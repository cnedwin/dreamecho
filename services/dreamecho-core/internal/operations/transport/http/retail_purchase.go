package httptransport

import (
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const RetailPurchasePrefix = "/api/dreamecho/v1/retail-purchases/v1/"

type RetailPurchaseHandlerConfig struct {
	Admission  *AdmissionBudget
	Enabled    bool
	Authorizer Authorizer
	Service    *commerce.RetailPurchaseService
}
type RetailPurchaseHandler struct{ config RetailPurchaseHandlerConfig }

func NewRetailPurchaseHandler(c RetailPurchaseHandlerConfig) (*RetailPurchaseHandler, error) {
	if c.Enabled && (c.Admission == nil || c.Authorizer == nil || c.Service == nil) {
		return nil, commerce.ErrRetailUnavailable
	}
	return &RetailPurchaseHandler{c}, nil
}
func retailError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:dreamecho:problem:" + strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(code, "DREAMECHO_"), "_", "-")), "title": http.StatusText(status), "status": status, "errorCode": code, "requestId": w.Header().Get("X-DreamEcho-Request-Id"), "retryable": false, "details": map[string]any{}})
}
func retailProblem(w http.ResponseWriter, e error) {
	status, code := 503, "DREAMECHO_SERVICE_UNAVAILABLE"
	switch {
	case errors.Is(e, identity.ErrUnauthorized):
		status, code = 401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"
	case errors.Is(e, identity.ErrForbidden):
		status, code = 403, "DREAMECHO_IDENTITY_FORBIDDEN"
	case errors.Is(e, commerce.ErrRetailInvalid):
		status, code = 400, "DREAMECHO_REQUEST_INVALID"
	case errors.Is(e, commerce.ErrRetailConflict):
		status, code = 409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT"
	case errors.Is(e, commerce.ErrRetailUnknown):
		status, code = 503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME"
	}
	retailError(w, status, code)
}

