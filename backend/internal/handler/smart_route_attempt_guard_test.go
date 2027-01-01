package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newSmartRouteGuardContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set(smartRouteUsageSubmittedContextKey, false)
	return c
}

func TestSmartRouteGuardPreflight(t *testing.T) {
	for _, tc := range []struct {
		status           int
		body             string
		noAccounts, want bool
	}{
		{503, `{"error":{"type":"api_error","message":"Service temporarily unavailable"}}`, true, true},
		{503, `{"error":{"type":"billing_service_error"}}`, false, false},
		{503, fmt.Sprintf(`{"error":{"type":"api_error","message":%q}}`, profitVetoExhaustedMessage), true, false},
		{503, `{"error":{"message":"No available accounts"}}`, false, false},
		{502, "", false, false},
		{429, `{"error":{"type":"rate_limit_exceeded","message":"capacity"}}`, false, false},
		{429, `{"error":{"type":"rate_limit_error"}}`, true, false},
		{400, `{"error":{"type":"unsupported_model"}}`, false, true},
		{404, `{"error":{"code":"model_not_found"}}`, false, true},
		{422, `{"error":{"code":"model_not_supported"}}`, false, true},
		{404, `{"error":{"message":"model not found"}}`, false, false},
		{404, `{"error":{"code":"model_not_found"}`, false, false},
		{400, `{"error":{"code":"invalid_request_error","message":"capacity"}}`, false, false},
	} {
		c := newSmartRouteGuardContext()
		if tc.noAccounts {
			markOpsRoutingCapacityLimitedIfNoAvailable(c, service.ErrNoAvailableAccounts)
		}
		require.Equal(t, tc.want, smartRouteCanReplay(c, tc.status, []byte(tc.body)), "%+v", tc)
		require.Equal(t, tc.want, smartRouteShouldCool(c, tc.status, []byte(tc.body)), "%+v", tc)
	}
}

func TestSmartRouteGuardUpstreamVerdicts(t *testing.T) {
	for _, tc := range []struct {
		upstream, downstream int
		body                 string
		replay, cool         bool
	}{
		{400, 400, `{"error":{"code":"model_not_found"}}`, true, true},
		{400, 400, `{"error":{"code":"model_not_found","type":"invalid_request_error"}}`, true, true},
		{400, 400, `{"error":{"code":"model_not_found","type":"invalid_request_error","status":"PERMISSION_DENIED"}}`, false, false},
		{400, 400, `{"error":{"code":"model_not_found","type":"invalid_request_error"},"usage":{"total_tokens":1}}`, false, false},
		{400, 400, `{"error":{"code":"bad_param","type":"invalid_request_error"}}`, false, false},
		{404, 502, `{"error":{"code":"model_unavailable"}}`, true, true},
		{422, 422, `{"error":{"type":"unsupported_model"}}`, true, true},
		{429, 429, `{"error":{"code":"server_is_overloaded"}}`, true, true},
		{529, 503, `{"type":"error","error":{"type":"overloaded_error"}}`, true, true},
		{503, 502, `{"error":{"message":"Selected model is at capacity. Please try a different model."}}`, true, true},
		{429, 429, "Selected model is at capacity. Please try a different model.", true, true},
		{403, 502, `{"error":{"code":"unsupported_model"}}`, false, false},
		{404, 502, `{"error":{"message":"model not found"}}`, false, false},
		{429, 429, `{"error":{"message":"overloaded, temporarily unavailable"}}`, false, false},
		{429, 429, `{"error":{"code":"insufficient_quota","type":"overloaded_error"}}`, false, false},
		{429, 429, `{"error":{"message":"rate limited"},"input":"Selected model is at capacity. Please try a different model."}`, false, false},
		{502, 502, `{"error":{"code":"server_is_overloaded"}}`, false, true},
		{503, 502, "service unavailable", false, true},
		{504, 502, `{"error":{"code":"model_not_found"}}`, false, true},
		{524, 524, "timeout", false, true},
	} {
		c := newSmartRouteGuardContext()
		f := &service.UpstreamFailoverError{StatusCode: tc.upstream, ResponseBody: []byte(tc.body)}
		guard := smartRouteBeginForward(c)
		guard.finish(c, fmt.Errorf("wrapped: %w", f), false)
		// Native handlers can hide the original code or rewrite its status.
		body := []byte(`{"error":{"type":"server_error","message":"All available accounts exhausted"}}`)
		require.Equal(t, tc.replay, smartRouteCanReplay(c, tc.downstream, body), "%+v", tc)
		require.Equal(t, tc.cool, smartRouteShouldCool(c, tc.downstream, body), "%+v", tc)
	}
}

