package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
)

// Called only after the existing mandatory V5 immutable-source/current-scene
// verifier returned current_scene_v5. Old V1–4 paths never query 0055 tables.
func recentV5Context(projection map[string]any) bool {
	return projection != nil && projection["viewKind"] == "current_scene_v5"
}
func (r *Repository) recentContextGroups(ctx context.Context, s domain.Scope, c domain.CompileCommand) ([]domain.EvidenceGroup, error) {
	observer := c.ObserverID
	if observer == "" {
		if len(c.ParticipantCharacterIDs) == 0 {
			return nil, domain.ErrInvalid
		}
		observer = c.ParticipantCharacterIDs[0]
	}
	if c.Projection == "public" {
		found := false
		for _, actor := range c.ParticipantCharacterIDs {
			if actor == observer {
				found = true
			}
		}
		if !found {
			return nil, domain.ErrBlocked
		}
	}
	result := []domain.EvidenceGroup{}
	e := withMemoryObserver(ctx, observer, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		// The historical scene stays in the certificate/subject-binding statement.
		// The output ReadScope is the verified current scene and current roster.
		rows, e := tx.Query(ctx, `SELECT g.group_id,g.scene_id,g.public,coalesce(g.observer_id,''),g.components,g.valid_from,g.valid_until FROM dreamecho_memory.evidence_groups g WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.instance_id=$4 AND g.branch_id=$5 AND g.purpose=$6 AND g.valid_from<=statement_timestamp()AND(g.valid_until IS NULL OR g.valid_until>statement_timestamp())AND(g.public OR($7='private'AND g.observer_id=$8))AND(
   (g.scene_id=$9 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.recent_session_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id,a.observer_id,a.purpose)=(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.group_id,$8,g.purpose)))
   OR EXISTS(SELECT 1 FROM dreamecho_memory.recent_session_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id,a.observer_id,a.purpose)=(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.group_id,$8,g.purpose)AND a.policy='committed_recent_session.v1'AND a.state='ADMITTED'AND a.occurred_at>=statement_timestamp()-interval '24 hours')
   OR(g.scene_id=$9 AND EXISTS(SELECT 1 FROM dreamecho_memory.committed_experience_memories m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.group_id,m.observer_id,m.purpose)=(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.group_id,$8,g.purpose)AND m.policy='committed_public_experience.v1'))
  )ORDER BY g.valid_from DESC,g.group_id LIMIT 128`, args(s, c.Purpose, c.Projection, observer, c.SceneID)...)
		if e != nil {
			return storageError(e)
		}
		defer rows.Close()
		for rows.Next() {
			var group domain.EvidenceGroup
			var raw []byte
			if e = rows.Scan(&group.GroupID, &group.SceneID, &group.Public, &group.ObserverID, &raw, &group.ValidFrom, &group.ValidUntil); e != nil {
				return e
			}
			if json.Unmarshal(raw, &group.Components) != nil {
				return domain.ErrInvalid
			}
			group.Purpose = c.Purpose
			result = append(result, group)
		}
		return rows.Err()
	})
	return result, e
}
func (r *Repository) recentContextEligible(ctx context.Context, s domain.Scope, ref domain.SourceRef, c domain.CompileCommand) (bool, error) {
	if ref.GovernanceRevision.SuppressionEpoch != 0 {
		return false, nil
	}
	observers := c.ParticipantCharacterIDs
	if c.Projection == "private" {
		observers = []string{c.ObserverID}
	}
	if len(observers) == 0 || len(observers) > 32 {
		return false, domain.ErrInvalid
	}
	seen := map[string]bool{}
	for _, observer := range observers {
		if !domain.PreferenceID(observer, "character") || seen[observer] {
			return false, domain.ErrInvalid
		}
		seen[observer] = true
		allowed := false
		e := withMemoryObserver(ctx, observer, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			var acquired, metadata, generation, private, disclosed bool
			e = tx.QueryRow(ctx, `SELECT
    EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND acquired_at<=statement_timestamp()AND observation_id IS NOT NULL),
    EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission='metadata.read'AND valid_until>statement_timestamp()),
    EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission='generation.use'AND valid_until>statement_timestamp()),
    EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission='private_body.read'AND valid_until>statement_timestamp()),
    EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND audience_kind='PUBLIC'AND valid_until>statement_timestamp())`, args(s, ref.SourceID, ref.SourceRevision, observer, c.Purpose)...).Scan(&acquired, &metadata, &generation, &private, &disclosed)
			if e==nil&&!acquired{acquired,e=r.forkAcquired(ctx,s,ref,observer,c.Purpose)}
			allowed = acquired && metadata && generation && (c.Projection != "private" || private) && (c.Projection != "public" || disclosed)
			return e
		})
		if errors.Is(e, domain.ErrBlocked) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if !allowed {
			return false, nil
		}
	}
	return true, nil
}
