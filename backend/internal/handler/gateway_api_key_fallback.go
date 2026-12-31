package handler

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// smartRouteHealth is deliberately process-local: it only suppresses a recently
// failed group/model for a short period. Every candidate is still revalidated
// against the live group before use, and a new request always starts at primary.
var smartRouteHealth = struct {
	sync.Mutex
	entries map[string]smartRouteHealthEntry
}{entries: make(map[string]smartRouteHealthEntry)}

type smartRouteHealthEntry struct {
	until   time.Time
	probing bool
	updated time.Time
}

const smartRouteCooldown = 10 * time.Second
const smartRouteHealthMaxEntries = 4096

const smartRouteUsageSubmittedContextKey = "__smart_route_usage_submitted"

func smartRouteKey(groupID int64, model string) string {
	return strings.Join([]string{strconv.FormatInt(groupID, 10), strings.ToLower(strings.TrimSpace(model))}, "\x00")
}

func smartRouteAllow(groupID int64, model string) bool {
	now := time.Now()
	key := smartRouteKey(groupID, model)
	smartRouteHealth.Lock()
	defer smartRouteHealth.Unlock()
	e, exists := smartRouteHealth.entries[key]
	if !exists {
		return true
	}
	return !e.probing && (e.until.IsZero() || !now.Before(e.until))
}

// smartRouteAcquire reserves a half-open probe only when this candidate is
// actually about to be invoked. Reserving during candidate enumeration leaves
// unattempted fallback groups permanently marked as probing.
func smartRouteAcquire(groupID int64, model string) bool {
	now := time.Now()
	key := smartRouteKey(groupID, model)
	smartRouteHealth.Lock()
	defer smartRouteHealth.Unlock()
	e, exists := smartRouteHealth.entries[key]
	if !exists {
		return true
	}
	if e.probing || (!e.until.IsZero() && now.Before(e.until)) {
		return false
	}
	e.probing = true
	e.updated = now
	smartRouteHealth.entries[key] = e
	return true
}

func smartRouteSuccess(groupID int64, model string) {
	key := smartRouteKey(groupID, model)
	smartRouteHealth.Lock()
	delete(smartRouteHealth.entries, key)
	smartRouteHealth.Unlock()
}

func smartRouteFailure(groupID int64, model string) {
	key := smartRouteKey(groupID, model)
	now := time.Now()
	smartRouteHealth.Lock()
	defer smartRouteHealth.Unlock()
	if _, exists := smartRouteHealth.entries[key]; !exists && len(smartRouteHealth.entries) >= smartRouteHealthMaxEntries {
		// Prefer pruning expired entries. If all entries are active, evict the
		// oldest record so arbitrary model names cannot grow the map without bound.
		for k, entry := range smartRouteHealth.entries {
			if !entry.probing && (entry.until.IsZero() || !now.Before(entry.until)) {
				delete(smartRouteHealth.entries, k)
			}
		}
		if len(smartRouteHealth.entries) >= smartRouteHealthMaxEntries {
			var oldestKey string
			var oldest time.Time
			for k, entry := range smartRouteHealth.entries {
				if oldest.IsZero() || entry.updated.Before(oldest) {
					oldestKey, oldest = k, entry.updated
				}
			}
			if oldestKey != "" {
				delete(smartRouteHealth.entries, oldestKey)
			}
		}
	}
	smartRouteHealth.entries[key] = smartRouteHealthEntry{until: now.Add(smartRouteCooldown), updated: now}
}

// smartRouteNeutral releases a half-open probe without declaring the group
// healthy or extending its cooldown. It is used for client/business errors.
func smartRouteNeutral(groupID int64, model string) {
	key := smartRouteKey(groupID, model)
	smartRouteHealth.Lock()
	if e, exists := smartRouteHealth.entries[key]; exists {
		e.probing = false
		e.updated = time.Now()
		smartRouteHealth.entries[key] = e
	}
	smartRouteHealth.Unlock()
}

