package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

// Conclusion controls reuse the existing scoped command and erasure service.
// The original observation remains available; the derived source is retired and
// a bodyless, immutable evidence/facet barrier prevents learning it again.
func (r *Repository) readControlledConclusion(ctx context.Context, s domain.Scope, actor string, m controlledMemory) (controlledMemory, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return m, e
	}
	e = tx.QueryRow(ctx, `SELECT l.facet,l.purpose,l.view_kind FROM dreamecho_memory.learning_receipts l JOIN dreamecho_memory.sources x ON x.tenant_id=l.tenant_id AND x.principal_id=l.principal_id AND x.region=l.region AND x.instance_id=l.instance_id AND x.branch_id=l.branch_id AND x.source_id=$8 WHERE l.tenant_id=$1 AND l.principal_id=$2 AND l.region=$3 AND l.instance_id=$4 AND l.branch_id=$5 AND l.memory_id=$6 AND l.observer_id=$7 AND l.disposition='accepted' AND l.layer=$9 AND l.turn_id=$10 AND l.run_id=$11 AND x.source_kind='memory' AND x.observer_id=$7 AND x.lifecycle='ACTIVE'`, args(s, m.ID, actor, m.Primary, m.Layer, m.OriginTurn, m.OriginRun)...).Scan(&m.Facet, &m.Purpose, &m.ViewKind)
	if e != nil {
		return m, storageError(e)
	}
	if (m.Purpose != "story_generation" && m.Purpose != "character_response") || len(m.Facet) < 1 || len(m.Facet) > 128 || len(m.Manifest.Sources) < 2 || len(m.Manifest.Sources) > 33 {
		return m, domain.ErrBlocked
	}
	if m.Layer == "L4" {
		var fact struct{ Facet, Purpose, SubjectKind string }
		b, _ := json.Marshal(m.Body["fact"])
		if json.Unmarshal(b, &fact) != nil || fact.Facet != m.Facet || fact.Purpose != m.Purpose || (fact.SubjectKind != "player_persona" && fact.SubjectKind != "character_perspective") || (fact.SubjectKind == "character_perspective") != (m.ViewKind == "CHARACTER_PERSPECTIVE") {
			return m, domain.ErrInvalid
		}
	} else if m.Layer != "L5" || m.ViewKind != "CHARACTER_PERSPECTIVE" {
		return m, domain.ErrInvalid
	}
	seen, primary := map[string]bool{}, false
	for _, ref := range m.Manifest.Sources {
		if seen[ref.SourceID] {
			return m, domain.ErrInvalid
		}
		seen[ref.SourceID] = true
		if ref.SourceID == m.Primary {
			primary = ref.SourceRevision == m.SourceRevision
		}
	}
	if !primary {
		return m, domain.ErrInvalid
	}
	return m, nil
}

func (r *Repository) writeConclusionSuppressions(ctx context.Context, s domain.Scope, c domain.PlayerMemoryControlCommand, d domain.PlayerMemoryControlRequest, m controlledMemory) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if d.Kind != "forget" || (m.Layer != "L4" && m.Layer != "L5") {
		return domain.ErrInvalid
	}
	for _, source := range m.Manifest.Sources {
		if source.SourceID == m.Primary {
			continue
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.profile_conclusion_suppressions(tenant_id,principal_id,region,instance_id,branch_id,operation_id,observer_id,layer,view_kind,facet,purpose,evidence_source_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, args(s, c.OperationID, d.ObserverID, m.Layer, m.ViewKind, m.Facet, m.Purpose, source.SourceID)...)
		if e != nil {
			return storageError(e)
		}
	}
	return nil
}

func (r *Repository) loadConclusionSuppressions(ctx context.Context, s domain.Scope, c domain.LearningCandidate, snapshot *domain.LearningSnapshot) error {
	if c.Layer != "L4" && c.Layer != "L5" {
		return nil
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT DISTINCT evidence_source_id FROM dreamecho_memory.profile_conclusion_suppressions WHERE `+whereScope+` AND observer_id=$6 AND layer=$7 AND view_kind=$8 AND facet=$9 AND purpose=$10 AND evidence_source_id=ANY($11::text[]) ORDER BY evidence_source_id LIMIT 33`, args(s, c.ObserverID, c.Layer, c.ViewKind, c.Facet, c.Purpose, c.SourceIDs)...)
	if e != nil {
		return e
	}
	count := 0
	for rows.Next() {
		var source string
		if e = rows.Scan(&source); e != nil {
			rows.Close()
			return e
		}
		count++
		if count > 32 {
			rows.Close()
			return domain.ErrBudget
		}
		snapshot.Suppressions = append(snapshot.Suppressions, domain.LearningSuppression{SourceID: source, Facet: c.Facet, Purpose: c.Purpose, ConclusionEvidenceOnly: true})
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	// The optional historical-branch surface translates real inherited aliases
	// to their original source scope. An unknown/unauthorized parent is an error,
	// never a negative suppression answer that permits learning.
	var hasAncestorSurface bool
	e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.branch_fork_conclusion_suppressed(text,text,text,text,text,text,text,text,text,text,text[])') IS NOT NULL`).Scan(&hasAncestorSurface)
	if e != nil || !hasAncestorSurface {
		return e
	}
	var suppressed bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.branch_fork_conclusion_suppressed($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, args(s, c.ObserverID, c.Layer, c.ViewKind, c.Facet, c.Purpose, c.SourceIDs)...).Scan(&suppressed)
	if e != nil {
		return storageError(e)
	}
	if suppressed {
		for _, source := range c.SourceIDs {
			snapshot.Suppressions = append(snapshot.Suppressions, domain.LearningSuppression{SourceID: source, Facet: c.Facet, Purpose: c.Purpose, ConclusionEvidenceOnly: true})
		}
	}
	return nil
}
