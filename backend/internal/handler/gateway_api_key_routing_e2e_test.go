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
	"github.com/tidwall/gjson"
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
	meteredFrames string
	passthrough   bool
	deepseekChat  bool
	preOutputEOF  int
}

// Exercise both account rotation and group fallback with a viable next
// target. The upstream has already billed this attempt; even a failed frame
// before the first visible token must not trigger a second generation.
func TestSmartRouteMeteredResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const created = `data: {"type":"response.created","id":"resp_event","response":{"id":"resp_current","status":"in_progress"}}` + "\n\n"
	const partial = `data: {"type":"response.output_text.delta","delta":"partial"}` + "\n\n"
	const metered = `data: {"type":"response.in_progress","response":{"id":"resp_later","usage":{"input_tokens":12,"output_tokens":3,"input_tokens_details":{"cached_tokens":4}}}}` + "\n\n"
	const failed = `data: {"type":"response.failed","response":{"status":"failed","error":{"code":"server_error","message":"upstream processing failed"},"usage":{"input_tokens":12,"output_tokens":3,"input_tokens_details":{"cached_tokens":4}}}}` + "\n\n"
	const tool = `data: {"id":"chat_tool","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_tool","type":"function","function":{"name":"write","arguments":"{\"value\":\"unfinished"}}]}}]}` + "\n\n" +
		`data: {"id":"chat_tool","choices":[{"delta":{},"finish_reason":"length"}]}` + "\n\n" +
		`data: {"id":"chat_tool","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":8192,"prompt_cache_hit_tokens":4}}` + "\n\ndata: [DONE]\n\n"
	for _, tc := range []smartRouteNativeCase{
		{name: "native_eof", meteredFrames: created + partial + metered + metered},
		{name: "passthrough_eof", passthrough: true, meteredFrames: created + partial + metered + metered},
		{name: "native_failed_before_output", meteredFrames: failed},
		{name: "passthrough_failed_before_output", passthrough: true, meteredFrames: failed},
		{name: "native_failed_after_output", meteredFrames: partial + failed},
		{name: "passthrough_failed_after_output", passthrough: true, meteredFrames: partial + failed},
		{name: "deepseek_tool_length", deepseekChat: true, meteredFrames: tool},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ep := smartRouteNativeEndpoint{
				path: "/v1/responses", handle: (*OpenAIGatewayHandler).Responses,
				request:   `{"model":"gpt-5.2","input":"hello","stream":%t}`,
				streamEnd: `data: {"type":"response.completed","response":{"id":"resp_replayed","status":"completed","usage":{"input_tokens":12,"output_tokens":3}}}` + "\n\n",
			}
			if tc.deepseekChat {
				ep.request = `{"model":"deepseek-v4-flash","input":"hello","stream":%t,"max_output_tokens":8192,"tools":[{"type":"function","name":"write","parameters":{"type":"object"}}]}`
			}
			tc.stream, tc.primaryStatus, tc.wantStatus = true, http.StatusOK, http.StatusOK
			runSmartRouteNativeCase(t, ep, tc)
		})
	}
}

