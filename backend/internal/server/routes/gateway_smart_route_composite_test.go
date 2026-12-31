package routes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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

// Keep deliberate rejections isolated from the process-local cooldown on -count runs.
var smartRouteCompositeGroupSeq atomic.Int64

func TestSmartRouteCompositeResolutionPerAttempt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const publicModel = "shared-alias"
	for _, tc := range []struct {
		name, primary, fallback string
		singleRequest           string
		unresolved              bool
		missingPrimary          bool
	}{
		{name: "distinct mappings", primary: service.PlatformComposite, fallback: service.PlatformComposite},
		{name: "resolve fallback", primary: service.PlatformOpenAI, fallback: service.PlatformComposite},
		{name: "missing primary mapping skips dispatch", primary: service.PlatformComposite, fallback: service.PlatformAnthropic, missingPrimary: true},
		{name: "discard primary mapping", primary: service.PlatformComposite, fallback: service.PlatformAnthropic},
		{name: "continuation resolves once", primary: service.PlatformComposite, fallback: service.PlatformAnthropic,
			singleRequest: `{"model":"shared-alias","input":"hello","previous_response_id":"resp_1"}`},
		{name: "media resolves once", primary: service.PlatformComposite, fallback: service.PlatformAnthropic,
			singleRequest: `{"model":"shared-alias","input":"hello","tools":[{"type":"image_generation"}]}`},
		{name: "reject unresolved fallback before dispatch", primary: service.PlatformOpenAI, fallback: service.PlatformComposite, unresolved: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := 70000 + smartRouteCompositeGroupSeq.Add(2)
			group := func(id int64, platform string) *service.Group {
				return &service.Group{ID: id, Platform: platform, Status: service.StatusActive, Hydrated: true, SubscriptionType: service.SubscriptionTypeStandard}
			}
			primary, fallback := group(id, tc.primary), group(id+1, tc.fallback)
			key := &service.APIKey{ID: 51, UserID: 42, User: &service.User{ID: 42, Status: service.StatusActive},
				GroupID: &primary.ID, Group: primary, FallbackGroupIDs: []int64{fallback.ID}}
			mapping := func(id int64, platform, model string) service.CompositeModelRoute {
				return service.CompositeModelRoute{ID: id, GroupID: id, PublicModel: publicModel, UpstreamModel: model,
					TargetPlatform: platform, MatchType: service.CompositeRouteMatchExact, Endpoint: service.CompositeRouteEndpointAny, Enabled: true}
			}
			routes := []service.CompositeModelRoute{mapping(primary.ID, service.PlatformOpenAI, "gpt-5")}
			if tc.missingPrimary {
				routes = nil
			}
			if !tc.unresolved {
				routes = append(routes, mapping(fallback.ID, service.PlatformAnthropic, "claude-sonnet-4-5"))
			}
			resolver := service.NewCompositeRouteResolver(compositeRouteRepoStub{routes: routes})
			cfg := &config.Config{RunMode: config.RunModeStandard}
			svc := service.NewGatewayService(
				nil, &keyBillingRouteGroupRepo{group: fallback}, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil,
				nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			)
			h := &handler.Handlers{Gateway: handler.NewGatewayHandler(
				svc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, cfg, nil,
			)}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyAPIKey), key)
				c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.Group, primary))
				c.Next()
			}, compositeTargetPlatformMiddleware(resolver))

			var calls []int64
			dispatch := func(platform, mappedModel string) gin.HandlerFunc {
				return func(c *gin.Context) {
					candidate, ok := middleware.GetAPIKeyFromContext(c)
					require.True(t, ok)
					calls = append(calls, *candidate.GroupID)
					if candidate.Group.ID == primary.ID {
						require.Equal(t, service.PlatformOpenAI, platform)
					} else {
						require.Equal(t, service.PlatformAnthropic, platform)
					}
					require.Equal(t, platform, service.QuotaPlatform(c.Request.Context(), candidate))
					body, err := io.ReadAll(c.Request.Body)
					require.NoError(t, err)
					wantModel := publicModel
					if candidate.Group.Platform == service.PlatformComposite {
						wantModel = mappedModel
						original, _ := service.RequestedPublicModelFromContext(c.Request.Context())
						require.Equal(t, publicModel, original)
					} else {
						_, resolved := service.ResolvedTargetPlatformFromContext(c.Request.Context())
						require.False(t, resolved)
					}
					require.Equal(t, wantModel, gjson.GetBytes(body, "model").String())
					if candidate.Group.ID == primary.ID {
						c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "model_not_found"}})
						return
					}
					c.JSON(http.StatusOK, gin.H{"ok": true})
				}
			}
			router.POST("/v1/responses", func(c *gin.Context) {
				dispatchOpenAICompatibleGatewayWithSmartRouting(c, h,
					dispatch(service.PlatformOpenAI, "gpt-5"), dispatch(service.PlatformAnthropic, "claude-sonnet-4-5"))
			})
			body := tc.singleRequest
			if body == "" {
				body = `{"model":"shared-alias","input":"hello"}`
			}
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if tc.unresolved {
				require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), "cannot be resolved")
				require.Equal(t, []int64{primary.ID}, calls)
				return
			}
			if tc.singleRequest != "" {
				require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
				require.Equal(t, []int64{primary.ID}, calls)
				return
			}
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			if tc.missingPrimary {
				require.Equal(t, []int64{fallback.ID}, calls)
				return
			}
			require.Equal(t, []int64{primary.ID, fallback.ID}, calls)
		})
	}
}
