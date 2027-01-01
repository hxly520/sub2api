//go:build unit

package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type smartRouteOwnerCache struct {
	service.GatewayCache
	err error
}

func (s *smartRouteOwnerCache) GetSessionAccountID(context.Context, int64, string) (int64, error) {
	return 0, s.err
}
func (s *smartRouteOwnerCache) SetSessionAccountID(context.Context, int64, string, int64, time.Duration) error {
	return nil
}

type smartRouteGroupRepo struct {
	*groupMapRepo
	reads []int64
}

func (r *smartRouteGroupRepo) GetByIDLite(ctx context.Context, id int64) (*service.Group, error) {
	r.reads = append(r.reads, id)
	return r.groupMapRepo.GetByIDLite(ctx, id)
}

func TestSmartRouteContinuationAndAdmission(t *testing.T) {
	resetSmartRouteHealthForTest()
	t.Cleanup(resetSmartRouteHealthForTest)
	groups := map[int64]*service.Group{}
	for i := int64(1); i <= 5; i++ {
		groups[i] = &service.Group{ID: i, Hydrated: true, Status: service.StatusActive, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeStandard}
	}
	groups[2].IsExclusive = true
	groups[3].SubscriptionType = service.SubscriptionTypeSubscription
	groups[4].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"other"}}
	repo := &smartRouteGroupRepo{groupMapRepo: &groupMapRepo{groups: groups}}
	cache := &smartRouteOwnerCache{err: service.ErrStickySessionNotFound}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	gateway := service.NewGatewayService(nil, repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	openAI := service.NewOpenAIGatewayService(nil, nil, nil, nil, nil, nil, cache, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := &GatewayHandler{cfg: cfg, gatewayService: gateway, openAIGatewayService: openAI}
	key := &service.APIKey{ID: 101, UserID: 42, User: &service.User{ID: 42}, GroupID: &groups[1].ID, Group: groups[1], FallbackGroupIDs: []int64{2, 3, 4, 5}}
	const text = `{"model":"m","input":"hello"}`
	const continuation = `{"model":"m","input":"hello","previous_response_id":"resp_owned"}`
	run := func(body string, reject bool, status int, turnState ...string) []int64 {
		repo.reads = nil
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/responses", strings.NewReader(body))
		if len(turnState) > 0 {
			c.Request.Header.Set("X-Codex-Turn-State", turnState[0])
		}
		c.Set(string(middleware.ContextKeyAPIKey), key)
		var calls []int64
		h.WithAPIKeySmartRouting(c, func() {
			selected := mustAPIKeyFromContext(t, c)
			calls = append(calls, *selected.GroupID)
			if reject && len(calls) == 1 {
				markOpsRoutingCapacityLimited(c)
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "no accounts"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})
		require.Equal(t, status, rec.Code, rec.Body.String())
		require.Same(t, key, mustAPIKeyFromContext(t, c))
		return calls
	}
	require.Equal(t, []int64{1}, run(text, false, 200))
	require.Equal(t, []int64{1}, repo.reads, "healthy primary must not issue fallback group queries")
	require.Equal(t, []int64{1, 5}, run(text, true, 200), "skip revoked, subscription and model-ineligible groups")
	require.Equal(t, []int64{5}, run(text, false, 200))
	require.Equal(t, []int64{1, 2, 3, 4, 5}, repo.reads, "a missing authenticated group context requires primary admission even during cooldown")
	require.Equal(t, []int64{1}, run(text, true, 503, "opaque"), "stateful Codex turns cannot migrate on an ambiguous owner")
	require.Empty(t, repo.reads)
	groups[1].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"other"}}
	require.Empty(t, run(text, false, 503), "primary allowlist must not be bypassed by cooldown")
	require.Equal(t, []int64{1}, repo.reads)
	groups[1].ModelAllowlist = service.GroupModelAllowlist{}
	require.NoError(t, openAI.BindOpenAIHTTPResponseOwner(t.Context(), 5, "resp_owned", key.UserID, key.ID))
	smartRouteFailure(5, "m")
	require.Equal(t, []int64{5}, run(continuation, true, 503), "never move a continuation to another group")
	require.Equal(t, []int64{5}, repo.reads)
	require.False(t, smartRouteAllow(5, "m"))
	key.UserID, key.User.ID = 43, 43
	require.Equal(t, []int64{1}, run(continuation, true, 503), "unknown ownership stays on the native primary validation path")
	require.Empty(t, repo.reads)
	key.UserID, key.User.ID = 42, 42
	cache.err = errors.New("owner store unavailable")
	require.Empty(t, run(continuation, false, 503), "storage errors are not a cache miss")
	cache.err = service.ErrStickySessionNotFound
	groups[5].IsExclusive = true
	require.Empty(t, run(continuation, false, 503), "a known owner must not override revoked access")
	require.Equal(t, []int64{1}, run(`{"model":"m","tools":[{"type":"image_generation"}]}`, true, 503))
	require.Empty(t, repo.reads)
	groups[1].SubscriptionType = service.SubscriptionTypeSubscription
	require.Equal(t, []int64{1}, run(text, true, 503))
	require.Empty(t, repo.reads)
	groups[1].SubscriptionType = service.SubscriptionTypeStandard
	key.FallbackGroupIDs = nil
	require.Equal(t, []int64{1}, run(text, true, 503))
	require.Empty(t, repo.reads)
}
