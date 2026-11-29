package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (r *Repository) createPlaytestIngressV5(ctx context.Context, s domain.Scope, c domain.PlaytestIngressCommand, origin ingressOrigin, canonical []byte) (domain.PlaytestIngress, error) {
	var projection content.PublicWorldProjectionV5
	if r.validator == nil || r.validator.Validate("#/$defs/PublicPlaytestProjectionV5", canonical) != nil || json.Unmarshal(canonical, &projection) != nil || projection.SchemaVersion != "5" || projection.CompilerPolicy != content.PlaytestProjectionPolicyV5 || origin.Version.CompilerPolicy != content.PlaytestProjectionPolicyV5 {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	sum := sha256.Sum256(canonical)
	if "sha256:"+hex.EncodeToString(sum[:]) != origin.Version.ProjectionHash {
		return domain.PlaytestIngress{}, domain.ErrConflict
	}
	actors := make([]string, 0, len(projection.Characters))
	seen := map[string]bool{}
	for _, actor := range projection.Characters {
		if seen[actor.CharacterID] {
			return domain.PlaytestIngress{}, domain.ErrInvalid
		}
		seen[actor.CharacterID] = true
		actors = append(actors, actor.CharacterID)
	}
	if len(actors) < 2 || len(actors) > 64 {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	sort.Strings(actors)
	initial := map[string]bool{}
	for _, actor := range projection.Scene.CharacterIDs {
		if !seen[actor] || initial[actor] {
			return domain.PlaytestIngress{}, domain.ErrInvalid
		}
		initial[actor] = true
	}
	if len(initial) == 0 || len(initial) > 32 {
		return domain.PlaytestIngress{}, domain.ErrInvalid
	}
	if err := r.InitializeGovernance(ctx, s); err != nil {
		return domain.PlaytestIngress{}, err
	}
	if _, err := r.LockGovernance(ctx, s); err != nil {
		return domain.PlaytestIngress{}, err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.PlaytestIngress{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_kind,content_hash)VALUES($1,$2,$3,$4,$5,$6,'content_playtest_projection',$7)`, args(s, c.SourceID, origin.Version.ProjectionHash)...); err != nil {
		return domain.PlaytestIngress{}, storageError(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,$7)`, args(s, c.SourceID, string(canonical))...); err != nil {
		return domain.PlaytestIngress{}, storageError(err)
	}
	var imported time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&imported); err != nil {
		return domain.PlaytestIngress{}, err
	}
	imported = imported.UTC()
	first, second := actors[0], actors[1]
	// Compatibility indexes name two actual catalog members. Only the complete
	// child rows below establish membership; these indexes never imply presence.
	firstIndex, secondIndex := ingressID("observation", c.SourceID+":"+first), ingressID("observation", c.SourceID+":"+second)
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.content_ingress_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,grant_author_principal_id,grant_id,world_version_id,projection_hash,content_version,creation_operation_id,origin_json,scene_id,first_character_id,second_character_id,first_observation_id,second_observation_id,imported_at,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, args(s, c.SourceID, origin.ContentOwner.PrincipalID, origin.GrantID, origin.Version.WorldVersionID, origin.Version.ProjectionHash, origin.Version.ContentVersion, c.OperationID, c.OriginJSON, projection.Scene.SceneID, first, second, firstIndex, secondIndex, imported, c.ExpiresAt)...)
	if err != nil {
		return domain.PlaytestIngress{}, storageError(err)
	}
	for _, actor := range actors {
		var sceneValue, observationValue any
		observation := ""
		if initial[actor] {
			observation = ingressID("observation", c.SourceID+":"+actor)
			sceneValue, observationValue = projection.Scene.SceneID, observation
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.content_ingress_actor_bindings(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,observer_id,initial_scene_id,observation_id,imported_at)VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9,$10)`, args(s, c.SourceID, actor, sceneValue, observationValue, imported)...)
		if err != nil {
			return domain.PlaytestIngress{}, storageError(err)
		}
		for _, purpose := range []string{"story_generation", "character_response"} {
			seed := c.SourceID + ":" + actor + ":" + purpose
			if initial[actor] {
				_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.acquisitions(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,acquisition_kind,event_sequence,acquired_at,observation_id)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,'INITIAL',0,$10,$11)`, args(s, ingressID("acquisition", seed), c.SourceID, actor, purpose, imported, observation)...)
				if err != nil {
					return domain.PlaytestIngress{}, storageError(err)
				}
			}
			for _, permission := range []string{"metadata.read", "generation.use"} {
				governance, e := r.LockGovernance(ctx, s)
				if e != nil {
					return domain.PlaytestIngress{}, e
				}
				_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,$10,$11,$12)`, args(s, ingressID("record", seed+":"+permission), c.SourceID, actor, purpose, permission, c.ExpiresAt, governance.Revision.PermissionRevision)...)
				if err != nil {
					return domain.PlaytestIngress{}, storageError(err)
				}
			}
			_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.disclosure_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,audience_kind,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,'PUBLIC',$10)`, args(s, ingressID("record", seed+":disclosure"), c.SourceID, actor, purpose, c.ExpiresAt)...)
			if err != nil {
				return domain.PlaytestIngress{}, storageError(err)
			}
		}
	}
	return r.ReadPlaytestIngress(ctx, s)
}
