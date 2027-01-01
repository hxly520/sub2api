package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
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
	for _, body := range []string{
		`{"model":"m","modalities":["text"]}`,
		`{"model":"m","conversation":null}`,
		`{"model":"m","tools":[{"type":"function","parameters":{"properties":{"image_url":{"type":"string"}}}}]}`,
		`{"model":"m","messages":[]}`,
		`{"model":"m","stream":true}`,
		`{"model":"m","input":"write code for image_url or image_generation"}`,
	} {
		require.True(t, smartRouteRequestEligible([]byte(body)), body)
	}
	for _, body := range []string{
		`{"model":"m","tools":[{"type":"image_generation"}]}`,
		`{"model":"gpt-image-1"}`,
		`{"model":"m","input":[{"content":[{"type":"input_image","image_url":"..."}]}]}`,
		`{"model":"m","messages":[{"content":[{"type":"input_audio"}]}]}`,
		`{"model":"m","tools":[{"type":"video_generation"}]}`,
		`{"model":"m","conversation":"state"}`,
		`{"model":"m","background":true}`,
		`{"model":"m","stream":true,"input":[{"type":"compaction_trigger"}]}`,
	} {
		require.False(t, smartRouteRequestEligible([]byte(body)), body)
	}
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
	var probe bool
	require.True(t, smartRouteAcquire(10, "model-a", &probe))
	require.True(t, probe)
	require.False(t, smartRouteAcquire(10, "model-a", &probe))
	smartRouteNeutral(10, "model-a")
	require.True(t, smartRouteAcquire(10, "model-a", &probe))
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

	(&GatewayHandler{}).smartRouteInvokeCandidates(c, slices.Values([]*service.APIKey{primary, fallback}), []byte(`{"model":"m"}`), "m", false, func() {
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
			markOpsRoutingCapacityLimited(c)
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

	(&GatewayHandler{}).smartRouteInvokeCandidates(c, slices.Values([]*service.APIKey{{GroupID: &primaryID}, {GroupID: &fallbackID}}), []byte(`{"model":"m"}`), "m", false, func() {
		calls++
		markOpsRoutingCapacityLimited(c)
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

	(&GatewayHandler{}).smartRouteInvokeCandidates(c, slices.Values([]*service.APIKey{{GroupID: &primaryID}, {GroupID: &fallbackID}}), []byte(`{"model":"m"}`), "m", false, func() {
		calls++
		c.Writer.WriteHeader(http.StatusBadGateway)
		markOpsRoutingCapacityLimited(c)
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

func expireSmartRouteCooldown(t *testing.T, id int64, model string) time.Duration {
	t.Helper()
	smartRouteHealth.Lock()
	defer smartRouteHealth.Unlock()
	k := smartRouteKey(id, model)
	e, ok := smartRouteHealth.entries[k]
	require.True(t, ok)
	require.False(t, e.probing)
	e.until = time.Now().Add(-time.Second)
	smartRouteHealth.entries[k] = e
	return e.cooldown
}

func TestSmartRouteOneHalfOpenProbeAndBackoff(t *testing.T) {
	resetSmartRouteHealthForTest()
	t.Cleanup(resetSmartRouteHealthForTest)
	const id, model = 61, "m"
	for _, seconds := range []int{10, 20, 40, 60, 60} {
		smartRouteFailure(id, model)
		smartRouteFailure(id, model) // another in-flight error must not double the delay
		require.False(t, smartRouteAllow(id, model))
		require.Equal(t, time.Duration(seconds)*time.Second, expireSmartRouteCooldown(t, id, model))
		ch := make(chan bool, 32)
		for range cap(ch) {
			go func() { var probe bool; ok := smartRouteAcquire(id, model, &probe); ch <- ok && probe }()
		}
		var probes int
		for range cap(ch) {
			if <-ch {
				probes++
			}
		}
		require.Equal(t, 1, probes)
		require.False(t, smartRouteAllow(id, model))
	}
	smartRouteSuccess(id, model)
	require.True(t, smartRouteAllow(id, model))
}

func TestSmartRouteOrderedRecoveryDuringLongStream(t *testing.T) {
	resetSmartRouteHealthForTest()
	t.Cleanup(resetSmartRouteHealthForTest)
	const model = "m"
	a, b, d := int64(71), int64(72), int64(73)
	candidates := []*service.APIKey{{GroupID: &a}, {GroupID: &b}, {GroupID: &d}}
	run := func(failed ...int64) []int64 {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Set(string(middleware2.ContextKeyAPIKey), candidates[0])
		var calls []int64
		(&GatewayHandler{}).smartRouteInvokeCandidates(c, slices.Values(candidates), nil, model, false, func() {
			id := *mustAPIKeyFromContext(t, c).GroupID
			calls = append(calls, id)
			if slices.Contains(failed, id) {
				smartRouteFailure(-id, model)
				markOpsRoutingCapacityLimited(c)
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "no accounts"})
				return
			}
			require.True(t, smartRouteAcquireAccount(c, id))
			c.Writer.Flush()
			const chunk = `data: {"type":"response.output_text.delta","delta":"hello"}` + "\n\n"
			_, err := c.Writer.WriteString(chunk)
			require.NoError(t, err)
			require.Equal(t, chunk, rec.Body.String(), "first delta must be visible before invoke returns")
			require.True(t, smartRouteAllow(id, model), "other requests need not wait for this stream to end")
			require.True(t, smartRouteAllow(-id, model), "the recovered account must be selectable before EOF")
		})
		require.Equal(t, http.StatusOK, rec.Code)
		return calls
	}
	require.Equal(t, []int64{a, b, d}, run(a, b))
	require.Equal(t, []int64{d}, run())
	expireSmartRouteCooldown(t, b, model)
	expireSmartRouteCooldown(t, -b, model)
	require.Equal(t, []int64{b}, run())
	expireSmartRouteCooldown(t, a, model)
	expireSmartRouteCooldown(t, -a, model)
	require.Equal(t, []int64{a}, run())
	require.Equal(t, []int64{a}, run())
}

func TestSmartRouteWriterBoundedErrors(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	w := newSmartRouteWriter(c.Writer)
	w.WriteHeader(http.StatusBadGateway)
	data := strings.Repeat("x", smartRouteErrorLimit)
	_, err := w.WriteString(data)
	require.NoError(t, err)
	require.Zero(t, rec.Body.Len())
	require.False(t, w.committed)
	_, err = w.Write([]byte("!"))
	require.NoError(t, err)
	require.True(t, w.committed)
	require.Equal(t, data+"!", rec.Body.String())
	require.Equal(t, http.StatusBadGateway, rec.Code)
}
