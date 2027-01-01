package handler

import (
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type routeCoverageKeys interface {
	GetByID(context.Context, int64) (*service.APIKey, error)
	GetAvailableGroups(context.Context, int64) ([]service.Group, error)
	GetUserGroupRates(context.Context, int64) (map[int64]float64, error)
}
type routeCoverageGroup struct {
	GroupID         int64   `json:"group_id"`
	Available       bool    `json:"available"`
	MatchedAccounts int     `json:"matched_accounts"`
	Reason          string  `json:"reason"`
	Platform        string  `json:"platform"`
	RateMultiplier  float64 `json:"rate_multiplier"`
}

// RouteCoverage checks the saved route, never arbitrary client-supplied group IDs.
func (h *APIKeyHandler) RouteCoverage(gateway *GatewayHandler) gin.HandlerFunc {
	return func(c *gin.Context) { serveRouteCoverage(c, h.apiKeyService, gateway.gatewayService) }
}
func serveRouteCoverage(c *gin.Context, keys routeCoverageKeys, gateway *service.GatewayService) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	model := strings.TrimSpace(c.Query("model"))
	if err != nil || id <= 0 || model == "" || len(model) > 512 || !utf8.ValidString(model) || strings.IndexFunc(model, unicode.IsControl) >= 0 {
		response.BadRequest(c, "Invalid key ID or model")
		return
	}
	ctx := c.Request.Context()
	key, err := keys.GetByID(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if key == nil || key.UserID != subject.UserID {
		response.NotFound(c, "API key not found")
		return
	}
	rows := make([]routeCoverageGroup, 0, 5)
	if key.GroupID != nil {
		groups, err := keys.GetAvailableGroups(ctx, subject.UserID)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		rates, err := keys.GetUserGroupRates(ctx, subject.UserID)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		byID := make(map[int64]*service.Group, len(groups))
		for i := range groups {
			byID[groups[i].ID] = &groups[i]
		}
		ids := append([]int64{*key.GroupID}, key.FallbackGroupIDs[:min(len(key.FallbackGroupIDs), 4)]...)
		for _, gid := range ids {
			row := routeCoverageGroup{GroupID: gid, Reason: "not_allowed"}
			if group := byID[gid]; group != nil {
				row.Platform = group.Platform
				row.RateMultiplier = group.RateMultiplier
				if rate, ok := rates[gid]; ok {
					row.RateMultiplier = rate
				}
				if !smartRouteTextModel(model) {
					row.Reason = "unsupported"
				} else {
					row.MatchedAccounts, row.Reason = gateway.SmartRouteModelCoverage(ctx, group, model)
					row.Available = row.Reason == "ok"
				}
			}
			rows = append(rows, row)
		}
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, gin.H{"model": model, "groups": rows})
}
