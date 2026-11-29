package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"unicode/utf8"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.CommittedExperienceRepository = (*Repository)(nil)

func (r *Repository) StoreCommittedExperience(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate) (domain.CommittedExperienceResult, error) {
	if !domain.ValidCommittedExperience(c, actor) {
		return domain.CommittedExperienceResult{}, domain.ErrInvalid
	}
	result := domain.CommittedExperienceResult{ObservationID: c.ObservationID, ObserverID: actor, GroupIDs: []string{}, MemoryIDs: []string{}}
	err := withMemoryObserver(ctx, actor, func(ctx context.Context) error {
		g, err := r.LockGovernance(ctx, s)
		if err != nil {
			return err
		}
		if !g.LearningEnabled {
			return domain.ErrBlocked
		}
		tx, _ := platform.Session(ctx)
		_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,53))`, ingressID("record", s.TenantID+"\x00"+s.PrincipalID+"\x00"+s.Region+"\x00"+s.InstanceID+"\x00"+s.BranchID+"\x00"+c.ObservationID))
		if err != nil {
			return err
		}
		var actual domain.CommittedExperienceCertificate
		err = tx.QueryRow(ctx, `SELECT observation_id,observer_id,scene_id,turn_id,run_id,event_id,experience_kind,source_id,source_revision,content_hash,event_sequence,world_revision,occurred_at FROM dreamecho_world.read_committed_experience_certificate($1,$2,$3,$4,$5,$6,$7)`, args(s, c.ObservationID, actor)...).Scan(&actual.ObservationID, &actual.ObserverID, &actual.SceneID, &actual.TurnID, &actual.RunID, &actual.EventID, &actual.Kind, &actual.Source.SourceID, &actual.Source.SourceRevision, &actual.Source.ContentHash, &actual.EventSequence, &actual.WorldRevision, &actual.OccurredAt)
		if err != nil {
			return storageError(err)
		}
		// DB timestamp lexemes need not match Go's formatting; the actual instant
		// and all immutable source/event fields must match exactly.
		actualAt := actual.OccurredAt
		actual.OccurredAt = c.OccurredAt
		if !actualAt.Equal(c.OccurredAt) || !reflect.DeepEqual(actual, c) {
			return domain.ErrConflict
		}
		if err = r.lockSources(ctx, s, []string{c.Source.SourceID}, true); err != nil {
			return err
		}
		source, err := r.ReadSourceBody(ctx, s, c.Source.SourceID)
		if err != nil {
			return err
		}
		if source.ObserverID != "" || source.Ref.SourceRevision != c.Source.SourceRevision || source.Ref.ContentHash != c.Source.ContentHash || source.Ref.GovernanceRevision.SuppressionEpoch != 0 {
			return domain.ErrBlocked
		}
		var suppressed bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions WHERE `+whereScope+` AND active AND (source_id=$6 OR facet='*'))`, args(s, c.Source.SourceID)...).Scan(&suppressed)
		if err != nil {
			return err
		}
		if suppressed {
			return domain.ErrBlocked
		}
		summary, err := committedStatement(c.Kind, source.Text)
		if err != nil {
			return err
		}
		purposes := []string{"story_generation", "character_response"}
		var count int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.committed_experience_memories WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND policy=$8`, args(s, c.ObservationID, actor, domain.CommittedExperiencePolicy)...).Scan(&count)
		if err != nil {
			return err
		}
		if count != 0 && count != len(purposes) {
			return domain.ErrConflict
		}
		for _, purpose := range purposes {
			seed := c.ObservationID + "\x00" + actor + "\x00" + purpose + "\x00" + domain.CommittedExperiencePolicy
			// The public statement is shared, while each actor's acquisition and
			// L3 remain independent. Do not repeat the same full body per cast member.
			groupID := ingressID("evidencegroup", c.EventID+"\x00"+c.Kind+"\x00"+purpose+"\x00"+domain.CommittedExperiencePolicy)
			memoryID, acquisitionID := ingressID("memory", seed), ingressID("acquisition", seed)
			if count == 0 {
				// Permissions confer use of this actual witnessed public artifact only.
				// They do not extend any source ancestor's grant/expiry/governance.
				source.Ref, err = r.ensureCommittedExperiencePermissions(ctx, s, actor, c, purpose, source.Ref)
				if err != nil {
					return err
				}
				// Grants/acquisition advance the actual source certificate. Refresh it
				// before sealing a complete group and the L3 manifest.
				source.Ref, err = r.ReadSource(ctx, s, c.Source.SourceID)
				if err != nil {
					return err
				}
				component := func(role, text string) domain.EvidenceComponent {
					return domain.EvidenceComponent{Source: source.Ref, Role: role, Text: text, EventSequence: c.EventSequence}
				}
				qualifier := "Observed roleplay content only. The player utterance or approved presentation is not independent verification of described events, persistent semantic truth, or real-account attributes. Preserve every negation, condition and temporal limitation in the complete source statement."
				group := domain.EvidenceGroup{GroupID: groupID, SceneID: c.SceneID, Purpose: purpose, Public: true, ValidFrom: c.OccurredAt, Components: domain.EvidenceComponents{Claim: component("claim", source.Text), SubjectBinding: component("subject_binding", fmt.Sprintf("Actual historical public audience witnessed %s at World event %s, scene %s; no real-account inference.", c.Kind, c.EventID, c.SceneID)), Corrections: []domain.EvidenceComponent{}, Negations: []domain.EvidenceComponent{}, Conditions: []domain.EvidenceComponent{component("condition", qualifier)}, CounterEvidence: []domain.EvidenceComponent{}, TemporalLimits: []domain.EvidenceComponent{component("temporal_limit", "This record establishes an observation at the bound committed event time; it does not assert that a statement remains true thereafter.")}}}
				var groupExists bool
				err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_groups WHERE `+whereScope+` AND group_id=$6)`, args(s, groupID)...).Scan(&groupExists)
				if err != nil {
					return err
				}
				if !groupExists {
					err = r.PutEvidenceGroup(ctx, s, group)
				}
				if err != nil {
					return err
				}
				g, err = r.LockGovernance(ctx, s)
				if err != nil {
					return err
				}
				source.Ref, err = r.ReadSource(ctx, s, c.Source.SourceID)
				if err != nil {
					return err
				}
				manifest, err := makeManifest([]domain.SourceRef{source.Ref}, g.Revision)
				if err != nil {
					return err
				}
				projection := map[string]any{"schemaVersion": "2", "memoryId": memoryID, "ownerPrincipalId": s.PrincipalID, "scope": scopeIdentity(s), "observerCharacterId": actor, "sourceManifest": manifest, "governanceRevision": g.Revision, "recordedAt": g.CutoffAt.UTC(), "validPeriod": map[string]any{"startsAt": c.OccurredAt.UTC()}, "lifecycle": "active", "revision": uint64(1), "layer": "l3_episodic", "eventSequence": c.EventSequence, "observationId": c.ObservationID, "eventSummary": summary, "acquisitionId": acquisitionID, "evidenceGroups": []string{groupID}}
				raw, _ := json.Marshal(projection)
				if err = r.PutMemoryRecord(ctx, s, domain.MemoryRecord{MemoryID: memoryID, Layer: "L3", SubjectKind: "CHARACTER", SubjectID: actor, ObserverID: actor, SourceID: source.Ref.SourceID, SourceRevision: source.Ref.SourceRevision, EvidenceStatus: "claimed", Projection: raw, EventTime: c.OccurredAt, ValidFrom: c.OccurredAt, CommitTurnID: c.TurnID, CommitRunID: c.RunID}); err != nil {
					return err
				}
				_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.committed_experience_memories(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,purpose,policy,group_id,memory_id,acquisition_id,source_id,source_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args(s, c.ObservationID, actor, purpose, domain.CommittedExperiencePolicy, groupID, memoryID, acquisitionID, source.Ref.SourceID, source.Ref.SourceRevision)...)
				if err != nil {
					return err
				}
			} else {
				var valid bool
				err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.committed_experience_memories WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND purpose=$8 AND policy=$9 AND group_id=$10 AND memory_id=$11 AND acquisition_id=$12 AND source_id=$13 AND source_revision=$14)`, args(s, c.ObservationID, actor, purpose, domain.CommittedExperiencePolicy, groupID, memoryID, acquisitionID, c.Source.SourceID, c.Source.SourceRevision)...).Scan(&valid)
				if err != nil {
					return err
				}
				if !valid {
					return domain.ErrConflict
				}
			}
			result.GroupIDs = append(result.GroupIDs, groupID)
			result.MemoryIDs = append(result.MemoryIDs, memoryID)
		}
		result.AlreadyStored = count == len(purposes)
		return nil
	})
	if err != nil {
		return domain.CommittedExperienceResult{}, err
	}
	return result, nil
}

func committedStatement(kind, body string) (string, error) {
	label := "Observed player input (roleplay statement, not verified account fact):\n"
	if kind == "approved_delivery" {
		label = "Observed approved presentation (not independent confirmation of its claims):\n"
	} else if kind != "player_input" {
		return "", domain.ErrInvalid
	}
	if !utf8.ValidString(body) || len(body) == 0 {
		return "", domain.ErrInvalid
	}
	result := label + body
	if utf8.RuneCountInString(result) > 16384 {
		return "", domain.ErrBudget
	}
	return result, nil
}