func smartRouteRetryableResponse(status int, body []byte) bool {
	switch status {
	case http.StatusBadGateway, http.StatusServiceUnavailable:
		return true
	case http.StatusTooManyRequests, 529:
		// Do not fail over local/user rate-limit responses. Only capacity-style
		// upstream throttling is safe to try on the next configured group.
		lower := strings.ToLower(string(body))
		return strings.Contains(lower, "capacity") || strings.Contains(lower, "overloaded") || strings.Contains(lower, "temporarily unavailable")
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
		// Model capability is group-specific. Match only structured, known error
		// codes; ordinary request validation errors must stay on the selected group.
		code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "error.code").String()))
		typ := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "error.type").String()))
		switch code {
		case "model_not_found", "model_unavailable", "unsupported_model", "model_not_supported":
			return true
		}
		switch typ {
		case "model_not_found", "model_unavailable", "unsupported_model", "model_not_supported":
			return true
		}
	default:
		return false
	}
	return false
}

func smartRouteRequestEligible(body []byte, stream bool) bool {
	if stream || !gjson.ValidBytes(body) {
		return false
	}
	// A Responses continuation is pinned to the group that created the response.
	if gjson.GetBytes(body, "previous_response_id").Exists() {
		return false
	}
	// Media tools must never enter the text fallback loop. Keep this conservative
	// so new tool spellings cannot accidentally be replayed on another group.
	raw := strings.ToLower(string(body))
	for _, marker := range []string{"image_generation", "video_generation", "audio_generation", "image_edit", "input_image", "image_url", "image_urls", "reference_image_urls", "input_audio", "audio_url", "reference_videos", "modalities", "compaction_trigger"} {
		if strings.Contains(raw, marker) {
			return false
		}
	}
	return true
}

func smartRouteCandidateIDs(key *service.APIKey) []int64 {
	if key == nil || key.GroupID == nil || len(key.FallbackGroupIDs) == 0 {
		return nil
	}
	out := make([]int64, 0, len(key.FallbackGroupIDs)+1)
	out = append(out, *key.GroupID)
	out = append(out, key.FallbackGroupIDs...)
	return out
}

func smartRouteCloneKey(key *service.APIKey, group *service.Group) *service.APIKey {
	cp := *key
	cp.Group = group
	cp.GroupID = &group.ID
	// Avoid nested fallback routing while running an individual attempt.
	cp.FallbackGroupIDs = nil
	return &cp
}

func (h *GatewayHandler) smartRouteCandidates(ctx context.Context, key *service.APIKey, model string) []*service.APIKey {
	ids := smartRouteCandidateIDs(key)
	if len(ids) == 0 || h == nil || h.gatewayService == nil {
		return nil
	}
	out := make([]*service.APIKey, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		group, err := h.gatewayService.ResolveGroupByID(ctx, id)
		if err != nil || group == nil || !group.IsActive() || group.SubscriptionType != domain.SubscriptionTypeStandard {
			continue
		}
		if key.User == nil || !key.User.CanBindGroup(group.ID, group.IsExclusive) {
			continue
		}
		if group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(model) {
			continue
		}
		if !smartRouteAllow(id, model) {
			continue
		}
		out = append(out, smartRouteCloneKey(key, group))
	}
	return out
}

// bufferedRouteWriter prevents an unsuccessful non-streaming attempt from
// committing an error response before the next configured group is tried.
type bufferedRouteWriter struct {
	header  http.Header
	body    bytes.Buffer
	status  int
	wrote   bool
	flushed bool
}

