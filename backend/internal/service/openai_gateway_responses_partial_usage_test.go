//go:build unit

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func runResponsesMeteredForward(t *testing.T, ctx context.Context, account *Account, body []byte, frames string) (*gin.Context, string, *httpUpstreamRecorder, *OpenAIForwardResult, error) {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", bytes.NewReader(body))
	ct := "application/json"
	if gjson.GetBytes(body, "stream").Bool() {
		ct = "text/event-stream"
	}
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {ct}, "X-Request-Id": {"rid_metered"}}, Body: io.NopCloser(strings.NewReader(frames))}}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
	result, err := svc.Forward(ctx, c, account, body)
	require.Len(t, upstream.requests, 1)
	return c, rec.Body.String(), upstream, result, err
}

func TestForwardResponsesPreservesMeteredStreamFailure(t *testing.T) {
	const partial = `data: {"type":"response.output_text.delta","delta":"partial"}` + "\n\n"
	const metered = `data: {"type":"response.in_progress","response":{"id":"resp_metered","usage":{"input_tokens":17,"output_tokens":8,"input_tokens_details":{"cached_tokens":4}}}}` + "\n\n"
	const failed = `data: {"type":"response.failed","response":{"id":"resp_metered","error":{"code":"server_error","message":"upstream processing failed"},"usage":{"input_tokens":17,"output_tokens":8,"input_tokens_details":{"cached_tokens":4}}}}` + "\n\n"
	for _, pass := range []bool{false, true} {
		for _, tc := range []struct {
			name, frames string
			wantUsage    bool
		}{
			{"after-output-eof", partial + metered, true},
			{"pre-output-eof", metered, true},
			{"failure-after-output", partial + failed, true},
			{"failure-before-output", failed, true},
			{"no-usage", partial, false},
		} {
			t.Run(fmt.Sprintf("passthrough=%t/%s", pass, tc.name), func(t *testing.T) {
				body := []byte(`{"model":"gpt-5.4","input":"hello","stream":true}`)
				account := rawChatCompletionsTestAccount()
				account.Extra = map[string]any{openai_compat.ExtraKeyResponsesSupported: true, "openai_passthrough": pass}
				c, out, _, result, err := runResponsesMeteredForward(t, t.Context(), account, body, tc.frames)
				require.Error(t, err)
				require.Equal(t, pass, c.GetBool("openai_passthrough"))
				require.Empty(t, OpenAIStreamFailureResponseID(c), "single-group fallback retains its original ID policy")
				if !tc.wantUsage {
					require.Nil(t, result)
					return
				}
				var retry *UpstreamFailoverError
				require.False(t, errors.As(err, &retry))
				require.NotNil(t, result)
				require.Equal(t, "rid_metered", result.RequestID)
				require.Equal(t, "resp_metered", result.ResponseID)
				require.True(t, result.Stream)
				require.Equal(t, 17, result.Usage.InputTokens)
				require.Equal(t, 8, result.Usage.OutputTokens)
				require.Equal(t, 4, result.Usage.CacheReadInputTokens)
				if strings.HasPrefix(tc.frames, partial) {
					require.Equal(t, 1, strings.Count(out, `"delta":"partial"`))
					require.NotNil(t, result.FirstTokenMs)
				}
				require.NotContains(t, out, "response.completed")
			})
		}
	}
}

func TestSmartRouteStreamFailureIDDoesNotExposeDiscardedPreamble(t *testing.T) {
	const created = `data: {"type":"response.created","response":{"id":"resp_discarded"}}` + "\n\n"
	body := []byte(`{"model":"gpt-5.4","input":"hello","stream":true}`)
	for _, pass := range []bool{false, true} {
		t.Run(fmt.Sprintf("passthrough=%t", pass), func(t *testing.T) {
			account := rawChatCompletionsTestAccount()
			account.Extra = map[string]any{openai_compat.ExtraKeyResponsesSupported: true, "openai_passthrough": pass}
			c, out, _, _, err := runResponsesMeteredForward(t, WithSmartRouteRPM(t.Context()), account, body, created)
			var failure *UpstreamFailoverError
			require.ErrorAs(t, err, &failure)
			require.True(t, failure.StreamOutcomeUnknown, "HTTP 200 followed by EOF is not a provider 502")
			require.NotContains(t, out, "resp_discarded")
			require.Empty(t, OpenAIStreamFailureResponseID(c))
		})
	}
}

