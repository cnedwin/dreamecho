package httptransport

import (
	community "dreamecho.local/core/internal/community/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const CommunityPrefix = "/api/dreamecho/v1/community/v1/"

type CommunityHandlerConfig struct {
	Enabled    bool
	Admission  *AdmissionBudget
	Authorizer Authorizer
	Service    *community.Service
}
type CommunityHandler struct{ config CommunityHandlerConfig }

func NewCommunityHandler(c CommunityHandlerConfig) (*CommunityHandler, error) {
	if c.Enabled && (c.Admission == nil || c.Authorizer == nil || c.Service == nil) {
		return nil, community.ErrUnavailable
	}
	return &CommunityHandler{c}, nil
}
func communityProblem(w http.ResponseWriter, e error) {
	status, code := 503, "DREAMECHO_SERVICE_UNAVAILABLE"
	switch {
	case errors.Is(e, identity.ErrUnauthorized):
		status, code = 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"
	case errors.Is(e, identity.ErrForbidden):
		status, code = 403, "DREAMECHO_IDENTITY_FORBIDDEN"
	case errors.Is(e, community.ErrInvalid):
		status, code = 400, "DREAMECHO_REQUEST_INVALID"
	case errors.Is(e, community.ErrConflict):
		status, code = 409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT"
	case errors.Is(e, community.ErrNotFound):
		status, code = 404, "DREAMECHO_RESOURCE_NOT_FOUND"
	case errors.Is(e, community.ErrUnknown):
		status, code = 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:dreamecho:problem:" + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(code, "DREAMECHO_"), "_", "-")), "title": http.StatusText(status), "status": status, "errorCode": code, "requestId": w.Header().Get("X-DreamEcho-Request-Id"), "retryable": false, "details": map[string]any{}})
}
func communityQuery(values url.Values, view string) (community.Query, error) {
	q := community.Query{SchemaVersion: "1", View: view, Filter: "all", Limit: 32}
	for name, v := range values {
		if len(v) != 1 {
			return q, community.ErrInvalid
		}
		switch name {
		case "limit":
			limit, e := strconv.ParseUint(v[0], 10, 64)
			if e != nil || limit < 1 || limit > 64 {
				return q, community.ErrInvalid
			}
			q.Limit = limit
		case "cursor":
			q.Cursor = &v[0]
		case "filter":
			if view != "feed" {
				return q, community.ErrInvalid
			}
			q.Filter = v[0]
		case "parentId":
			if view != "feed" {
				return q, community.ErrInvalid
			}
			q.ParentID = &v[0]
		default:
			return q, community.ErrInvalid
		}
	}
	return q, nil
}
func (h *CommunityHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || !h.config.Enabled {
		communityProblem(w, community.ErrUnavailable)
		return
	}
	release, ok := h.config.Admission.enter()
	if !ok {
		retailError(w, 429, "DREAMECHO_REQUEST_RATE_LIMITED")
		return
	}
	defer release()
	releaseBody, ok := h.config.Admission.reserveBody(r.ContentLength, 16384)
	if !ok {
		retailError(w, 429, "DREAMECHO_REQUEST_RATE_LIMITED")
		return
	}
	defer releaseBody()
	if r.URL.RawPath != "" || !strings.HasPrefix(r.URL.Path, CommunityPrefix) {
		communityProblem(w, community.ErrInvalid)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, CommunityPrefix), "/")
	role := "PLAYER"
	if len(parts) > 0 && parts[0] == "moderation" {
		role = "OPERATOR"
	}
	subject, e := authenticateHTTPBearer(h.config.Authorizer, r, role)
	if e != nil {
		communityProblem(w, e)
		return
	}
	a := community.Actor{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region, Role: role, SessionEpoch: subject.SessionEpoch, AuthorizationVersion: subject.AuthorizationVersion, SubjectUntil: subject.ExpiresAt}
	if !a.Valid() {
		communityProblem(w, community.ErrUnavailable)
		return
	}
	ctx := operations.WithSubject(r.Context(), subject, role)
	var result community.Result
	if r.Method == http.MethodPost && ((role == "PLAYER" && len(parts) == 2 && parts[0] == "player" && parts[1] == "commands") || (role == "OPERATOR" && len(parts) == 2 && parts[1] == "commands")) {
		if r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || r.Body == nil {
			communityProblem(w, community.ErrInvalid)
			return
		}
		key, unique := singleHeader(r.Header, "Idempotency-Key")
		if !unique || !community.ValidKey(key) {
			communityProblem(w, community.ErrInvalid)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		var command community.Command
		var fields map[string]json.RawMessage
		if err != nil || len(raw) > 16384 || community.ClosedJSON(raw, &command) != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 13 || !command.Valid(role) {
			communityProblem(w, community.ErrInvalid)
			return
		}
		result, e = h.config.Service.Execute(ctx, a, key, command)
	} else if r.Method == http.MethodGet && r.ContentLength == 0 {
		if len(parts) == 3 && ((role == "PLAYER" && parts[0] == "player") || (role == "OPERATOR" && parts[0] == "moderation")) && parts[1] == "originals" {
			if r.URL.RawQuery != "" {
				e = community.ErrInvalid
			} else {
				result, e = h.config.Service.Original(ctx, a, parts[2])
			}
		} else {
			view := ""
			switch {
			case role == "PLAYER" && len(parts) == 1 && parts[0] == "feed":
				view = "feed"
			case role == "PLAYER" && len(parts) == 1 && parts[0] == "own":
				view = "own"
			case role == "PLAYER" && len(parts) == 2 && parts[0] == "items":
				view = "detail"
			case role == "PLAYER" && len(parts) == 2 && parts[0] == "profiles":
				view = "profile"
			case role == "OPERATOR" && len(parts) == 2 && parts[1] == "pending":
				view = "moderation_pending"
			case role == "OPERATOR" && len(parts) == 2 && parts[1] == "reports":
				view = "moderation_reports"
			case role == "OPERATOR" && len(parts) == 3 && parts[1] == "items":
				view = "moderation_detail"
			default:
				e = community.ErrNotFound
			}
			if e == nil {
				var q community.Query
				q, e = communityQuery(r.URL.Query(), view)
				if view == "detail" {
					q.ItemID = &parts[1]
				}
				if view == "profile" {
					q.TargetPrincipalID = &parts[1]
				}
				if view == "moderation_detail" {
					q.ItemID = &parts[2]
				}
				if e == nil {
					result, e = h.config.Service.Read(ctx, a, q)
				}
			}
		}
	} else {
		e = community.ErrNotFound
	}
	if e != nil {
		communityProblem(w, e)
		return
	}
	raw, e := community.Canonical(result)
	if e != nil || len(raw) > 786432 || !result.Lease.ExpiresAt.After(time.Now()) {
		communityProblem(w, community.ErrUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
