package routes

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSmartRouteProtocolCompositeMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const geminiPath = "/v1beta/models/shared:streamGenerateContent"
	const geminiText = `{"contents":[{"parts":[{"text":"hello"}]}]}`
	for _, tc := range []struct {
		name, path, body string
		switches         bool
	}{
		{"native", geminiPath, geminiText, true},
		{"native_lookup", geminiPath, geminiText, false},
		{"messages_lookup", "/v1/messages", `{"model":"shared","messages":[{"role":"user","content":"hello"}]}`, false},
		{"messages", "/v1/messages", `{"model":"shared","messages":[{"role":"user","content":"hello"}]}`, true},
		{"cached", geminiPath, `{"cachedContent":"cachedContents/x","contents":[{"parts":[{"text":"hello"}]}]}`, false},
		{"count", "/v1beta/models/shared:countTokens", geminiText, false},
		{"media", "/v1/messages", `{"model":"shared","messages":[{"role":"user","content":[{"type":"image","source":{}}]}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := 80000 + smartRouteCompositeGroupSeq.Add(2)
			group := func(id int64) *service.Group {
				return &service.Group{ID: id, Platform: service.PlatformComposite, Status: service.StatusActive, Hydrated: true, SubscriptionType: service.SubscriptionTypeStandard, AllowMessagesDispatch: true}
			}
			primary, backup := group(id), group(id+1)
			key := &service.APIKey{ID: 81, UserID: 82, User: &service.User{ID: 82}, GroupID: &primary.ID, Group: primary, FallbackGroupIDs: []int64{backup.ID}}
			mapping := func(id int64, model string) service.CompositeModelRoute {
				return service.CompositeModelRoute{ID: id, GroupID: id, PublicModel: "shared", UpstreamModel: model, TargetPlatform: service.PlatformGemini, MatchType: service.CompositeRouteMatchExact, Endpoint: service.CompositeRouteEndpointAny, Enabled: true}
			}
			resolver := service.NewCompositeRouteResolver(compositeRouteRepoStub{routes: []service.CompositeModelRoute{mapping(primary.ID, "gemini-3.6-flash"), mapping(backup.ID, "gemini-3.1-pro")}})
			lookupFailure := strings.HasSuffix(tc.name, "_lookup")
			lookups := 0
			if lookupFailure {
				resolver = service.NewCompositeRouteResolver(nil)
				resolver.SetModelOwnershipResolver(func(context.Context, int64, string) (service.CompositeModelOwnership, error) {
					lookups++
					return service.CompositeModelOwnership{}, errors.New("catalog unavailable")
				})
			}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			svc := service.NewGatewayService(nil, &keyBillingRouteGroupRepo{group: backup}, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			h := &handler.Handlers{Gateway: handler.NewGatewayHandler(svc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, cfg, nil)}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyAPIKey), key)
				c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.Group, primary))
				c.Next()
			})
			var calls []string
			dispatch := func(c *gin.Context) {
				resolved, ok := service.ResolvedUpstreamModelFromContext(c.Request.Context())
				require.True(t, ok)
				calls = append(calls, resolved)
				raw, err := io.ReadAll(c.Request.Body)
				require.NoError(t, err)
				if tc.path == "/v1/messages" {
					require.Equal(t, resolved, gjson.GetBytes(raw, "model").Str)
				} else {
					require.JSONEq(t, tc.body, string(raw))
					require.Equal(t, "shared", compositeGeminiModelFromParams(c))
				}
				if len(calls) == 1 {
					if !handler.RejectUnresolvedSmartRouteModel(c, "test route unavailable") {
						c.Status(http.StatusBadRequest)
					}
					return
				}
				c.JSON(http.StatusOK, gin.H{"ok": true})
			}
			if tc.path == "/v1/messages" {
				router.POST(tc.path, compositeTargetPlatformMiddleware(resolver), func(c *gin.Context) {
					dispatchOpenAICompatibleGatewayWithSmartRouting(c, h, func(*gin.Context) { t.Fatal("unexpected provider") }, dispatch)
				})
			} else {
				router.POST("/v1beta/models/*modelAction", compositeGeminiTargetPlatformMiddleware(resolver), func(c *gin.Context) { dispatchWithSmartRouting(c, h, dispatch) })
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(rec, req)
			if lookupFailure {
				require.Equal(t, 1, lookups)
				require.Empty(t, calls)
				require.Equal(t, http.StatusInternalServerError, rec.Code)
				if tc.path == "/v1/messages" {
					require.Equal(t, "error", gjson.Get(rec.Body.String(), "type").Str)
				} else {
					require.Equal(t, "INTERNAL", gjson.Get(rec.Body.String(), "error.status").Str)
				}
			} else if tc.switches {
				require.Equal(t, []string{"gemini-3.6-flash", "gemini-3.1-pro"}, calls, rec.Body.String())
				require.Equal(t, 200, rec.Code)
			} else {
				require.Equal(t, []string{"gemini-3.6-flash"}, calls)
				require.Equal(t, 400, rec.Code)
			}
		})
	}
}
