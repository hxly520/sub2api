package handler

import (
	"errors"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

const (
	smartRouteSessionKey  = "__smart_route_session"
	smartRouteMaxAttempts = 12
	smartRouteRetryWindow = 30 * time.Second
)

// One request, independent of Gin key restoration and per-provider loops. All
// mutations are on the handler goroutine. Never send this state to billing jobs.
type smartRouteSession struct {
	primaryID        int64
	modelKey         string
	current          *service.APIKey
	pinned           bool
	stateless        bool
	uncertainLimit   int
	attempts         int
	firstFailure     time.Time
	attempted        map[int64]struct{}
	accountProbe     int64
	exhausted        bool
	poolLimited      bool
	selectionBlocked bool
	skippedCooling   bool
	probeBusy        bool
	policyDenied     bool
}

// A composite platform or profit gate may exclude the last remaining account
// after another one already returned 502. Keep native selection within this
// group, but never treat that pool as an outage and bill a different group.
func smartRoutePolicyDenied(c *gin.Context) {
	if s := smartRouteSessionFor(c); s != nil {
		s.policyDenied = true
	}
}

func smartRouteSessionFor(c *gin.Context) *smartRouteSession {
	if c == nil {
		return nil
	}
	v, _ := c.Get(smartRouteSessionKey)
	s, _ := v.(*smartRouteSession)
	return s
}

// Isolate protocols; aliases of the same endpoint share the same health.
func smartRouteHealthModel(path, model string) string {
	switch strings.TrimSuffix(path, "/") {
	case "/v1/responses", "/responses":
		return model
	case "/v1/chat/completions", "/chat/completions":
		return "chat\x00" + model
	case "/v1/messages", "/messages":
		return "messages\x00" + model
	default:
		return "generate\x00" + model
	}
}
func smartRouteIsPlainGeneration(body []byte) bool {
	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return false
	}
	// A tool result can be in the conversation history even if the client
	// did not send any new definitions. Never inspect the text itself.
	return smartRouteAll(root, func(k string, v gjson.Result) bool {
		switch k {
		case "tools", "tool_choice", "functions", "function_call", "previous_response_id", "conversation", "background", "include", "prompt", "metadata", "web_search_options", "cachedContent", "cached_content", "container":
			return false
		case "store":
			return v.Type == gjson.False
		case "messages", "input", "contents":
			return smartRoutePlainHistory(v, 0)
		}
		return true
	})
}

func smartRoutePlainHistory(v gjson.Result, depth int) bool {
	if depth > 8 {
		return false
	}
	if v.Type == gjson.String {
		return true
	}
	if !v.IsArray() && !v.IsObject() {
		return false
	}
	return smartRouteAll(v, func(k string, item gjson.Result) bool {
		switch k {
		case "", "content", "parts":
			return smartRoutePlainHistory(item, depth+1)
		case "role":
			return item.Str == "user" || item.Str == "assistant" || item.Str == "system" || item.Str == "developer" || item.Str == "model"
		case "type":
			return item.Str == "text" || item.Str == "message" || item.Str == "input_text" || item.Str == "output_text"
		case "text", "name":
			return item.Type == gjson.String
		}
		return false
	})
}
func (s *smartRouteSession) hasBudget() bool {
	return s == nil || (s.attempts < smartRouteMaxAttempts && (s.uncertainLimit == 0 || s.attempts < s.uncertainLimit) &&
		(s.firstFailure.IsZero() || time.Since(s.firstFailure) < smartRouteRetryWindow))
}
func smartRouteWithinBudget(c *gin.Context) bool { return smartRouteSessionFor(c).hasBudget() }
func smartRouteBudgetError(c *gin.Context) {
	if !c.Writer.Written() && c.Request.Context().Err() == nil {
		c.Header("Retry-After", "1")
		smartRouteProtocolError(c, http.StatusServiceUnavailable, "server_error", "route_budget_exhausted", "Route retry budget exhausted; retry shortly")
	}
}
func (s *smartRouteSession) fail() {
	if s.firstFailure.IsZero() {
		s.firstFailure = time.Now()
	}
}

// The scheduler alone is allowed to signal pool exhaustion. A downstream 429 or
// an error that merely mentions capacity must not bypass any local quota.
func smartRouteSelectionFailed(c *gin.Context, err error) bool {
	s := smartRouteSessionFor(c)
	if s == nil || err == nil {
		return false
	}
	noAccounts := errors.Is(err, service.ErrNoAvailableAccounts) || errors.Is(err, service.ErrNoAvailableCompactAccounts)
	s.selectionBlocked = !noAccounts || errors.Is(err, service.ErrChannelModelRestricted) || errors.Is(err, service.ErrSmartRoutePoolPolicyDenied)
	s.exhausted = !s.selectionBlocked
	s.poolLimited = s.exhausted && selectionFailureHasEffectiveRateLimit(err.Error())
	if s.exhausted {
		s.fail()
	}
	// Locally skipped accounts do not represent failed HTTP attempts. Do not
	// invent an upstream 502 or query persistent model support for this case.
	if s.exhausted && !s.policyDenied && (s.skippedCooling || c.GetBool(smartRouteMediaSkippedKey)) &&
		smartRouteGuard(c) == nil && !c.Writer.Written() && c.Request.Context().Err() == nil {
		markOpsRoutingCapacityLimited(c)
		smartRouteProtocolError(c, http.StatusServiceUnavailable, "server_error", "route_unavailable", "No eligible text account is currently available")
		return true
	}
	return false
}

