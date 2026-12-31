package handler

import (
	"errors"
	"net/http"
	"strings"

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
	blocked        bool
	forwards       int
	verifiedEvents int
	lastStatus     int
	failed         bool
	rejected       bool
}

func smartRouteGuard(c *gin.Context) *smartRouteAttemptGuard {
	v, _ := c.Get(smartRouteAttemptGuardKey)
	g, _ := v.(*smartRouteAttemptGuard)
	return g
}

func smartRouteBeginForward(c *gin.Context) *smartRouteAttemptGuard {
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
	if g == nil || err == nil || errors.Is(err, pkghttputil.ErrRequestBodyMemoryBudget) || shouldSkipOpenAIAccountFailureReport(c, err) {
		return
	}
	g.failed, g.lastStatus = true, c.GetInt(service.OpsUpstreamStatusCodeKey)
	f := smartRouteSingleFailoverError(err)
	if f == nil {
		return
	}
	if f.IsCredentialFailure() || f.Stage == service.GatewayFailureStageRequestCompatibility {
		g.failed = false
		return
	}
	g.lastStatus = f.StatusCode
	if hasResult || !f.ShouldRetryNextAccount() || f.Reason != "" ||
		f.StreamFailedFrame != nil || f.StreamReadErrorCode != "" || f.ConnectionResetBeforeOutput ||
		f.SafeToFailoverAfterWrite || f.BoundUpstreamPassthrough || f.ForceCacheBilling ||
		strings.Contains(strings.ToLower(f.ResponseHeaders.Get("Content-Type")), "text/event-stream") {
		return
	}
	// A service may synthesize a 529 for an error frame received inside
	// HTTP 200, or retry internally. Its diagnostics can veto, never authorize.
	v, _ := c.Get(service.OpsUpstreamErrorsKey)
	events, _ := v.([]*service.OpsUpstreamErrorEvent)
	if len(events) != g.verifiedEvents {
		if len(events) != g.verifiedEvents+1 {
			return
		}
		e := events[g.verifiedEvents]
		if e == nil || e.Kind != "failover" || e.UpstreamStatusCode != f.StatusCode || e.DroppedEarlierAttempts != 0 {
			return
		}
		g.verifiedEvents++
	}
	g.rejected = smartRouteExplicitRejection(f.StatusCode, f.ResponseBody, true)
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
	switch status {
	case http.StatusServiceUnavailable, http.StatusBadGateway:
		// Profit admission uses the same diagnostic as an empty account pool.
		return isOpsRoutingCapacityLimited(c) && gjson.GetBytes(body, "error.message").String() != profitVetoExhaustedMessage
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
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
		// Keep one chance for another account in the cheaper group. Never
		// multiply native same-account sleeps by up to five candidates.
		if !f.RetryableOnSameAccount && g.forwards < 2 {
			return f
		}
		bounded := *f
		bounded.RetryableOnSameAccount = false
		if g.forwards >= 2 {
			bounded.NextAccountAction = service.NextAccountStop
		}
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
	if c == nil || c.Request == nil || c.Request.Context().Err() != nil || service.IsOpsRequestScopedError(c) {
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
