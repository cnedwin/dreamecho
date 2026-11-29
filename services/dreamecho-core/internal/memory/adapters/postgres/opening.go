package postgres

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.InitialOpeningRepository = (*Repository)(nil)

// This path performs SELECTs only. The existing grant barrier, governance and
// source locks must be held until the enclosing read transaction is acknowledged.
func (r *Repository) ReadInitialOpeningEvidence(ctx context.Context, s domain.Scope) (domain.InitialOpeningEvidence, error) {
	var out domain.InitialOpeningEvidence
	ingress, err := r.ReadPlaytestIngress(ctx, s)
	if err != nil {
		return out, err
	}
	var p content.PublicWorldProjectionV5
	if r.validator == nil || r.validator.Validate("#/$defs/PublicPlaytestProjectionV5", ingress.ProjectionJSON) != nil || json.Unmarshal(ingress.ProjectionJSON, &p) != nil || p.CompilerPolicy != content.PlaytestProjectionPolicyV5 || p.SchemaVersion != "5" || p.Scene.SceneID != ingress.SceneID {
		return out, domain.ErrNotFound
	}
	actors := append([]string{}, p.Scene.CharacterIDs...)
	sort.Strings(actors)
	if len(actors) < 1 || len(actors) > 32 {
		return out, domain.ErrInvalid
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return out, err
	}
	var until time.Time
	if err = tx.QueryRow(ctx, `SELECT expires_at FROM dreamecho_memory.content_ingress_origins WHERE `+whereScope+` AND source_id=$6 AND projection_hash=$7 AND expires_at>clock_timestamp()`, args(s, ingress.Source.SourceID, ingress.Source.ContentHash)...).Scan(&until); err != nil {
		return out, storageError(err)
	}
	out = domain.InitialOpeningEvidence{Ingress: ingress, Witnesses: []domain.InitialOpeningWitness{}, ValidUntil: until.UTC()}
	for index, actor := range actors {
		if index > 0 && actor == actors[index-1] {
			return domain.InitialOpeningEvidence{}, domain.ErrInvalid
		}
		err = withMemoryObserver(ctx, actor, func(ctx context.Context) error {
			for _, purpose := range []string{"story_generation", "character_response"} {
				var w domain.InitialOpeningWitness
				var acquired, deadline time.Time
				// The V5 public-binding metadata function narrows by actual source;
				// acquisitions/grants themselves remain actor-RLS protected.
				q := `SELECT a.record_id,a.observer_id,a.purpose,a.acquisition_kind,a.observation_id,a.event_sequence,a.acquired_at,
				LEAST(o.expires_at,
				 (SELECT max(g.valid_until)FROM dreamecho_memory.source_grants g WHERE g.tenant_id=a.tenant_id AND g.principal_id=a.principal_id AND g.region=a.region AND g.instance_id=a.instance_id AND g.branch_id=a.branch_id AND g.source_id=a.source_id AND g.source_revision=a.source_revision AND g.observer_id=a.observer_id AND g.purpose=a.purpose AND g.permission='metadata.read' AND g.valid_until>clock_timestamp()),
				 (SELECT max(g.valid_until)FROM dreamecho_memory.source_grants g WHERE g.tenant_id=a.tenant_id AND g.principal_id=a.principal_id AND g.region=a.region AND g.instance_id=a.instance_id AND g.branch_id=a.branch_id AND g.source_id=a.source_id AND g.source_revision=a.source_revision AND g.observer_id=a.observer_id AND g.purpose=a.purpose AND g.permission='generation.use' AND g.valid_until>clock_timestamp()),
				 (SELECT max(g.valid_until)FROM dreamecho_memory.disclosure_grants g WHERE g.tenant_id=a.tenant_id AND g.principal_id=a.principal_id AND g.region=a.region AND g.instance_id=a.instance_id AND g.branch_id=a.branch_id AND g.source_id=a.source_id AND g.source_revision=a.source_revision AND g.observer_id=a.observer_id AND g.purpose=a.purpose AND g.audience_kind='PUBLIC' AND g.audience_id IS NULL AND g.valid_until>clock_timestamp()))
				FROM dreamecho_memory.acquisitions a JOIN dreamecho_memory.content_ingress_origins o USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
				JOIN dreamecho_memory.v5_ingress_bindings($1,$2,$3,$4,$5,$6) b ON b.observer_id=a.observer_id AND b.initial_scene_id=$9 AND b.observation_id=a.observation_id AND b.imported_at=a.acquired_at
				WHERE a.tenant_id=$1 AND a.principal_id=$2 AND a.region=$3 AND a.instance_id=$4 AND a.branch_id=$5 AND a.source_id=$6 AND a.source_revision=1 AND a.observer_id=$7 AND a.purpose=$8 AND a.record_id=$10 AND a.acquisition_kind='INITIAL' AND a.event_sequence=0 AND a.acquired_at=o.imported_at AND a.acquired_at<=clock_timestamp() AND o.expires_at>clock_timestamp()
				ORDER BY a.record_id LIMIT 1`
				if e := tx.QueryRow(ctx, q, args(s, ingress.Source.SourceID, actor, purpose, ingress.SceneID, ingressID("acquisition", ingress.Source.SourceID+":"+actor+":"+purpose))...).Scan(&w.AcquisitionID, &w.ObserverCharacterID, &w.Purpose, &w.AcquisitionKind, &w.ObservationID, &w.EventSequence, &acquired, &deadline); e != nil {
					return storageError(e)
				}
				// LEAST ignores SQL NULLs, so independently prove all three current
				// grants instead of treating a non-null origin deadline as permission.
				var metadata bool
				if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission='metadata.read' AND valid_until>clock_timestamp())`, args(s, ingress.Source.SourceID, actor, purpose)...).Scan(&metadata); e != nil {
					return storageError(e)
				}
				allowed, e := r.eligible(ctx, s, ingress.Source, domain.CompileCommand{Projection: "public", Purpose: purpose, ParticipantCharacterIDs: []string{actor}})
				if e != nil {
					return e
				}
				if !metadata || !allowed {
					return domain.ErrBlocked
				}
				w.AcquiredAt = acquired.UTC().Format(time.RFC3339Nano)
				out.Witnesses = append(out.Witnesses, w)
				if deadline.Before(out.ValidUntil) {
					out.ValidUntil = deadline.UTC()
				}
			}
			return nil
		})
		if err != nil {
			return domain.InitialOpeningEvidence{}, err
		}
	}
	return out, nil
}
