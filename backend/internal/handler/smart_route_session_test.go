package handler

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func routeTestSession(t *testing.T) (*gin.Context, *smartRouteSession) {
	t.Helper()
	resetSmartRouteHealthForTest()
	t.Cleanup(resetSmartRouteHealthForTest)
	c := newSmartRouteGuardContext()
	s := &smartRouteSession{modelKey: "m", stateless: true, attempted: make(map[int64]struct{})}
	c.Set(smartRouteSessionKey, s)
	return c, s
}

func TestSmartRouteSelectionOrigin(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   bool
	}{
		{"pool429", fmt.Errorf("%w (rate_limited=4)", service.ErrNoAvailableAccounts), 429, true},
		{"model429", fmt.Errorf("%w (model_rate_limited=2)", service.ErrNoAvailableAccounts), 429, true},
		{"local429", nil, 429, false},
		{"other limit", service.ErrNoAvailableAccounts, 429, false},
		{"lookup error", errors.New("no available accounts: store disconnected"), 503, false},
		{"restricted", service.ErrChannelModelRestricted, 404, false},
		{"profit denial", errors.Join(service.ErrSmartRoutePoolPolicyDenied, service.ErrNoAvailableAccounts), 503, false},
		{"all accounts cooling", service.ErrNoAvailableAccounts, 502, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := routeTestSession(t)
			smartRouteSelectionFailed(c, tc.err)
			require.Equal(t, tc.want, smartRouteCanReplay(c, tc.status, nil))
		})
	}
}

func TestSmartRouteProviderResultAndPolicyBarriers(t *testing.T) {
	for _, body := range []string{
		`{"error":{"usageMetadata":{"totalTokenCount":10}}}`, `{"response_id":"r"}`, `{"responseId":"r"}`, `{"usage_metadata":{}}`, `{"content":[]}`, `{"candidates":[{}]}`, `{"error":{"status":"PERMISSION_DENIED"}}`, `{"error":{"status":"INVALID_ARGUMENT"}}`,
	} {
		c, _ := routeTestSession(t)
		g := smartRouteBeginForward(c, 11)
		g.finish(c, &service.UpstreamFailoverError{StatusCode: 502, ResponseBody: []byte(body)}, false)
		require.False(t, smartRouteCanReplay(c, 502, nil), body)
		require.True(t, smartRouteAllow(-11, "m"))
	}
}

func TestSmartRouteUncertainLimitAndHistory(t *testing.T) {
	for _, body := range []string{`{"input":"hello"}`, `{"messages":[{"role":"user","content":"mention tool_calls"}]}`, `{"contents":[{"parts":[{"text":"hello"}]}]}`} {
		require.True(t, smartRouteIsPlainGeneration([]byte(body)), body)
	}
	for _, body := range []string{`{"input":[{"type":"function_call_output","output":"done"}]}`, `{"messages":[{"role":"tool","content":"done"}]}`, `{"messages":[{"role":"assistant","tool_calls":[]}]}`, `{"messages":[{"content":[{"type":"tool_result","content":"done"}]}]}`, `{"tools":[]}`, `{"store":true}`} {
		require.False(t, smartRouteIsPlainGeneration([]byte(body)), body)
	}
	for _, status := range []int{504, 524, 502} {
		c, s := routeTestSession(t)
		if status == 502 {
			c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{{Kind: "request_error"}})
		}
		g := smartRouteBeginForward(c, 1)
		g.finish(c, &service.UpstreamFailoverError{StatusCode: status}, false)
		require.True(t, smartRouteCanReplay(c, status, nil))
		require.True(t, s.hasBudget())
		g = smartRouteBeginForward(c, 2)
		g.finish(c, &service.UpstreamFailoverError{StatusCode: 503}, false)
		require.False(t, s.hasBudget())
		require.False(t, smartRouteCanReplay(c, 503, nil))
		c, s = routeTestSession(t)
		s.stateless = false
		if status == 502 {
			c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{{Kind: "request_error"}})
		}
		smartRouteBeginForward(c, 1).finish(c, &service.UpstreamFailoverError{StatusCode: status}, false)
		require.False(t, smartRouteCanReplay(c, status, nil))
	}
}

