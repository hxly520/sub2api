package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const smartRouteAttemptGuardKey = "__smart_route_attempt_guard"

// A candidate can make multiple native account attempts. Every Forward starts
// unsafe; a later rejection must never erase a reset, timeout or partial result.
// The wrapper replaces Gin keys between candidates. Only the handler goroutine
// touches this state, and it never stores upstream bodies or request data.
type smartRouteAttemptGuard struct {
	started        time.Time
	accountID      int64
	blocked        bool
	forwards       int
	verifiedEvents int
	lastStatus     int
	retryAfter     time.Duration
	failed         bool
	rejected       bool
}

func smartRouteGuard(c *gin.Context) *smartRouteAttemptGuard {
	v, _ := c.Get(smartRouteAttemptGuardKey)
	g, _ := v.(*smartRouteAttemptGuard)
	return g
}

func smartRouteBeginForward(c *gin.Context, accountIDs ...int64) *smartRouteAttemptGuard {
	if submitted, _ := c.Get(smartRouteUsageSubmittedContextKey); submitted != false {
		return nil // ordinary API key, or usage already submitted
	}
	g := smartRouteGuard(c)
	if g == nil {
		g = &smartRouteAttemptGuard{}
		c.Set(smartRouteAttemptGuardKey, g)
	} else if !g.rejected {
		g.blocked = true
	}
	g.started = time.Now()
	g.retryAfter = 0
	g.accountID = 0
	if len(accountIDs) > 0 {
		g.accountID = accountIDs[0]
	}
	if s := smartRouteSessionFor(c); s != nil {
		s.attempts++
		if g.accountID > 0 {
			s.attempted[g.accountID] = struct{}{}
		}
	}
	g.forwards++
	g.failed, g.rejected, g.lastStatus = false, false, 0
	return g
}

// Only a single causal chain can confirm rejection. errors.As alone would
// also match a rejection joined with a transport error.
func smartRouteSingleFailoverError(err error) *service.UpstreamFailoverError {
	for ; err != nil; err = errors.Unwrap(err) {
		if f, ok := err.(*service.UpstreamFailoverError); ok {
			return f
		}
	}
	return nil
}

func (g *smartRouteAttemptGuard) finish(c *gin.Context, err error, hasResult bool) {
	if g == nil {
		return
	}
	session := smartRouteSessionFor(c)
	defer session.finishAttempt(c, g, err, hasResult)
	if err == nil || errors.Is(err, pkghttputil.ErrRequestBodyMemoryBudget) || shouldSkipOpenAIAccountFailureReport(c, err) {
		return
	}
	g.failed, g.lastStatus = true, c.GetInt(service.OpsUpstreamStatusCodeKey)
	f := smartRouteSingleFailoverError(err)
	if f == nil {
		return
	}
	g.lastStatus = f.StatusCode
	if seconds, ok := service.UpstreamRateLimitRetryAfterSeconds(f.StatusCode, f.ResponseHeaders, f.ResponseBody, 86400); ok {
		g.retryAfter = time.Duration(seconds) * time.Second
	}
	if service.GetOpsCyberPolicy(c) != nil || service.GetOpsOpenAISafety(c) != nil || c.GetBool(cyberPolicyRecordedKey) || hasResult || !f.ShouldRetryNextAccount() {
		return
	}
	credential := f.IsCredentialFailure()
	compat := f.Stage == service.GatewayFailureStageRequestCompatibility
	if credential || compat {
		g.failed = false
	}
	if f.StreamFailedFrame != nil ||
		f.SafeToFailoverAfterWrite || f.BoundUpstreamPassthrough || f.ForceCacheBilling ||
		strings.Contains(strings.ToLower(f.ResponseHeaders.Get("Content-Type")), "text/event-stream") {
		return
	}
	// A service may synthesize a 529 for an error frame received inside
	// HTTP 200, or retry internally. Its diagnostics can veto, never authorize.
	v, _ := c.Get(service.OpsUpstreamErrorsKey)
	events, _ := v.([]*service.OpsUpstreamErrorEvent)
	transportUnknown := false
	if len(events) != g.verifiedEvents {
		if len(events) != g.verifiedEvents+1 {
			return
		}
		e := events[g.verifiedEvents]
		if e == nil || e.DroppedEarlierAttempts != 0 {
			return
		}
		transportUnknown = e.Kind == "request_error" && e.UpstreamStatusCode == 0 && f.StatusCode == http.StatusBadGateway
		credentialEvent := credential && e.Kind == "credential_failover" && e.Stage == string(service.GatewayFailureStageAccountAuth)
		if !transportUnknown && ((!credentialEvent && e.Kind != "failover" && e.Kind != "retry_exhausted_failover") || e.UpstreamStatusCode != f.StatusCode) {
			return
		}
		g.verifiedEvents++
	}
	if smartRoutePayloadHasResult(f.ResponseBody) || smartRouteRequestRejection(f.StatusCode, f.ResponseBody) {
		g.failed = false
		return
	}
	unknown := transportUnknown || f.StreamOutcomeUnknown || f.ConnectionResetBeforeOutput || f.StreamReadErrorCode != "" || f.StatusCode == 504 || f.StatusCode == 524 || f.StatusCode == 408
	// Typed credential and local tool compatibility failures are exceptions to
	// the scope rules, not to result, stream or attempt-attribution barriers.
	if credential || compat {
		g.rejected = !unknown && ((credential && f.Scope == service.GatewayFailureScopeAccount) || (compat && f.Reason == service.OpenAIResponsesToolsUnsupportedReason))
		return
	}
	if f.Reason != "" || f.Scope == service.GatewayFailureScopeRequest {
		return
	}
	if unknown {
		if session != nil && session.stateless && session.uncertainLimit == 0 && !c.Writer.Written() && c.Request.Context().Err() == nil {
			session.uncertainLimit = session.attempts + 1
			g.rejected = true
		}
		return
	}
	g.rejected = smartRouteExplicitRejection(f.StatusCode, f.ResponseBody, true)
	// Only a native, typed upstream failure authorizes the broader policy.
	// Never treat a local middleware response as a provider error.
	if !g.rejected && session != nil && !session.pinned {
		switch f.StatusCode {
		case 401, 402, 403, 405, 429, 500, 502, 503, 529:
			g.rejected = true
		}
	}
}

