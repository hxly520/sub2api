package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSmartRouteProtocolPaths(t *testing.T) {
	for _, path := range []string{"/v1/messages", "/v1beta/models/gemini-2.5-flash:generateContent", "/v1beta/models/public:streamGenerateContent"} {
		require.True(t, smartRoutePathEligible(http.MethodPost, path), path)
		require.False(t, smartRoutePathEligible(http.MethodGet, path), path)
	}
	for _, path := range []string{"/v1/messages/count_tokens", "/antigravity/v1/messages", "/antigravity/v1beta/models/m:generateContent", "/v1beta/models/m:countTokens", "/v1beta/models/m:predict", "/v1beta/models/m:generateContent:generateContent", "/v1beta/models/m/other:generateContent", "/v1beta/interactions", "/v1beta/cachedContents"} {
		require.False(t, smartRoutePathEligible(http.MethodPost, path), path)
	}
}

func TestSmartRouteProtocolTextOnly(t *testing.T) {
	const messages = "/v1/messages"
	const gemini = "/v1beta/models/m:generateContent"
	for _, tc := range []struct {
		path, body string
		eligible   bool
	}{
		{messages, `{"model":"m","messages":[{"role":"user","content":"text"}]}`, true},
		{messages, `{"model":"m","stream":true,"messages":[{"role":"user","content":[{"type":"text","text":"image_url"}]}],"tools":[{"name":"describe","input_schema":{"properties":{"image_url":{"type":"string"}}}}]}`, true},
		{messages, `{"model":"m","messages":[{"content":[{"type":"tool_result","content":[{"type":"image","source":{}}]}]}]}`, false},
		{messages, `{"model":"m","messages":[{"content":[{"type":"document"}]}]}`, false},
		{messages, `{"model":"m","messages":[{"content":"text"}],"container":"server-id"}`, false},
		{messages, `{"model":"m","messages":[{"content":"text"}],"tools":[{"type":"web_search_20250305"}]}`, false},
		{messages, `{"model":"m","messages":[{"content":"text"}],"stream":"true"}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"inlineData"}]}],"generationConfig":{"responseModalities":["TEXT"]}}`, true},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"generation_config":{"response_modalities":[1]}}`, true},
		{gemini, `{"contents":[{"parts":[{"text":"a"},{"inlineData":{}}]}]}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"system_instruction":{"parts":[{"file_data":{}}]}}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"generation_config":{"response_modalities":[1,2]}}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"generationConfig":{"responseModalities":["AUDIO"]}}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"generationConfig":{"responseModalities":["TEXT"],"responseModalities":["IMAGE"]}}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"cached_content":"cachedContents/123"}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a","thoughtSignature":"opaque"}]}]}`, false},
		{gemini, `{"contents":[{"parts":[{"text":"a"}]}],"tools":[{"codeExecution":{}}]}`, false},
		{"/v1beta/models/gemini-2.5-flash-image:generateContent", `{"contents":[{"parts":[{"text":"a"}]}]}`, false},
	} {
		model, eligible := smartRouteProtocolModel(tc.path, []byte(tc.body))
		require.Equal(t, tc.eligible, eligible, tc.body)
		if eligible {
			require.Equal(t, "m", model)
		}
	}
}

func TestSmartRouteProtocolAdmissionAndErrors(t *testing.T) {
	for _, tc := range []struct {
		path, platform string
		allowed        bool
	}{
		{"/v1/messages", service.PlatformOpenAI, false},
		{"/v1/messages", service.PlatformAnthropic, true},
		{"/v1/messages", service.PlatformDeepseek, true},
		{"/v1/messages", service.PlatformTypeSafe, false},
		{"/v1beta/models/m:generateContent", service.PlatformGemini, true},
		{"/v1beta/models/m:generateContent", service.PlatformComposite, true},
		{"/v1beta/models/m:generateContent", service.PlatformOpenAI, false},
		{"/v1beta/models/m:generateContent", service.PlatformAntigravity, false},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, tc.path, nil)
		key := &service.APIKey{Group: &service.Group{Platform: tc.platform}}
		require.Equal(t, tc.allowed, smartRouteProtocolCandidateAllowed(c, key), tc.platform)
		require.Equal(t, tc.allowed, smartRouteProtocolPrimaryAllowed(c, key), tc.platform)
		smartRouteProtocolError(c, 503, "server_error", "route_unavailable", "try later")
		require.Equal(t, 503, rec.Code)
		envelope := gjson.Parse(rec.Body.String())
		require.Equal(t, "try later", envelope.Get("error.message").Str)
		if tc.path == "/v1/messages" {
			require.Equal(t, "error", envelope.Get("type").Str)
		} else {
			require.Equal(t, int64(503), envelope.Get("error.code").Int())
			require.Equal(t, "INTERNAL", envelope.Get("error.status").Str)
		}
	}
}
