package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"reflect"
	"sort"

	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.CommittedExperienceRepository = (*Repository)(nil)

func experienceID(seed string) string {
	h := sha256.Sum256([]byte(seed))
	return "de_observation_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(h[:16])
}

func (r *Repository) CaptureCommittedPublicExperience(ctx context.Context, s ports.Scope, c ports.CaptureCommittedExperience) ([]ports.CommittedExperienceObservation, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	// Both artifacts are read through their actual public source identity. No
	// caller-supplied prose, audience or timestamp is accepted by this method.
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT b.body FROM dreamecho_memory.sources src JOIN dreamecho_memory.source_bodies b ON b.tenant_id=src.tenant_id AND b.principal_id=src.principal_id AND b.region=src.region AND b.instance_id=src.instance_id AND b.branch_id=src.branch_id AND b.source_id=src.source_id AND b.source_revision=src.revision WHERE src.tenant_id=$1 AND src.principal_id=$2 AND src.region=$3 AND src.instance_id=$4 AND src.branch_id=$5 AND src.source_id=$6 AND src.revision=$7 AND src.content_hash=$8 AND src.source_kind='delivery' AND src.observer_id IS NULL AND dreamecho_memory.source_readable(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)`, args(s, c.DeliverySource.SourceID, c.DeliverySource.SourceRevision, c.DeliverySource.ContentHash)...).Scan(&raw)
	if err != nil {
		return nil, storageError(err)
	}
	var plan struct {
		Audience struct {
			Kind                    string
			ParticipantCharacterIDs []string
		}
		OrderedCues []struct {
			Type     string
			Audience struct{ Kind string }
		}
	}
	if json.Unmarshal(raw, &plan) != nil {
		return nil, domain.ErrInvalid
	}
	if plan.Audience.Kind != "public_scene" {
		return []ports.CommittedExperienceObservation{}, nil
	}
	for _, cue := range plan.OrderedCues {
		if cue.Type == "dialogue" && cue.Audience.Kind != "public_scene" {
			return []ports.CommittedExperienceObservation{}, nil
		}
	}
	before := append([]string{}, c.BeforePresent...)
	sort.Strings(before)
	actualAudience := append([]string{}, plan.Audience.ParticipantCharacterIDs...)
	sort.Strings(actualAudience)
	if !reflect.DeepEqual(before, actualAudience) {
		return nil, domain.ErrInvalid
	}
	var scene string
	var roster []string
	err = tx.QueryRow(ctx, `SELECT scene_id,present_character_ids FROM dreamecho_world.committed_experience_snapshots WHERE `+scopeWhere+` AND world_revision=$6 AND creation_xid=pg_current_xact_id()`, args(s, c.BeforeRevision+1)...).Scan(&scene, &roster)
	if err != nil {
		return nil, storageError(err)
	}
	if scene != c.BeforeScene || !reflect.DeepEqual(before, roster) {
		return nil, domain.ErrInvalid
	}
	for _, source := range []ports.ExperienceSource{c.InputSource, c.DeliverySource} {
		_, err = tx.Exec(ctx, `SELECT dreamecho_memory.bind_committed_experience_origin($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, c.TurnID, c.RunID, source.SourceID)...)
		if err != nil {
			return nil, storageError(err)
		}
	}
	result := make([]ports.CommittedExperienceObservation, 0, len(before)*2)
	for _, actor := range before {
		for _, entry := range []struct {
			kind string
			ref  ports.ExperienceSource
		}{{"player_input", c.InputSource}, {"approved_delivery", c.DeliverySource}} {
			ob := ports.CommittedExperienceObservation{ObservationID: experienceID(c.EventID + "\x00" + actor + "\x00" + entry.kind), ObserverID: actor, SceneID: scene, TurnID: c.TurnID, RunID: c.RunID, EventID: c.EventID, Kind: entry.kind, Source: entry.ref}
			err = platform.WithinObserver(ctx, actor, func(ctx context.Context) error {
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.observations(tenant_id,principal_id,region,instance_id,branch_id,observation_id,event_id,observer_id,source_id,source_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT DO NOTHING`, args(s, ob.ObservationID, c.EventID, actor, entry.ref.SourceID, entry.ref.SourceRevision)...)
				if e != nil {
					return e
				}
				// Copy the verified event scope rather than infer the same untyped
				// parameter as both an opaque_id INSERT target and a text predicate.
				_, e = tx.Exec(ctx, `INSERT INTO dreamecho_world.committed_experience_observations(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,event_id,turn_id,run_id,scene_id,source_id,source_revision,content_hash,experience_kind,world_revision,event_sequence,occurred_at) SELECT e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,$6,$7,e.event_id,e.turn_id,e.run_id,$8,$9,$10,$11,$12,e.world_revision,e.event_sequence,e.occurred_at FROM dreamecho_world.events e WHERE e.tenant_id=$1 AND e.principal_id=$2 AND e.region=$3 AND e.instance_id=$4 AND e.branch_id=$5 AND e.event_id=$13 AND e.turn_id=$14 AND e.run_id=$15 AND e.world_revision=$16 ON CONFLICT DO NOTHING`, args(s, ob.ObservationID, actor, scene, entry.ref.SourceID, entry.ref.SourceRevision, entry.ref.ContentHash, entry.kind, c.EventID, c.TurnID, c.RunID, c.BeforeRevision+1)...)
				if e != nil {
					return e
				}
				return tx.QueryRow(ctx, `SELECT event_sequence,world_revision,occurred_at FROM dreamecho_world.committed_experience_observations WHERE `+scopeWhere+` AND observation_id=$6 AND observer_id=$7 AND event_id=$8 AND source_id=$9 AND source_revision=$10 AND content_hash=$11 AND experience_kind=$12`, args(s, ob.ObservationID, actor, c.EventID, entry.ref.SourceID, entry.ref.SourceRevision, entry.ref.ContentHash, entry.kind)...).Scan(&ob.EventSequence, &ob.WorldRevision, &ob.OccurredAt)
			})
			if err != nil {
				return nil, storageError(err)
			}
			result = append(result, ob)
		}
	}
	return result, nil
}
