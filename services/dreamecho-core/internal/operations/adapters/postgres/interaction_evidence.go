package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"time"
)

var _ ports.InteractionEvidenceStore = (*Store)(nil)

func (s *Store) RegisterInteractionEvidenceFact(ctx context.Context, v domain.Scope, i domain.Identity, f domain.InteractionEvidenceFact) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	body, e := json.Marshal(f)
	if e != nil {
		return e
	}
	if f.AfterSceneID != "" {
		var fields map[string]json.RawMessage
		if e = json.Unmarshal(body, &fields); e != nil {
			return e
		}
		for key, value := range map[string][]string{"approvedSpeakers": f.ApprovedSpeakers, "privateAudience": f.PrivateAudience, "presentAfter": f.PresentAfter} {
			if value == nil {
				value = []string{}
			}
			fields[key], e = json.Marshal(value)
			if e != nil {
				return e
			}
		}
		body, e = json.Marshal(fields)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.register_interaction_evidence_fact($1,$2,$3,$4,$5,$6,$7,$8::jsonb)`, args(v, i.TurnID, i.RunID, string(body))...)
	return e
}
func (s *Store) ListInteractionEvidence(ctx context.Context, o domain.InspectionOperator, q domain.InteractionEvidenceQuery) (domain.InteractionEvidencePage, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.InteractionEvidencePage{}, e
	}
	var raw []byte
	filter := map[string]any{"playerId": q.PlayerID, "contentWorldVersionId": q.ContentWorldVersionID, "instanceId": q.InstanceID, "branchId": q.BranchID, "characterId": q.CharacterID, "turnId": q.TurnID, "runId": q.RunID, "eventId": q.EventID, "status": q.Status, "from": q.From, "to": q.To, "limit": q.Limit, "watermark": q.Watermark, "beforeTurnId": q.BeforeTurnID}
	if !q.BeforeAt.IsZero() {
		filter["beforeAt"] = q.BeforeAt
	}
	b, e := json.Marshal(filter)
	if e != nil {
		return domain.InteractionEvidencePage{}, e
	}
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.inspect_interaction_list($1,$2,$3::jsonb)`, o.SessionEpoch, o.AuthorizationVersion, string(b)).Scan(&raw)
	if e != nil {
		return domain.InteractionEvidencePage{}, e
	}
	var result struct {
		Coverage   json.RawMessage   `json:"coverage"`
		Records    []json.RawMessage `json:"records"`
		Watermark  uint64            `json:"projectionWatermark"`
		HasMore    bool              `json:"hasMore"`
		LastAt     *time.Time        `json:"lastAt"`
		LastTurnID string            `json:"lastTurnId"`
	}
	e = json.Unmarshal(raw, &result)
	p := domain.InteractionEvidencePage{Coverage: result.Coverage, Records: result.Records, ProjectionWatermark: result.Watermark, HasMore: result.HasMore, LastTurnID: result.LastTurnID}
	if result.LastAt != nil {
		p.LastAt = *result.LastAt
	}
	return p, e
}
func (s *Store) ReadInteractionEvidence(ctx context.Context, o domain.InspectionOperator, turnID string) (json.RawMessage, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.inspect_interaction_detail($1,$2,$3)`, o.SessionEpoch, o.AuthorizationVersion, turnID).Scan(&raw)
	if e != nil {
		return nil, e
	}
	if string(raw) == "null" || len(raw) == 0 {
		return nil, domain.ErrNotFound
	}
	return raw, nil
}
