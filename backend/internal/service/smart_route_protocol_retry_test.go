//go:build unit

package service

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSmartRouteProtocolGeminiSingleGeneration(t *testing.T) {
	for _, action := range []string{"generateContent", "streamGenerateContent", "messages", "chat"} {
		t.Run(action, func(t *testing.T) {
			svc, upstream, _ := newGeminiSingleCheckService(geminiSequenceUpstreamResponse{503, `{"error":{"code":503,"status":"UNAVAILABLE"}}`})
			svc.cfg.Gateway.MaxSameAccountRetriesGemini = 4
			acct := geminiAPIKeyAccountWithTempRule(geminiAccountScoped401Rule())
			ctx := WithSmartRouteRPM(t.Context())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			var err error
			switch action {
			case "chat", "messages":
				body := []byte(`{"model":"gemini-2.5-flash","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
				c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/"+action, bytes.NewReader(body))
				if action == "messages" {
					_, err = svc.Forward(ctx, c, acct, body)
				} else {
					_, err = svc.ForwardAsChatCompletions(ctx, c, acct, body)
				}
			default:
				body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
				c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1beta/models/gemini-2.5-flash:"+action, bytes.NewReader(body))
				_, err = svc.ForwardNative(ctx, c, acct, "gemini-2.5-flash", action, action == "streamGenerateContent", body)
			}
			var failover *UpstreamFailoverError
			require.ErrorAs(t, err, &failover)
			require.Equal(t, 503, failover.StatusCode)
			require.False(t, c.Writer.Written())
			require.Equal(t, 1, upstream.calls)
		})
	}
}

func TestSmartRouteProtocolDoesNotFollowImplicitGroupFallback(t *testing.T) {
	primaryID, fallbackID := int64(1), int64(2)
	svc := &GatewayService{groupRepo: &mockGroupRepoForGateway{groups: map[int64]*Group{
		primaryID:  {ID: primaryID, ClaudeCodeOnly: true, FallbackGroupID: &fallbackID},
		fallbackID: {ID: fallbackID},
	}}}
	_, id, err := svc.resolveGatewayGroup(t.Context(), &primaryID)
	require.NoError(t, err)
	require.Equal(t, &fallbackID, id, "ordinary keys retain native fallback")
	ctx := WithSmartRouteRPM(t.Context())
	_, id, err = svc.resolveGatewayGroup(ctx, &primaryID)
	require.ErrorIs(t, err, ErrClaudeCodeOnly)
	require.Nil(t, id)
	_, id, err = svc.resolveGatewayGroup(SetClaudeCodeClient(ctx, true), &primaryID)
	require.NoError(t, err)
	require.Equal(t, &primaryID, id)
}