func smartRoutePayloadHasResult(body []byte) bool {
	if !gjson.ValidBytes(body) {
		return false
	}
	r := gjson.ParseBytes(body)
	for _, path := range []string{"usage", "response", "output", "choices", "error.usage", "data.usage", "usageMetadata", "usage_metadata", "error.usageMetadata", "error.usage_metadata", "candidates", "content", "responseId", "response_id", "tool_calls", "output_text"} {
		if r.Get(path).Exists() {
			return true
		}
	}
	return false
}
func smartRouteRequestRejection(status int, body []byte) bool {
	for _, path := range []string{"error.code", "error.type", "error.status"} {
		switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, path).String())) {
		case "invalid_request_error":
			// A typed model-missing code is often wrapped in the generic
			// invalid_request_error type. Still veto any other policy field.
			if path != "error.type" || !smartRouteExplicitRejection(status, body, false) {
				return true
			}
		case "invalid_argument", "context_length_exceeded", "safety", "content_policy_violation", "request_filtered", "content_filter", "permission_error", "permission_denied", "insufficient_quota", "billing_hard_limit_reached":
			return true
		}
	}
	return false
}

// Match actual error fields, not echoed request content or a generic 5xx.
func smartRouteExplicitRejection(status int, body []byte, upstream bool) bool {
	const atCapacity = "Selected model is at capacity. Please try a different model."
	capacityStatus := upstream && (status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable || status == 529)
	if !gjson.ValidBytes(body) {
		return capacityStatus && strings.EqualFold(strings.TrimSpace(string(body)), atCapacity)
	}
	root := gjson.ParseBytes(body)
	if root.Get("usage").Exists() || root.Get("response").Exists() || root.Get("output").Exists() || root.Get("choices").Exists() {
		return false
	}
	code := strings.TrimSpace(root.Get("error.code").String())
	if code == "" {
		code = strings.TrimSpace(root.Get("error.type").String())
	}
	switch strings.ToLower(code) {
	case "model_not_found", "model_unavailable", "unsupported_model", "model_not_supported":
		return status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusUnprocessableEntity
	case "server_is_overloaded", "overloaded_error", "model_overloaded", "capacity_exceeded", "insufficient_capacity":
		return capacityStatus || (upstream && status == http.StatusBadRequest)
	case "", "server_error", "rate_limit_error":
		return capacityStatus && (strings.EqualFold(strings.TrimSpace(root.Get("error.message").String()), atCapacity) ||
			strings.EqualFold(strings.TrimSpace(root.Get("message").String()), atCapacity))
	}
	return false
}

