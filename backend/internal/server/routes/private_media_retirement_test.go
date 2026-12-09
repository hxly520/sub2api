package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPrivateMediaRetirementRoutesRemainUnregistered(t *testing.T) {
	router := newGatewayRoutesTestRouter()
	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for _, prefix := range []string{"/v1", ""} {
		for _, retired := range []string{
			"GET " + prefix + "/images/generations/:request_id",
			"GET " + prefix + "/images/edits/:request_id",
			"POST " + prefix + "/video/generations",
			"GET " + prefix + "/video/generations/:request_id",
			"GET " + prefix + "/video/generations/:request_id/content",
			"GET " + prefix + "/contents/generations/tasks/:task_id/content",
		} {
			require.False(t, registered[retired], "retired private route must not submit, poll or settle an old media task: %s", retired)
		}
		for _, supported := range []string{
			"POST " + prefix + "/images/generations",
			"POST " + prefix + "/images/edits",
			"POST " + prefix + "/images/generations/async",
			"POST " + prefix + "/images/edits/async",
			"GET " + prefix + "/images/tasks/:task_id",
			"POST " + prefix + "/videos",
			"POST " + prefix + "/videos/generations",
			"GET " + prefix + "/videos/:request_id",
			"GET " + prefix + "/videos/:request_id/content",
			"POST " + prefix + "/contents/generations/tasks",
		} {
			require.True(t, registered[supported], "official media route must remain registered: %s", supported)
		}
	}
}

func TestPrivateMediaRetirementKeepsOfficialImagePlatformGate(t *testing.T) {
	for _, platform := range []string{service.PlatformGemini, service.PlatformAnthropic, service.PlatformAntigravity} {
		for _, endpoint := range []string{"/v1/images/generations", "/v1/images/edits"} {
			t.Run(platform+endpoint, func(t *testing.T) {
				router := newGatewayRoutesTestRouter(platform)
				req := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"model":"gemini-3.1-flash-image","prompt":"test"}`))
				req.Header.Set("Content-Type", "application/json")
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, req)
				require.Equal(t, http.StatusNotFound, recorder.Code)
				require.Contains(t, recorder.Body.String(), "Images API is not supported for this platform")
			})
		}
	}
}

func TestPrivateMediaRetirementOpenAIGroupRejectsUnifiedVideoRelay(t *testing.T) {
	router := newGatewayRoutesTestRouter(service.PlatformOpenAI)
	for _, model := range []string{"minimax-h3-2k", "seedance-2.0-mini", "grok-imagine-video-1.5"} {
		req := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{"model":"`+model+`","prompt":"test"}`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusNotFound, recorder.Code)
		require.Contains(t, recorder.Body.String(), "Videos API is not supported for this platform")
	}
}
