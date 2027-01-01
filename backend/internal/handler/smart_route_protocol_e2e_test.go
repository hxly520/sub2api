//go:build unit

package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type smartRouteProtocolCache struct{ *handlerInflightCache }

func (m *smartRouteProtocolCache) DeductUserBalance(_ context.Context, _ int64, amount float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.balance -= amount
	return nil
}

// Run the native handlers through the scheduler, provider adapter, and billing
// path. Only the HTTP transport and persistence layers are replaced.
func TestSmartRouteProtocolNativeFailover(t *testing.T) {
	for _, client := range []string{"messages", "gemini"} {
		for _, scenario := range []string{"nonstream", "stream", "upstream_usage", "stream_committed", "mapped_media", "primary_media", "primary_denied", "permission_denied"} {
			t.Run(client+"/"+scenario, func(t *testing.T) { runSmartRouteProtocolNative(t, client, scenario) })
		}
	}
}

func TestSmartRouteProtocolOpenAIMessages(t *testing.T) {
	runSmartRouteProtocolNative(t, "openai_messages", "stream")
}

func runSmartRouteProtocolNative(t *testing.T, client, scenario string) {
	t.Helper()
	stream := scenario == "stream" || scenario == "stream_committed"
	resetSmartRouteHealthForTest()
	t.Cleanup(resetSmartRouteHealthForTest)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Default.RateMultiplier = 1
	cfg.Gateway.MaxSameAccountRetriesGemini = 4
	cfg.Gateway.MaxLineSize = 1 << 20
	group := func(id int64, platform string) *service.Group {
		return &service.Group{ID: id, Hydrated: true, Platform: platform, Status: service.StatusActive, SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: 2, RPMLimit: 10}
	}
	primary, blocked, backup := group(171, service.PlatformGemini), group(172, service.PlatformOpenAI), group(173, service.PlatformGemini)
	groups := &groupMapRepo{groups: map[int64]*service.Group{primary.ID: primary, blocked.ID: blocked, backup.ID: backup}}
	account := func(id, groupID int64, priority int) *service.Account {
		return &service.Account{ID: id, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 3, Priority: priority,
			Credentials: map[string]any{"api_key": "test-key"}, AccountGroups: []service.AccountGroup{{AccountID: id, GroupID: groupID}}}
	}
	pool := []*service.Account{account(101, primary.ID, 1), account(102, primary.ID, 2), account(103, backup.ID, 1)}
	repo := &cachedBillingAccountRepo{accounts: map[int64]*service.Account{101: pool[0], 102: pool[1], 103: pool[2]}}
	cache := &groupScopedSchedulerCache{fakeSchedulerCache: &fakeSchedulerCache{accounts: pool}}
	snapshot := service.NewSchedulerSnapshotService(cache, nil, nil, nil, cfg)
	reply := func(status int, body string) *http.Response {
		mime := "application/json"
		if status == 200 && stream {
			mime = "text/event-stream"
			body = "data: " + body + "\n\n"
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	upstream := &geminiSignatureCaptureUpstream{responses: []*http.Response{
		reply(502, `{"error":{"code":502,"status":"INTERNAL"}}`),
		reply(503, `{"error":{"code":503,"status":"UNAVAILABLE"}}`),
		reply(200, `{"candidates":[{"content":{"role":"model","parts":[{"text":"answer"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":3,"totalTokenCount":15}}`),
	}}
	switch scenario {
	case "upstream_usage":
		upstream.responses[0] = reply(502, `{"error":{"code":502,"message":"failed"},"usageMetadata":{"promptTokenCount":12}}`)
	case "stream_committed":
		upstream.responses[0] = reply(200, `{"candidates":[{"content":{"role":"model","parts":[{"text":"partial"}]}}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":3,"totalTokenCount":15}}`+"\n\ndata: "+`{"error":{"code":503,"message":"busy"}}`)
	case "primary_media", "primary_denied":
		primary.AllowImageGeneration = scenario == "primary_media"
		pool[0].Credentials["model_mapping"] = map[string]any{"gemini-3.6-flash": "gemini-3.6-flash-image"}
	case "permission_denied":
		upstream.responses[0] = reply(403, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"permission denied"}}`)
	case "mapped_media":
		backup.AllowImageGeneration = true
		pool[2].Credentials["model_mapping"] = map[string]any{"gemini-3.6-flash": "gemini-3.6-flash-image"}
	}
	logs := &compositePoolUsageLogRepo{}
	charges := &compatStreamUsageBillingRepo{}
	rpm := &smartRouteTestRPM{}
	userRepo := &cachedBillingUserRepo{balance: 100}
	balanceCache := &smartRouteProtocolCache{newHandlerInflightCache(100)}
	billing := service.NewBillingCacheService(balanceCache, userRepo, nil, nil, rpm, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	gw := service.NewGatewayService(repo, groups, logs, charges, userRepo, nil, nil, nil, cfg, snapshot, nil, service.NewBillingService(cfg, nil), nil, billing, nil, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	gem := service.NewGeminiMessagesCompatService(repo, groups, nil, snapshot, nil, nil, upstream, nil, cfg)
	h := NewGatewayHandler(gw, nil, gem, nil, nil, service.NewConcurrencyService(&fakeConcurrencyCache{}), billing, nil, &service.APIKeyService{}, nil, nil, nil, nil, cfg, nil)
	key := &service.APIKey{ID: 180, UserID: 181, Status: service.StatusActive, Group: primary, GroupID: &primary.ID, FallbackGroupIDs: []int64{blocked.ID, backup.ID}, User: &service.User{ID: 181, Status: service.StatusActive, Concurrency: 10, Balance: 100, RPMLimit: 10}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	ctx := context.WithValue(t.Context(), ctxkey.Group, primary)
	path := "/v1/messages"
	body := fmt.Sprintf(`{"model":"gemini-3.6-flash","messages":[{"role":"user","content":"hello"}],"max_tokens":16,"stream":%t}`, stream)
	handler := h.Messages
	if client == "openai_messages" {
		for _, g := range []*service.Group{primary, backup} {
			g.Platform, g.AllowMessagesDispatch = service.PlatformOpenAI, true
		}
		for _, a := range pool {
			a.Platform = service.PlatformOpenAI
			a.Credentials["base_url"] = "https://upstream.example"
			a.Extra = map[string]any{"openai_responses_supported": true}
		}
		body = strings.Replace(body, "gemini-3.6-flash", "gpt-5.4", 1)
		upstream.responses[0] = reply(502, `{"error":{"type":"server_error","message":"bad gateway"}}`)
		upstream.responses[1] = reply(503, `{"error":{"type":"server_error","message":"unavailable"}}`)
		upstream.responses[2] = preContentSSEResponse(io.NopCloser(strings.NewReader(preContentHandlerSuccess)))
		openAI := service.NewOpenAIGatewayService(nil, logs, charges, nil, nil, nil, nil, cfg, snapshot, nil, service.NewBillingService(cfg, nil), nil, nil, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
		handler = NewOpenAIGatewayHandler(openAI, service.NewConcurrencyService(&fakeConcurrencyCache{}), billing, &service.APIKeyService{}, nil, nil, nil, nil, cfg).Messages
	}
	if client == "gemini" {
		action := "generateContent"
		if stream {
			action = "streamGenerateContent"
		}
		path = "/v1beta/models/gemini-3.6-flash:" + action
		body = `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`
		c.Params = gin.Params{{Key: "modelAction", Value: "/gemini-3.6-flash:" + action}}
		handler = h.GeminiV1BetaModels
	}
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(string(middleware.ContextKeyAPIKey), key)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: 10})
	h.WithAPIKeySmartRouting(c, func() { handler(c) })
	require.Zero(t, balanceCache.count())
	switch scenario {
	case "upstream_usage":
		require.Equal(t, []int64{101}, upstream.accountIDs)
		require.Equal(t, 502, rec.Code)
		require.Empty(t, logs.snapshot())
		require.Empty(t, charges.commands)
		return
	case "stream_committed":
		require.Equal(t, []int64{101}, upstream.accountIDs)
		require.Equal(t, 200, rec.Code)
		require.Contains(t, rec.Body.String(), "partial")
		require.Len(t, charges.commands, 1)
		require.Equal(t, int64(101), charges.commands[0].AccountID)
		return
	case "primary_media", "primary_denied", "permission_denied":
		if scenario == "primary_denied" {
			require.Empty(t, upstream.accountIDs)
		} else {
			require.Equal(t, []int64{101}, upstream.accountIDs)
		}
		require.GreaterOrEqual(t, rec.Code, 400)
		require.Empty(t, charges.commands)
		return
	case "mapped_media":
		require.Equal(t, []int64{101, 102}, upstream.accountIDs)
		healthModel := smartRouteHealthModel(path, "gemini-3.6-flash")
		require.True(t, smartRouteAllow(backup.ID, healthModel), "skipped media must not cool the backup group")
		require.True(t, smartRouteAllow(-103, healthModel), "skipped media must not cool the backup account")
		require.GreaterOrEqual(t, rec.Code, 400)
		require.Empty(t, charges.commands)
		return
	}
	require.Equal(t, []int64{101, 102, 103}, upstream.accountIDs, rec.Body.String())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 1, strings.Count(rec.Body.String(), "answer"), rec.Body.String())
	require.NotContains(t, rec.Body.String(), `"error"`)
	if stream {
		require.Contains(t, rec.Header().Get("Content-Type"), "text/event-stream")
		require.True(t, rec.Flushed)
	}
	if client == "gemini" {
		require.Contains(t, rec.Body.String(), `"candidates"`)
	} else {
		require.Contains(t, rec.Body.String(), `"assistant"`)
	}
	require.Equal(t, []int64{key.UserID}, rpm.users)
	require.Equal(t, []int64{primary.ID, backup.ID}, rpm.groups)
	usage := logs.snapshot()
	require.Len(t, usage, 1)
	require.Equal(t, &backup.ID, usage[0].GroupID)
	require.Len(t, charges.commands, 1)
	require.Equal(t, int64(103), charges.commands[0].AccountID)
	inputTokens, outputTokens := 12, 3
	if client == "openai_messages" {
		inputTokens, outputTokens = 3, 4
		require.Equal(t, 1, strings.Count(rec.Body.String(), "event: message_stop"))
	}
	require.Equal(t, inputTokens, charges.commands[0].InputTokens)
	require.Equal(t, outputTokens, charges.commands[0].OutputTokens)
	require.Positive(t, usage[0].TotalCost)
	require.InDelta(t, usage[0].TotalCost*backup.RateMultiplier, usage[0].ActualCost, 1e-12)
}