func smartRoutePreflightRejected(c *gin.Context, status int, body []byte) bool {
	v, _ := c.Get(service.OpsUpstreamErrorsKey)
	events, _ := v.([]*service.OpsUpstreamErrorEvent)
	if c.GetInt(service.OpsUpstreamStatusCodeKey) != 0 || len(events) > 0 {
		return false
	}
	if service.HasOpsClientBusinessLimited(c) && service.OpsClientBusinessLimitedReason(c) != service.OpsClientBusinessLimitedReasonLocalModelConfiguration {
		return false
	}
	s := smartRouteSessionFor(c)
	if s != nil && s.selectionBlocked {
		return false
	}
	switch status {
	case http.StatusTooManyRequests:
		return s != nil && s.poolLimited && s.exhausted
	case http.StatusServiceUnavailable, http.StatusBadGateway:
		// Profit admission uses the same diagnostic as an empty account pool.
		return (isOpsRoutingCapacityLimited(c) || (s != nil && s.exhausted)) && gjson.GetBytes(body, "error.message").String() != profitVetoExhaustedMessage
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
		if (c.GetBool(smartRouteUnresolvedKey) || (status == http.StatusNotFound && s != nil && s.exhausted)) && service.OpsClientBusinessLimitedReason(c) == service.OpsClientBusinessLimitedReasonLocalModelConfiguration {
			return true
		}
		return smartRouteExplicitRejection(status, body, false)
	}
	return false
}

// Native handlers map exhausted model/capacity errors to generic 502/503.
func (g *smartRouteAttemptGuard) rejectedWithStatus(status int) bool {
	return g.rejected && (status == g.lastStatus || status == http.StatusBadGateway || status == http.StatusServiceUnavailable)
}

func smartRouteCanReplay(c *gin.Context, status int, body []byte) bool {
	if c == nil || c.Request == nil || c.Request.Context().Err() != nil || service.IsResponseCommitted(c) || service.IsOpsRequestScopedError(c) {
		return false
	}
	if submitted, _ := c.Get(smartRouteUsageSubmittedContextKey); submitted != false {
		return false
	}
	if s := smartRouteSessionFor(c); s != nil && (!s.hasBudget() || s.selectionBlocked || s.pinned) {
		return false
	}
	if _, inBand := service.GetOpsStreamError(c); inBand {
		return false
	}
	g := smartRouteGuard(c)
	if g == nil {
		return smartRoutePreflightRejected(c, status, body)
	}
	return !g.blocked && !service.HasOpsClientBusinessLimited(c) && g.rejectedWithStatus(status)
}

// Keep native scheduling and exhausted-error handling, but prevent the
// handler from replaying an ambiguous request on this or another account.
// Never mutate the service's original error (also used for health reporting).
func smartRouteHandlerFailover(c *gin.Context, err error, hasResult bool) *service.UpstreamFailoverError {
	var f *service.UpstreamFailoverError
	if !errors.As(err, &f) || f == nil {
		return nil
	}
	g := smartRouteGuard(c)
	if g == nil {
		return f // ordinary keys retain all native retries
	}
	if !hasResult && !c.IsAborted() && !c.Writer.Written() && !c.GetBool(cyberPolicyRecordedKey) &&
		service.GetOpsCyberPolicy(c) == nil && service.GetOpsOpenAISafety(c) == nil && smartRouteCanReplay(c, f.StatusCode, nil) {
		// Retain the native per-group account budget; the session bounds the
		// entire chain. Pool mode must not sleep and retry the same account.
		if !f.RetryableOnSameAccount {
			return f
		}
		bounded := *f
		bounded.RetryableOnSameAccount = false
		return &bounded
	}
	g.blocked = true
	if hasResult && !c.GetBool(smartRouteUsageSubmittedContextKey) {
		// Let the existing terminal error path account for a partial result.
		return nil
	}
	stopped := *f
	stopped.NextAccountAction = service.NextAccountStop
	return &stopped
}

// A failed upstream may justify a short cooldown for future requests even if
// the present request might already have run. This never grants replay rights.
func smartRouteShouldCool(c *gin.Context, status int, body []byte) bool {
	if c == nil || c.Request == nil || c.Request.Context().Err() != nil || service.IsOpsRequestScopedError(c) || c.GetBool(smartRouteMediaSkippedKey) {
		return false
	}
	// A terminal error after SSE headers still has HTTP 200 on the wire.
	streamErr, inBand := service.GetOpsStreamError(c)
	if inBand {
		if streamErr.RequestScoped {
			return false
		}
		status = streamErr.IntendedStatus
	}
	if status < http.StatusBadRequest || c.GetBool(cyberPolicyRecordedKey) || service.GetOpsCyberPolicy(c) != nil || service.GetOpsOpenAISafety(c) != nil {
		return false
	}
	g := smartRouteGuard(c)
	if g == nil {
		return smartRoutePreflightRejected(c, status, body)
	}
	if (!g.failed && !streamErr.CountTowardsSLA) || service.HasOpsClientBusinessLimited(c) {
		return false
	}
	if g.rejected {
		return g.rejectedWithStatus(status)
	}
	if status < http.StatusInternalServerError {
		return false
	}
	if streamErr.UpstreamStatus != 0 {
		status = streamErr.UpstreamStatus
	} else if g.lastStatus != 0 {
		status = g.lastStatus // do not mistake a mapped 401/403/429 for a 502
	}
	switch status {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, 524, 529:
		return true
	}
	return false
}
