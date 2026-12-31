package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSmartRouteRequestEligibility(t *testing.T) {
	require.True(t, smartRouteRequestEligible([]byte(`{"model":"m","messages":[]}`), false))
	require.False(t, smartRouteRequestEligible([]byte(`{"model":"m","stream":true}`), true))
	require.False(t, smartRouteRequestEligible([]byte(`{"model":"m","previous_response_id":"r"}`), false))
	require.False(t, smartRouteRequestEligible([]byte(`{"model":"m","tools":[{"type":"image_generation"}]}`), false))
}

func TestSmartRouteRetryableStatus(t *testing.T) {
	require.True(t, smartRouteRetryableResponse(429, []byte(`capacity`)))
	require.True(t, smartRouteRetryableResponse(502, nil))
	require.True(t, smartRouteRetryableResponse(404, []byte(`{"error":{"code":"model_not_found"}}`)))
	require.True(t, smartRouteRetryableResponse(422, []byte(`{"error":{"type":"unsupported_model"}}`)))
	require.False(t, smartRouteRetryableResponse(400, []byte(`{"error":{"code":"invalid_request_error","message":"bad temperature"}}`)))
	require.False(t, smartRouteRetryableResponse(404, []byte(`{"error":{"message":"model not found"}}`)))
	require.False(t, smartRouteRetryableResponse(400, nil))
	require.False(t, smartRouteRetryableResponse(504, nil))
	require.False(t, smartRouteRetryableResponse(429, []byte(`rate limit exceeded`)))
	require.False(t, smartRouteRetryableResponse(524, nil))
	require.False(t, smartRouteRetryableResponse(500, nil))
}

func TestSmartRouteHealthModelIsolationAndCooldown(t *testing.T) {
	resetSmartRouteHealthForTest()

	require.True(t, smartRouteAllow(10, "model-a"))
	smartRouteFailure(10, "model-a")
	require.False(t, smartRouteAllow(10, "model-a"))
	require.True(t, smartRouteAllow(10, "model-b"))
	smartRouteSuccess(10, "model-b")

	smartRouteHealth.Lock()
	smartRouteHealth.entries[smartRouteKey(10, "model-a")] = smartRouteHealthEntry{until: time.Now().Add(-time.Second), updated: time.Now()}
	smartRouteHealth.Unlock()
	require.True(t, smartRouteAllow(10, "model-a"))
	// Health enumeration is read-only; only the request about to invoke owns
	// the single half-open probe.
	require.True(t, smartRouteAcquire(10, "model-a"))
	require.False(t, smartRouteAcquire(10, "model-a"))
	smartRouteNeutral(10, "model-a")
	require.True(t, smartRouteAcquire(10, "model-a"))
}

func TestSmartRoutePathEligibility(t *testing.T) {
	for _, path := range []string{"/v1/chat/completions", "/chat/completions", "/v1/responses", "/responses", "/v1/responses/"} {
		require.True(t, smartRoutePathEligible(http.MethodPost, path), path)
	}
	for _, path := range []string{"/v1/responses/compact", "/v1/responses/input_tokens", "/backend-api/codex/responses", "/v1/images/generations", "/v1/embeddings"} {
		require.False(t, smartRoutePathEligible(http.MethodPost, path), path)
	}
	require.False(t, smartRoutePathEligible(http.MethodGet, "/v1/responses"))
}

