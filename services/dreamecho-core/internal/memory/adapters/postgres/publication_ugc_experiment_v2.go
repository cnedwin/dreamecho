package postgres

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"fmt"
)

func approvedExperimentSchemaRefs(raw []byte) (string, string, error) {
	var p struct{ SchemaVersion, CompilerPolicy string }
	if json.Unmarshal(raw, &p) != nil {
		return "", "", domain.ErrInvalid
	}
	switch {
	case p.SchemaVersion == "1" && p.CompilerPolicy == content.ApprovedExperimentPolicyV1:
		return "#/$defs/ApprovedExperimentProjectionV1", "#/$defs/ApprovedExperimentContentOriginV1", nil
	case p.SchemaVersion == "2" && p.CompilerPolicy == content.ApprovedExperimentPolicyV2:
		return "#/$defs/ApprovedExperimentProjectionV2", "#/$defs/ApprovedExperimentContentOriginV2", nil
	}
	return "", "", domain.ErrInvalid
}

func (r *Repository) mandatoryApprovedExperimentV2(ctx context.Context, s domain.Scope, c domain.CompileCommand, ingress domain.ApprovedExperimentIngress) (map[string]any, *domain.SourceRef, error) {
	p, e := content.DecodeApprovedExperimentProjectionV2(ingress.ProjectionJSON)
	if e != nil {
		return nil, nil, domain.ErrInvalid
	}
	if c.SceneID != c.World.SceneID || !sameCurrentCast(c.ParticipantCharacterIDs, c.World.VisibleCharacterIDs) || (c.Projection != "public" && !(c.Role == "actor" && c.Projection == "private")) {
		return nil, nil, domain.ErrInvalid
	}
	view, e := content.CurrentApprovedExperimentViewV2(p, c.SceneID, c.World.VisibleCharacterIDs)
	if e != nil {
		return nil, nil, domain.ErrConflict
	}
	if c.Projection == "private" {
		present := false
		for _, a := range c.World.VisibleCharacterIDs {
			present = present || a == c.ObserverID
		}
		if !present {
			return nil, nil, domain.ErrBlocked
		}
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, nil, e
	}
	var current bool
	fork, e := r.approvedForkV2Alias(ctx, s, ingress.Source)
	if e != nil {
		return nil, nil, e
	}
	sceneQuery := `SELECT dreamecho_memory.approved_v2_scene_current($1,$2,$3,$4,$5,$6,$7,$8,$9::text[])`
	if fork {
		sceneQuery = `SELECT dreamecho_memory.branch_fork_scene_current($1,$2,$3,$4,$5,$6,$7,$8,$9::text[])`
	}
	if e = tx.QueryRow(ctx, sceneQuery, args(s, ingress.Source.SourceID, c.SceneID, c.World.WorldRevision, c.World.VisibleCharacterIDs)...).Scan(&current); e != nil {
		return nil, nil, storageError(e)
	}
	if !current {
		return nil, nil, domain.ErrBlocked
	}
	// Authored configuration permission is separate from an acquisition. An
	// absent initial actor gets no fabricated INITIAL/observation certificate.
	for _, a := range c.World.VisibleCharacterIDs {
		var allowed bool
		actorQuery := `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_actor_bindings_v2 b WHERE ` + whereScope + ` AND source_id=$6 AND observer_id=$7) AND 2=(SELECT count(DISTINCT permission)FROM dreamecho_memory.source_grants WHERE ` + whereScope + ` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission IN('metadata.read','generation.use')AND valid_until>clock_timestamp())`
		if fork {
			actorQuery = approvedForkV2ActorQuery
		}
		if e = tx.QueryRow(ctx, actorQuery, args(s, ingress.Source.SourceID, a, c.Purpose)...).Scan(&allowed); e != nil {
			return nil, nil, storageError(e)
		}
		if !allowed {
			return nil, nil, domain.ErrBlocked
		}
	}
	raw, e := json.Marshal(view)
	if e != nil {
		return nil, nil, e
	}
	h, e := wire.CanonicalHash(raw)
	if e != nil {
		return nil, nil, e
	}
	out := map[string]any{"viewKind": "current_scene_approved_v2", "origin": json.RawMessage(ingress.OriginJSON), "sourceKind": approvedExperimentSourceKind, "ingressSource": ingress.Source, "sourceProjectionHash": ingress.Source.ContentHash, "currentSceneId": c.SceneID, "currentWorldRevision": c.World.WorldRevision, "projection": view, "projectionHash": h}
	if r.validator.Validate("#/$defs/ApprovedExperimentContextProjectionV2", mustJSON(out)) != nil {
		return nil, nil, fmt.Errorf("%w: approved V2 context projection contract", domain.ErrInvalid)
	}
	if len(mustJSON(out)) > c.MaxBytes {
		return nil, nil, domain.ErrBudget
	}
	return out, &ingress.Source, nil
}