func TestSmartRouteGuardTypedFailuresRespectReplayBarriers(t *testing.T) {
	for _, cause := range []service.UpstreamFailoverError{
		{StatusCode: 403, Stage: service.GatewayFailureStageAccountAuth, Scope: service.GatewayFailureScopeAccount, Reason: service.OpenAIUpstreamAccessStateReason},
		{StatusCode: 400, Stage: service.GatewayFailureStageRequestCompatibility, Scope: service.GatewayFailureScopeRequest, Reason: service.OpenAIResponsesToolsUnsupportedReason},
	} {
		for _, tc := range []struct {
			name string
			edit func(*service.UpstreamFailoverError)
		}{
			{"usage", func(f *service.UpstreamFailoverError) {
				f.ResponseBody = []byte(`{"error":{"code":"account_disabled"},"usage":{"output_tokens":7}}`)
			}},
			{"stream", func(f *service.UpstreamFailoverError) { f.StreamFailedFrame = &service.OpenAIStreamFailedFrame{} }},
			{"unknown", func(f *service.UpstreamFailoverError) { f.StreamOutcomeUnknown = true }},
			{"policy", func(f *service.UpstreamFailoverError) {
				f.ResponseBody = []byte(`{"error":{"status":"PERMISSION_DENIED"}}`)
			}},
		} {
			t.Run(string(cause.Stage)+"/"+tc.name, func(t *testing.T) {
				c, _ := routeTestSession(t)
				f := cause
				tc.edit(&f)
				smartRouteBeginForward(c, 11).finish(c, &f, false)
				require.False(t, smartRouteHandlerFailover(c, &f, false).ShouldRetryNextAccount())
				require.False(t, smartRouteCanReplay(c, 502, nil))
				require.True(t, smartRouteAllow(-11, "m"))
			})
		}
	}
}

func TestSmartRouteGuardConsumesCredentialEventBeforeNextRejection(t *testing.T) {
	for _, kind := range []string{"failover", "credential_failover"} {
		t.Run(kind, func(t *testing.T) {
			c, _ := routeTestSession(t)
			f := &service.UpstreamFailoverError{StatusCode: 403, Stage: service.GatewayFailureStageAccountAuth, Scope: service.GatewayFailureScopeAccount, Reason: service.OpenAIUpstreamAccessStateReason}
			if kind == "credential_failover" {
				f.StatusCode = 0 // credential acquisition, no generation HTTP status
			}
			events := []*service.OpsUpstreamErrorEvent{{Kind: kind, Stage: string(f.Stage), AccountID: 11, UpstreamStatusCode: f.StatusCode}}
			c.Set(service.OpsUpstreamErrorsKey, events)
			smartRouteBeginForward(c, 11).finish(c, f, false)
			require.True(t, smartRouteHandlerFailover(c, f, false).ShouldRetryNextAccount())
			f = &service.UpstreamFailoverError{StatusCode: 502}
			c.Set(service.OpsUpstreamErrorsKey, append(events, &service.OpsUpstreamErrorEvent{Kind: "failover", AccountID: 12, UpstreamStatusCode: 502}))
			smartRouteBeginForward(c, 12).finish(c, f, false)
			require.True(t, smartRouteHandlerFailover(c, f, false).ShouldRetryNextAccount())
			require.True(t, smartRouteAllow(-11, "m"))
			require.False(t, smartRouteAllow(-12, "m"))
		})
	}
}

