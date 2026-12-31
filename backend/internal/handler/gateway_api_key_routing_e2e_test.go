//go:build unit

package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type smartRouteTestRPM struct {
	service.UserRPMCache
	users  []int64
	groups []int64
}

func (r *smartRouteTestRPM) IncrementUserRPM(_ context.Context, userID int64) (int, error) {
	r.users = append(r.users, userID)
	return len(r.users), nil
}

func (r *smartRouteTestRPM) IncrementUserGroupRPM(_ context.Context, _, groupID int64) (int, error) {
	r.groups = append(r.groups, groupID)
	return 1, nil
}

type smartRouteNativeEndpoint struct {
	path        string
	request     string
	response    string
	streamStart string
	streamEnd   string
	terminal    string
	handle      func(*OpenAIGatewayHandler, *gin.Context)
}

type smartRouteNativeCase struct {
	name          string
	stream        bool
	primaryStatus int // zero means no primary accounts are available
	wantStatus    int
}

func TestSmartRouteNativeOpenAI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, ep := range []smartRouteNativeEndpoint{
		{
			path:        "/v1/responses",
			streamStart: `data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"answer"}` + "\n\n",
			streamEnd:   `data: {"type":"response.completed","response":{"id":"resp_ok","object":"response","status":"completed","usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}}` + "\n\n",
			terminal:    `"type":"response.completed"`,
			request:     `{"model":"gpt-5.2","input":"hello","stream":%t}`,
			response:    `{"id":"resp_ok","object":"response","created_at":1700000000,"model":"gpt-5.2","status":"completed","usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}`,
			handle:      (*OpenAIGatewayHandler).Responses,
		},
		{
			path:        "/v1/chat/completions",
			streamStart: `data: {"id":"chatcmpl_ok","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"answer"},"finish_reason":null}]}` + "\n\n",
			streamEnd:   `data: {"id":"chatcmpl_ok","object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}` + "\n\ndata: [DONE]\n\n",
			terminal:    "data: [DONE]",
			request:     `{"model":"gpt-5.2","messages":[{"role":"user","content":"hello"}],"stream":%t}`,
			response:    `{"id":"chatcmpl_ok","object":"chat.completion","model":"gpt-5.2","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`,
			handle:      (*OpenAIGatewayHandler).ChatCompletions,
		},
	} {
		for _, tc := range []smartRouteNativeCase{
			{name: "bills_only_serving_group", wantStatus: http.StatusOK},
			{name: "explicit_overload_can_retry", primaryStatus: http.StatusServiceUnavailable, wantStatus: http.StatusOK},
			{name: "stream_can_switch_before_output", stream: true, wantStatus: http.StatusOK},
			{name: "truncated_stream_is_not_replayed", stream: true, primaryStatus: http.StatusOK, wantStatus: http.StatusOK},
			{name: "ambiguous_502_is_not_replayed", primaryStatus: http.StatusBadGateway, wantStatus: http.StatusBadGateway},
		} {
			t.Run(strings.TrimPrefix(ep.path, "/v1/")+"/"+tc.name, func(t *testing.T) {
				runSmartRouteNativeCase(t, ep, tc)
			})
		}
	}
}