func newBufferedRouteWriter() *bufferedRouteWriter {
	return &bufferedRouteWriter{header: make(http.Header), status: http.StatusOK}
}
func (w *bufferedRouteWriter) Header() http.Header { return w.header }
func (w *bufferedRouteWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.status = code
	w.wrote = true
}
func (w *bufferedRouteWriter) WriteHeaderNow() {
	if !w.wrote {
		w.WriteHeader(w.status)
	}
}
func (w *bufferedRouteWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeaderNow()
	}
	return w.body.Write(p)
}
func (w *bufferedRouteWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *bufferedRouteWriter) Flush()                            { w.flushed = true; w.WriteHeaderNow() }
func (w *bufferedRouteWriter) Status() int                       { return w.status }
func (w *bufferedRouteWriter) Size() int                         { return w.body.Len() }
func (w *bufferedRouteWriter) Written() bool                     { return w.wrote || w.body.Len() > 0 }
func (w *bufferedRouteWriter) Reset(http.ResponseWriter) {
	w.header = make(http.Header)
	w.body.Reset()
	w.status = http.StatusOK
	w.wrote = false
	w.flushed = false
}
func (w *bufferedRouteWriter) CloseNotify() <-chan bool { return make(chan bool) }
func (w *bufferedRouteWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, errors.New("smart route buffered writer does not support hijacking")
}
func (w *bufferedRouteWriter) ReadFrom(r io.Reader) (int64, error) {
	if !w.wrote {
		w.WriteHeaderNow()
	}
	return io.Copy(&w.body, r)
}
func (w *bufferedRouteWriter) Pusher() http.Pusher { return nil }

func copyBufferedResponse(dst gin.ResponseWriter, src *bufferedRouteWriter) {
	for k, vals := range src.header {
		dst.Header()[k] = append([]string(nil), vals...)
	}
	if src.Written() {
		dst.WriteHeader(src.status)
	}
	_, _ = dst.Write(src.body.Bytes())
}

func cloneGinKeys(keys map[string]any) map[string]any {
	if len(keys) == 0 {
		return nil
	}
	clone := make(map[string]any, len(keys))
	for key, value := range keys {
		clone[key] = value
	}
	return clone
}

func smartRoutePathEligible(method, path string) bool {
	if method != http.MethodPost {
		return false
	}
	path = strings.TrimSuffix(path, "/")
	switch path {
	case "/v1/chat/completions", "/chat/completions", "/v1/responses", "/responses":
		return true
	default:
		// In particular, do not replay /responses/* subpaths (compact, input
		// tokens, or future stateful operations) or Codex-direct routes.
		return false
	}
}

func smartRouteAttemptSucceeded(status int, written bool) bool {
	return written && status >= http.StatusOK && status < http.StatusBadRequest
}

func (h *GatewayHandler) smartRouteInvoke(c *gin.Context, key *service.APIKey, body []byte, model string, invoke func()) {
	candidates := h.smartRouteCandidates(c.Request.Context(), key, model)
	h.smartRouteInvokeCandidates(c, key, candidates, body, model, invoke)
}

