package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func (r *Repository) InstallApprovedExperimentBootstrapV2(ctx context.Context, s domain.Scope, c domain.ApprovedCharacterBootstrap) (domain.CharacterBootstrapProjection, error) {
	var out domain.CharacterBootstrapProjection
	e := withMemoryObserver(ctx, c.CharacterID, func(txctx context.Context) error {
		if r.validator == nil || r.validator.Validate("#/$defs/CharacterBehaviorConfigurationV1", c.BehaviorJSON) != nil || len(c.InitialKnowledgeSources) != 0 {
			return domain.ErrInvalid
		}
		ingress, e := r.ReadApprovedExperimentIngress(txctx, s)
		if e != nil {
			return e
		}
		var p struct{ SchemaVersion string }
		if json.Unmarshal(ingress.ProjectionJSON, &p) != nil || p.SchemaVersion != "2" {
			return domain.ErrInvalid
		}
		raw, e := jsoncanonicalizer.Transform(c.BehaviorJSON)
		if e != nil {
			return domain.ErrInvalid
		}
		h, e := wire.CanonicalHash(raw)
		if e != nil {
			return e
		}
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		var actual string
		if e = tx.QueryRow(txctx, `SELECT dreamecho_content.approved_experiment_behavior_hash_v2($1,$2,$3,$4,$5,$6)`, args(s, c.CharacterID)...).Scan(&actual); e != nil {
			return storageError(e)
		}
		if actual != h {
			return domain.ErrBlocked
		}
		sourceID := ingressID("source", "approved-v2:"+ingress.Source.SourceID+":"+c.CharacterID+":behavior")
		if _, e = r.CreateInputSource(txctx, s, domain.InputSource{SourceID: sourceID, Kind: "profile", ObserverID: c.CharacterID, BodyHash: h, Text: string(raw)}); e != nil {
			return e
		}
		if e = r.AddDependency(txctx, s, ingress.Source.SourceID, sourceID); e != nil {
			return e
		}
		var expiry string
		if e = tx.QueryRow(txctx, `SELECT expires_at::text FROM dreamecho_memory.approved_experiment_ingress WHERE `+whereScope+` AND source_id=$6`, args(s, ingress.Source.SourceID)...).Scan(&expiry); e != nil {
			return storageError(e)
		}
		// Permissions are configuration read/use for exactly this observer.
		// There is deliberately no acquisition or public disclosure row.
		for _, permission := range []string{"metadata.read", "generation.use", "private_body.read"} {
			g, e := r.LockGovernance(txctx, s)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(txctx, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,'character_response',$9,$10::timestamptz,$11)`, args(s, ingressID("record", sourceID+":"+permission), sourceID, c.CharacterID, permission, expiry, g.Revision.PermissionRevision)...); e != nil {
				return storageError(e)
			}
		}
		if _, e = tx.Exec(txctx, `INSERT INTO dreamecho_memory.approved_experiment_bootstraps_v2(tenant_id,principal_id,region,instance_id,branch_id,observer_id,ingress_source_id,configuration_source_id,content_hash,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::timestamptz)`, args(s, c.CharacterID, ingress.Source.SourceID, sourceID, h, expiry)...); e != nil {
			return storageError(e)
		}
		out, e = r.readApprovedExperimentBootstrapV2(txctx, s, c.CharacterID)
		return e
	})
	return out, e
}

func (r *Repository) readApprovedExperimentBootstrapV2(ctx context.Context, s domain.Scope, actor string) (domain.CharacterBootstrapProjection, error) {
	var out domain.CharacterBootstrapProjection
	e := withMemoryObserver(ctx, actor, func(txctx context.Context) error {
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		var id, h string
		var current bool
		if e = tx.QueryRow(txctx, `SELECT configuration_source_id,content_hash,expires_at>clock_timestamp()AND dreamecho_memory.approved_experiment_source_current(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id) FROM dreamecho_memory.approved_experiment_bootstraps_v2 WHERE `+whereScope+` AND observer_id=$6`, args(s, actor)...).Scan(&id, &h, &current); e != nil {
			return storageError(e)
		}
		if !current {
			return domain.ErrBlocked
		}
		var grants int
		if e = tx.QueryRow(txctx, `SELECT count(DISTINCT permission)FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose='character_response'AND permission IN('metadata.read','generation.use','private_body.read')AND valid_until>clock_timestamp()`, args(s, id, actor)...).Scan(&grants); e != nil {
			return storageError(e)
		}
		if grants != 3 {
			return domain.ErrBlocked
		}
		body, e := r.ReadSourceBody(txctx, s, id)
		if e != nil {
			return e
		}
		if body.Kind != "profile" || body.ObserverID != actor || body.Ref.SourceRevision != 1 || body.Ref.ContentHash != h || r.validator.Validate("#/$defs/CharacterBehaviorConfigurationV1", []byte(body.Text)) != nil {
			return domain.ErrConflict
		}
		out = domain.CharacterBootstrapProjection{CharacterID: actor, Source: body.Ref, BehaviorJSON: []byte(body.Text), InitialKnowledgeSources: []domain.SourceRef{}}
		return nil
	})
	return out, e
}

func (r *Repository) actorBootstrapForContent(ctx context.Context, s domain.Scope, actor string, viewKind any) (domain.CharacterBootstrapProjection, error) {
	if viewKind == "current_scene_approved_v2" {
		return r.readApprovedExperimentBootstrapV2(ctx, s, actor)
	}
	return r.ReadCharacterBootstrap(ctx, s, actor)
}
