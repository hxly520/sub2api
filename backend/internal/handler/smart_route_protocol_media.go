package handler

import (
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Per-candidate only; skipping a media mapping is not a pool health failure.
const smartRouteMediaSkippedKey = "__smart_route_media_skipped"

func smartRouteTextModel(model string) bool { return service.SmartRouteTextModel(model) }

// An alias may become a media model only after group, channel or account
// mapping. Allow that operation on the original primary only; retain the native
// image permission check there and lock it against replay. A backup must never
// turn text into a media job, even when the backup allows image generation.
func smartRouteProtocolTextAccount(c *gin.Context, account *service.Account, models ...string) bool {
	s := smartRouteSessionFor(c)
	if s == nil {
		return true
	}
	for i, model := range models {
		if model == "" || slices.Contains(models[:i], model) {
			continue
		}
		if smartRouteTextModel(model) {
			if mapped := account.GetMappedModel(model); mapped == model || smartRouteTextModel(mapped) {
				continue
			}
		}
		if s.attempts > 0 || s.current == nil || s.current.GroupID == nil || *s.current.GroupID != s.primaryID {
			c.Set(smartRouteMediaSkippedKey, true)
			return false
		}
		s.pinned = true
		s.stateless = false
		break
	}
	return true
}

// The composite Messages handler can delegate to the OpenAI adapter, which
// normalizes effort suffixes before resolving account and dispatch defaults.
func smartRouteCompositeMessagesTextAccount(c *gin.Context, key *service.APIKey, account *service.Account, model string, mapping service.ChannelMappingResult) bool {
	if smartRouteSessionFor(c) == nil {
		return true
	}
	if !compositePoolAccountDelegatesToOpenAI(account) {
		return smartRouteProtocolTextAccount(c, account, model, mapping.MappedModel)
	}
	normalized := service.NormalizeOpenAICompatRequestedModel(openAIChannelForwardModel(mapping, model))
	dispatch := resolveOpenAIMessagesDispatchMappedModel(c, key, model)
	return smartRouteProtocolTextAccount(c, account, model, mapping.MappedModel, normalized, dispatch)
}