func TestSmartRouteGuardAmbiguitySurvivesNativeRetry(t *testing.T) {
	safe := &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: []byte(`{"error":{"code":"server_is_overloaded"}}`)}
	for _, tc := range []struct {
		name      string
		err       error
		hasResult bool
		want      bool
	}{
		{"all rejected", safe, false, true},
		{"unverified success", nil, false, false},
		{"partial result", safe, true, false},
		{"transport failure", errors.New("socket closed"), false, false},
		{"mixed rejection and transport failure", fmt.Errorf("account: %w", errors.Join(safe, context.DeadlineExceeded)), false, false},
		{"deadline", context.DeadlineExceeded, false, false},
		{"gateway error", &service.UpstreamFailoverError{StatusCode: 502}, false, false},
		{"timeout", &service.UpstreamFailoverError{StatusCode: 504}, false, false},
		{"SSE failure", &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: safe.ResponseBody, StreamFailedFrame: &service.OpenAIStreamFailedFrame{}}, false, false},
		{"stream read error", &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: safe.ResponseBody, StreamReadErrorCode: "interrupted"}, false, false},
		{"stream response", &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: safe.ResponseBody, ResponseHeaders: http.Header{"Content-Type": {"text/event-stream"}}}, false, false},
		{"connection reset", &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: safe.ResponseBody, ConnectionResetBeforeOutput: true}, false, false},
		{"usage in body", &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: []byte(`{"error":{"code":"server_is_overloaded"},"usage":{"output_tokens":1}}`)}, false, false},
		{"no more accounts permitted", &service.UpstreamFailoverError{StatusCode: 503, ResponseBody: safe.ResponseBody, NextAccountAction: service.NextAccountStop}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSmartRouteGuardContext()
			guard := smartRouteBeginForward(c)
			require.False(t, smartRouteCanReplay(c, 503, safe.ResponseBody))
			guard.finish(c, tc.err, tc.hasResult)
			markOpsRoutingCapacityLimited(c)
			smartRouteBeginForward(c).finish(c, safe, false)
			require.Equal(t, tc.want, smartRouteCanReplay(c, 503, safe.ResponseBody))
		})
	}
}

func TestSmartRouteGuardInternalAttempts(t *testing.T) {
	f := &service.UpstreamFailoverError{StatusCode: 529, ResponseBody: []byte(`{"type":"error","error":{"type":"overloaded_error"}}`)}
	for _, tc := range []struct {
		events []*service.OpsUpstreamErrorEvent
		want   bool
	}{
		{[]*service.OpsUpstreamErrorEvent{{Kind: "failover", UpstreamStatusCode: 529}}, true},
		{[]*service.OpsUpstreamErrorEvent{{Kind: "stream_error", UpstreamStatusCode: 529}}, false},
		{[]*service.OpsUpstreamErrorEvent{{Kind: "request_error"}, {Kind: "failover", UpstreamStatusCode: 529}}, false},
	} {
		c := newSmartRouteGuardContext()
		guard := smartRouteBeginForward(c)
		c.Set(service.OpsUpstreamErrorsKey, tc.events)
		guard.finish(c, f, false)
		require.Equal(t, tc.want, smartRouteCanReplay(c, 503, nil))
	}
}

func TestSmartRouteGuardBarriers(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	guard := smartRouteBeginForward(c)
	require.Nil(t, guard)
	guard.finish(c, errors.New("ordinary key"), false)
	require.Empty(t, c.Keys)
	require.False(t, smartRouteCanReplay(c, 404, []byte(`{"error":{"type":"model_not_found"}}`)))

	c = newSmartRouteGuardContext()
	smartRouteBeginForward(c).finish(c, pkghttputil.ErrRequestBodyMemoryBudget, false)
	require.False(t, smartRouteCanReplay(c, 503, nil))
	require.False(t, smartRouteShouldCool(c, 503, nil))

	c = newSmartRouteGuardContext()
	f := &service.UpstreamFailoverError{StatusCode: 429, ResponseBody: []byte(`{"error":{"code":"model_overloaded"}}`)}
	smartRouteBeginForward(c).finish(c, f, false)
	require.False(t, smartRouteCanReplay(c, 200, nil))
	require.False(t, smartRouteShouldCool(c, 200, nil))
	c.Set(smartRouteUsageSubmittedContextKey, true)
	require.False(t, smartRouteCanReplay(c, 429, f.ResponseBody))
	require.True(t, smartRouteShouldCool(c, 429, f.ResponseBody))

	c = newSmartRouteGuardContext()
	markOpsRoutingCapacityLimited(c)
	service.MarkResponseCommitted(c)
	require.False(t, smartRouteCanReplay(c, 503, nil))

	c = newSmartRouteGuardContext()
	markOpsRoutingCapacityLimited(c)
	ctx, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	cancel()
	require.False(t, smartRouteCanReplay(c, 503, nil))
	require.False(t, smartRouteShouldCool(c, 503, nil))
}

