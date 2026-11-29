package postgres

import (
	"bytes"
	"context"
	"encoding/json"

	"sort"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.PrivatePersonaRepository = (*Repository)(nil)

type personaEnvelope struct {
	ContextID, RunID, TurnID string
	ReadScope                struct {
		ObserverCharacterID string
		Scope               struct{ TenantID, InstanceID, BranchID string }
	}
	PersonaLearning    struct{ ObserverCharacterID, SubjectID string }
	ContextReceipt     struct{ ContextHash string }
	SourceManifest     struct{ Sources []domain.SourceRef }
	GovernanceRevision domain.GovernanceRevision
}
type personaResult struct{ ContextID, ContextHash, TurnID, RunID, ObserverCharacterID, SubjectID string }
type personaBody struct {
	SchemaVersion           string                `json:"schemaVersion"`
	Context                 json.RawMessage       `json:"contextPack"`
	Result                  json.RawMessage       `json:"result"`
	ExecutionSourceManifest domain.SourceManifest `json:"executionSourceManifest"`
}
type personaRow struct {
	Binding                                                       domain.PrivatePersonaBinding
	ObserverID, SourceID, ContextID, ContextHash, BodyHash, State string
}

func personaEncode(r *Repository, s domain.Scope, c domain.PrivatePersonaStage) ([]byte, personaEnvelope, error) {
	var p personaEnvelope
	var result personaResult
	if _, e := wire.CanonicalHash(c.ContextJSON); e != nil {
		return nil, p, domain.ErrInvalid
	}
	if _, e := wire.CanonicalHash(c.ResultJSON); e != nil {
		return nil, p, domain.ErrInvalid
	}
	if json.Unmarshal(c.ContextJSON, &p) != nil {
		return nil, p, domain.ErrInvalid
	}
	manifest, e := makeManifest(c.Parents, p.GovernanceRevision)
	if e != nil {
		return nil, p, domain.ErrInvalid
	}
	raw, e := json.Marshal(personaBody{"1", c.ContextJSON, c.ResultJSON, manifest})
	if e != nil || r.validator == nil || r.validator.Validate("#/$defs/PrivatePersonaSourceBodyV1", raw) != nil {
		return nil, p, domain.ErrInvalid
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil || len(raw) > 262144 || json.Unmarshal(c.ContextJSON, &p) != nil || json.Unmarshal(c.ResultJSON, &result) != nil {
		return nil, p, domain.ErrInvalid
	}
	if p.ContextID != result.ContextID || p.ContextReceipt.ContextHash != result.ContextHash || p.RunID != c.Binding.RunID || p.TurnID != c.Binding.TurnID || result.RunID != p.RunID || result.TurnID != p.TurnID || p.ReadScope.ObserverCharacterID != c.ObserverID || p.PersonaLearning.ObserverCharacterID != c.ObserverID || result.ObserverCharacterID != c.ObserverID || p.PersonaLearning.SubjectID != s.PrincipalID || result.SubjectID != s.PrincipalID || p.ReadScope.Scope.TenantID != s.TenantID || p.ReadScope.Scope.InstanceID != s.InstanceID || p.ReadScope.Scope.BranchID != s.BranchID {
		return nil, p, domain.ErrInvalid
	}
	seen := map[string]bool{}
	parentRefs := map[string]domain.SourceRef{}
	for _, ref := range c.Parents {
		if seen[ref.SourceID] || ref.SourceID == c.SourceID {
			return nil, p, domain.ErrInvalid
		}
		seen[ref.SourceID] = true
		parentRefs[ref.SourceID] = ref
	}
	for _, ref := range p.SourceManifest.Sources {
		if parentRefs[ref.SourceID] != ref {
			return nil, p, domain.ErrInvalid
		}
	}
	return raw, p, nil
}
func (r *Repository) personaRows(ctx context.Context, s domain.Scope, b domain.PrivatePersonaBinding) ([]personaRow, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	// This is a complete, stable job cursor, never an actor-filtered view.
	// Enumerate metadata as Core, then narrow each separate body read below.
	var observer string
	if e = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&observer); e != nil {
		return nil, e
	}
	if observer != "" {
		return nil, domain.ErrBlocked
	}
	rows, e := tx.Query(ctx, `SELECT commit_key,public_candidate_source_id,fence,authority_generation,plan_revision,observer_id,source_id,context_id,context_hash,body_hash,state FROM dreamecho_memory.private_persona_stages WHERE `+whereScope+` AND turn_id=$6 AND run_id=$7 ORDER BY observer_id,source_id`, args(s, b.TurnID, b.RunID)...)
	if e != nil {
		return nil, storageError(e)
	}
	defer rows.Close()
	out := []personaRow{}
	for rows.Next() {
		var x personaRow
		x.Binding.TurnID = b.TurnID
		x.Binding.RunID = b.RunID
		if e = rows.Scan(&x.Binding.CommitKey, &x.Binding.PublicCandidateSourceID, &x.Binding.Fence, &x.Binding.AuthorityGeneration, &x.Binding.PlanRevision, &x.ObserverID, &x.SourceID, &x.ContextID, &x.ContextHash, &x.BodyHash, &x.State); e != nil {
			return nil, e
		}
		if x.Binding != b {
			return nil, domain.ErrConflict
		}
		out = append(out, x)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(out) > 3 {
		return nil, domain.ErrConflict
	}
	return out, nil
}
func (r *Repository) personaRead(ctx context.Context, s domain.Scope, row personaRow) (domain.PrivatePersonaRecord, error) {
	var out domain.PrivatePersonaRecord
	e := withMemoryObserver(ctx, row.ObserverID, func(ctx context.Context) error {
		source, e := r.ReadSourceBody(ctx, s, row.SourceID)
		if e != nil {
			return e
		}
		if source.Kind != "context" || source.ObserverID != row.ObserverID || source.Ref.ContentHash != row.BodyHash || r.validator == nil || r.validator.Validate("#/$defs/PrivatePersonaSourceBodyV1", []byte(source.Text)) != nil {
			return domain.ErrBlocked
		}
		var b personaBody
		if json.Unmarshal([]byte(source.Text), &b) != nil {
			return domain.ErrBlocked
		}
		var p personaEnvelope
		if json.Unmarshal(b.Context, &p) != nil {
			return domain.ErrBlocked
		}
		canonical, bound, err := personaEncode(r, s, domain.PrivatePersonaStage{Binding: row.Binding, ObserverID: row.ObserverID, SourceID: row.SourceID, ContextJSON: b.Context, ResultJSON: b.Result, Parents: b.ExecutionSourceManifest.Sources})
		if err != nil || !bytes.Equal(canonical, []byte(source.Text)) || bound.ContextID != row.ContextID || bound.ContextReceipt.ContextHash != row.ContextHash {
			return domain.ErrBlocked
		}
		out = domain.PrivatePersonaRecord{ObserverID: row.ObserverID, SourceID: row.SourceID, ContextJSON: b.Context, ResultJSON: b.Result}
		return nil
	})
	return out, e
}
func (r *Repository) StagePrivatePersona(ctx context.Context, s domain.Scope, c domain.PrivatePersonaStage) error {
	raw, p, e := personaEncode(r, s, c)
	if e != nil {
		return e
	}
	hash := learningBodyHash(string(raw))
	g, e := r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	if !g.LearningEnabled {
		return domain.ErrBlocked
	}
	rows, e := r.personaRows(ctx, s, c.Binding)
	if e != nil {
		return e
	}
	return withMemoryObserver(ctx, c.ObserverID, func(ctx context.Context) error {
		for _, row := range rows {
			if row.ObserverID == c.ObserverID {
				if row.SourceID != c.SourceID || row.ContextID != p.ContextID || row.ContextHash != p.ContextReceipt.ContextHash || row.BodyHash != hash || (row.State != "STAGED" && row.State != "COMMITTED") {
					return domain.ErrConflict
				}
				existing, e := r.personaRead(ctx, s, row)
				if e != nil {
					return e
				}
				encoded, _, e := personaEncode(r, s, domain.PrivatePersonaStage{Binding: c.Binding, ObserverID: row.ObserverID, SourceID: row.SourceID, ContextJSON: existing.ContextJSON, ResultJSON: existing.ResultJSON, Parents: c.Parents})
				if e != nil || !bytes.Equal(encoded, raw) {
					return domain.ErrConflict
				}
				return nil
			}
		}
		if len(rows) >= 3 {
			return domain.ErrInvalid
		}
		if e = r.lockSources(ctx, s, sourceIDs(c.Parents), false); e != nil {
			return e
		}
		refs, e := r.currentRefs(ctx, s, c.Parents, g.Revision)
		if e != nil {
			return e
		}
		for i := range refs {
			if refs[i] != c.Parents[i] {
				return domain.ErrConflict
			}
		}
		if _, e = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: c.SourceID, Kind: "context", ObserverID: c.ObserverID, BodyHash: hash, Text: string(raw), OriginTurnID: c.Binding.TurnID, OriginRunID: c.Binding.RunID}); e != nil {
			return e
		}
		for _, parent := range c.Parents {
			if e = r.AddDependency(ctx, s, parent.SourceID, c.SourceID); e != nil {
				return e
			}
		}
		tx, _ := platform.Session(ctx)
		b := c.Binding
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.private_persona_stages(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,public_candidate_source_id,fence,authority_generation,plan_revision,observer_id,source_id,context_id,context_hash,body_hash,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,'STAGED')`, args(s, b.TurnID, b.RunID, b.CommitKey, b.PublicCandidateSourceID, b.Fence, b.AuthorityGeneration, b.PlanRevision, c.ObserverID, c.SourceID, p.ContextID, p.ContextReceipt.ContextHash, hash)...)
		return storageError(e)
	})
}
func (r *Repository) CommitPrivatePersonas(ctx context.Context, s domain.Scope, b domain.PrivatePersonaBinding) error {
	rows, e := r.personaRows(ctx, s, b)
	if e != nil {
		return e
	}
	if len(rows) == 0 {
		return nil
	}
	g, e := r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	if !g.LearningEnabled {
		return domain.ErrBlocked
	}
	for _, row := range rows {
		if row.State != "STAGED" && row.State != "COMMITTED" {
			return domain.ErrConflict
		}
		e = withMemoryObserver(ctx, row.ObserverID, func(ctx context.Context) error {
			if _, e := r.personaRead(ctx, s, row); e != nil {
				return e
			}
			source, e := r.ReadSourceBody(ctx, s, row.SourceID)
			if e != nil {
				return e
			}
			var body personaBody
			if json.Unmarshal([]byte(source.Text), &body) != nil {
				return domain.ErrBlocked
			}
			for _, ref := range body.ExecutionSourceManifest.Sources {
				actual, e := r.ReadSource(ctx, s, ref.SourceID)
				if e != nil || actual != ref {
					return domain.ErrBlocked
				}
			}
			if e = r.RegisterCommittedSources(ctx, s, b.TurnID, b.RunID, []string{row.SourceID}); e != nil {
				return e
			}
			tx, _ := platform.Session(ctx)
			tag, e := tx.Exec(ctx, `UPDATE dreamecho_memory.private_persona_stages SET state='COMMITTED' WHERE `+whereScope+` AND turn_id=$6 AND run_id=$7 AND observer_id=$8 AND state='STAGED'`, args(s, b.TurnID, b.RunID, row.ObserverID)...)
			if e != nil {
				return storageError(e)
			}
			if row.State == "STAGED" && tag.RowsAffected() != 1 {
				return domain.ErrConflict
			}
			return nil
		})
		if e != nil {
			return e
		}
	}
	return nil
}
func (r *Repository) ReadCommittedPrivatePersonas(ctx context.Context, s domain.Scope, b domain.PrivatePersonaBinding) ([]domain.PrivatePersonaRecord, error) {
	rows, e := r.personaRows(ctx, s, b)
	if e != nil {
		return nil, e
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ObserverID == rows[j].ObserverID {
			return rows[i].SourceID < rows[j].SourceID
		}
		return rows[i].ObserverID < rows[j].ObserverID
	})
	out := make([]domain.PrivatePersonaRecord, 0, len(rows))
	for _, row := range rows {
		if row.State != "COMMITTED" {
			return nil, domain.ErrBlocked
		}
		rec, e := r.personaRead(ctx, s, row)
		if e != nil {
			return nil, e
		}
		out = append(out, rec)
	}
	return out, nil
}
