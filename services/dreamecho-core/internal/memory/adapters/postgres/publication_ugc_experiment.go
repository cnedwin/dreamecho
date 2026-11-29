package postgres

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"sort"
	"time"
)

var _ ports.ApprovedExperimentRepository = (*Repository)(nil)

const approvedExperimentSourceKind = "content_approved_experiment_projection"

type approvedExperimentProjection struct {
	SchemaVersion, CompilerPolicy, Title, Synopsis string
	Scene                                          struct {
		SceneID, Title, Description string
		CharacterIDs                []string
	}
	Characters []struct{ CharacterID, DisplayName, PublicDescription string }
	WorldStory struct{ Background, PlayerIdentity, Rules string }
}

func (r *Repository) CreateApprovedExperimentIngress(ctx context.Context, s domain.Scope, c domain.ApprovedExperimentIngressCommand) (domain.ApprovedExperimentIngress, error) {
	projectionRef, originRef, ve := approvedExperimentSchemaRefs(c.ProjectionJSON)
	if ve != nil || r.validator == nil || r.validator.Validate(originRef, c.OriginJSON) != nil || r.validator.Validate(projectionRef, c.ProjectionJSON) != nil {
		return domain.ApprovedExperimentIngress{}, domain.ErrInvalid
	}
	raw, e := jsoncanonicalizer.Transform(c.ProjectionJSON)
	if e != nil || !bytes.Equal(raw, c.ProjectionJSON) {
		return domain.ApprovedExperimentIngress{}, domain.ErrInvalid
	}
	var p approvedExperimentProjection
	var origin struct {
		Kind  string
		Grant struct {
			GrantID, ViewerPrincipalID, AuthorPrincipalID, ProjectionHash, ContentVersion string
			ExpiresAt                                                                     time.Time
		}
	}
	if json.Unmarshal(raw, &p) != nil || json.Unmarshal(c.OriginJSON, &origin) != nil || origin.Kind != "approved_experiment_content" || origin.Grant.ViewerPrincipalID != s.PrincipalID || !origin.Grant.ExpiresAt.Equal(c.ExpiresAt) || (p.SchemaVersion == "1" && len(p.Characters) != 2) || len(p.Characters) < 2 || len(p.Characters) > 10 {
		return domain.ApprovedExperimentIngress{}, domain.ErrInvalid
	}
	for i, a := range p.Characters {
		if i > 0 && p.Characters[i-1].CharacterID >= a.CharacterID {
			return domain.ApprovedExperimentIngress{}, domain.ErrInvalid
		}
	}
	h, e := wire.CanonicalHash(raw)
	if e != nil || h != origin.Grant.ProjectionHash {
		return domain.ApprovedExperimentIngress{}, domain.ErrConflict
	}
	if e = r.InitializeGovernance(ctx, s); e != nil {
		return domain.ApprovedExperimentIngress{}, e
	}
	if _, e = r.LockGovernance(ctx, s); e != nil {
		return domain.ApprovedExperimentIngress{}, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ApprovedExperimentIngress{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_kind,content_hash)VALUES($1,$2,$3,$4,$5,$6,'content_approved_experiment_projection',$7)`, args(s, c.SourceID, h)...); e != nil {
		return domain.ApprovedExperimentIngress{}, storageError(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,$7)`, args(s, c.SourceID, string(raw))...); e != nil {
		return domain.ApprovedExperimentIngress{}, storageError(e)
	}
	var imported time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&imported); e != nil {
		return domain.ApprovedExperimentIngress{}, e
	}
	imported = imported.UTC()
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.approved_experiment_ingress(tenant_id,principal_id,region,instance_id,branch_id,source_id,grant_id,grant_author_principal_id,projection_hash,content_version,creation_operation_id,origin_json,scene_id,imported_at,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, args(s, c.SourceID, origin.Grant.GrantID, origin.Grant.AuthorPrincipalID, h, origin.Grant.ContentVersion, c.OperationID, c.OriginJSON, p.Scene.SceneID, imported, c.ExpiresAt)...)
	if e != nil {
		return domain.ApprovedExperimentIngress{}, storageError(e)
	}
	initial := map[string]bool{}
	if p.SchemaVersion == "2" {
		for _, a := range p.Scene.CharacterIDs {
			initial[a] = true
		}
	} else {
		for _, a := range p.Characters {
			initial[a.CharacterID] = true
		}
	}
	for _, actor := range p.Characters {
		if p.SchemaVersion == "2" {
			if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.approved_experiment_actor_bindings_v2(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,initially_present)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, c.SourceID, actor.CharacterID, initial[actor.CharacterID])...); e != nil {
				return domain.ApprovedExperimentIngress{}, storageError(e)
			}
		}
		observation := ingressID("observation", "approved:"+c.SourceID+":"+actor.CharacterID)
		if initial[actor.CharacterID] {
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.approved_experiment_initial_observers(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,observation_id,scene_id,imported_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, c.SourceID, actor.CharacterID, observation, p.Scene.SceneID, imported)...)
			if e != nil {
				return domain.ApprovedExperimentIngress{}, storageError(e)
			}
		}
		for _, purpose := range []string{"story_generation", "character_response"} {
			seed := "approved:" + c.SourceID + ":" + actor.CharacterID + ":" + purpose
			if initial[actor.CharacterID] {
				_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.acquisitions(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,acquisition_kind,event_sequence,acquired_at,observation_id)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,'INITIAL',0,$10,$11)`, args(s, ingressID("acquisition", seed), c.SourceID, actor.CharacterID, purpose, imported, observation)...)
				if e != nil {
					return domain.ApprovedExperimentIngress{}, storageError(e)
				}
			}
			for _, permission := range []string{"metadata.read", "generation.use"} {
				g, e := r.LockGovernance(ctx, s)
				if e != nil {
					return domain.ApprovedExperimentIngress{}, e
				}
				_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,$10,$11,$12)`, args(s, ingressID("record", seed+":"+permission), c.SourceID, actor.CharacterID, purpose, permission, c.ExpiresAt, g.Revision.PermissionRevision)...)
				if e != nil {
					return domain.ApprovedExperimentIngress{}, storageError(e)
				}
			}
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.disclosure_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,audience_kind,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,'PUBLIC',$10)`, args(s, ingressID("record", seed+":disclosure"), c.SourceID, actor.CharacterID, purpose, c.ExpiresAt)...)
			if e != nil {
				return domain.ApprovedExperimentIngress{}, storageError(e)
			}
		}
	}
	return r.ReadApprovedExperimentIngress(ctx, s)
}
func (r *Repository) ReadApprovedExperimentIngress(ctx context.Context, s domain.Scope) (domain.ApprovedExperimentIngress, error) {
	g, e := r.governance(ctx, s, false)
	if e != nil {
		return domain.ApprovedExperimentIngress{}, e
	}
	return r.readApprovedExperimentIngress(ctx, s, g)
}
func (r *Repository) readApprovedExperimentIngress(ctx context.Context, s domain.Scope, g domain.Governance) (domain.ApprovedExperimentIngress, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ApprovedExperimentIngress{}, e
	}
	var out domain.ApprovedExperimentIngress
	var id string
	e = tx.QueryRow(ctx, `SELECT source_id,origin_json::text,scene_id FROM dreamecho_memory.approved_experiment_ingress WHERE `+whereScope, args(s)...).Scan(&id, &out.OriginJSON, &out.SceneID)
	if errors.Is(storageError(e), domain.ErrNotFound) {
		id, out.OriginJSON, out.SceneID, e = r.readForkApprovedOrigin(ctx, s)
	}
	if e != nil {
		return out, storageError(e)
	}
	if e = r.lockSources(ctx, s, []string{id}, false); e != nil {
		return out, e
	}
	out.Source, e = r.readSource(ctx, s, id, g.Revision)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT body FROM dreamecho_memory.source_bodies WHERE `+whereScope+` AND source_id=$6 AND source_revision=1`, args(s, id)...).Scan(&out.ProjectionJSON)
	if e != nil {
		return out, storageError(e)
	}
	projectionRef, originRef, ve := approvedExperimentSchemaRefs(out.ProjectionJSON)
	if ve != nil {
		return out, domain.ErrConflict
	}
	h, e := wire.CanonicalHash(out.ProjectionJSON)
	if e != nil || h != out.Source.ContentHash || r.validator == nil || r.validator.Validate(projectionRef, out.ProjectionJSON) != nil || r.validator.Validate(originRef, out.OriginJSON) != nil {
		return out, domain.ErrConflict
	}
	var p approvedExperimentProjection
	if json.Unmarshal(out.ProjectionJSON, &p) != nil || p.Scene.SceneID != out.SceneID {
		return out, domain.ErrConflict
	}
	for _, a := range p.Characters {
		out.CharacterIDs = append(out.CharacterIDs, a.CharacterID)
	}
	sort.Strings(out.CharacterIDs)
	out.Manifest, e = makeManifest([]domain.SourceRef{out.Source}, g.Revision)
	out.Watermark = watermark(g)
	return out, e
}
func (r *Repository) mandatoryApprovedExperimentProjection(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance) (map[string]any, *domain.SourceRef, error) {
	ingress, e := r.readApprovedExperimentIngress(ctx, s, g)
	if errors.Is(e, domain.ErrNotFound) {
		tx, _ := platform.Session(ctx)
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_ingress WHERE `+whereScope+`) OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses WHERE `+whereScope+` AND origin_row->>'fork_origin_kind'='approved_experiment')`, args(s)...).Scan(&exists); e != nil {
			return nil, nil, e
		}
		if exists {
			return nil, nil, domain.ErrBlocked
		}
		return nil, nil, nil
	}
	if e != nil {
		return nil, nil, e
	}
	var version struct{ SchemaVersion string }
	if json.Unmarshal(ingress.ProjectionJSON, &version) != nil {
		return nil, nil, domain.ErrInvalid
	}
	if version.SchemaVersion == "2" {
		return r.mandatoryApprovedExperimentV2(ctx, s, c, ingress)
	}
	if c.Projection != "public" || c.SceneID != ingress.SceneID || !sameCast(c.ParticipantCharacterIDs, ingress.CharacterIDs) || !sameCast(c.World.VisibleCharacterIDs, ingress.CharacterIDs) {
		return nil, nil, domain.ErrInvalid
	}
	allowed, e := r.eligible(ctx, s, ingress.Source, c)
	if e != nil {
		return nil, nil, e
	}
	if !allowed {
		return nil, nil, domain.ErrBlocked
	}
	var p approvedExperimentProjection
	if json.Unmarshal(ingress.ProjectionJSON, &p) != nil {
		return nil, nil, domain.ErrInvalid
	}
	characters := make([]any, 0, 2)
	for _, a := range p.Characters {
		characters = append(characters, map[string]any{"characterId": a.CharacterID, "displayName": a.DisplayName, "publicDescription": a.PublicDescription})
	}
	current := map[string]any{"schemaVersion": "1", "compilerPolicy": p.CompilerPolicy, "title": p.Title, "synopsis": p.Synopsis, "scene": map[string]any{"sceneId": p.Scene.SceneID, "title": p.Scene.Title, "description": p.Scene.Description}, "characters": characters, "worldStory": map[string]any{"background": p.WorldStory.Background, "playerIdentity": p.WorldStory.PlayerIdentity, "rules": p.WorldStory.Rules}}
	raw, e := json.Marshal(current)
	if e != nil {
		return nil, nil, e
	}
	viewHash, e := wire.CanonicalHash(raw)
	if e != nil {
		return nil, nil, e
	}
	out := map[string]any{"origin": json.RawMessage(ingress.OriginJSON), "sourceKind": approvedExperimentSourceKind, "ingressSource": ingress.Source, "sourceProjectionHash": ingress.Source.ContentHash, "projection": current, "projectionHash": viewHash}
	if r.validator.Validate("#/$defs/ApprovedExperimentContextProjectionV1", mustJSON(out)) != nil {
		return nil, nil, domain.ErrInvalid
	}
	return out, &ingress.Source, nil
}
