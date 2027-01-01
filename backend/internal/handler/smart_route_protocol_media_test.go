package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSmartRouteProtocolMappedMedia(t *testing.T) {
	const primaryID int64 = 23
	for _, tc := range []struct {
		name            string
		current         int64
		attempts        int
		models          []string
		allowed, pinned bool
	}{
		{"first primary account", primaryID, 0, []string{"public", "alias-imagegen"}, true, true},
		{"after upstream failure", primaryID, 1, []string{"public", "alias-a"}, false, false},
		{"cooling primary", 24, 0, []string{"public", "alias-b"}, false, false},
		{"media channel mapping", 24, 2, []string{"public", "gpt-image-1"}, false, false},
		{"provider-qualified", 24, 2, []string{"vendor/dall-e-3"}, false, false},
		{"composite pool", 24, 2, []string{"public", "gpt-5", "alias-c"}, false, false},
		{"text account", 24, 2, []string{"public", "", "gpt-5"}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias-*": "gpt-image-1", "public": "gpt-5"}}}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			require.True(t, smartRouteProtocolTextAccount(c, account, tc.models...), "ordinary keys retain native behavior")
			session := &smartRouteSession{primaryID: primaryID, current: &service.APIKey{GroupID: &tc.current}, attempts: tc.attempts, stateless: true}
			c.Set(smartRouteSessionKey, session)
			c.Set(smartRouteUsageSubmittedContextKey, false)
			require.Equal(t, tc.allowed, smartRouteProtocolTextAccount(c, account, tc.models...))
			require.Equal(t, tc.pinned, session.pinned)
			require.Equal(t, !tc.pinned, session.stateless)
			require.Equal(t, !tc.allowed, c.GetBool(smartRouteMediaSkippedKey))
			if !tc.allowed {
				smartRouteSelectionFailed(c, service.ErrNoAvailableAccounts)
				require.True(t, smartRouteCanReplay(c, 503, nil), "next text group may be tried")
				require.False(t, smartRouteShouldCool(c, 503, nil))
			}
		})
	}
}

func TestSmartRouteProtocolCompositeMessagesMedia(t *testing.T) {
	group := &service.Group{ID: 44, Platform: service.PlatformComposite, AllowMessagesDispatch: true, MessagesDispatchModelConfig: service.OpenAIMessagesDispatchModelConfig{
		ExactModelMappings: map[string]string{"public": "gpt-image-1"},
	}}
	backup := &service.APIKey{GroupID: &group.ID, Group: group}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Set(smartRouteSessionKey, &smartRouteSession{current: backup, primaryID: 43})
	openAI := &service.Account{Type: service.AccountTypeAPIKey, Platform: service.PlatformOpenAI}
	anthropic := &service.Account{Type: service.AccountTypeAPIKey, Platform: service.PlatformAnthropic}
	require.False(t, smartRouteCompositeMessagesTextAccount(c, backup, openAI, "public", service.ChannelMappingResult{}))
	require.True(t, smartRouteCompositeMessagesTextAccount(c, backup, anthropic, "public", service.ChannelMappingResult{}), "native Messages does not apply OpenAI dispatch defaults")
}