func runSmartRouteNativeCase(t *testing.T, ep smartRouteNativeEndpoint, tc smartRouteNativeCase) {
	t.Helper()
	resetSmartRouteHealthForTest()
	t.Cleanup(resetSmartRouteHealthForTest)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Default.RateMultiplier = 1
	group := func(id int64, rate float64) *service.Group {
		return &service.Group{
			ID: id, Hydrated: true, Platform: service.PlatformOpenAI, Status: service.StatusActive,
			SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: rate, RPMLimit: 1,
		}
	}
	primary, secondary := group(9510, 4), group(9511, 2)
	groups := &groupMapRepo{groups: map[int64]*service.Group{primary.ID: primary, secondary.ID: secondary}}
	gateway := service.NewGatewayService(nil, groups, nil, nil, nil, nil, nil, nil, cfg,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := &GatewayHandler{gatewayService: gateway, cfg: cfg}

	// The secondary can always serve the request. Primary failures come from
	// the native scheduler (empty group) or a real Forward to a stub upstream.
	account := func(id, groupID int64) *service.Account {
		return &service.Account{
			ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
			Status: service.StatusActive, Schedulable: true,
			Credentials:   map[string]any{"api_key": "test-key", "base_url": "https://upstream.example"},
			Extra:         map[string]any{"openai_responses_supported": ep.path == "/v1/responses"},
			AccountGroups: []service.AccountGroup{{AccountID: id, GroupID: groupID}},
		}
	}
	answer := func(status int, body string) *http.Response {
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
	}
	serving := account(9512, secondary.ID)
	pool := []*service.Account{serving}
	var replies []*http.Response
	var wantAccounts []int64
	if tc.primaryStatus != 0 {
		first := account(9515, primary.ID)
		pool = append(pool, first)
		wantAccounts = append(wantAccounts, first.ID)
		switch tc.primaryStatus {
		case http.StatusOK:
			// Simulate a clean EOF after semantic output, without a terminal frame.
			replies = append(replies, preContentSSEResponse(io.NopCloser(strings.NewReader(ep.streamStart))))
		case http.StatusServiceUnavailable:
			replies = append(replies, answer(tc.primaryStatus, `{"error":{"type":"server_error","code":"model_overloaded","message":"model overloaded"}}`))
		case http.StatusBadGateway:
			// An ambiguous failure must not hit either the native account
			// retry loop or the outer group fallback. Both have viable targets.
			alternate := account(9516, primary.ID)
			first.Priority, alternate.Priority = 1, 2
			pool = append(pool, alternate)
			replies = append(replies, answer(tc.primaryStatus, `{"error":{"type":"upstream_error","message":"response lost"}}`))
		}
	}
	if tc.stream {
		replies = append(replies, preContentSSEResponse(io.NopCloser(strings.NewReader(ep.streamStart+ep.streamEnd))))
	} else {
		replies = append(replies, answer(http.StatusOK, ep.response))
	}
	cache := &groupScopedSchedulerCache{fakeSchedulerCache: &fakeSchedulerCache{accounts: pool}}
	snapshot := service.NewSchedulerSnapshotService(cache, nil, nil, nil, cfg)
	upstream := newAstraProCapturedUpstream(replies...)
	usage := &compositePoolUsageLogRepo{}
	charges := &compatStreamUsageBillingRepo{}
	rpm := &smartRouteTestRPM{}
	billing := service.NewBillingCacheService(newHandlerInflightCache(100), nil, nil, nil, rpm, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	openAI := service.NewOpenAIGatewayService(nil, usage, charges, nil, nil, nil, nil, cfg,
		snapshot, nil, service.NewBillingService(cfg, nil), nil, nil, upstream,
		&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	// No worker pool: usage and billing finish synchronously before assertions.
	native := NewOpenAIGatewayHandler(openAI, service.NewConcurrencyService(nil), billing,
		&service.APIKeyService{}, nil, nil, nil, nil, cfg)

	key := &service.APIKey{
		ID: 9513, UserID: 9514, Status: service.StatusActive, Group: primary, GroupID: &primary.ID,
		FallbackGroupIDs: []int64{secondary.ID}, User: &service.User{ID: 9514, Status: service.StatusActive, Balance: 100, RPMLimit: 1},
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	ctx := context.WithValue(t.Context(), ctxkey.Group, primary)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, ep.path, strings.NewReader(fmt.Sprintf(ep.request, tc.stream)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(string(middleware.ContextKeyAPIKey), key)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID})

	router.WithAPIKeySmartRouting(c, func() { ep.handle(native, c) })

	require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
	require.False(t, smartRouteAllow(primary.ID, "gpt-5.2"), "primary failure should cool the route even when replay is unsafe")
	require.True(t, smartRouteAllow(secondary.ID, "gpt-5.2"))
	require.Equal(t, []int64{key.UserID}, rpm.users, "one global RPM admission for this request")
	require.Equal(t, rpm.groups, slices.Compact(cache.queriedGroupIDs()))
	urls, accounts, _ := upstream.snapshot()
	truncated := tc.stream && tc.primaryStatus == http.StatusOK
	if tc.wantStatus == http.StatusOK && !truncated {
		wantAccounts = append(wantAccounts, serving.ID)
	}
	require.Equal(t, wantAccounts, accounts)
	for _, url := range urls {
		require.Equal(t, "https://upstream.example"+ep.path, url)
	}
	logs := usage.snapshot()
	if tc.stream {
		require.True(t, rec.Flushed)
		require.Contains(t, rec.Header().Get("Content-Type"), "text/event-stream")
		require.Contains(t, rec.Body.String(), "answer")
		require.Equal(t, 1, strings.Count(rec.Body.String(), `"delta":`), rec.Body.String())
		if truncated {
			require.Equal(t, []int64{primary.ID}, rpm.groups)
			require.NotContains(t, rec.Body.String(), ep.terminal)
			require.Contains(t, rec.Body.String(), "error")
			// The native handlers may record partial usage on a truncated stream.
			require.LessOrEqual(t, len(logs), 1)
			require.LessOrEqual(t, len(charges.commands), 1)
			for _, log := range logs {
				require.Equal(t, &primary.ID, log.GroupID)
			}
			for _, charge := range charges.commands {
				require.Equal(t, accounts[0], charge.AccountID)
			}
			return
		}
		require.Equal(t, 1, strings.Count(rec.Body.String(), ep.terminal), rec.Body.String())
		require.NotContains(t, rec.Body.String(), `"error"`)
	}
	if tc.wantStatus != http.StatusOK {
		require.Equal(t, []int64{primary.ID}, rpm.groups)
		require.Empty(t, logs)
		require.Empty(t, charges.commands)
		return
	}
	if !tc.stream {
		require.JSONEq(t, ep.response, rec.Body.String())
	}
	require.Equal(t, []int64{primary.ID, secondary.ID}, rpm.groups)
	require.Len(t, logs, 1)
	log := logs[0]
	require.Equal(t, tc.stream, log.Stream)
	require.Equal(t, &secondary.ID, log.GroupID)
	require.Equal(t, secondary.RateMultiplier, log.RateMultiplier)
	require.Positive(t, log.TotalCost)
	require.InDelta(t, log.TotalCost*secondary.RateMultiplier, log.ActualCost, 1e-12)
	require.Len(t, charges.commands, 1)
	charge := charges.commands[0]
	require.Equal(t, log.RequestID, charge.RequestID)
	require.Equal(t, key.UserID, charge.UserID)
	require.Equal(t, key.ID, charge.APIKeyID)
	require.Equal(t, serving.ID, charge.AccountID)
	require.Equal(t, 12, charge.InputTokens)
	require.Equal(t, 3, charge.OutputTokens)
	require.Equal(t, service.QuantizeUsageBillingAmount(log.ActualCost), charge.BalanceCost)
}
