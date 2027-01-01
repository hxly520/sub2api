//go:build unit

package service

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSmartRouteModelCoverage(t *testing.T) {
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{10: {{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"internal": "target"}}}, {ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"other": "other"}}}}}}
	ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{10}, ModelMapping: map[string]map[string]string{PlatformOpenAI: {"public": "internal"}}}
	svc := &GatewayService{accountRepo: repo, channelService: newTestChannelService(makeStandardRepo(ch, map[int64]string{10: PlatformOpenAI}))}
	g := &Group{ID: 10, Status: StatusActive, SubscriptionType: SubscriptionTypeStandard, Platform: PlatformOpenAI}
	check := func(model string, count int, reason string) {
		t.Helper()
		n, status := svc.SmartRouteModelCoverage(t.Context(), g, model)
		require.Equal(t, reason, status)
		require.Equal(t, count, n)
	}
	check("public", 1, "ok")
	check("missing", 0, "no_match")
	g.ModelAllowlist = GroupModelAllowlist{Enabled: true, Models: []string{"other"}}
	check("public", 0, "not_allowed")
	g.ModelAllowlist = GroupModelAllowlist{}
	g.SubscriptionType = SubscriptionTypeSubscription
	check("public", 0, "unsupported")
	g.SubscriptionType = SubscriptionTypeStandard
	g.Platform = PlatformComposite
	check("public", 0, "unknown")
	g.Platform = PlatformOpenAI
	repo.err = errors.New("lookup unavailable")
	check("public", 0, "unknown")
}

func TestSmartRouteModelCoverageMedia(t *testing.T) {
	account := func(id int64, source, target string) Account {
		return Account{ID: id, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Credentials: map[string]any{"model_mapping": map[string]any{source: target}}}
	}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{10: {
		account(1, "mixed", "gpt-5"),
		account(2, "mixed", "gpt-image-1"),
		account(3, "alias-*", "vendor/gemini-nano-banana-3"),
	}}}
	ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{10}, ModelMapping: map[string]map[string]string{
		PlatformOpenAI: {"public": "mixed", "channel": "gpt-image-1", "wildcard": "alias-public"},
	}}
	svc := &GatewayService{accountRepo: repo, channelService: newTestChannelService(makeStandardRepo(ch, map[int64]string{10: PlatformOpenAI}))}
	g := &Group{ID: 10, Status: StatusActive, SubscriptionType: SubscriptionTypeStandard, Platform: PlatformOpenAI, AllowImageGeneration: true}
	for _, model := range []string{"gpt-image-1", "channel", "wildcard", "alias-public", "models/dall-e-3", "gpt-4o-audio-preview"} {
		n, status := svc.SmartRouteModelCoverage(t.Context(), g, model)
		require.Zero(t, n, model)
		require.Equal(t, "unsupported", status, model)
	}
	n, status := svc.SmartRouteModelCoverage(t.Context(), g, "public")
	require.Equal(t, 1, n)
	require.Equal(t, "ok", status)
}
