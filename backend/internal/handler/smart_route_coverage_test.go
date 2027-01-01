//go:build unit

package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type routeCoverageStub struct {
	key        *service.APIKey
	groupCalls int
}

func (s *routeCoverageStub) GetByID(context.Context, int64) (*service.APIKey, error) {
	return s.key, nil
}
func (s *routeCoverageStub) GetAvailableGroups(context.Context, int64) ([]service.Group, error) {
	s.groupCalls++
	return []service.Group{{ID: 7, Status: service.StatusActive, Platform: service.PlatformOpenAI, SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: 0.5}, {ID: 9, Status: service.StatusActive, Platform: service.PlatformComposite, SubscriptionType: service.SubscriptionTypeStandard, IsExclusive: true, RateMultiplier: 0.3}}, nil
}
func (s *routeCoverageStub) GetUserGroupRates(context.Context, int64) (map[int64]float64, error) {
	return map[int64]float64{9: 0.07, 4: 0.99}, nil
}

func TestSmartRouteCoverageSavedKeyOnly(t *testing.T) {
	id := int64(9)
	keys := &routeCoverageStub{key: &service.APIKey{ID: 3, UserID: 8, Key: "private-value", GroupID: &id, FallbackGroupIDs: []int64{4, 7}}}
	get := func(uid int64, model string, code int) gjson.Result {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("GET", "/keys/3/route-coverage?group_id=99&model="+model, nil)
		c.Params = gin.Params{{Key: "id", Value: "3"}}
		if uid > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: uid})
		}
		serveRouteCoverage(c, keys, &service.GatewayService{})
		require.Equal(t, code, rec.Code)
		require.NotContains(t, rec.Body.String(), "private-value")
		return gjson.Get(rec.Body.String(), "data.groups")
	}
	get(0, "m", 401)
	get(6, "m", 404)
	get(8, "", 400)
	get(8, strings.Repeat("x", 513), 400)
	get(8, "%00", 400)
	require.Zero(t, keys.groupCalls)
	groups := get(8, "m", 200)
	require.Equal(t, "[9,4,7]", groups.Get("#.group_id").Raw)
	require.Equal(t, 0.07, groups.Get("0.rate_multiplier").Float())
	require.Equal(t, "unknown", groups.Get("0.reason").Str)
	require.Equal(t, "not_allowed", groups.Get("1.reason").Str)
	require.Zero(t, groups.Get("1.rate_multiplier").Float())
	require.Empty(t, groups.Get("1.platform").Str)
	require.Equal(t, 0.5, groups.Get("2.rate_multiplier").Float())
	require.Equal(t, "unsupported", get(8, "gpt-image-1", 200).Get("0.reason").Str)
	keys.key.GroupID = nil
	require.Equal(t, "[]", get(8, "m", 200).Raw)
}
