package handler

import (
	"strings"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	smartRouteMessagesPath = "/v1/messages"
	smartRouteGeminiPrefix = "/v1beta/models/"
)

// Only the canonical model:action form has the same model in the allowlist,
// composite resolver and native Gemini handler. Keep all other actions native.
func smartRouteGeminiModel(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, smartRouteGeminiPrefix)
	if !ok {
		return "", false
	}
	model, action, ok := strings.Cut(rest, ":")
	return model, ok && (action == "generateContent" || action == "streamGenerateContent") &&
		model == strings.TrimSpace(model) && service.IsSafeGeminiModelPathSegment(model)
}

func smartRouteProtocolPathEligible(path string) bool {
	if path == smartRouteMessagesPath {
		return true
	}
	_, ok := smartRouteGeminiModel(path)
	return ok
}

func smartRouteProtocolPrimaryAllowed(c *gin.Context, key *service.APIKey) bool {
	// A denied primary must receive its native error, even when cooling down.
	return !middleware.HasForcePlatform(c) && smartRouteProtocolCandidateAllowed(c, key)
}

func smartRouteProtocolCandidateAllowed(c *gin.Context, key *service.APIKey) bool {
	path := strings.TrimSuffix(c.Request.URL.Path, "/")
	if !smartRouteProtocolPathEligible(path) {
		return true
	}
	if key == nil || key.Group == nil {
		return false
	}
	p := key.Group.Platform
	// Composite decisions are made after each selection, never from the previous
	// attempt's resolved platform. Native handlers enforce their target gates.
	if p == service.PlatformComposite || p == service.PlatformGemini {
		return true
	}
	if path != smartRouteMessagesPath {
		return false
	}
	switch p {
	case service.PlatformAnthropic, service.PlatformAntigravity, service.PlatformGrok:
		return true
	case service.PlatformOpenAI:
		return key.Group.AllowMessagesDispatch
	default:
		return service.IsMultiProtocolAPIKeyProvider(p)
	}
}

func smartRouteProtocolError(c *gin.Context, status int, errType, code, message string) {
	path := strings.TrimSuffix(c.Request.URL.Path, "/")
	if strings.HasPrefix(path, smartRouteGeminiPrefix) {
		googleErrorWithType(c, status, errType, code, message)
		return
	}
	detail := gin.H{"type": errType, "message": message}
	if code != "" {
		detail["code"] = code
	}
	envelope := gin.H{"error": detail}
	if path == smartRouteMessagesPath {
		envelope["type"] = "error"
	}
	c.JSON(status, envelope)
}

func (h *GatewayHandler) readSmartRouteBody(c *gin.Context) ([]byte, error) {
	if strings.HasPrefix(c.Request.URL.Path, smartRouteGeminiPrefix) {
		return pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	}
	return readLenientJSONRequestBodyWithPrealloc(c.Request, h.cfg)
}

func (h *GatewayHandler) withSmartRouteProtocol(c *gin.Context, key *service.APIKey, body []byte, invoke func()) bool {
	path := strings.TrimSuffix(c.Request.URL.Path, "/")
	if !smartRouteProtocolPathEligible(path) {
		return false
	}
	model, ok := smartRouteProtocolModel(path, body)
	if !ok || strings.TrimSpace(c.GetHeader("X-Codex-Turn-State")) != "" {
		invoke() // media, state, malformed requests: exactly the original handler
		return true
	}
	h.smartRouteInvokeCandidates(c, h.smartRouteCandidates(c.Request.Context(), key, model, 0, path), body, model, false, invoke)
	return true
}

func smartRouteProtocolModel(path string, body []byte) (string, bool) {
	if !gjson.ValidBytes(body) {
		return "", false
	}
	root := gjson.ParseBytes(body)
	if path == smartRouteMessagesPath {
		model := root.Get("model")
		_, validStream := parseOpenAICompatibleStream(body)
		return model.Str, validStream && model.Type == gjson.String && smartRouteTextModel(model.Str) && smartRouteMessagesText(root)
	}
	model, ok := smartRouteGeminiModel(path)
	return model, ok && smartRouteTextModel(model) && smartRouteGeminiText(root)
}

