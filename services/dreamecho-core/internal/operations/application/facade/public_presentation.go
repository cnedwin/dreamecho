package facade

import (
	"context"
	"encoding/json"
)

func (p *PublicCore) presentation(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Coordinator == nil || c.PresentationAdmitter == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/PresentationReadQuery", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query struct {
		RunID        string          `json:"runId"`
		Capabilities json.RawMessage `json:"clientCapabilities"`
	}
	if json.Unmarshal(r.Body, &query) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	location, e := c.Coordinator.Locate(ctx, ownerScope(r.Subject), query.RunID)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	run, e := p.readRun(ctx, r, location)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	if run.Result["kind"] != "committed" || len(run.Plan) == 0 {
		reason := "pending"
		if run.Result["kind"] == "committed" {
			reason = "revoked"
		}
		return jsonResponse(200, map[string]any{"kind": "unavailable", "runId": query.RunID, "reason": reason})
	}
	var plan struct {
		Requirements json.RawMessage `json:"compatibilityRequirements"`
	}
	if json.Unmarshal(run.Plan, &plan) != nil {
		return PublicResponse{}, unavailable()
	}
	admission, e := c.PresentationAdmitter.Admit(query.Capabilities, plan.Requirements)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var decision struct{ Status string }
	if json.Unmarshal(admission, &decision) != nil {
		return PublicResponse{}, unavailable()
	}
	if decision.Status == "upgrade_required" {
		return jsonResponse(200, map[string]any{"kind": "upgrade_required", "runId": query.RunID, "admission": json.RawMessage(admission)})
	}
	admission, e = p.admitPrivatePresentationOutput(ctx, r, location.Scope, admission)
	if e != nil {
		if privatePlaytestInactive(e) {
			return jsonResponse(200, map[string]any{"kind": "unavailable", "runId": query.RunID, "reason": "revoked"})
		}
		return PublicResponse{}, publicError(e)
	}
	return jsonResponse(200, map[string]any{"kind": "ready", "plan": run.Plan, "admission": json.RawMessage(admission)})
}