func TestSmartRoutePreOutputEOF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Both a second account and a fallback group are healthy. A clean EOF
	// after HTTP 200 is ambiguous, unlike a provider rejection with HTTP 502.
	for _, pass := range []bool{false, true} {
		for _, tc := range []smartRouteNativeCase{
			{name: "tools_stop", preOutputEOF: 1},
			{name: "plain_retry_once", preOutputEOF: 2},
		} {
			t.Run(fmt.Sprintf("pass=%t/%s", pass, tc.name), func(t *testing.T) {
				ep := smartRouteNativeEndpoint{
					path: "/v1/responses", handle: (*OpenAIGatewayHandler).Responses,
					request:   `{"model":"gpt-5.2","input":"hello","stream":%t}`,
					streamEnd: `data: {"type":"response.completed","response":{"id":"resp_replayed","status":"completed","usage":{"input_tokens":12,"output_tokens":3}}}` + "\n\n",
				}
				if tc.name == "tools_stop" {
					ep.request = `{"model":"gpt-5.2","input":"hello","stream":%t,"tools":[{"type":"function","name":"write","parameters":{"type":"object"}}]}`
				}
				tc.passthrough, tc.stream, tc.primaryStatus, tc.wantStatus = pass, true, 200, 502
				runSmartRouteNativeCase(t, ep, tc)
			})
		}
	}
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
			{name: "provider_502_same_group", primaryStatus: 502, wantStatus: 200},
			{name: "provider_502_stream", stream: true, primaryStatus: 502, wantStatus: 200},
			{name: "provider_503_same_group", primaryStatus: 503, wantStatus: 200},
			{name: "third_account", primaryStatus: 503, wantStatus: 200},
			{name: "upstream_429", primaryStatus: 429, wantStatus: 200},
			{name: "pool_exhausted_502", primaryStatus: 502, wantStatus: 200},
			{name: "cooling_accounts", primaryStatus: 502, wantStatus: 200},
			{name: "shared_failed_account", primaryStatus: 502, wantStatus: 200},
			{name: "pool_exhausted_429", primaryStatus: 429, wantStatus: 200},
			{name: "uncertain_524", primaryStatus: 524, wantStatus: 200},
			{name: "usage_barrier", primaryStatus: 502, wantStatus: 502},
			{name: "credential_usage_barrier", primaryStatus: 403, wantStatus: 502},
			{name: "credential_then_502", primaryStatus: 403, wantStatus: 200},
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
		switch {
		case tc.preOutputEOF > 0:
			const preamble = `data: {"type":"response.created","response":{"id":"resp_hidden","status":"in_progress"}}` + "\n\n"
			alternate := account(9516, primary.ID)
			first.Priority, alternate.Priority = 1, 2
			first.Extra["openai_passthrough"], alternate.Extra["openai_passthrough"] = tc.passthrough, tc.passthrough
			pool = append(pool, alternate)
			if tc.preOutputEOF == 2 {
				wantAccounts = append(wantAccounts, alternate.ID)
			}
			for range tc.preOutputEOF {
				replies = append(replies, preContentSSEResponse(io.NopCloser(strings.NewReader(preamble))))
			}
		case tc.meteredFrames != "":
			first.Extra["openai_passthrough"] = tc.passthrough
			first.Extra["openai_responses_supported"] = !tc.deepseekChat
			alternate := account(9516, primary.ID)
			first.Priority, alternate.Priority = 1, 2
			pool = append(pool, alternate)
			replies = append(replies, preContentSSEResponse(io.NopCloser(strings.NewReader(tc.meteredFrames))))
		case tc.primaryStatus == http.StatusOK:
			replies = append(replies, preContentSSEResponse(io.NopCloser(strings.NewReader(ep.streamStart))))
		case tc.name == "usage_barrier":
			replies = append(replies, answer(502, `{"error":{"code":"upstream_error"},"usage":{"output_tokens":7}}`))
		case tc.name == "credential_usage_barrier":
			replies = append(replies, answer(403, `{"error":{"code":"account_disabled"},"usage":{"output_tokens":7}}`))
		case tc.name == "cooling_accounts":
			smartRouteFailure(-first.ID, smartRouteHealthModel(ep.path, "gpt-5.2"))
			wantAccounts = nil
		case tc.name == "shared_failed_account":
			first.Priority, serving.Priority = 1, 2
			first.AccountGroups = append(first.AccountGroups, service.AccountGroup{AccountID: first.ID, GroupID: secondary.ID})
			replies = append(replies, answer(502, `{"error":{"code":"server_error"}}`))
		case tc.name == "explicit_overload_can_retry":
			replies = append(replies, answer(503, `{"error":{"type":"server_error","code":"model_overloaded","message":"model overloaded"}}`))
		default:
			first.Priority = 1
			alternate := account(9516, primary.ID)
			alternate.Priority = 2
			pool = append(pool, alternate)
			wantAccounts = append(wantAccounts, alternate.ID)
			body := `{"error":{"type":"upstream_error","code":"upstream_error","message":"The service is temporarily unavailable. Please retry later."}}`
			if tc.primaryStatus == 429 {
				body = `{"error":{"type":"rate_limit_error","message":"try again"}}`
			}
			if tc.name == "third_account" {
				body = `{"error":{"code":"model_overloaded"}}`
			}
			if tc.name == "credential_then_502" {
				replies = append(replies, answer(403, `{"error":{"code":"account_disabled"}}`))
				last := account(9517, primary.ID)
				last.Priority = 3
				pool = append(pool, last)
				wantAccounts = append(wantAccounts, last.ID)
				replies = append(replies, answer(502, body))
				break
			}
			replies = append(replies, answer(tc.primaryStatus, body))
			if tc.name == "third_account" || tc.name == "pool_exhausted_502" || tc.name == "pool_exhausted_429" {
				replies = append(replies, answer(tc.primaryStatus, body))
				if tc.name == "third_account" {
					last := account(9517, primary.ID)
					last.Priority = 3
					pool = append(pool, last)
					wantAccounts = append(wantAccounts, last.ID)
				}
			}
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
	requestBody := fmt.Sprintf(ep.request, tc.stream)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, ep.path, strings.NewReader(requestBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(string(middleware.ContextKeyAPIKey), key)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID})

	router.WithAPIKeySmartRouting(c, func() { ep.handle(native, c) })

	require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
	switched := tc.primaryStatus == 0 || tc.name == "explicit_overload_can_retry" || strings.HasPrefix(tc.name, "pool_exhausted_") || tc.name == "cooling_accounts" || tc.name == "shared_failed_account"
	model := gjson.Get(requestBody, "model").String()
	require.Equal(t, !switched, smartRouteAllow(primary.ID, smartRouteHealthModel(ep.path, model)), "only an exhausted pool should cool")
	require.True(t, smartRouteAllow(secondary.ID, model))
	require.Equal(t, []int64{key.UserID}, rpm.users, "one global RPM admission for this request")
	require.Equal(t, rpm.groups, slices.Compact(cache.queriedGroupIDs()))
	urls, accounts, bodies := upstream.snapshot()
	truncated := tc.stream && tc.primaryStatus == http.StatusOK
	if tc.wantStatus == http.StatusOK && !truncated && switched {
		wantAccounts = append(wantAccounts, serving.ID)
	}
	require.Equal(t, wantAccounts, accounts)
	upstreamPath := ep.path
	if tc.deepseekChat {
		upstreamPath = "/v1/chat/completions"
	}
	for _, url := range urls {
		require.Equal(t, "https://upstream.example"+upstreamPath, url)
	}
	logs := usage.snapshot()
	if tc.preOutputEOF > 0 {
		require.Equal(t, tc.passthrough, c.GetBool("openai_passthrough"))
		require.NotContains(t, rec.Body.String(), "resp_hidden")
		require.NotContains(t, rec.Body.String(), "resp_replayed")
		require.True(t, gjson.Get(rec.Body.String(), "error").Exists())
	} else if tc.meteredFrames != "" {
		out := rec.Body.String()
		require.True(t, rec.Flushed)
		require.Contains(t, rec.Header().Get("Content-Type"), "text/event-stream")
		require.Equal(t, tc.passthrough, c.GetBool("openai_passthrough"))
		require.True(t, c.GetBool(smartRouteUsageSubmittedContextKey))
		require.NotContains(t, out, "response.completed")
		require.NotContains(t, out, "event: error")
		require.NotContains(t, out, "[DONE]")
		require.Equal(t, strings.Count(tc.meteredFrames, `"delta":"partial"`), strings.Count(out, `"delta":"partial"`))
		if tc.deepseekChat {
			require.Equal(t, int64(8192), gjson.GetBytes(bodies[0], "max_completion_tokens").Int())
			require.Equal(t, 1, strings.Count(out, `"type":"response.incomplete"`), out)
			require.Contains(t, out, `"reason":"max_output_tokens"`)
			require.Contains(t, out, `"output_tokens":8192`)
			require.NotContains(t, out, "response.failed")
			require.NotContains(t, out, "response.output_item.done")
			require.NotContains(t, out, "response.function_call_arguments.done")
			require.NotContains(t, out, "unfinished")
		} else {
			require.Equal(t, 1, strings.Count(out, `"type":"response.failed"`), out)
			require.NotContains(t, out, "response.incomplete")
			if strings.Contains(tc.meteredFrames, `"type":"response.created"`) {
				idx := strings.Index(out, "event: response.failed\n")
				require.GreaterOrEqual(t, idx, 0, out)
				require.Contains(t, out[:idx], `"id":"resp_current"`)
				response, _ := parseResponsesFailedSSE(t, out[idx:])
				require.Equal(t, "resp_current", response["id"])
			}
		}
	} else if tc.stream {
		require.True(t, rec.Flushed)
		require.Contains(t, rec.Header().Get("Content-Type"), "text/event-stream")
		require.Contains(t, rec.Body.String(), "answer")
		require.Equal(t, 1, strings.Count(rec.Body.String(), `"delta":`), rec.Body.String())
		if truncated {
			require.Equal(t, []int64{primary.ID}, rpm.groups)
			require.NotContains(t, rec.Body.String(), ep.terminal)
			require.Contains(t, rec.Body.String(), "error")
			// The bare Responses delta carries no billable usage. The separate
			// metered cases above exercise the one-settlement path.
			if ep.path == "/v1/responses" {
				require.Empty(t, logs)
				require.Empty(t, charges.commands)
				return
			}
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
	servedGroup := primary
	if switched {
		servedGroup = secondary
		require.Equal(t, []int64{primary.ID, secondary.ID}, rpm.groups)
	} else {
		require.Equal(t, []int64{primary.ID}, rpm.groups)
	}
	require.Len(t, logs, 1)
	log := logs[0]
	require.Equal(t, tc.stream, log.Stream)
	require.Equal(t, &servedGroup.ID, log.GroupID)
	require.Equal(t, servedGroup.RateMultiplier, log.RateMultiplier)
	require.Positive(t, log.TotalCost)
	require.InDelta(t, log.TotalCost*servedGroup.RateMultiplier, log.ActualCost, 1e-12)
	require.Len(t, charges.commands, 1)
	charge := charges.commands[0]
	require.Equal(t, log.RequestID, charge.RequestID)
	require.Equal(t, key.UserID, charge.UserID)
	require.Equal(t, key.ID, charge.APIKeyID)
	require.Equal(t, wantAccounts[len(wantAccounts)-1], charge.AccountID)
	wantCached, wantOutput := 0, 3
	if tc.meteredFrames != "" {
		wantCached = 4
		if tc.deepseekChat {
			wantOutput = 8192
		}
		require.Equal(t, &upstreamPath, log.UpstreamEndpoint)
		require.Equal(t, charge.AccountID, log.AccountID)
		require.NotEmpty(t, charge.RequestID)
	}
	require.Equal(t, 12-wantCached, charge.InputTokens)
	require.Equal(t, wantCached, charge.CacheReadTokens)
	require.Equal(t, wantOutput, charge.OutputTokens)
	require.Equal(t, charge.InputTokens, log.InputTokens)
	require.Equal(t, charge.OutputTokens, log.OutputTokens)
	require.Equal(t, charge.CacheReadTokens, log.CacheReadTokens)
	require.Equal(t, service.QuantizeUsageBillingAmount(log.ActualCost), charge.BalanceCost)
}