// smartRouteInvokeCandidates contains the side-effecting dispatch seam so
// candidate ordering, request isolation, and exactly-once response behavior can
// be verified without constructing a live gateway repository.
func (h *GatewayHandler) smartRouteInvokeCandidates(c *gin.Context, key *service.APIKey, candidates []*service.APIKey, body []byte, model string, invoke func()) {
	if len(candidates) == 0 {
		// Do not silently bypass a cooling/probing primary by invoking the
		// original API-key group after the candidate filter excluded it.
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"type":    "server_error",
			"message": "No configured route is currently available; retry shortly",
		}})
		return
	}
	originalRequest := c.Request
	realWriter := c.Writer
	baseKeys := cloneGinKeys(c.Keys)
	baseErrors := append(c.Errors[:0:0], c.Errors...)
	originalBody := append([]byte(nil), body...)
	var probeGroupID int64
	probeActive := false
	defer func() {
		if probeActive {
			smartRouteNeutral(probeGroupID, model)
		}
		// Restore the caller's request, auth snapshot, error list and writer even
		// if a native/generic handler panics or returns through an unusual branch.
		c.Request = originalRequest
		c.Writer = realWriter
		c.Keys = cloneGinKeys(baseKeys)
		c.Errors = append(baseErrors[:0:0], baseErrors...)
	}()

	baseRequest := originalRequest.Clone(originalRequest.Context())
	var lastBuffered *bufferedRouteWriter
	attempted := false
	for _, candidate := range candidates {
		if candidate.GroupID == nil || !smartRouteAcquire(*candidate.GroupID, model) {
			continue
		}
		attempted = true
		probeGroupID = *candidate.GroupID
		probeActive = true
		c.Keys = cloneGinKeys(baseKeys)
		c.Errors = nil
		c.Set(string(middleware2.ContextKeyAPIKey), candidate)
		c.Set(smartRouteUsageSubmittedContextKey, false)

		// Start every attempt with the selected candidate group in both request
		// context and API-key context. Token pricing freezes ctxkey.Group, so
		// retaining the authentication-time primary group here would price a
		// fallback response with the wrong multiplier/policies.
		candidateCtx := baseRequest.Context()
		if candidate.Group != nil {
			candidateCtx = context.WithValue(candidateCtx, ctxkey.Group, candidate.Group)
		}
		if candidate.User != nil {
			candidateCtx = service.WithHeaderOverrideRequestScope(candidateCtx, candidate.User.ID, candidate.ID, candidate.GroupID)
		}
		request := baseRequest.Clone(candidateCtx)
		request.Body = io.NopCloser(bytes.NewReader(originalBody))
		c.Request = request

		bw := newBufferedRouteWriter()
		c.Writer = bw
		invoke()
		lastBuffered = bw
		usageSubmitted, _ := c.Get(smartRouteUsageSubmittedContextKey)
		retryableFailure := !bw.flushed && originalRequest.Context().Err() == nil && smartRouteRetryableResponse(bw.status, bw.body.Bytes())
		if retryableFailure {
			smartRouteFailure(*candidate.GroupID, model)
			probeActive = false
			if usageSubmitted != true && originalRequest.Context().Err() == nil {
				continue
			}
			// Never replay once any usage record was submitted; still retain the
			// failure health signal for the next independent request.
			copyBufferedResponse(realWriter, bw)
			return
		}
		if smartRouteAttemptSucceeded(bw.status, bw.Written()) {
			smartRouteSuccess(*candidate.GroupID, model)
		} else {
			smartRouteNeutral(*candidate.GroupID, model)
		}
		probeActive = false
		copyBufferedResponse(realWriter, bw)
		return
	}

	if lastBuffered != nil {
		// All remaining candidates may be cooling/probing concurrently. Return the
		// last actual upstream failure instead of bypassing health state and
		// issuing a second untracked request to the primary.
		copyBufferedResponse(realWriter, lastBuffered)
		return
	}
	if !attempted {
		c.Writer = realWriter
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"type":    "server_error",
			"message": "No configured route is currently available; retry shortly",
		}})
	}
}

// WithAPIKeySmartRouting wraps a protocol dispatcher so each candidate group
// can be dispatched through its native OpenAI or generic handler. This keeps
// the smart-route decision above platform dispatch and therefore also covers
// OpenAI-family groups without changing their official handler implementation.
func (h *GatewayHandler) WithAPIKeySmartRouting(c *gin.Context, invoke func()) {
	key, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || key == nil || len(key.FallbackGroupIDs) == 0 || c == nil || c.Request == nil || c.Request.URL == nil || !smartRoutePathEligible(c.Request.Method, c.Request.URL.Path) {
		invoke()
		return
	}
	body, err := readLenientJSONRequestBodyWithPrealloc(c.Request, h.cfg)
	if err != nil {
		invoke()
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	model := gjson.GetBytes(body, "model").String()
	if strings.TrimSpace(model) == "" {
		invoke()
		return
	}
	stream, validStream := parseOpenAICompatibleStream(body)
	if !validStream {
		invoke()
		return
	}
	if !smartRouteRequestEligible(body, stream) {
		invoke()
		return
	}
	h.smartRouteInvoke(c, key, body, model, invoke)
}

// ChatCompletionsWithSmartRouting is the generic-platform route entry point.
func (h *GatewayHandler) ChatCompletionsWithSmartRouting(c *gin.Context) {
	h.WithAPIKeySmartRouting(c, func() { h.ChatCompletions(c) })
}

// ResponsesWithSmartRouting is the generic-platform route entry point for the
// ordinary text Responses API; media/stateful requests remain single-group.
func (h *GatewayHandler) ResponsesWithSmartRouting(c *gin.Context) {
	h.WithAPIKeySmartRouting(c, func() { h.Responses(c) })
}