func TestSmartRouteGuardCommittedStreamFailureOnlyCools(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		signal service.OpsStreamError
		cool   bool
	}{
		{"stream disconnected", errors.New("broken stream"), service.OpsStreamError{IntendedStatus: 502}, true},
		{"upstream timeout", context.DeadlineExceeded, service.OpsStreamError{IntendedStatus: 504}, true},
		{"billable partial result", nil, service.OpsStreamError{IntendedStatus: 503, CountTowardsSLA: true}, true},
		{"request policy", errors.New("policy"), service.OpsStreamError{IntendedStatus: 502, RequestScoped: true}, false},
		{"rate limit", errors.New("limited"), service.OpsStreamError{IntendedStatus: 429}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSmartRouteGuardContext()
			guard := smartRouteBeginForward(c)
			_, err := c.Writer.WriteString("data: first\n\n")
			require.NoError(t, err)
			service.MarkOpsStreamErrorValue(c, tc.signal)
			guard.finish(c, tc.err, true)
			c.Set(smartRouteUsageSubmittedContextKey, true)
			require.Equal(t, http.StatusOK, c.Writer.Status())
			require.False(t, smartRouteCanReplay(c, c.Writer.Status(), nil))
			require.Equal(t, tc.cool, smartRouteShouldCool(c, c.Writer.Status(), nil))
		})
	}
}

func TestSmartRouteGuardNativeAccountRetries(t *testing.T) {
	ambiguous := &service.UpstreamFailoverError{StatusCode: http.StatusBadGateway, RetryableOnSameAccount: true}
	safe := &service.UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable, ResponseBody: []byte(`{"error":{"code":"model_overloaded"}}`)}

	ordinary, _ := gin.CreateTestContext(httptest.NewRecorder())
	ordinary.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	smartRouteBeginForward(ordinary).finish(ordinary, ambiguous, false)
	require.Same(t, ambiguous, smartRouteHandlerFailover(ordinary, fmt.Errorf("wrapped: %w", ambiguous), false))

	c := newSmartRouteGuardContext()
	smartRouteBeginForward(c).finish(c, safe, false)
	allowed := smartRouteHandlerFailover(c, safe, false)
	require.Same(t, safe, allowed)
	fs := NewFailoverState(1, false)
	require.Equal(t, FailoverContinue, fs.HandleFailoverError(c.Request.Context(), nil, 1, service.PlatformOpenAI, 0, allowed))

	for _, tc := range []struct {
		name    string
		failure *service.UpstreamFailoverError
		mark    func(*gin.Context)
	}{
		{"ambiguous 502", ambiguous, nil},
		{"ambiguous 503", &service.UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable}, nil},
		{"upstream timeout", &service.UpstreamFailoverError{StatusCode: http.StatusGatewayTimeout}, nil},
		{"committed output", safe, func(c *gin.Context) { c.Writer.WriteHeaderNow() }},
		{"usage submitted", safe, func(c *gin.Context) { c.Set(smartRouteUsageSubmittedContextKey, true) }},
		{"policy blocked", safe, func(c *gin.Context) { c.Set(cyberPolicyRecordedKey, true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSmartRouteGuardContext()
			smartRouteBeginForward(c).finish(c, tc.failure, false)
			if tc.mark != nil {
				tc.mark(c)
			}
			stopped := smartRouteHandlerFailover(c, tc.failure, false)
			require.NotNil(t, stopped)
			require.False(t, stopped.ShouldRetryNextAccount())
			require.True(t, tc.failure.ShouldRetryNextAccount(), "service error must stay unchanged")
			fs := NewFailoverState(3, false)
			require.Equal(t, FailoverExhausted, fs.HandleFailoverError(c.Request.Context(), nil, 1, service.PlatformOpenAI, 3, stopped))
			require.Zero(t, fs.SwitchCount)
			require.Empty(t, fs.SameAccountRetryCount)
			require.False(t, smartRouteCanReplay(c, tc.failure.StatusCode, tc.failure.ResponseBody))
		})
	}

	c = newSmartRouteGuardContext()
	smartRouteBeginForward(c).finish(c, safe, true)
	require.Nil(t, smartRouteHandlerFailover(c, safe, true), "partial usage must reach the original terminal-error path")
	require.False(t, smartRouteCanReplay(c, safe.StatusCode, safe.ResponseBody))
}

func TestSmartRouteUsesNativeAccountBudget(t *testing.T) {
	c := newSmartRouteGuardContext()
	f := &service.UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, ResponseBody: []byte(`{"error":{"code":"model_overloaded"}}`)}
	for n := 1; n <= 4; n++ {
		smartRouteBeginForward(c).finish(c, f, false)
		bounded := smartRouteHandlerFailover(c, f, false)
		require.NotNil(t, bounded)
		require.False(t, bounded.RetryableOnSameAccount)
		require.True(t, bounded.ShouldRetryNextAccount())
		require.True(t, smartRouteCanReplay(c, 503, nil), "explicit refusals still allow the next group")
	}
	require.True(t, f.RetryableOnSameAccount)
	require.True(t, f.ShouldRetryNextAccount())
}
