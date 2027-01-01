//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/ent/usagelog"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestSmartRouteBilling_FallbackReplayChargesOnce(t *testing.T) {
	id := uuid.NewString()
	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, id)
	client := testEntClient(t)
	// The billing lane commits on its own connections. testEntClient has no
	// enclosing rollback: an uncollected usage row changes dashboard totals in
	// later suites. Register only this fixture's IDs, in foreign-key order.
	// Cleanup is LIFO, so the lane and cache workers stop before row removal.
	cleanup := func(query string, args ...any) {
		t.Cleanup(func() {
			_, err := integrationDB.ExecContext(context.Background(), query, args...)
			require.NoError(t, err)
		})
	}
	user := mustCreateUser(t, client, &service.User{Email: id + "@example.com", Balance: 100})
	cleanup("DELETE FROM users WHERE id = $1 AND email = $2", user.ID, user.Email)
	primary := mustCreateGroup(t, client, &service.Group{Name: "primary-" + id, RateMultiplier: 0.5})
	cleanup("DELETE FROM groups WHERE id = $1 AND name = $2", primary.ID, primary.Name)
	fallback := mustCreateGroup(t, client, &service.Group{Name: "fallback-" + id, RateMultiplier: 2})
	cleanup("DELETE FROM groups WHERE id = $1 AND name = $2", fallback.ID, fallback.Name)
	account := mustCreateAccount(t, client, &service.Account{
		Name: "account-" + id, Type: service.AccountTypeAPIKey, Extra: map[string]any{"quota_limit": 100.0},
	})
	cleanup("DELETE FROM accounts WHERE id = $1 AND name = $2", account.ID, account.Name)
	keys := NewAPIKeyRepository(client, integrationDB)
	key := &service.APIKey{
		Key: "sk-" + id, Name: "smart-route", UserID: user.ID, User: user, Status: service.StatusActive,
		GroupID: &primary.ID, Group: primary, FallbackGroupIDs: []int64{fallback.ID}, Quota: 10, RateLimit5h: 10,
	}
	require.NoError(t, keys.Create(ctx, key))
	cleanup("DELETE FROM api_keys WHERE id = $1 AND user_id = $2", key.ID, user.ID)
	cleanup("DELETE FROM user_group_rate_multipliers WHERE user_id = $1 AND group_id = $2", user.ID, fallback.ID)
	cleanup("DELETE FROM usage_billing_dedup WHERE api_key_id = $1 AND request_id = $2", key.ID, "client:"+id)
	cleanup("DELETE FROM usage_logs WHERE api_key_id = $1 AND user_id = $2", key.ID, user.ID)
	rates := NewUserGroupRateRepository(integrationDB)
	fallbackRate := 1.5
	require.NoError(t, rates.SyncUserGroupRates(ctx, user.ID, map[int64]*float64{fallback.ID: &fallbackRate}))

	cfg := &config.Config{}
	cfg.Default.RateMultiplier = 1
	users := NewUserRepository(client, integrationDB)
	cache := NewBillingCache(testRedis(t))
	require.NoError(t, cache.SetUserBalance(ctx, user.ID, user.Balance))
	require.NoError(t, cache.SetAPIKeyRateLimit(ctx, key.ID, &service.APIKeyRateLimitCacheData{}))
	cacheService := service.NewBillingCacheService(cache, users, nil, keys, nil, rates, cfg, nil)
	t.Cleanup(cacheService.Stop)
	lane := service.NewUsageBillingLaneCombiner(NewUsageBillingRepository(client, integrationDB))
	t.Cleanup(lane.Stop)
	gateway := service.NewGatewayService(
		nil, nil, NewUsageLogRepository(client, integrationDB), lane, users, nil, rates, nil, cfg,
		nil, nil, service.NewBillingService(cfg, nil), nil, cacheService, nil, nil, &service.DeferredService{},
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)

	// The handler bills the successful attempt with a request-local copy of the original key.
	record := func(group *service.Group, upstreamID string) error {
		attempt := *key
		attempt.GroupID, attempt.Group, attempt.FallbackGroupIDs = &group.ID, group, nil
		return gateway.RecordUsage(ctx, &service.RecordUsageInput{
			APIKey: &attempt, User: user, Account: account, APIKeyService: &service.APIKeyService{},
			Result: &service.ForwardResult{
				RequestID: upstreamID, Model: "claude-sonnet-4",
				Usage: service.ClaudeUsage{
					InputTokens: 1000, OutputTokens: 200, CacheCreationInputTokens: 400, CacheReadInputTokens: 3000,
				},
			},
		})
	}
	const (
		creationCost = 400 * 3.75e-6
		readCost     = 3000 * 0.3e-6
		totalCost    = 1000*3e-6 + 200*15e-6 + creationCost + readCost
		epsilon      = 1e-8
	)
	charge := totalCost * fallbackRate
	require.NoError(t, record(fallback, "upstream-first"))
	first, err := keys.GetRateLimitData(ctx, key.ID)
	require.NoError(t, err)
	require.InDelta(t, charge, first.QuotaUsed, epsilon)
	require.NoError(t, record(fallback, "upstream-retry"))
	// A late primary result would apply a different price to the same logical request.
	require.ErrorIs(t, record(primary, "upstream-late"), service.ErrUsageBillingRequestConflict)
	cacheService.Stop() // Drain every queued update before checking for duplicate charges.

	var dedupCount int
	require.NoError(t, integrationDB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM usage_billing_dedup WHERE api_key_id = $1 AND request_id = $2", key.ID, "client:"+id,
	).Scan(&dedupCount))
	require.Equal(t, 1, dedupCount)
	log, err := client.UsageLog.Query().Where(usagelog.APIKeyIDEQ(key.ID)).Only(ctx)
	require.NoError(t, err)
	require.Equal(t, "client:"+id, log.RequestID)
	require.Equal(t, &fallback.ID, log.GroupID)
	require.Equal(t, account.ID, log.AccountID)
	require.Equal(t, 400, log.CacheCreationTokens)
	require.Equal(t, 3000, log.CacheReadTokens)
	require.InDelta(t, creationCost, log.CacheCreationCost, epsilon)
	require.InDelta(t, readCost, log.CacheReadCost, epsilon)
	require.InDelta(t, fallbackRate, log.RateMultiplier, epsilon)
	require.InDelta(t, totalCost, log.TotalCost, epsilon)
	require.InDelta(t, charge, log.ActualCost, epsilon)

	saved, err := keys.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.NotNil(t, saved.User)
	require.Equal(t, &primary.ID, saved.GroupID)
	require.Equal(t, []int64{fallback.ID}, saved.FallbackGroupIDs)
	require.InDelta(t, charge, saved.QuotaUsed, epsilon)
	require.InDelta(t, charge, saved.Usage5h, epsilon)
	require.InDelta(t, user.Balance-charge, saved.User.Balance, epsilon)
	var accountUsed float64
	require.NoError(t, integrationDB.QueryRowContext(ctx,
		"SELECT (extra->>'quota_used')::numeric FROM accounts WHERE id = $1", account.ID,
	).Scan(&accountUsed))
	require.InDelta(t, totalCost, accountUsed, epsilon)
	cachedBalance, err := cache.GetUserBalance(ctx, user.ID)
	require.NoError(t, err)
	require.InDelta(t, saved.User.Balance, cachedBalance, epsilon)
	window, err := cache.GetAPIKeyRateLimit(ctx, key.ID)
	require.NoError(t, err)
	require.InDelta(t, charge, window.Usage5h, epsilon)
}