func retailBody(r *http.Request, max int, v any) error {
	if r.Header.Get("Content-Type") != "application/json" || r.Body == nil {
		return commerce.ErrRetailInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, int64(max+1)))
	if e != nil || len(raw) > max {
		return commerce.ErrRetailInvalid
	}
	canonical, e := commerce.BillingCanonical(raw)
	if e != nil || commerce.BillingClosedJSON(canonical, v) != nil {
		return commerce.ErrRetailInvalid
	}
	return nil
}
func (h *RetailPurchaseHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DreamEcho-Request-Id", newRequestID())
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if h == nil || !h.config.Enabled {
		retailProblem(w, commerce.ErrRetailUnavailable)
		return
	}
	release, admitted := h.config.Admission.enter()
	if !admitted {
		retailError(w, 429, "DREAMECHO_REQUEST_RATE_LIMITED")
		return
	}
	defer release()
	releaseBody, admittedBody := h.config.Admission.reserveBody(r.ContentLength, 131072)
	if !admittedBody {
		retailError(w, 429, "DREAMECHO_REQUEST_RATE_LIMITED")
		return
	}
	defer releaseBody()
	if r.URL.RawPath != "" || r.URL.RawQuery != "" || !strings.HasPrefix(r.URL.Path, RetailPurchasePrefix) {
		retailProblem(w, commerce.ErrRetailInvalid)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, RetailPurchasePrefix), "/")
	role := "PLAYER"
	owner := ""
	if len(parts) > 2 && parts[0] == "finance" && parts[1] == "owners" {
		role = "OPERATOR"
		owner = parts[2]
		parts = parts[3:]
	}
	var sub identity.Subject
	var e error
	sub, e = authenticateHTTPBearer(h.config.Authorizer, r, role)
	if e != nil {
		retailProblem(w, e)
		return
	}
	if owner == "" {
		owner = sub.PrincipalID
	}
	actor := commerce.RetailActor{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, OwnerPrincipalID: owner, Region: sub.Region, Role: role, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion}
	if !commerce.ValidRetailActor(actor) {
		retailProblem(w, commerce.ErrRetailInvalid)
		return
	}
	ctx := operations.WithSubject(r.Context(), sub, role)
	if r.Method == http.MethodGet && r.ContentLength != 0 {
		retailProblem(w, commerce.ErrRetailInvalid)
		return
	}
	if len(parts) >= 2 && parts[0] == "orders" && !commerce.ValidRetailOrderID(parts[1]) {
		retailProblem(w, commerce.ErrRetailInvalid)
		return
	}
	var out any
	status := 200
	switch {
	case role == "PLAYER" && len(parts) == 1 && parts[0] == "catalog" && r.Method == http.MethodGet:
		products, err := h.config.Service.Catalog(ctx, actor)
		e = err
		credits := false
		for _, product := range products {
			if product.Kind == "credit_topup" {
				credits = true
			}
		}
		out = map[string]any{"schemaVersion": "1", "kind": "retail_catalog", "products": products, "creditPurchasesEnabled": credits}
	case role == "PLAYER" && len(parts) == 1 && parts[0] == "orders" && r.Method == http.MethodGet:
		orders, err := h.config.Service.List(ctx, actor)
		e = err
		out = map[string]any{"schemaVersion": "1", "kind": "retail_order_list", "orders": orders}
	case role == "PLAYER" && len(parts) == 1 && parts[0] == "orders" && r.Method == http.MethodPost:
		var q commerce.RetailCreateRequest
		if e = retailBody(r, 4096, &q); e == nil {
			key, ok := singleHeader(r.Header, "Idempotency-Key")
			if !ok || !commerce.RetailOriginalKey.MatchString(key) {
				e = commerce.ErrRetailInvalid
			} else {
				out, e = h.config.Service.Create(ctx, actor, key, q)
				status = 201
			}
		}
	case role == "PLAYER" && len(parts) == 2 && parts[0] == "originals" && r.Method == http.MethodGet:
		out, e = h.config.Service.Original(ctx, actor, parts[1])
	case len(parts) == 2 && parts[0] == "orders" && r.Method == http.MethodGet:
		out, e = h.config.Service.Read(ctx, actor, parts[1])
	case len(parts) == 3 && parts[0] == "orders" && parts[2] == "reconcile" && r.Method == http.MethodPost:
		if r.ContentLength != 0 {
			e = commerce.ErrRetailInvalid
		} else {
			out, e = h.config.Service.Reconcile(ctx, actor, parts[1])
		}
	case role == "PLAYER" && len(parts) == 3 && parts[0] == "orders" && parts[2] == "cancel-renewal" && r.Method == http.MethodPost:
		key, ok := singleHeader(r.Header, "Idempotency-Key")
		if !ok {
			e = commerce.ErrRetailInvalid
		} else {
			if r.ContentLength != 0 {
				e = commerce.ErrRetailInvalid
			} else {
				out, e = h.config.Service.CancelRenewal(ctx, actor, parts[1], key)
			}
		}
	case role == "OPERATOR" && len(parts) == 3 && parts[0] == "orders" && parts[2] == "refund" && r.Method == http.MethodPost:
		var q struct {
			InvoiceID string `json:"invoiceId"`
			Reason    string `json:"reason"`
		}
		if e = retailBody(r, 4096, &q); e == nil {
			key, ok := singleHeader(r.Header, "Idempotency-Key")
			if !ok {
				e = commerce.ErrRetailInvalid
			} else {
				out, e = h.config.Service.Refund(ctx, actor, parts[1], key, q.InvoiceID, q.Reason)
			}
		}
	case role == "OPERATOR" && len(parts) == 3 && parts[0] == "orders" && parts[2] == "verified-receipts" && r.Method == http.MethodPost:
		if r.Header.Get("Content-Type") != "application/json" {
			e = commerce.ErrRetailInvalid
			break
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 131073))
		if err != nil || len(raw) > 131072 {
			e = commerce.ErrRetailInvalid
		} else {
			out, e = h.config.Service.Ingest(ctx, actor, parts[1], raw)
		}
	default:
		retailError(w, 404, "DREAMECHO_RESOURCE_NOT_FOUND")
		return
	}
	if e != nil {
		retailProblem(w, e)
		return
	}
	lease, leaseErr := h.config.Service.DisplayLease(ctx, actor, sub.ExpiresAt, retailResponseOrderIDs(out))
	if leaseErr != nil {
		retailProblem(w, leaseErr)
		return
	}
	if leaseErr = retailDisplayHeader(w, lease); leaseErr != nil {
		retailProblem(w, leaseErr)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}
