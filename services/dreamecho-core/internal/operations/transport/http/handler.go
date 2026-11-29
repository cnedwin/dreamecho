// Package httptransport admits only the frozen machine-readable HTTP contract.
package httptransport

import (
	"context"
	"crypto/rand"
	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Authorizer interface {
	Authenticate(context.Context, string, string) (identity.Subject, error)
}

var canonicalPublicVersionPath = regexp.MustCompile(`^/api/dreamecho/v[1-9][0-9]*/[^/]+`)

type Config struct {
	Metrics                    *operations.RuntimeMetrics
	Admission                  *AdmissionBudget
	SchemaJSON, OpenAPIJSON    []byte
	Authorizer                 Authorizer
	Application                operations.PublicApplication
	MaxBodyBytes               int64
	WorldSourceArchivesEnabled bool
	StreamOptions              StreamOptions
}
type parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required"`
	Schema   struct {
		Ref string `json:"$ref"`
	} `json:"schema"`
}
type operation struct {
	ID           string      `json:"operationId"`
	RequiredRole string      `json:"x-dreamecho-required-role"`
	Parameters   []parameter `json:"parameters"`
	RequestBody  *struct {
		Required bool        `json:"required"`
		Content  bodyContent `json:"content"`
	} `json:"requestBody"`
	Responses map[string]struct {
		Content bodyContent `json:"content"`
	} `json:"responses"`
}
type route struct {
	method, path string
	segments     []string
	operation    operation
	role         string
}
type Handler struct {
	metrics                    *operations.RuntimeMetrics
	admission                  *AdmissionBudget
	validator                  *wire.Validator
	authorizer                 Authorizer
	application                operations.PublicApplication
	routes                     []route
	maxBody                    int64
	worldSourceArchivesEnabled bool
	streamOptions              StreamOptions
	streamSlots                chan struct{}
	streamMu                   sync.Mutex
	streamOwners               map[string]int
}