func TestSmartRouteCandidateSwitchRestoresRequestAndWritesOneResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"m"}`))
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	primaryID, fallbackID := int64(10), int64(20)
	user := &service.User{ID: 7}
	primaryGroup := &service.Group{ID: primaryID}
	fallbackGroup := &service.Group{ID: fallbackID}
	primary := &service.APIKey{ID: 101, User: user, Group: primaryGroup, GroupID: &primaryID}
	fallback := &service.APIKey{ID: 101, User: user, Group: fallbackGroup, GroupID: &fallbackID}
	baseKey := &service.APIKey{ID: 101, User: user, Group: primaryGroup, GroupID: &primaryID}
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.Group, primaryGroup))
	c.Set(string(middleware2.ContextKeyAPIKey), baseKey)
	originalRequest := c.Request
	var calls []int64
	var bodies [][]byte

	(&GatewayHandler{}).smartRouteInvokeCandidates(c, baseKey, []*service.APIKey{primary, fallback}, []byte(`{"model":"m"}`), "m", func() {
		key, ok := middleware2.GetAPIKeyFromContext(c)
		require.True(t, ok)
		calls = append(calls, *key.GroupID)
		attemptGroup, ok := c.Request.Context().Value(ctxkey.Group).(*service.Group)
		require.True(t, ok)
		require.Equal(t, *key.GroupID, attemptGroup.ID)
		attemptBody, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		bodies = append(bodies, attemptBody)
		if *key.GroupID == primaryID {
			c.Writer.Header().Set("X-Per-Attempt", "discard-me")
			c.Writer.WriteHeader(http.StatusBadGateway)
			_, _ = c.Writer.Write([]byte(`{"error":{"message":"temporary"}}`))
			return
		}
		c.Writer.Header().Set("X-Selected", "fallback")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(`{"ok":true}`))
	})

	require.Equal(t, []int64{primaryID, fallbackID}, calls)
	require.Equal(t, [][]byte{[]byte(`{"model":"m"}`), []byte(`{"model":"m"}`)}, bodies)
	require.Same(t, originalRequest, c.Request)
	require.Same(t, baseKey, mustAPIKeyFromContext(t, c))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, `{"ok":true}`, recorder.Body.String())
	require.Equal(t, "fallback", recorder.Header().Get("X-Selected"))
	require.Empty(t, recorder.Header().Get("X-Per-Attempt"))
}

func TestSmartRouteDoesNotRetryAfterUsageSubmitted(t *testing.T) {
	resetSmartRouteHealthForTest()
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{"model":"m"}`)))
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	primaryID, fallbackID := int64(31), int64(32)
	baseKey := &service.APIKey{GroupID: &primaryID}
	c.Set(string(middleware2.ContextKeyAPIKey), baseKey)
	var calls int

	(&GatewayHandler{}).smartRouteInvokeCandidates(c, baseKey, []*service.APIKey{{GroupID: &primaryID}, {GroupID: &fallbackID}}, []byte(`{"model":"m"}`), "m", func() {
		calls++
		c.Set(smartRouteUsageSubmittedContextKey, true)
		c.Writer.WriteHeader(http.StatusBadGateway)
		_, _ = c.Writer.Write([]byte(`{"error":{"message":"after usage"}}`))
	})

	require.Equal(t, 1, calls)
	require.Equal(t, http.StatusBadGateway, recorder.Code)
	require.Contains(t, recorder.Body.String(), "after usage")
	require.False(t, smartRouteAllow(primaryID, "m"), "the failed group should cool even when billing safety prevents replay")
}

func TestSmartRouteDoesNotRetryAfterFlush(t *testing.T) {
	resetSmartRouteHealthForTest()
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"m"}`))
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	primaryID, fallbackID := int64(41), int64(42)
	baseKey := &service.APIKey{GroupID: &primaryID}
	c.Set(string(middleware2.ContextKeyAPIKey), baseKey)
	var calls int

	(&GatewayHandler{}).smartRouteInvokeCandidates(c, baseKey, []*service.APIKey{{GroupID: &primaryID}, {GroupID: &fallbackID}}, []byte(`{"model":"m"}`), "m", func() {
		calls++
		c.Writer.WriteHeader(http.StatusBadGateway)
		c.Writer.Flush()
		_, _ = c.Writer.Write([]byte(`partial`))
	})

	require.Equal(t, 1, calls)
	require.Equal(t, http.StatusBadGateway, recorder.Code)
	require.Equal(t, "partial", recorder.Body.String())
}

func resetSmartRouteHealthForTest() {
	smartRouteHealth.Lock()
	smartRouteHealth.entries = make(map[string]smartRouteHealthEntry)
	smartRouteHealth.Unlock()
}

func mustAPIKeyFromContext(t *testing.T, c *gin.Context) *service.APIKey {
	t.Helper()
	key, ok := middleware2.GetAPIKeyFromContext(c)
	require.True(t, ok)
	return key
}