// Inspect only protocol containers. Never descend into schemas, tool arguments
// or text. Iterate every occurrence so duplicate fields cannot hide media.
func smartRouteAll(value gjson.Result, check func(string, gjson.Result) bool) bool {
	valid := true
	value.ForEach(func(k, v gjson.Result) bool { valid = check(k.Str, v); return valid })
	return valid
}

func smartRouteTextList(list gjson.Result, check func(gjson.Result) bool) bool {
	seen := false
	return list.IsArray() && smartRouteAll(list, func(_ string, v gjson.Result) bool { seen = true; return check(v) }) && seen
}

func smartRouteMessagesText(root gjson.Result) bool {
	model := root.Get("model").Str
	return root.IsObject() && root.Get("messages").Exists() && smartRouteAll(root, func(key string, v gjson.Result) bool {
		switch key {
		case "messages":
			return smartRouteTextList(v, func(message gjson.Result) bool {
				return message.IsObject() && message.Get("content").Exists() && smartRouteAll(message, func(k string, content gjson.Result) bool {
					return k == "role" || (k == "content" && smartRouteMessageContent(content, true))
				})
			})
		case "system":
			return smartRouteMessageContent(v, false)
		case "tools":
			return v.IsArray() && smartRouteAll(v, func(_ string, tool gjson.Result) bool {
				return tool.IsObject() && tool.Get("input_schema").IsObject() && smartRouteAll(tool, func(k string, field gjson.Result) bool {
					switch k {
					case "type":
						return field.Str == "custom"
					case "name":
						return smartRouteTextModel(field.Str)
					}
					return true
				})
			})
		case "model":
			return v.Type == gjson.String && v.Str == model
		case "stream":
			return v.Type == gjson.True || v.Type == gjson.False
		case "metadata", "max_tokens", "temperature", "top_p", "top_k", "stop_sequences", "thinking", "output_config", "tool_choice", "service_tier", "cache_control", "speed":
			return true
		default:
			return false // server tools, containers, context management or new protocols
		}
	})
}

func smartRouteMessageContent(value gjson.Result, tools bool) bool {
	if value.Type == gjson.String {
		return true
	}
	return smartRouteTextList(value, func(block gjson.Result) bool {
		kind := block.Get("type").Str
		switch kind {
		case "text":
			if block.Get("text").Type != gjson.String {
				return false
			}
		case "tool_use", "tool_result":
			if !tools {
				return false
			}
		default:
			return false
		}
		return smartRouteAll(block, func(k string, v gjson.Result) bool {
			switch k {
			case "type":
				return kind == v.Str
			case "content":
				return kind == "tool_result" && smartRouteMessageContent(v, false)
			case "source", "image_url", "audio", "video":
				return false
			}
			return true
		})
	})
}

func smartRouteGeminiText(root gjson.Result) bool {
	return root.IsObject() && root.Get("contents").Exists() && smartRouteAll(root, func(key string, v gjson.Result) bool {
		switch key {
		case "contents":
			return smartRouteTextList(v, smartRouteGeminiContent)
		case "systemInstruction", "system_instruction":
			return smartRouteGeminiContent(v)
		case "generationConfig", "generation_config":
			return v.IsObject() && smartRouteAll(v, func(k string, field gjson.Result) bool {
				switch k {
				case "responseModalities", "response_modalities":
					return smartRouteTextList(field, func(m gjson.Result) bool { return m.Str == "TEXT" || (m.Type == gjson.Number && m.Num == 1) })
				case "responseMimeType", "response_mime_type":
					return field.Str == "application/json" || strings.HasPrefix(field.Str, "text/")
				case "imageConfig", "image_config", "speechConfig", "speech_config", "audioTimestamp", "audio_timestamp", "responseFormat", "response_format", "mediaResolution", "media_resolution":
					return false
				}
				return true
			})
		case "safetySettings", "safety_settings", "labels":
			return true
		default:
			return false // including cachedContent, executable tools and media
		}
	})
}

func smartRouteGeminiContent(content gjson.Result) bool {
	return content.IsObject() && content.Get("parts").Exists() && smartRouteAll(content, func(k string, v gjson.Result) bool {
		if k == "role" {
			return true
		}
		return k == "parts" && smartRouteTextList(v, func(part gjson.Result) bool {
			return part.IsObject() && part.Get("text").Type == gjson.String && smartRouteAll(part, func(key string, _ gjson.Result) bool { return key == "text" })
		})
	})
}