func TestSmartRouteStreamFailureIDOnlyUsesValidResponses(t *testing.T) {
	ctx := WithSmartRouteRPM(t.Context())
	const valid = `{"id":"resp_event","response":{"id":"resp_ok-1"}}`
	require.Equal(t, "resp_ok-1", openAIStreamLifecycleResponseID(ctx, []byte(valid), "response.in_progress"))
	require.Empty(t, openAIStreamLifecycleResponseID(t.Context(), []byte(valid), "response.created"))
	require.Empty(t, openAIStreamLifecycleResponseID(ctx, []byte(valid), "response.output_item.added"))
	for _, body := range []string{
		`{"id":"resp_event"}`,
		`{"response":{"id":"msg_wrong"}}`,
		`{"response":{"id":" resp_not_exact "}}`,
		`{"response":{"id":"resp_"}}`,
		`{"response":{"id":"resp_bad\n"}}`,
		`{"response":{"id":"resp_partial"}`,
	} {
		require.Empty(t, openAIStreamLifecycleResponseID(ctx, []byte(body), "response.created"), body)
	}
}

func TestForwardResponsesChatRejectsTruncatedOrInterruptedToolCalls(t *testing.T) {
	const usage = `{"prompt_tokens":42,"completion_tokens":8192,"prompt_cache_hit_tokens":12,"total_tokens":8234}`
	const tool = `{"tool_calls":[{"index":0,"id":"call_sensitive","type":"function","function":{"name":"private_name","arguments":"{\"value\":\"private_fragment"}}]}`
	const text = `data: {"id":"chat_first","choices":[{"delta":{"content":"already sent"}}]}` + "\n\n"
	for _, tc := range []struct {
		name, finish, prefix, terminal string
		stream                         bool
	}{
		{"length", "length", "", "incomplete", true},
		{"after-text", "length", text, "incomplete", true},
		{"filtered", "content_filter", "", "incomplete", true},
		{"malformed", "tool_calls", "", "failed", true},
		{"bad-finish", "secret_reason", "", "failed", true},
		{"buffered-length", "length", "", "incomplete", false},
		{"buffered-malformed", "tool_calls", "", "failed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":"deepseek-v4-flash","input":"hello","max_output_tokens":8192,"stream":%t}`, tc.stream))
			frames := fmt.Sprintf(`{"id":"chat_first","choices":[{"message":%s,"finish_reason":%q}],"usage":%s}`, tool, tc.finish, usage)
			if tc.stream {
				frames = tc.prefix + fmt.Sprintf(`data: {"id":"chat_first","choices":[{"delta":%s,"finish_reason":%q}]}`, tool, tc.finish) + "\n\n" +
					`data: {"id":"chat_usage","choices":[],"usage":` + usage + "}\n\ndata: [DONE]\n\n"
			}
			c, out, upstream, result, err := runResponsesMeteredForward(t, t.Context(), forceChatResponsesFallbackAccount(), body, frames)
			require.Error(t, err)
			require.NotNil(t, result)
			require.Equal(t, 8192, result.Usage.OutputTokens)
			require.Equal(t, 12, result.Usage.CacheReadInputTokens)
			require.Equal(t, int64(8192), gjson.GetBytes(upstream.lastBody, "max_completion_tokens").Int())
			require.False(t, gjson.GetBytes(upstream.lastBody, "max_tokens").Exists())
			require.True(t, IsResponseCommitted(c))
			require.Contains(t, out, `"status":"`+tc.terminal+`"`)
			require.Contains(t, out, `"output_tokens":8192`)
			require.NotContains(t, out, "chat_usage")
			require.NotContains(t, out, "response.completed")
			require.NotContains(t, out, "response.function_call_arguments.done")
			require.NotContains(t, out, "response.output_item.done")
			require.NotContains(t, out, "[DONE]")
			if tc.prefix != "" {
				require.Contains(t, out, "already sent")
				require.Contains(t, out, "response.function_call_arguments.delta")
			} else {
				require.NotContains(t, out, "private_fragment")
			}
			if tc.stream {
				require.Equal(t, 1, strings.Count(out, "event: response."+tc.terminal))
				seq := int64(0)
				for _, line := range strings.Split(out, "\n") {
					if data, ok := strings.CutPrefix(line, "data: "); ok {
						require.Equal(t, seq, gjson.Get(data, "sequence_number").Int())
						seq++
					}
				}
			}
			op, ok := GetOpsStreamError(c)
			require.True(t, ok)
			require.Equal(t, !tc.stream, op.NonStream)
			for _, s := range []string{"secret_reason", "private_name", "private_fragment", "call_sensitive"} {
				require.NotContains(t, err.Error()+op.Message, s)
			}
			if tc.finish == "length" {
				require.Contains(t, out, `"reason":"max_output_tokens"`)
				require.True(t, op.RequestScoped)
			}
		})
	}
}

func TestResponsesChatPrefixSizeAndDrain(t *testing.T) {
	var released string
	prefix := &responsesChatToolPrefix{release: func(wire string) { released += wire }}
	event := apicompat.ResponsesStreamEvent{Type: "response.function_call_arguments.delta"}
	require.True(t, prefix.hold(event, "first"))
	require.Empty(t, released)
	require.False(t, prefix.hold(event, strings.Repeat("x", responsesChatPrefixMaxBytes)))
	require.Equal(t, "first", released)
	require.Nil(t, prefix.deadline())
	require.False(t, prefix.hold(event, "late"))
	require.Zero(t, prefix.finish(true))
	require.Equal(t, "first", released)
}

func TestResponsesChatPrefixDeadlineWhileUpstreamIsIdle(t *testing.T) {
	// The upstream doesn't produce the next line until the pending prefix
	// reaches the wire. No independent goroutine may touch the writer.
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	released := make(chan struct{})
	go func() {
		_, _ = io.WriteString(pw, `data: {"choices":[{"delta":{"tool_calls":[{"function":{"name":"write","arguments":"{}"}}]}}]}`+"\n\n")
		select {
		case <-released:
		case <-time.After(3 * time.Second):
		}
		_, _ = io.WriteString(pw, "data: [DONE]\n\n")
	}()
	prefix := &responsesChatToolPrefix{release: func(wire string) { close(released) }}
	defer prefix.finish(false)
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	start := time.Now()
	scan := svc.scanCCStreamWithPrefix(c, &http.Response{Body: pr}, rawChatCompletionsTestAccount(), "deepseek-v4-flash", "test", "", start, prefix, func(_ *apicompat.ChatCompletionsChunk) {
		require.True(t, prefix.hold(apicompat.ResponsesStreamEvent{Type: "response.function_call_arguments.delta"}, "{}"))
	})
	require.NoError(t, scan.Err)
	require.True(t, scan.SawDone)
	require.Nil(t, prefix.deadline())
	require.GreaterOrEqual(t, time.Since(start), responsesChatPrefixMaxWait)
}

func TestForwardResponsesChatDrainWithoutFakeCompletion(t *testing.T) {
	const chunk = `data: {"id":"chat_tool","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_tool","function":{"name":"write","arguments":"{}"}}]}}]}` + "\n\n"
	const usage = `data: {"choices":[],"usage":{"prompt_tokens":2,"completion_tokens":7}}` + "\n\n"
	const done = "data: [DONE]\n\n"
	const stop = `data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n"
	for _, tc := range []struct {
		name, tail       string
		success, metered bool
	}{
		{"valid", stop + usage + done, true, true},
		{"valid-no-sentinel", stop + usage, true, true},
		{"missing-terminal", usage, false, true},
		{"wrong-delta-with-usage", `data: {"choices":[{"delta":false}],"usage":{"prompt_tokens":2,"completion_tokens":7}}` + "\n\n" + done, false, true},
		{"failed-finish", strings.Replace(stop, "tool_calls", "insufficient_system_resource", 1) + usage + done, false, true},
		{"empty-usage-after-real", usage + `data: {"choices":[],"usage":{}}` + "\n\n", false, true},
		{"malformed-delta", "data: {\n\n" + stop + usage + done, false, true},
		{"upstream-error", `data: {"error":{"message":"oops"}}` + "\n\n" + usage + done, false, true},
		{"no-usage", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"deepseek-v4-flash","input":"hi","stream":true}`)
			c, out, upstream, result, err := runResponsesMeteredForward(t, t.Context(), forceChatResponsesFallbackAccount(), body, chunk+tc.tail)
			require.False(t, gjson.GetBytes(upstream.lastBody, "max_completion_tokens").Exists())
			if tc.metered {
				require.NotNil(t, result)
				require.Equal(t, 7, result.Usage.OutputTokens)
				require.Contains(t, out, `"output_tokens":7`)
			} else {
				require.Nil(t, result)
			}
			if tc.success {
				require.NoError(t, err)
				for _, evt := range []string{"response.output_item.added", "response.function_call_arguments.delta", "response.function_call_arguments.done", "response.output_item.done", "response.completed"} {
					require.Equal(t, 1, strings.Count(out, "event: "+evt+"\n"))
				}
			} else {
				require.Error(t, err)
				require.True(t, IsResponseCommitted(c))
				require.Equal(t, 1, strings.Count(out, "event: response.failed"))
				require.NotContains(t, out, "response.completed")
				require.NotContains(t, out, "call_tool")
				require.NotContains(t, out, "[DONE]")
			}
		})
	}
}
