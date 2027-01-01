package service

import (
	"context"
	"strings"
)

// SmartRouteTextModel applies the same media exclusions to public names,
// provider-qualified names, channel aliases and resolved account mappings.
func SmartRouteTextModel(model string) bool {
	if len(model) > 512 || strings.TrimSpace(model) == "" || IsImageGenerationSafetyModel(model) {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(name, '/'); slash >= 0 && IsImageGenerationSafetyModel(name[slash+1:]) {
		return false
	}
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '/' || r == '.' }) {
		switch word {
		case "image", "audio", "tts", "video", "veo", "lyria", "live", "sora", "realtime", "whisper", "imagen", "imagine", "speech", "music":
			return false
		}
	}
	return true
}

// SmartRouteModelCoverage counts configured candidates, not live capacity. Never
// load account secrets into a public DTO or send probes to an upstream.
func (s *GatewayService) SmartRouteModelCoverage(ctx context.Context, group *Group, model string) (int, string) {
	if group == nil || !group.IsActive() {
		return 0, "unavailable"
	}
	if group.SubscriptionType != SubscriptionTypeStandard || !SmartRouteTextModel(model) {
		return 0, "unsupported"
	}
	if group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(model) {
		return 0, "not_allowed"
	}
	// Composite routing depends on the request protocol and body. The shared
	// simple-mode pool is not an authorized per-group inventory either.
	if s == nil || s.accountRepo == nil || group.Platform == "" || group.Platform == PlatformComposite || s.cfg.UsesSharedSimpleModePool() {
		return 0, "unknown"
	}
	if s.checkChannelPricingRestriction(ctx, &group.ID, model) {
		return 0, "not_allowed"
	}
	mapping, _ := s.ResolveChannelMappingAndRestrict(ctx, &group.ID, model)
	if mapping.Mapped {
		model = mapping.MappedModel
		if !SmartRouteTextModel(model) {
			return 0, "unsupported"
		}
	}
	platforms := []string{group.Platform}
	mixed := group.Platform == PlatformAnthropic || group.Platform == PlatformGemini
	if mixed {
		platforms = append(platforms, PlatformAntigravity)
	}
	accounts, err := s.accountRepo.ListModelAvailabilityCandidates(ctx, &group.ID, platforms, false)
	if err != nil {
		return 0, "unknown"
	}
	restrict := s.needsUpstreamChannelRestrictionCheck(ctx, &group.ID)
	count := 0
	mediaOnly := false
	for i := range accounts {
		a := &accounts[i]
		if mixed && a.Platform == PlatformAntigravity && !a.IsMixedSchedulingEnabled() {
			continue
		}
		if !s.isModelSupportedByAccountWithContext(ctx, a, model) || (restrict && s.isUpstreamModelRestrictedByChannel(ctx, group.ID, a, model)) {
			continue
		}
		if !SmartRouteTextModel(a.GetMappedModel(model)) {
			mediaOnly = true
			continue
		}
		count++
	}
	if count == 0 {
		if mediaOnly {
			return 0, "unsupported"
		}
		return 0, "no_match"
	}
	return count, "ok"
}
