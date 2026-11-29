package httptransport

import (
	"encoding/json"
	"net/http"
	"strings"

	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/platform/wire"
)

const ProviderBuiltinVoicePrefix = "/api/dreamecho/v1/provider-voices/"

type ProviderBuiltinVoiceHandler struct {
	service    *asset.ProviderBuiltinVoiceService
	authorizer Authorizer
	validator  *wire.Validator
}

func NewProviderBuiltinVoiceHandler(service *asset.ProviderBuiltinVoiceService, authorizer Authorizer, schema []byte) (*ProviderBuiltinVoiceHandler, error) {
	v, e := wire.NewValidator(schema)
	if e != nil || authorizer == nil {
		return nil, asset.ErrInvalid
	}
	return &ProviderBuiltinVoiceHandler{service, authorizer, v}, nil
}

type builtinVoiceRoute struct{ Role, Request, Response string }

var builtinVoiceRoutes = map[string]builtinVoiceRoute{
	"reviewer-register": {"OPERATOR", "ReviewerRegistrationRequest", "ReviewerReceipt"}, "reviewer-original": {"OPERATOR", "OriginalRequest", "ReviewerReceipt"},
	"reviewers": {"AUTHOR", "ListRequest", "ReviewerList"}, "submit": {"AUTHOR", "SubmissionRequest", "Command"},
	"submissions": {"AUTHOR", "ListRequest", "SubmissionList"}, "review-queue": {"OPERATOR", "ListRequest", "SubmissionList"},
	"review-read": {"OPERATOR", "SourceRequest", "ReviewRecord"}, "review-backends": {"OPERATOR", "ListRequest", "ReviewBackendList"},
	"review": {"OPERATOR", "ReviewRequest", "Command"}, "author-original": {"AUTHOR", "OriginalRequest", "Command"}, "review-original": {"OPERATOR", "OriginalRequest", "Command"},
	"author-lifecycle": {"AUTHOR", "LifecycleRequest", "Command"}, "operator-lifecycle": {"OPERATOR", "LifecycleRequest", "Command"},
	"author-physical-status": {"AUTHOR", "SourceRequest", "PhysicalStatus"}, "operator-physical-status": {"OPERATOR", "SourceRequest", "PhysicalStatus"},
	"catalog": {"PLAYER", "CatalogRequest", "CatalogList"}, "select": {"PLAYER", "SelectRequest", "Binding"}, "select-original": {"PLAYER", "OriginalRequest", "Binding"},
}

func (h *ProviderBuiltinVoiceHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || h.service == nil {
		mediaProblem(w, 503, "disabled")
		return
	}
	if r.Method != http.MethodPost || r.URL.RawPath != "" || r.URL.RawQuery != "" || !strings.HasPrefix(r.URL.Path, ProviderBuiltinVoicePrefix) {
		mediaProblem(w, 400, "invalid_request")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, ProviderBuiltinVoicePrefix)
	route, ok := builtinVoiceRoutes[path]
	if !ok {
		mediaProblem(w, 404, "unavailable")
		return
	}
	sub, e := authenticateHTTPBearer(h.authorizer, r, route.Role)
	if e != nil {
		mediaError(w, e)
		return
	}
	decode := func(q any) bool {
		if mediaDecodeContract(r, 65536, q, h.validator, "ProviderBuiltinVoice"+route.Request+"V1") != nil {
			mediaProblem(w, 400, "invalid_request")
			return false
		}
		return true
	}
	var out any
	switch path {
	case "reviewer-register":
		var q asset.ProviderBuiltinVoiceReviewerRegistration
		if !decode(&q) {
			return
		}
		out, e = h.service.RegisterReviewer(r.Context(), sub, q)
	case "reviewer-original":
		var q asset.ProviderBuiltinVoiceCommandQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.InspectReviewer(r.Context(), sub, q)
	case "submit":
		var q asset.ProviderBuiltinVoiceSubmission
		if !decode(&q) {
			return
		}
		out, e = h.service.Submit(r.Context(), sub, q)
	case "review":
		var q asset.ProviderBuiltinVoiceReview
		if !decode(&q) {
			return
		}
		out, e = h.service.Review(r.Context(), sub, q)
	case "author-original", "review-original":
		var q asset.ProviderBuiltinVoiceCommandQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.Inspect(r.Context(), sub, route.Role, q)
	case "author-lifecycle", "operator-lifecycle":
		var q asset.ProviderBuiltinVoiceLifecycle
		if !decode(&q) {
			return
		}
		out, e = h.service.Change(r.Context(), sub, route.Role, q)
	case "review-read", "author-physical-status", "operator-physical-status":
		var q struct {
			SchemaVersion string `json:"schemaVersion"`
			Owner         string `json:"licenseOwnerPrincipalId"`
			SubmissionID  string `json:"submissionId"`
		}
		if !decode(&q) {
			return
		}
		if path == "review-read" {
			out, e = h.service.ReadReview(r.Context(), sub, q.Owner, q.SubmissionID)
		} else {
			out, e = h.service.PhysicalStatus(r.Context(), sub, route.Role, q.Owner, q.SubmissionID)
		}
	case "catalog":
		var q struct {
			SchemaVersion string                        `json:"schemaVersion"`
			Source        asset.ProviderBuiltinVoiceCue `json:"source"`
		}
		if !decode(&q) {
			return
		}
		out, e = h.service.Catalog(r.Context(), sub, q.Source)
	case "select":
		var q asset.ProviderBuiltinVoiceSelection
		if !decode(&q) {
			return
		}
		out, e = h.service.Bind(r.Context(), sub, q)
	case "select-original":
		var q asset.ProviderBuiltinVoiceCommandQuery
		if !decode(&q) {
			return
		}
		out, e = h.service.InspectBinding(r.Context(), sub, q)
	default:
		var q struct {
			SchemaVersion string `json:"schemaVersion"`
		}
		if !decode(&q) {
			return
		}
		switch path {
		case "reviewers":
			out, e = h.service.Reviewers(r.Context(), sub)
		case "submissions", "review-queue":
			out, e = h.service.ListSubmissions(r.Context(), sub, path == "review-queue")
		case "review-backends":
			out, e = h.service.ReviewBackends(r.Context(), sub)
		}
	}
	if e != nil {
		mediaError(w, e)
		return
	}
	b, e := json.Marshal(out)
	if e != nil || h.validator.Validate("#/$defs/ProviderBuiltinVoice"+route.Response+"V1", b) != nil {
		mediaProblem(w, 503, "unavailable")
		return
	}
	mediaJSON(w, 200, out)
}