func New(c Config) (*Handler, error) {
	if c.Authorizer == nil || c.Application == nil {
		return nil, errors.New("identity and application boundaries are required")
	}
	v, e := wire.NewValidator(c.SchemaJSON)
	if e != nil {
		return nil, e
	}
	if _, e = wire.CanonicalHash(c.OpenAPIJSON); e != nil {
		return nil, e
	}
	var api struct {
		Version string                          `json:"openapi"`
		Paths   map[string]map[string]operation `json:"paths"`
	}
	if json.Unmarshal(c.OpenAPIJSON, &api) != nil || !strings.HasPrefix(api.Version, "3.1.") || len(api.Paths) == 0 {
		return nil, errors.New("canonical public OpenAPI 3.1 is required")
	}
	h := &Handler{validator: v, authorizer: c.Authorizer, application: c.Application, maxBody: c.MaxBodyBytes, worldSourceArchivesEnabled: c.WorldSourceArchivesEnabled}
	h.admission = c.Admission
	h.metrics = c.Metrics
	if h.admission == nil {
		h.admission, e = NewAdmissionBudget(AdmissionBudgetConfig{})
		if e != nil {
			return nil, e
		}
	}
	h.streamOptions, e = boundedStreamOptions(c.StreamOptions)
	if e != nil {
		return nil, e
	}
	h.streamSlots = make(chan struct{}, h.streamOptions.GlobalConnections)
	h.streamOwners = map[string]int{}
	if h.maxBody == 0 {
		h.maxBody = 1048576
	}
	if h.maxBody < 1 || h.maxBody > 1048576 {
		return nil, errors.New("HTTP body budget must be within 1 MiB")
	}
	for path, methods := range api.Paths {
		for method, op := range methods {
			if op.ID == "" || !canonicalPublicVersionPath.MatchString(path) {
				return nil, errors.New("invalid canonical public operation")
			}
			role := op.RequiredRole
			if role != "PLAYER" && role != "AUTHOR" && role != "OPERATOR" {
				return nil, errors.New("every public operation requires one supported canonical role")
			}
			if h.metrics != nil {
				if e = h.metrics.Register(op.ID, role); e != nil {
					return nil, e
				}
			}
			h.routes = append(h.routes, route{strings.ToUpper(method), path, strings.Split(strings.TrimPrefix(path, "/"), "/"), op, role})
		}
	}
	sort.Slice(h.routes, func(i, j int) bool { return h.routes[i].path < h.routes[j].path })
	return h, nil
}
func schemaRef(ref string) string {
	if n := strings.Index(ref, "#/$defs/"); n >= 0 {
		return ref[n:]
	}
	return ""
}
func (h *Handler) validateString(ref, value string) bool {
	raw, _ := json.Marshal(value)
	return h.validator.Validate(schemaRef(ref), raw) == nil
}
func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("request entropy unavailable")
	}
	return "de_request_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(b[:])
}
func (h *Handler) problem(w http.ResponseWriter, id string, status int, code string, retry bool, detail ...map[string]any) {
	details := map[string]any{}
	if len(detail) == 1 && detail[0] != nil {
		details = detail[0]
	}
	raw, _ := json.Marshal(map[string]any{"type": "urn:dreamecho:problem:" + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(code, "DREAMECHO_"), "_", "-")), "title": http.StatusText(status), "status": status, "errorCode": code, "requestId": id, "retryable": retry, "details": details})
	if h.validator.Validate("#/$defs/ProblemDetails", raw) != nil {
		status = 503
		raw = []byte(`{"type":"urn:dreamecho:problem:service-unavailable","title":"Service Unavailable","status":503,"errorCode":"DREAMECHO_SERVICE_UNAVAILABLE","requestId":"` + id + `","retryable":false,"details":{}}`)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
func (h *Handler) authenticationProblem(w http.ResponseWriter, id string, err error) {
	if errors.Is(err, identity.ErrForbidden) {
		h.problem(w, id, 403, "DREAMECHO_IDENTITY_FORBIDDEN", false)
		return
	}
	if errors.Is(err, identity.ErrUnauthorized) {
		h.problem(w, id, 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED", false)
		return
	}
	h.problem(w, id, 503, "DREAMECHO_SERVICE_UNAVAILABLE", true)
}
func match(r route, path string) (map[string]string, bool) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) != len(r.segments) {
		return nil, false
	}
	out := map[string]string{}
	for n, part := range r.segments {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			out[part[1:len(part)-1]] = parts[n]
		} else if part != parts[n] {
			return nil, false
		}
	}
	return out, true
}
func singleHeader(headers http.Header, name string) (string, bool) {
	vs := headers.Values(name)
	if len(vs) > 1 {
		return "", false
	}
	if len(vs) == 0 {
		return "", true
	}
	return vs[0], true
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w, observation := newMetricObservation(w, h.metrics)
	defer observation.finish()
	id := newRequestID()
	w.Header().Set("X-DreamEcho-Request-Id", id)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	defer func() {
		if recover() != nil {
			h.problem(w, id, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
		}
	}()
	releaseRequest, admitted := h.admission.enter()
	if !admitted {
		w.Header().Set("Retry-After", "1")
		h.problem(w, id, 429, "DREAMECHO_REQUEST_RATE_LIMITED", true)
		return
	}
	defer releaseRequest()
	if supplied, ok := singleHeader(r.Header, "X-DreamEcho-Request-Id"); !ok || (supplied != "" && !h.validateString("#/$defs/RequestId", supplied)) {
		h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
		return
	} else if supplied != "" {
		id = supplied
		w.Header().Set("X-DreamEcho-Request-Id", id)
	}
	if r.URL.RawPath != "" {
		h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
		return
	}
	var chosen *route
	var params map[string]string
	for n := range h.routes {
		candidate := &h.routes[n]
		if candidate.method != r.Method {
			continue
		}
		if p, ok := match(*candidate, r.URL.Path); ok {
			chosen = candidate
			params = p
			break
		}
	}
	if chosen == nil {
		h.problem(w, id, 404, "DREAMECHO_RESOURCE_NOT_FOUND", false)
		return
	}
	authorization, _ := singleHeader(r.Header, "Authorization")
	subject, err := authenticateHTTPBearer(h.authorizer, r, chosen.role)
	if err != nil {
		h.authenticationProblem(w, id, err)
		return
	}
	if observation != nil {
		observation.tenant = subject.TenantID
		observation.region = subject.Region
		observation.operation = chosen.operation.ID
		observation.role = chosen.role
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
		return
	}
	queryAllowed := map[string]bool{}
	for _, p := range chosen.operation.Parameters {
		var value string
		var valid bool = true
		supplied := false
		switch p.In {
		case "path":
			value = params[p.Name]
		case "header":
			value, valid = singleHeader(r.Header, p.Name)
			supplied = len(r.Header.Values(p.Name)) != 0
		case "query":
			queryAllowed[p.Name] = true
			vs := query[p.Name]
			if len(vs) > 1 {
				valid = false
			} else if len(vs) == 1 {
				value = vs[0]
				supplied = true
			}
		default:
			valid = false
		}
		if !valid || (p.Required && value == "") {
			status := 400
			code := "DREAMECHO_REQUEST_INVALID"
			if valid && p.In == "header" && p.Required && value == "" {
				status = 428
				code = "DREAMECHO_OPERATION_PRECONDITION_REQUIRED"
			}
			h.problem(w, id, status, code, false)
			return
		}
		if value != "" || supplied {
			if p.Name == "limit" && p.In == "query" {
				n, e := strconv.ParseUint(value, 10, 16)
				raw := []byte(strconv.FormatUint(n, 10))
				valid = e == nil && strconv.FormatUint(n, 10) == value && h.validator.Validate(schemaRef(p.Schema.Ref), raw) == nil
			} else {
				valid = h.validateString(p.Schema.Ref, value)
			}
			if !valid {
				h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
				return
			}
			params[p.Name] = value
		}
	}
	for key := range query {
		if !queryAllowed[key] {
			h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
			return
		}
	}
	if value, ok := params["traceparent"]; ok {
		w.Header().Set("traceparent", value)
	}
	if r.Header.Get("Content-Encoding") != "" {
		h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
		return
	}
	bodyLimit := h.maxBody
	if h.worldSourceArchivesEnabled && (chosen.operation.ID == "createContentPackage" || chosen.operation.ID == "updateContentDraft") {
		bodyLimit = 10 * 1048576
	}
	if limit, ok := performanceGenerationBodyLimit(chosen.operation.ID); ok && bodyLimit > limit {
		bodyLimit = limit
	}
	if limit, ok := performanceQuoteBodyLimit(chosen.operation.ID); ok && bodyLimit > limit {
		bodyLimit = limit
	}
	if limit, ok := performanceAccountBodyLimit(chosen.operation.ID); ok && bodyLimit > limit {
		bodyLimit = limit
	}
	if performancePolicyOperation(chosen.operation.ID) && bodyLimit > 270336 {
		bodyLimit = 270336
	}
	if privatePlaytestOperation(chosen.operation.ID) && bodyLimit > 16384 {
		bodyLimit = 16384
	}
	releaseBody, admittedBody := h.admission.reserveBody(r.ContentLength, bodyLimit)
	if !admittedBody {
		w.Header().Set("Retry-After", "1")
		h.problem(w, id, 429, "DREAMECHO_REQUEST_RATE_LIMITED", true)
		return
	}
	defer releaseBody()
	body, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit+1))
	if err != nil || int64(len(body)) > bodyLimit {
		if _, ok := performanceQuoteBodyLimit(chosen.operation.ID); err == nil && ok {
			h.problem(w, id, 422, "DREAMECHO_PERFORMANCE_QUOTE_INVALID", false)
			return
		}
		if _, ok := performanceAccountBodyLimit(chosen.operation.ID); err == nil && ok {
			h.problem(w, id, 422, "DREAMECHO_PERFORMANCE_ACCOUNT_INVALID", false)
			return
		}
		if err == nil && performancePolicyOperation(chosen.operation.ID) {
			h.problem(w, id, 422, "DREAMECHO_PERFORMANCE_POLICY_INVALID", false)
			return
		}
		if err == nil && (chosen.operation.ID == "createContentPackage" || chosen.operation.ID == "updateContentDraft") && len(body) > 1048576 {
			h.problem(w, id, 422, "DREAMECHO_CONTENT_DRAFT_INVALID", false, map[string]any{"reason": "request_too_large", "limitBytes": 1048576})
			return
		}
		h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
		return
	}
	if chosen.operation.RequestBody != nil {
		media, options, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		valid := e == nil && media == "application/json"
		for key, val := range options {
			if key != "charset" || !strings.EqualFold(val, "utf-8") {
				valid = false
			}
		}
		declaration, exists := chosen.operation.RequestBody.Content["application/json"]
		if _, quoteOp := performanceQuoteBodyLimit(chosen.operation.ID); valid && exists && len(body) > 0 && quoteOp {
			if _, rawErr := wire.CanonicalHash(body); rawErr != nil {
				h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
				return
			}
			if h.validateBodySchema(declaration.Schema, body) != nil {
				h.problem(w, id, 422, "DREAMECHO_PERFORMANCE_QUOTE_INVALID", false)
				return
			}
		}
		if _, accountOp := performanceAccountBodyLimit(chosen.operation.ID); valid && exists && len(body) > 0 && accountOp {
			if _, rawErr := wire.CanonicalHash(body); rawErr != nil {
				h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
				return
			}
			if h.validateBodySchema(declaration.Schema, body) != nil {
				h.problem(w, id, 422, "DREAMECHO_PERFORMANCE_ACCOUNT_INVALID", false)
				return
			}
		}
		if valid && exists && len(body) > 0 && performancePolicyOperation(chosen.operation.ID) {
			if _, rawErr := wire.CanonicalHash(body); rawErr != nil {
				h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
				return
			}
			if h.validateBodySchema(declaration.Schema, body) != nil {
				h.problem(w, id, 422, "DREAMECHO_PERFORMANCE_POLICY_INVALID", false)
				return
			}
		}
		if !valid || !exists || len(body) == 0 || h.validateBodySchema(declaration.Schema, body) != nil {
			h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
			return
		}
	} else if len(body) != 0 {
		h.problem(w, id, 400, "DREAMECHO_REQUEST_INVALID", false)
		return
	}
	ctx := operations.WithSubject(r.Context(), subject, chosen.role)
	if chosen.operation.ID == "getRunEvents" {
		h.serveRunEvents(w, r, ctx, chosen, operations.PublicRequest{OperationID: chosen.operation.ID, Subject: subject, Parameters: params, RequestID: id}, strings.TrimPrefix(authorization, "Bearer "))
		return
	}
	response, err := h.application.Execute(ctx, operations.PublicRequest{OperationID: chosen.operation.ID, Subject: subject, Parameters: params, IdempotencyKey: params["Idempotency-Key"], RequestID: id, Body: body})
	if err != nil {
		var detailed operations.DetailedPublicFailure
		var failure operations.PublicFailure
		if errors.As(err, &detailed) {
			h.problem(w, id, detailed.Status, detailed.Code, detailed.Retryable, detailed.Details)
		} else if errors.As(err, &failure) {
			h.problem(w, id, failure.Status, failure.Code, failure.Retryable)
		} else {
			h.problem(w, id, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
		}
		return
	}
	declaration, exists := chosen.operation.Responses[strconv.Itoa(response.Status)]
	representation, jsonResponse := declaration.Content["application/json"]
	quoteResponse := performanceQuoteOperation(chosen.operation.ID)
	_, quoteBody := performanceQuoteBodyLimit(chosen.operation.ID)
	generationLimit, generationResponse := performanceGenerationResponseLimit(chosen.operation.ID)
	if !exists || !jsonResponse || (generationResponse && len(response.Body) > generationLimit) || (quoteBody && len(response.Body) > 65536) || ((privatePlaytestOperation(chosen.operation.ID) || performancePolicyOperation(chosen.operation.ID) || performanceAccountOperation(chosen.operation.ID) || quoteResponse) && len(response.Body) > 1048576) || h.validateBodySchema(representation.Schema, response.Body) != nil {
		h.problem(w, id, 503, "DREAMECHO_SERVICE_UNAVAILABLE", false)
		return
	}
	// Only contract response headers may cross the boundary. Hop-by-hop, cookies,
	// redirects and backend supplied identity/security headers are never forwarded.
	for key, value := range response.Headers {
		if key == "ETag" && !quoteResponse && !generationResponse && h.validateString("#/$defs/EntityTag", value) {
			w.Header().Set(key, value)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.Status)
	_, _ = w.Write(response.Body)
}

func (h *Handler) String() string {
	return fmt.Sprintf("DreamEcho canonical HTTP: %d operations", len(h.routes))
}

func performancePolicyOperation(id string) bool {
	switch id {
	case "createPerformancePolicy", "updatePerformancePolicy", "getCurrentPerformancePolicy", "readOriginalPerformancePolicyOperation":
		return true
	}
	return false
}

func performanceAccountBodyLimit(id string) (int64, bool) {
	switch id {
	case "replacePerformancePreferences":
		return 16384, true
	case "grantAccountEntitlement", "revokeAccountEntitlement", "readOriginalPerformancePreferenceOperation", "readOriginalAccountEntitlementOperation":
		return 4096, true
	}
	return 0, false
}
func performanceAccountOperation(id string) bool {
	if _, ok := performanceAccountBodyLimit(id); ok {
		return true
	}
	return id == "getCustomerPerformanceCatalog" || id == "getCustomerPerformanceAccountState" || id == "getPerformanceAccountIssuerContext"
}

func performanceQuoteBodyLimit(id string) (int64, bool) {
	switch id {
	case "createPerformanceRetailQuote", "createAuthoringPerformanceRetailQuote":
		return 16384, true
	case "readOriginalPerformanceRetailQuote", "readOriginalAuthoringPerformanceRetailQuote":
		return 4096, true
	}
	return 0, false
}
func performanceQuoteOperation(id string) bool {
	if _, ok := performanceQuoteBodyLimit(id); ok {
		return true
	}
	return id == "getAuthoringPerformanceAccountState"
}