func TestSmartRouteSessionBudgetDedupAndCooldown(t *testing.T) {
	c, s := routeTestSession(t)
	smartRouteBeginForward(c, 17).finish(c, &service.UpstreamFailoverError{StatusCode: 429, ResponseHeaders: http.Header{"Retry-After": {"91"}}}, false)
	require.False(t, smartRouteAllow(-17, "m"))
	require.True(t, smartRouteAllow(-17, "other"))
	require.True(t, smartRouteAllow(-17, smartRouteHealthModel("/v1/messages", "m")))
	smartRouteHealth.Lock()
	until := smartRouteHealth.entries[smartRouteKey(-17, "m")].until
	smartRouteHealth.Unlock()
	require.Greater(t, time.Until(until), 90*time.Second)
	native := map[int64]struct{}{42: {}}
	excluded := smartRouteExclusions(c, native)
	require.Len(t, excluded, 2)
	require.Contains(t, excluded, int64(17))
	require.Len(t, native, 1)
	require.False(t, smartRouteAcquireAccount(c, 17))
	require.True(t, smartRouteAcquireAccount(c, 18))
	s.attempts = smartRouteMaxAttempts - 1
	require.True(t, s.hasBudget())
	s.attempts++
	require.False(t, s.hasBudget())
	s.attempts = 1
	s.firstFailure = time.Now().Add(-smartRouteRetryWindow)
	require.False(t, s.hasBudget())
}

func TestSmartRoutePolicyAndNativeLimitAreNotOutages(t *testing.T) {
	for _, denied := range []bool{false, true} {
		c, _ := routeTestSession(t)
		a, b := int64(41), int64(42)
		calls := 0
		(&GatewayHandler{}).smartRouteInvokeCandidates(c, slices.Values([]*service.APIKey{{GroupID: &a}, {GroupID: &b}}), []byte(`{"model":"m","input":"hi"}`), "m", false, func() {
			calls++
			if calls == 1 {
				smartRouteBeginForward(c, 9).finish(c, &service.UpstreamFailoverError{StatusCode: 502}, false)
				if denied {
					smartRoutePolicyDenied(c)
					smartRouteSelectionFailed(c, service.ErrNoAvailableAccounts)
				}
				c.JSON(502, gin.H{"error": "exhausted"})
				return
			}
			require.Contains(t, smartRouteExclusions(c, nil), int64(9))
			c.JSON(200, gin.H{"ok": true})
		})
		if denied {
			require.Equal(t, 1, calls)
		} else {
			require.Equal(t, 2, calls)
		}
		require.True(t, smartRouteAllow(a, "m"), "native account budget or policy denial must not cool the group")
	}
}

func TestSmartRouteConcurrentAccountHalfOpen(t *testing.T) {
	_, _ = routeTestSession(t)
	smartRouteFailure(-21, "m")
	expireSmartRouteCooldown(t, -21, "m")
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			var probe bool
			if smartRouteAcquire(-21, "m", &probe) && probe {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	require.Equal(t, int32(1), wins.Load())
	smartRouteSuccess(-21, "m")
	require.True(t, smartRouteAllow(-21, "m"))
}

func TestSmartRouteBusyProbeDoesNotExtendGroupCooldown(t *testing.T) {
	c, _ := routeTestSession(t)
	smartRouteFailure(-42, "m")
	expireSmartRouteCooldown(t, -42, "m")
	a, b := int64(7), int64(8)
	serve := func(c *gin.Context, primary func()) {
		(&GatewayHandler{}).smartRouteInvokeCandidates(c, slices.Values([]*service.APIKey{{GroupID: &a}, {GroupID: &b}}), nil, "m", false, func() {
			if *mustAPIKeyFromContext(t, c).GroupID == a {
				primary()
				return
			}
			c.JSON(200, gin.H{"fallback": true})
		})
		require.Equal(t, 200, c.Writer.Status())
	}
	serve(c, func() {
		require.True(t, smartRouteAcquireAccount(c, 42))
		other := newSmartRouteGuardContext()
		serve(other, func() {
			require.False(t, smartRouteAcquireAccount(other, 42))
			require.True(t, smartRouteSelectionFailed(other, service.ErrNoAvailableAccounts))
		})
		require.True(t, smartRouteAllow(a, "m"), "a busy half-open probe is not a new outage")
		require.False(t, smartRouteAllow(-42, "m"))
		_, err := c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"x\"}\n\n")
		require.NoError(t, err)
		require.True(t, smartRouteAllow(-42, "m"), "account recovery must not require a group probe or EOF")
	})
}
