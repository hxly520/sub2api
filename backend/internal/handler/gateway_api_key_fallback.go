package handler

import (
	"bytes"
	"context"
	"errors"
	"iter"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// smartRouteHealth is deliberately process-local: it only suppresses a recently
// failed group/model for a short period. Reuse the authenticated primary group
// snapshot and validate each fallback against the live group before use.
var smartRouteHealth = struct {
	sync.Mutex
	entries map[string]smartRouteHealthEntry
}{entries: make(map[string]smartRouteHealthEntry)}

type smartRouteHealthEntry struct {
	until    time.Time
	probing  bool
	updated  time.Time
	cooldown time.Duration
}

const smartRouteCooldown = 10 * time.Second
const smartRouteHealthMaxEntries = 4096

const smartRouteUsageSubmittedContextKey = "__smart_route_usage_submitted"
const smartRouteUnresolvedKey = "__smart_route_unresolved"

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
func smartRouteAcquire(groupID int64, model string, probe *bool) bool {
	ok, _ := smartRouteTryAcquire(groupID, model, probe)
	return ok
}

// An in-flight probe is not another outage. Its result will decide recovery;
// other requests must not extend a group's cooldown while that probe runs.
func smartRouteTryAcquire(groupID int64, model string, probe *bool) (ok, busy bool) {
	*probe = false
	now := time.Now()
	key := smartRouteKey(groupID, model)
	smartRouteHealth.Lock()
	defer smartRouteHealth.Unlock()
	e, exists := smartRouteHealth.entries[key]
	if !exists {
		return true, false
	}
	if e.probing || (!e.until.IsZero() && now.Before(e.until)) {
		return false, e.probing
	}
	*probe = true
	e.probing = true
	e.updated = now
	smartRouteHealth.entries[key] = e
	return true, false
}

func smartRouteSuccess(groupID int64, model string) {
	key := smartRouteKey(groupID, model)
	smartRouteHealth.Lock()
	delete(smartRouteHealth.entries, key)
	smartRouteHealth.Unlock()
}

func smartRouteFailure(groupID int64, model string) {
	smartRouteFailureWithDelay(groupID, model, 0)
}

func smartRouteFailureWithDelay(groupID int64, model string, retryAfter time.Duration) {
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
	// Back off only when a half-open probe failed, not on a burst of
	// concurrent in-flight attempts returning the same error.
	cooldown := smartRouteCooldown
	if prev, ok := smartRouteHealth.entries[key]; ok {
		if now.Before(prev.until) {
			if now.Add(retryAfter).After(prev.until) {
				prev.until = now.Add(retryAfter)
				smartRouteHealth.entries[key] = prev
			}
			return
		}
		if prev.probing {
			cooldown = min(6*smartRouteCooldown, max(smartRouteCooldown, 2*prev.cooldown))
		}
	}
	smartRouteHealth.entries[key] = smartRouteHealthEntry{until: now.Add(max(cooldown, retryAfter)), updated: now, cooldown: cooldown}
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

// Match protocol fields, never example code or prose in a long prompt.
func smartRouteHasMedia(value gjson.Result, depth int) bool {
	if depth > 24 {
		return true
	}
	found := false
	value.ForEach(func(k, v gjson.Result) bool {
		switch strings.ToLower(k.Str) {
		case "parameters", "input_schema", "schema":
			// User-defined tool/structured output properties do not carry media.
			return true
		case "modalities":
			modalities := v.Array()
			found = !v.IsArray() || len(modalities) != 1 || modalities[0].Str != "text"
		case "image_url", "image_urls", "reference_image_urls", "audio_url", "input_audio", "input_image", "reference_videos", "video_url", "video_read", "audio", "compaction_trigger":
			found = true
		case "type", "name":
			if v.Type == gjson.String {
				switch strings.ToLower(v.Str) {
				case "compaction_trigger", "image_generation", "image_edit", "image_url", "image", "input_image", "output_image", "video_generation", "video_read", "video_url", "input_video", "audio_generation", "input_audio", "audio_url":
					found = true
				}
			}
		}
		if !found && (v.IsObject() || v.IsArray()) {
			found = smartRouteHasMedia(v, depth+1)
		}
		return !found
	})
	return found
}

func smartRouteRequestEligible(body []byte) bool {
	if !gjson.ValidBytes(body) {
		return false
	}
	model := gjson.GetBytes(body, "model")
	if model.Type != gjson.String || !smartRouteTextModel(model.Str) || service.IsExplicitImageGenerationIntentValidated("/v1/responses", model.Str, body) {
		return false
	}
	if gjson.GetBytes(body, "conversation").Type != gjson.Null || gjson.GetBytes(body, "background").Bool() {
		return false
	}
	return !smartRouteHasMedia(gjson.ParseBytes(body), 0)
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

// Query candidates on demand. A healthy primary needs no fallback lookups.
func (h *GatewayHandler) smartRouteCandidates(ctx context.Context, key *service.APIKey, model string, ownerID int64, path string) iter.Seq[*service.APIKey] {
	return func(yield func(*service.APIKey) bool) {
		if h == nil || h.gatewayService == nil || key == nil || key.User == nil {
			return
		}
		seen := make(map[int64]bool)
		for i, id := range smartRouteCandidateIDs(key) {
			if i > 4 || ctx.Err() != nil {
				return
			}
			if id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			if ownerID != 0 && id != ownerID {
				continue
			}
			if i != 0 && ownerID == 0 && !smartRouteAllow(id, smartRouteHealthModel(path, model)) {
				continue
			}
			group, err := h.gatewayService.ResolveGroupByID(ctx, id)
			if err != nil || group == nil || group.ID != id || !group.IsActive() || group.SubscriptionType != domain.SubscriptionTypeStandard || !key.User.CanBindGroup(group.ID, group.IsExclusive) {
				if i == 0 {
					return
				}
				continue
			}
			if group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(model) {
				if i == 0 {
					return
				}
				continue
			}
			if !yield(smartRouteCloneKey(key, group)) {
				return
			}
		}
	}
}

// Buffer only small error responses. Success (including SSE), explicit flushes
// and oversized errors commit synchronously, preserving native backpressure.
const smartRouteErrorLimit = 32 << 10

type smartRouteWriter struct {
	gin.ResponseWriter
	header    http.Header
	status    int
	body      bytes.Buffer
	committed bool
	onOutput  func()
}

func newSmartRouteWriter(dst gin.ResponseWriter) *smartRouteWriter {
	return &smartRouteWriter{ResponseWriter: dst, header: dst.Header().Clone(), status: http.StatusOK}
}
func (w *smartRouteWriter) Header() http.Header {
	if w.committed {
		return w.ResponseWriter.Header()
	}
	return w.header
}
func (w *smartRouteWriter) WriteHeader(status int) {
	if !w.Written() && status > 0 {
		w.status = status
	}
}
func (w *smartRouteWriter) Status() int   { return w.status }
func (w *smartRouteWriter) Written() bool { return w.committed || w.body.Len() != 0 }
func (w *smartRouteWriter) Size() int {
	if w.committed {
		return w.ResponseWriter.Size()
	}
	if w.body.Len() == 0 {
		return -1
	}
	return w.body.Len()
}
func (w *smartRouteWriter) commit() error {
	if w.committed {
		return nil
	}
	w.committed = true
	dst := w.ResponseWriter.Header()
	clear(dst)
	for k, v := range w.header {
		dst[k] = v
	}
	w.ResponseWriter.WriteHeader(w.status)
	w.ResponseWriter.WriteHeaderNow()
	if w.body.Len() != 0 {
		_, err := w.body.WriteTo(w.ResponseWriter)
		return err
	}
	return nil
}
func (w *smartRouteWriter) WriteHeaderNow() { _ = w.commit() }
func (w *smartRouteWriter) Write(p []byte) (int, error) {
	if !w.committed && w.status >= 400 && len(p) <= smartRouteErrorLimit-w.body.Len() {
		return w.body.Write(p)
	}
	if err := w.commit(); err != nil {
		return 0, err
	}
	n, err := w.ResponseWriter.Write(p)
	if w.onOutput != nil && n > 0 && err == nil {
		w.confirmOutput(string(p[:min(n, 512)]))
	}
	return n, err
}
func (w *smartRouteWriter) WriteString(s string) (int, error) {
	if !w.committed && w.status >= 400 && len(s) <= smartRouteErrorLimit-w.body.Len() {
		return w.body.WriteString(s)
	}
	if err := w.commit(); err != nil {
		return 0, err
	}
	n, err := w.ResponseWriter.WriteString(s)
	if w.onOutput != nil && n > 0 && err == nil {
		w.confirmOutput(s[:min(n, 512)])
	}
	return n, err
}

// A long-lived half-open stream is already serving the cheaper group. Do
// not keep other requests on a fallback until the whole stream finishes.
func (w *smartRouteWriter) confirmOutput(chunk string) {
	if w.status != http.StatusOK || !strings.Contains(chunk, "data:") {
		return
	}
	if strings.Contains(chunk, "\"choices\"") || strings.Contains(chunk, "response.output_text.delta") || strings.Contains(chunk, "response.function_call_arguments.delta") ||
		strings.Contains(chunk, "content_block_delta") || strings.Contains(chunk, "\"candidates\"") {
		w.onOutput()
		w.onOutput = nil
	}
}
func (w *smartRouteWriter) Flush()                      { w.WriteHeaderNow(); w.ResponseWriter.Flush() }
func (w *smartRouteWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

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
		return smartRouteProtocolPathEligible(path)
	}
}

func smartRouteAttemptSucceeded(status int, written bool) bool {
	return written && status >= http.StatusOK && status < http.StatusBadRequest
}

// RejectUnresolvedSmartRouteModel terminates just this candidate. Aborting
// the entire Gin request would also discard any later authorized groups.
func RejectUnresolvedSmartRouteModel(c *gin.Context, message string) bool {
	if _, ok := c.Writer.(*smartRouteWriter); !ok {
		return false
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
	c.Set(smartRouteUnresolvedKey, true)
	smartRouteProtocolError(c, http.StatusBadRequest, "invalid_request_error", "model_not_found", message)
	return true
}

// APIKeySmartRouteEnabled also tells the router to resolve a composite
// platform only after selecting this request's group and public model.
func APIKeySmartRouteEnabled(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil || !smartRoutePathEligible(c.Request.Method, c.Request.URL.Path) {
		return false
	}
	key, ok := middleware2.GetAPIKeyFromContext(c)
	return ok && key != nil && key.GroupID != nil && key.Group != nil && key.Group.ID == *key.GroupID &&
		key.Group.SubscriptionType == domain.SubscriptionTypeStandard && key.Group.IsActive() &&
		key.User != nil && key.User.CanBindGroup(*key.GroupID, key.Group.IsExclusive) && len(key.FallbackGroupIDs) > 0 && len(key.FallbackGroupIDs) <= 4 && smartRouteProtocolPrimaryAllowed(c, key)
}

func (h *GatewayHandler) smartRouteInvokeCandidates(c *gin.Context, candidates iter.Seq[*service.APIKey], body []byte, model string, pinned bool, invoke func()) {
	originalRequest, realWriter := c.Request, c.Writer
	baseKeys := cloneGinKeys(c.Keys)
	baseErrors := append(c.Errors[:0:0], c.Errors...)
	baseCtx := service.WithSmartRouteRPM(originalRequest.Context())
	model = smartRouteHealthModel(originalRequest.URL.Path, model)
	session := &smartRouteSession{modelKey: model, pinned: pinned, stateless: !pinned && smartRouteIsPlainGeneration(body), attempted: make(map[int64]struct{})}
	if key, ok := middleware2.GetAPIKeyFromContext(c); ok && key != nil && key.GroupID != nil {
		session.primaryID = *key.GroupID
	}
	defer session.releaseProbe()
	var probeID int64
	var isProbe bool
	var last *smartRouteWriter
	defer func() {
		if probeID != 0 && isProbe {
			smartRouteNeutral(probeID, model)
		}
		c.Request, c.Writer = originalRequest, realWriter
		// Keep final Ops diagnostics but never leak a substituted credential.
		if last != nil {
			c.Set(string(middleware2.ContextKeyAPIKey), baseKeys[string(middleware2.ContextKeyAPIKey)])
			c.Errors = append(baseErrors, c.Errors...)
		}
	}()
	for candidate := range candidates {
		if baseCtx.Err() != nil || c.IsAborted() || realWriter.Written() {
			return
		}
		if candidate == nil || candidate.GroupID == nil || !smartRouteProtocolCandidateAllowed(c, candidate) {
			continue
		}
		id := *candidate.GroupID
		if !session.hasBudget() {
			break
		}
		if !pinned {
			if !smartRouteAcquire(id, model, &isProbe) {
				continue
			}
			probeID = id
		}
		c.Keys, c.Errors = cloneGinKeys(baseKeys), nil
		c.Set(string(middleware2.ContextKeyAPIKey), candidate)
		session.current = candidate
		session.skippedCooling, session.probeBusy = false, false
		session.exhausted, session.poolLimited, session.selectionBlocked = false, false, false
		c.Set(smartRouteSessionKey, session)
		c.Set(smartRouteUsageSubmittedContextKey, false)
		candidateCtx := service.WithoutCompositeRouteContext(baseCtx)
		if candidate.Group != nil {
			candidateCtx = context.WithValue(candidateCtx, ctxkey.Group, candidate.Group)
		}
		if candidate.User != nil {
			candidateCtx = service.WithHeaderOverrideRequestScope(candidateCtx, candidate.User.ID, candidate.ID, candidate.GroupID)
		}
		req := originalRequest.Clone(candidateCtx)
		req.Body = pkghttputil.NewPrereadBody(body)
		last = newSmartRouteWriter(realWriter)
		if isProbe {
			last.onOutput = func() {
				session.confirmAccount()
				smartRouteSuccess(id, model)
				isProbe = false
			}
		}
		c.Request, c.Writer = req, last
		invoke()
		if !last.Written() && last.status == http.StatusOK && baseCtx.Err() == nil {
			smartRouteProtocolError(c, http.StatusBadGateway, "upstream_error", "", "Upstream returned no response")
		}
		if session.pinned {
			last.WriteHeaderNow()
			return
		}
		_, streamFailed := service.GetOpsStreamError(c)
		maySwitch := !session.policyDenied && !last.committed && !realWriter.Written() && !c.IsAborted() && baseCtx.Err() == nil &&
			!c.GetBool(cyberPolicyRecordedKey) && service.GetOpsCyberPolicy(c) == nil && service.GetOpsOpenAISafety(c) == nil &&
			smartRouteCanReplay(c, last.status, last.body.Bytes())
		switch {
		case !session.policyDenied && !session.probeBusy && (smartRouteGuard(c) == nil || session.exhausted) && smartRouteShouldCool(c, last.status, last.body.Bytes()):
			var retryAfter time.Duration
			if session.poolLimited {
				if seconds, err := strconv.Atoi(last.Header().Get("Retry-After")); err == nil && seconds > 0 {
					retryAfter = time.Duration(min(seconds, 86400)) * time.Second
				}
			}
			smartRouteFailureWithDelay(id, model, retryAfter)
		case isProbe && !streamFailed && baseCtx.Err() == nil && smartRouteAttemptSucceeded(last.status, last.Written()):
			smartRouteSuccess(id, model)
		case isProbe:
			smartRouteNeutral(id, model)
		}
		probeID = 0
		session.releaseProbe()
		switch {
		case !session.hasBudget() && last.status >= 400:
			session.groupDecision(c, "budget_exhausted", last.status)
		case maySwitch:
			session.groupDecision(c, "try_next_group", last.status)
		case last.status >= 400 || streamFailed:
			session.groupDecision(c, "stopped", last.status)
		case session.attempts > 1 || !session.firstFailure.IsZero():
			session.groupDecision(c, "served", last.status)
		}
		if !maySwitch {
			break
		}
	}
	if last != nil {
		last.WriteHeaderNow()
	} else if baseCtx.Err() == nil && !realWriter.Written() {
		c.Header("Retry-After", "1")
		smartRouteProtocolError(c, http.StatusServiceUnavailable, "server_error", "", "No configured route is currently available; retry shortly")
	}
}

// Use the native tenant-scoped response-owner store, not a client-supplied
// group ID. A continuation is dispatched once, even during owner cooldown.
func (h *GatewayHandler) smartRouteOwner(ctx context.Context, key *service.APIKey, responseID string) (int64, error) {
	for _, id := range smartRouteCandidateIDs(key) {
		if id <= 0 {
			continue
		}
		owned, err := h.openAIGatewayService.ValidateOpenAIHTTPResponseOwner(ctx, id, responseID, key.UserID, key.ID)
		if errors.Is(err, service.ErrStickySessionNotFound) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if owned {
			return id, nil
		}
	}
	return 0, nil
}

func (h *GatewayHandler) WithAPIKeySmartRouting(c *gin.Context, invoke func()) {
	if !APIKeySmartRouteEnabled(c) || c.Writer.Written() {
		invoke()
		return
	}
	key, _ := middleware2.GetAPIKeyFromContext(c)
	body, err := h.readSmartRouteBody(c)
	if err != nil {
		const component = "gateway.smart_route"
		if !middleware2.RejectRequestBodyReadError(c, component, err) {
			middleware2.AbortWithRequestBodyReadFailure(c, component, err)
		}
		return
	}
	c.Request.Body = pkghttputil.NewPrereadBody(body)
	if h.withSmartRouteProtocol(c, key, body, invoke) {
		return
	}
	if _, valid := parseOpenAICompatibleStream(body); !valid || !smartRouteRequestEligible(body) {
		invoke()
		return
	}
	ctx := c.Request.Context()
	model := gjson.GetBytes(body, "model").String()
	var ownerID int64
	if prev := gjson.GetBytes(body, "previous_response_id"); prev.Exists() && prev.Type != gjson.Null {
		if prev.Type != gjson.String || strings.TrimSpace(prev.Str) == "" || !strings.HasSuffix(strings.TrimSuffix(c.Request.URL.Path, "/"), "/responses") {
			invoke()
			return
		}
		ownerID, err = h.smartRouteOwner(ctx, key, prev.Str)
		if err != nil {
			smartRouteProtocolError(c, http.StatusServiceUnavailable, "server_error", "", "Unable to verify response ownership; retry shortly")
			return
		}
		if ownerID == 0 {
			// Other native protocols (e.g. Gemini) manage their own state.
			// Preserve normal primary validation and never retry a continuation.
			invoke()
			return
		}
	}
	if ownerID == 0 && strings.TrimSpace(c.GetHeader("X-Codex-Turn-State")) != "" {
		invoke()
		return
	}
	h.smartRouteInvokeCandidates(c, h.smartRouteCandidates(ctx, key, model, ownerID, c.Request.URL.Path), body, model, ownerID != 0, invoke)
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
