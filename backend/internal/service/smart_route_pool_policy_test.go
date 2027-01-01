//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestSmartRoutePoolPolicyDenied(t *testing.T) {
	for _, mode := range []string{"generic", "generic-batch", "openai", "openai-advanced"} {
		t.Run(mode, func(t *testing.T) {
			cfg := &config.Config{RunMode: config.RunModeStandard}
			cfg.Gateway.Scheduling.LoadBatchEnabled = mode == "generic-batch"
			group := gatewayProfitTestGroup(981, PlatformAnthropic)
			if mode == "openai" || mode == "openai-advanced" {
				group.Platform = PlatformOpenAI
			}
			first := gatewayProfitTestAccount(31, group.Platform, 0.8, group.ID)
			second := gatewayProfitTestAccount(32, group.Platform, 0.9, group.ID)
			second.RateMultiplier = nil
			accounts := []Account{first, second}
			concurrency := NewConcurrencyService(stubConcurrencyCache{})
			var selectAccount func(context.Context, map[int64]struct{}) error
			if group.Platform == PlatformOpenAI {
				resetOpenAIAdvancedSchedulerSettingCacheForTest()
				t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
				advanced := "false"
				if mode == "openai-advanced" {
					advanced = "true"
				}
				svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cfg: cfg, rateLimitService: newOpenAIAdvancedSchedulerRateLimitService(advanced), concurrencyService: concurrency}
				selectAccount = func(ctx context.Context, excluded map[int64]struct{}) error {
					result, _, err := svc.SelectAccountWithScheduler(ctx, &group.ID, "", "", "gpt-test", excluded, OpenAIUpstreamTransportAny, false)
					require.Nil(t, result)
					return err
				}
			} else {
				repo := &mockAccountRepoForPlatform{accounts: accounts, accountsByID: map[int64]*Account{first.ID: &first, second.ID: &second}}
				svc := &GatewayService{accountRepo: repo, cache: &mockGatewayCacheForPlatform{}, cfg: cfg, concurrencyService: concurrency}
				selectAccount = func(ctx context.Context, excluded map[int64]struct{}) error {
					result, err := svc.SelectAccountWithLoadAwareness(ctx, &group.ID, "", "claude-test", excluded, "", 0)
					require.Nil(t, result)
					return err
				}
			}
			native := gatewayProfitTestContext(group)
			ordinary := selectAccount(native, nil)
			require.ErrorIs(t, ordinary, ErrNoAvailableAccounts)
			require.NotErrorIs(t, ordinary, ErrSmartRoutePoolPolicyDenied)
			smart := WithSmartRouteRPM(native)
			denied := selectAccount(smart, nil)
			require.EqualError(t, denied, ordinary.Error())
			require.ErrorIs(t, denied, ErrNoAvailableAccounts)
			require.ErrorIs(t, denied, ErrSmartRoutePoolPolicyDenied)
			mixed := selectAccount(smart, map[int64]struct{}{first.ID: {}})
			require.ErrorIs(t, mixed, ErrNoAvailableAccounts)
			require.NotErrorIs(t, mixed, ErrSmartRoutePoolPolicyDenied, "a partial filter is not proof of pool policy denial")
		})
	}
	require.NotErrorIs(t, smartRoutePoolError(WithSmartRouteRPM(t.Context()), ErrNoAvailableAccounts, 0, 0), ErrSmartRoutePoolPolicyDenied)
}
