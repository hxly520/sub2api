package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Hold only a tool-only prefix for a DeepSeek Chat bridge. response.created
// stays on the wire, so this is never a window for replaying the request.
// Payloads are measured after SSE encoding; neither deadline nor size resets
// across parallel tools. The scanner goroutine never writes to Gin.
const (
	responsesChatPrefixMaxBytes = 64 << 10
	responsesChatPrefixMaxWait  = 500 * time.Millisecond
)

type responsesChatToolPrefix struct {
	release func(string)
	pending strings.Builder
	count   int
	expired <-chan struct{}
	stop    context.CancelFunc
}

func (p *responsesChatToolPrefix) deadline() <-chan struct{} {
	if p == nil {
		return nil
	}
	return p.expired
}

func (p *responsesChatToolPrefix) hold(event apicompat.ResponsesStreamEvent, wire string) bool {
	if p == nil || p.release == nil || event.Type == "response.created" {
		return false
	}
	tool := event.Type == "response.function_call_arguments.delta" ||
		(event.Type == "response.output_item.added" && event.Item != nil &&
			(event.Item.Type == "function_call" || event.Item.Type == "custom_tool_call" || event.Item.Type == "tool_search_call"))
	if !tool || p.pending.Len()+len(wire) > responsesChatPrefixMaxBytes {
		p.finish(true)
		return false
	}
	if p.stop == nil {
		ctx, cancel := context.WithTimeout(context.Background(), responsesChatPrefixMaxWait)
		p.stop, p.expired = cancel, ctx.Done()
	}
	_, _ = p.pending.WriteString(wire)
	p.count++
	return true
}

// finish permanently locks in pass-through. Return the number of unsent
// events so a terminal failure can use the next contiguous wire sequence.
func (p *responsesChatToolPrefix) finish(send bool) int {
	if p == nil || p.release == nil {
		return 0
	}
	if p.stop != nil {
		p.stop()
	}
	discarded := p.count
	if send && p.count != 0 {
		p.release(p.pending.String())
		discarded = 0
	}
	*p = responsesChatToolPrefix{}
	return discarded
}

// Keep scalar limits only, after the final upstream policy/clamp. An absent
// limit is unknown, not proof of a provider default or a hard model cap.
type responsesChatLimits struct {
	requested          *int
	completion, legacy *int64
}

func newResponsesChatLimits(requested *int, outbound []byte) responsesChatLimits {
	read := func(key string) *int64 {
		v := gjson.GetBytes(outbound, key)
		if v.Type != gjson.Number {
			return nil
		}
		n := v.Int()
		return &n
	}
	return responsesChatLimits{requested: requested, completion: read("max_completion_tokens"), legacy: read("max_tokens")}
}

func (limits responsesChatLimits) observe(c *gin.Context, accountID int64, stream bool, finish string, tools bool, usage OpenAIUsage, err error) {
	// finish_reason is supplied by the upstream, not trusted diagnostic text.
	switch finish {
	case "", "stop", "length", "tool_calls", "function_call", "content_filter", "error", "failed", "cancelled", "canceled", "insufficient_system_resource":
	default:
		finish = "other"
	}
	invalid := errors.Is(err, apicompat.ErrInvalidChatToolArguments)
	log := logger.FromContext(c.Request.Context())
	if err == nil && !log.Core().Enabled(zap.DebugLevel) {
		return
	}
	log = log.With(
		zap.Int64("account_id", accountID), zap.Bool("stream", stream),
		zap.Intp("inbound_max_output_tokens", limits.requested),
		zap.Int64p("outbound_max_completion_tokens", limits.completion),
		zap.Int64p("outbound_max_tokens", limits.legacy),
		zap.String("finish_reason", finish), zap.Int("output_tokens", usage.OutputTokens),
		zap.Bool("usage_observed", openAIUsageHasTokens(&usage)),
		zap.Bool("has_tool_calls", tools), zap.Bool("tool_arguments_complete", tools && err == nil),
	)
	if err == nil {
		log.Debug("openai.responses_chat.terminal")
		return
	}
	op := OpsStreamError{ErrType: "upstream_error", Code: "chat_response_interrupted", Message: "Upstream Chat response was interrupted.", IntendedStatus: http.StatusBadGateway, NonStream: !stream}
	if invalid {
		op.Code, op.Message = "invalid_tool_arguments", "Upstream returned invalid tool arguments."
	}
	switch finish {
	case "length":
		op.Code, op.Message = "max_output_tokens", "Upstream reached the output limit. Split the operation into smaller steps."
		op.RequestScoped = limits.requested != nil && *limits.requested > 0 && usage.OutputTokens == *limits.requested && limits.completion != nil && *limits.completion == int64(*limits.requested)
	case "content_filter":
		op.Code, op.Message, op.RequestScoped = "content_filter", "Upstream filtered the response.", true
	}
	if op.RequestScoped {
		op.IntendedStatus = http.StatusBadRequest
		op.ErrType = "invalid_request_error"
		MarkOpsRequestScopedError(c, op.ErrType)
	}
	op.CountTowardsSLA = !op.RequestScoped
	MarkOpsStreamErrorValue(c, op)
	log.Warn("openai.responses_chat.terminal", zap.String("code", op.Code))
}