func smartRouteExclusions(c *gin.Context, native map[int64]struct{}) map[int64]struct{} {
	s := smartRouteSessionFor(c)
	if s == nil {
		return native
	}
	s.releaseProbe()
	if len(s.attempted) == 0 {
		return native
	}
	out := make(map[int64]struct{}, len(native)+len(s.attempted))
	maps.Copy(out, native)
	maps.Copy(out, s.attempted)
	return out
}

// Negative IDs are the account namespace of the bounded health table. Do not
// enumerate all failed accounts on the hot path. Reject a cooling selection
// before taking any extra slots; add it to the native exclusion set locally.
func smartRouteAcquireAccount(c *gin.Context, id int64) bool {
	s := smartRouteSessionFor(c)
	if s == nil || s.pinned || id <= 0 {
		return true
	}
	if _, seen := s.attempted[id]; seen {
		return false
	}
	var probe bool
	if ok, busy := smartRouteTryAcquire(-id, s.modelKey, &probe); !ok {
		s.skippedCooling = true
		s.probeBusy = s.probeBusy || busy
		return false
	}
	if probe {
		s.accountProbe = id
		if writer, ok := c.Writer.(*smartRouteWriter); ok && writer.onOutput == nil {
			writer.onOutput = s.confirmAccount
		}
	}
	return true
}
func (s *smartRouteSession) confirmAccount() {
	if s.accountProbe != 0 {
		smartRouteSuccess(-s.accountProbe, s.modelKey)
		s.accountProbe = 0
	}
}
func (s *smartRouteSession) releaseProbe() {
	if s.accountProbe != 0 {
		smartRouteNeutral(-s.accountProbe, s.modelKey)
		s.accountProbe = 0
	}
}
func (s *smartRouteSession) finishAttempt(c *gin.Context, g *smartRouteAttemptGuard, err error, hasResult bool) {
	if s == nil {
		return
	}
	defer s.releaseProbe()
	reason := "completed"
	switch {
	case c.Request.Context().Err() != nil:
		reason = "client_gone"
	case err == nil:
		s.confirmAccount()
	case hasResult || c.Writer.Written():
		reason = "partial_or_committed"
	case g.rejected && !g.blocked:
		reason = "account_failover"
	default:
		reason = "terminal"
	}
	if err != nil && c.Request.Context().Err() == nil {
		s.fail()
		if g.failed && !s.pinned && g.accountID > 0 && !service.HasOpsClientBusinessLimited(c) && !service.IsOpsRequestScopedError(c) && service.GetOpsCyberPolicy(c) == nil && service.GetOpsOpenAISafety(c) == nil &&
			(g.rejected || g.lastStatus == 500 || g.lastStatus == 502 || g.lastStatus == 503 || g.lastStatus == 504 || g.lastStatus == 524) {
			smartRouteFailureWithDelay(-g.accountID, s.modelKey, g.retryAfter)
			s.accountProbe = 0
		}
	}
	if err == nil && s.attempts == 1 && !s.exhausted {
		return
	}
	if s.current == nil || s.current.GroupID == nil {
		return
	}
	logger.FromContext(c.Request.Context()).Info("gateway.smart_route.attempt",
		zap.String("component", "audit.smart_route"), zap.Int64("api_key_id", s.current.ID),
		zap.Int64("group_id", *s.current.GroupID), zap.Int64("account_id", g.accountID),
		zap.Int("attempt", s.attempts), zap.Int("upstream_status", g.lastStatus),
		zap.String("decision", reason), zap.Bool("has_result", hasResult),
		zap.Bool("committed", service.IsResponseCommitted(c) || c.Writer.Written()),
		zap.Int64("elapsed_ms", time.Since(g.started).Milliseconds()))
}
func (s *smartRouteSession) groupDecision(c *gin.Context, decision string, status int) {
	if s.current == nil || s.current.GroupID == nil {
		return
	}
	logger.FromContext(c.Request.Context()).Info("gateway.smart_route.group",
		zap.String("component", "audit.smart_route"), zap.Int64("api_key_id", s.current.ID),
		zap.Int64("group_id", *s.current.GroupID), zap.Int("attempts", s.attempts),
		zap.String("decision", decision), zap.Int("status", status),
		zap.Bool("pool_exhausted", s.exhausted), zap.Bool("usage_submitted", c.GetBool(smartRouteUsageSubmittedContextKey)))
}
