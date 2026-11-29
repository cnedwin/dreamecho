package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"reflect"
	"unicode/utf8"
)

var _ ports.RecentExperienceRepository = (*Repository)(nil)

func recentSeed(c domain.CommittedExperienceCertificate, actor, purpose string) string {
	return c.ObservationID + "\x00" + actor + "\x00" + purpose + "\x00" + domain.CommittedExperiencePolicy
}
func recentGroupID(c domain.CommittedExperienceCertificate, purpose string) string {
	return ingressID("evidencegroup", c.EventID+"\x00"+c.Kind+"\x00"+purpose+"\x00"+domain.CommittedExperiencePolicy)
}
func (r *Repository) verifyRecentCertificate(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var actual domain.CommittedExperienceCertificate
	e = tx.QueryRow(ctx, `SELECT observation_id,observer_id,scene_id,turn_id,run_id,event_id,experience_kind,source_id,source_revision,content_hash,event_sequence,world_revision,occurred_at FROM dreamecho_world.read_committed_experience_certificate($1,$2,$3,$4,$5,$6,$7)`, args(s, c.ObservationID, actor)...).Scan(&actual.ObservationID, &actual.ObserverID, &actual.SceneID, &actual.TurnID, &actual.RunID, &actual.EventID, &actual.Kind, &actual.Source.SourceID, &actual.Source.SourceRevision, &actual.Source.ContentHash, &actual.EventSequence, &actual.WorldRevision, &actual.OccurredAt)
	if e != nil {
		return storageError(e)
	}
	at := actual.OccurredAt
	actual.OccurredAt = c.OccurredAt
	if !at.Equal(c.OccurredAt) || !reflect.DeepEqual(actual, c) {
		return domain.ErrConflict
	}
	return nil
}

// A complete existing first acquisition is reused verbatim. A missing/expired
// grant is a revocation, never an invitation to INSERT it again. The only new
// set is certified by World in the actual current TxB before its first INSERT.
// Both callers hold the governed branch and exact source locks in this actor scope.
func (r *Repository) ensureCommittedExperiencePermissions(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate, purpose string, ref domain.SourceRef, revision domain.GovernanceRevision) (domain.SourceRef, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ref, e
	}
	seed := recentSeed(c, actor, purpose)
	acquisition := ingressID("acquisition", seed)
	metadata, generation, private, disclosure := ingressID("record", seed+"metadata.read"), ingressID("record", seed+"generation.use"), ingressID("record", seed+"private_body.read"), ingressID("record", seed+"disclosure")
	var identity, complete bool
	e = tx.QueryRow(ctx, `SELECT (a.source_id,a.source_revision,a.content_hash,a.event_sequence,a.occurred_at,a.acquisition_id,a.metadata_grant_id,a.generation_grant_id,a.private_grant_id,a.disclosure_grant_id)=($9,$10,$11,$12,$13,$14,$15,$16,$17,$18),dreamecho_memory.recent_first_acquisition_complete(a) FROM dreamecho_memory.recent_first_acquisitions a WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND purpose=$8`, args(s, c.ObservationID, actor, purpose, ref.SourceID, ref.SourceRevision, ref.ContentHash, c.EventSequence, c.OccurredAt, acquisition, metadata, generation, private, disclosure)...).Scan(&identity, &complete)
	if e == nil {
		if !identity {
			return ref, domain.ErrConflict
		}
		if !complete {
			return ref, domain.ErrBlocked
		}
		return r.readSource(ctx, s, ref.SourceID, revision)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return ref, storageError(e)
	}
	var current bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_world.committed_experience_is_current($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, c.ObservationID, actor, ref.SourceID, ref.SourceRevision, ref.ContentHash)...).Scan(&current)
	if e != nil {
		return ref, storageError(e)
	}
	if !current {
		return ref, domain.ErrBlocked
	}
	// The previous purpose's writes advance the journal. Read the scoped
	// permission epoch for this purpose under the already held locks.
	var epoch uint64
	e = tx.QueryRow(ctx, `SELECT coalesce(max(sequence),0) FROM dreamecho_memory.source_changes WHERE `+whereScope+` AND change_kind='PERMISSION'`, args(s)...).Scan(&epoch)
	if e != nil {
		return ref, storageError(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.recent_first_acquisitions(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,purpose,source_id,source_revision,content_hash,event_sequence,occurred_at,acquisition_id,metadata_grant_id,generation_grant_id,private_grant_id,disclosure_grant_id,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, args(s, c.ObservationID, actor, purpose, ref.SourceID, ref.SourceRevision, ref.ContentHash, c.EventSequence, c.OccurredAt, acquisition, metadata, generation, private, disclosure, epoch)...)
	if e != nil {
		return ref, storageError(e)
	}
	if e = r.RecordAcquisition(ctx, s, domain.Acquisition{AcquisitionID: acquisition, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ObserverID: actor, Purpose: purpose, Kind: "witnessed", ObservationID: c.ObservationID, EventSequence: c.EventSequence, AcquiredAt: c.OccurredAt}); e != nil {
		return ref, e
	}
	// PostgreSQL authorizes each row and closes the exact permission set at commit.
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants
		(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch)
		VALUES ($1,$2,$3,$4,$5,$11,$6,$7,$8,$9,'metadata.read','infinity',$10),
		       ($1,$2,$3,$4,$5,$12,$6,$7,$8,$9,'generation.use','infinity',$10),
		       ($1,$2,$3,$4,$5,$13,$6,$7,$8,$9,'private_body.read','infinity',$10)`,
		args(s, ref.SourceID, ref.SourceRevision, actor, purpose, epoch, metadata, generation, private)...)
	if e != nil {
		return ref, storageError(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.disclosure_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,audience_kind,audience_id,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'PUBLIC',NULL,'infinity')`, args(s, disclosure, ref.SourceID, ref.SourceRevision, actor, purpose)...)
	if e != nil {
		return ref, storageError(e)
	}
	return r.readSource(ctx, s, ref.SourceID, revision)
}
func recentGroup(c domain.CommittedExperienceCertificate, purpose string, source domain.SourceContent) domain.EvidenceGroup {
	component := func(role, text string) domain.EvidenceComponent {
		return domain.EvidenceComponent{Source: source.Ref, Role: role, Text: text, EventSequence: c.EventSequence}
	}
	qualifier := "Observed roleplay content only. The player utterance or approved presentation is not independent verification of described events, persistent semantic truth, or real-account attributes. Preserve every negation, condition and temporal limitation in the complete source statement."
	return domain.EvidenceGroup{GroupID: recentGroupID(c, purpose), SceneID: c.SceneID, Purpose: purpose, Public: true, ValidFrom: c.OccurredAt, Components: domain.EvidenceComponents{Claim: component("claim", source.Text), SubjectBinding: component("subject_binding", fmt.Sprintf("Actual historical public audience witnessed %s at World event %s, scene %s; no real-account inference.", c.Kind, c.EventID, c.SceneID)), Corrections: []domain.EvidenceComponent{}, Negations: []domain.EvidenceComponent{}, Conditions: []domain.EvidenceComponent{component("condition", qualifier)}, CounterEvidence: []domain.EvidenceComponent{}, TemporalLimits: []domain.EvidenceComponent{component("temporal_limit", "This record establishes an observation at the bound committed event time; it does not assert that a statement remains true thereafter.")}}}
}
func recentGroupFits(group domain.EvidenceGroup) bool {
	if !utf8.ValidString(group.Components.Claim.Text) || len(group.Components.Claim.Text) == 0 || utf8.RuneCountInString(group.Components.Claim.Text) > domain.RecentSessionMaxStatementRunes {
		return false
	}
	raw, e := json.Marshal(group.Components)
	return e == nil && len(raw) <= domain.RecentSessionMaxGroupBytes
}

// Exact original claim/binding/qualifiers are retained. Legitimate appended
// corrections remain part of the group; they are never replaced by this stage.
func recentGroupCompatible(actual, expected domain.EvidenceComponents, ref domain.SourceRef) bool {
	actual = normalizeComponents(actual, map[string]domain.SourceRef{ref.SourceID: ref})
	expected = normalizeComponents(expected, map[string]domain.SourceRef{ref.SourceID: ref})
	if !reflect.DeepEqual(actual.Claim, expected.Claim) || !reflect.DeepEqual(actual.SubjectBinding, expected.SubjectBinding) {
		return false
	}
	prefix := func(a, b []domain.EvidenceComponent) bool {
		if len(a) < len(b) {
			return false
		}
		for n := range b {
			if !reflect.DeepEqual(a[n], b[n]) {
				return false
			}
		}
		return true
	}
	return prefix(actual.Corrections, expected.Corrections) && prefix(actual.Negations, expected.Negations) && prefix(actual.Conditions, expected.Conditions) && prefix(actual.CounterEvidence, expected.CounterEvidence) && prefix(actual.TemporalLimits, expected.TemporalLimits)
}
func (r *Repository) ensureCommittedRecentGroup(ctx context.Context, s domain.Scope, group domain.EvidenceGroup, ref domain.SourceRef) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var scene, purpose, observer string
	var public bool
	var raw []byte
	// Timestamps are verified by SQL equality, not a Go lexeme/default rewrite.
	var identity bool
	e = tx.QueryRow(ctx, `SELECT scene_id,purpose,public,coalesce(observer_id,''),components,valid_from=$7 AND valid_until IS NULL FROM dreamecho_memory.evidence_groups WHERE `+whereScope+` AND group_id=$6`, args(s, group.GroupID, group.ValidFrom)...).Scan(&scene, &purpose, &public, &observer, &raw, &identity)
	if errors.Is(e, pgx.ErrNoRows) {
		return r.PutEvidenceGroup(ctx, s, group)
	}
	if e != nil {
		return storageError(e)
	}
	var actual domain.EvidenceComponents
	if json.Unmarshal(raw, &actual) != nil || scene != group.SceneID || purpose != group.Purpose || !public || observer != "" || !identity || !recentGroupCompatible(actual, group.Components, ref) {
		return domain.ErrConflict
	}
	var linked bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources WHERE `+whereScope+` AND group_id=$6 AND source_id=$7 AND source_revision=$8)`, args(s, group.GroupID, ref.SourceID, ref.SourceRevision)...).Scan(&linked)
	if e != nil {
		return storageError(e)
	}
	if !linked {
		return domain.ErrConflict
	}
	return nil
}
func (r *Repository) admitCommittedRecentExperience(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate) (domain.RecentExperienceResult, error) {
	result := domain.RecentExperienceResult{ObservationID: c.ObservationID, ObserverID: actor, SourceID: c.Source.SourceID, Disposition: "admitted", Reason: "complete_statement", GroupIDs: []string{}, AcquisitionIDs: []string{}}
	if !domain.ValidCommittedExperience(c, actor) {
		return result, domain.ErrInvalid
	}
	e := withMemoryObserver(ctx, actor, func(ctx context.Context) error {
		governance, e := r.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		if e := r.verifyRecentCertificate(ctx, s, actor, c); e != nil {
			return e
		}
		if e := r.lockSources(ctx, s, []string{c.Source.SourceID}, true); e != nil {
			return e
		}
		ref, e := r.readSource(ctx, s, c.Source.SourceID, governance.Revision)
		if e != nil {
			return e
		}
		source, e := readSourceBodyForRef(ctx, s, ref)
		if e != nil {
			return e
		}
		if source.ObserverID != "" || source.Ref.SourceRevision != c.Source.SourceRevision || source.Ref.ContentHash != c.Source.ContentHash || (c.Kind == "player_input" && source.Kind != "message") || (c.Kind == "approved_delivery" && source.Kind != "delivery") || source.Ref.GovernanceRevision.SuppressionEpoch != 0 {
			return domain.ErrBlocked
		}
		tx, _ := platform.Session(ctx)
		var current bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE `+whereScope+` AND read_ready AND generation_ready)AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions WHERE `+whereScope+` AND active AND(source_id=$6 OR facet='*'))`, args(s, c.Source.SourceID)...).Scan(&current)
		if e != nil {
			return e
		}
		if !current {
			return domain.ErrBlocked
		}
		for _, purpose := range []string{"story_generation", "character_response"} {
			source.Ref, e = r.ensureCommittedExperiencePermissions(ctx, s, actor, c, purpose, source.Ref, governance.Revision)
			if e != nil {
				return e
			}
			group := recentGroup(c, purpose, source)
			state := "ADMITTED"
			var groupID any = group.GroupID
			if !recentGroupFits(group) {
				state = "WHOLE_GROUP_EXCLUDED"
				groupID = nil
				result.Disposition = "whole_group_excluded"
				result.Reason = "statement_budget"
			} else {
				if e = r.ensureCommittedRecentGroup(ctx, s, group, source.Ref); e != nil {
					return e
				}
				result.GroupIDs = append(result.GroupIDs, group.GroupID)
			}
			seed := recentSeed(c, actor, purpose)
			acq := ingressID("acquisition", seed)
			result.AcquisitionIDs = append(result.AcquisitionIDs, acq)
			var existing bool
			e = tx.QueryRow(ctx, `SELECT event_id=$9 AND scene_id=$10 AND source_id=$11 AND source_revision=$12 AND content_hash=$13 AND acquisition_id=$14 AND state=$15 AND group_id IS NOT DISTINCT FROM $16::text FROM dreamecho_memory.recent_session_admissions WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND purpose=$8 AND policy='committed_recent_session.v1'`, args(s, c.ObservationID, actor, purpose, c.EventID, c.SceneID, c.Source.SourceID, c.Source.SourceRevision, c.Source.ContentHash, acq, state, groupID)...).Scan(&existing)
			if errors.Is(e, pgx.ErrNoRows) {
				_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.recent_session_admissions(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,purpose,policy,permission_policy,turn_id,run_id,event_id,scene_id,source_id,source_revision,content_hash,experience_kind,event_sequence,world_revision,occurred_at,acquisition_id,metadata_grant_id,generation_grant_id,private_grant_id,disclosure_grant_id,state,group_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'committed_recent_session.v1',$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27)`, args(s, c.ObservationID, actor, purpose, domain.CommittedExperiencePolicy, c.TurnID, c.RunID, c.EventID, c.SceneID, c.Source.SourceID, c.Source.SourceRevision, c.Source.ContentHash, c.Kind, c.EventSequence, c.WorldRevision, c.OccurredAt, acq, ingressID("record", seed+"metadata.read"), ingressID("record", seed+"generation.use"), ingressID("record", seed+"private_body.read"), ingressID("record", seed+"disclosure"), state, groupID)...)
			} else if e == nil && !existing {
				return domain.ErrConflict
			}
			if e != nil {
				return storageError(e)
			}
		}
		return nil
	})
	if e != nil {
		return domain.RecentExperienceResult{}, e
	}
	return result, nil
}

func (r *Repository) AdmitCommittedRecentExperience(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate) (domain.RecentExperienceResult, error) {
	empty := domain.RecentExperienceResult{ObservationID: c.ObservationID, ObserverID: actor, SourceID: c.Source.SourceID, Disposition: "held", Reason: "current_source_unavailable", GroupIDs: []string{}, AcquisitionIDs: []string{}}
	if !domain.ValidCommittedExperience(c, actor) {
		return empty, domain.ErrInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `SAVEPOINT dreamecho_recent_admission`); e != nil {
		return empty, e
	}
	result, e := r.admitCommittedRecentExperience(ctx, s, actor, c)
	if e != nil {
		if _, q := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT dreamecho_recent_admission`); q != nil {
			return empty, q
		}
		if _, q := tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_recent_admission`); q != nil {
			return empty, q
		}
		if errors.Is(e, domain.ErrBlocked) || errors.Is(e, domain.ErrNotFound) || errors.Is(e, domain.ErrBudget) {
			out := domain.CommittedExperienceProjectionResult{ObservationID: c.ObservationID, ObserverID: actor, Disposition: "held", Reason: "current_source_unavailable"}
			return empty, r.recordRecentProjectionDisposition(ctx, s, actor, c, out)
		}
		return empty, e
	}
	if _, e = tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_recent_admission`); e != nil {
		return empty, e
	}
	return result, nil
}
func (r *Repository) recordRecentProjectionDisposition(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate, out domain.CommittedExperienceProjectionResult) error {
	return withMemoryObserver(ctx, actor, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var disposition, reason string
		e = tx.QueryRow(ctx, `SELECT disposition,reason FROM dreamecho_memory.recent_projection_dispositions WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND policy=$8`, args(s, c.ObservationID, actor, domain.CommittedExperiencePolicy)...).Scan(&disposition, &reason)
		if errors.Is(e, pgx.ErrNoRows) {
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.recent_projection_dispositions(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,policy,source_id,source_revision,content_hash,disposition,reason)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, args(s, c.ObservationID, actor, domain.CommittedExperiencePolicy, c.Source.SourceID, c.Source.SourceRevision, c.Source.ContentHash, out.Disposition, out.Reason)...)
			return storageError(e)
		}
		if e != nil {
			return storageError(e)
		}
		if disposition == "complete" || (disposition == out.Disposition && reason == out.Reason) {
			return nil
		}
		_, e = tx.Exec(ctx, `UPDATE dreamecho_memory.recent_projection_dispositions SET disposition=$9,reason=$10,recorded_at=clock_timestamp()WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND policy=$8`, args(s, c.ObservationID, actor, domain.CommittedExperiencePolicy, out.Disposition, out.Reason)...)
		return storageError(e)
	})
}

// Savepoints isolate a whole certificate, including any permission/evidence
// writes. A handled budget/source hold cannot leave half a certificate behind.
func (r *Repository) ProjectCommittedExperience(ctx context.Context, s domain.Scope, actor string, c domain.CommittedExperienceCertificate) (domain.CommittedExperienceProjectionResult, error) {
	out := domain.CommittedExperienceProjectionResult{ObservationID: c.ObservationID, ObserverID: actor, Disposition: "complete", Reason: "processed"}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SAVEPOINT dreamecho_recent_projection`); e != nil {
		return out, e
	}
	result, e := r.StoreCommittedExperience(ctx, s, actor, c)
	if e != nil {
		if _, rollback := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT dreamecho_recent_projection`); rollback != nil {
			return out, rollback
		}
		if _, release := tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_recent_projection`); release != nil {
			return out, release
		}
		if errors.Is(e, domain.ErrBudget) {
			out.Disposition = "whole_group_excluded"
			out.Reason = "statement_budget"
			return out, r.recordRecentProjectionDisposition(ctx, s, actor, c, out)
		}
		if errors.Is(e, domain.ErrBlocked) || errors.Is(e, domain.ErrNotFound) {
			out.Disposition = "held"
			out.Reason = "current_source_unavailable"
			return out, r.recordRecentProjectionDisposition(ctx, s, actor, c, out)
		}
		return out, e
	}
	if _, e = tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_recent_projection`); e != nil {
		return out, e
	}
	out.Result = &result
	return out, r.recordRecentProjectionDisposition(ctx, s, actor, c, out)
}

func (r *Repository) SummarizeCommittedExperienceProjections(ctx context.Context, s domain.Scope, certificates []domain.CommittedExperienceCertificate) (domain.CommittedExperienceProjectionSummary, error) {
	out := domain.CommittedExperienceProjectionSummary{}
	if len(certificates) > 64 {
		return out, domain.ErrInvalid
	}
	seen := map[string]bool{}
	for _, c := range certificates {
		key := c.ObservationID + "\x00" + c.ObserverID
		if !domain.ValidCommittedExperience(c, c.ObserverID) || seen[key] {
			return out, domain.ErrInvalid
		}
		seen[key] = true
		e := withMemoryObserver(ctx, c.ObserverID, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			var disposition string
			e = tx.QueryRow(ctx, `SELECT disposition FROM dreamecho_memory.recent_projection_dispositions WHERE `+whereScope+` AND observation_id=$6 AND observer_id=$7 AND policy=$8 AND source_id=$9 AND source_revision=$10 AND content_hash=$11`, args(s, c.ObservationID, c.ObserverID, domain.CommittedExperiencePolicy, c.Source.SourceID, c.Source.SourceRevision, c.Source.ContentHash)...).Scan(&disposition)
			if errors.Is(e, pgx.ErrNoRows) {
				out.Unprocessed++
				return nil
			}
			if e != nil {
				return storageError(e)
			}
			switch disposition {
			case "complete":
				out.Complete++
			case "whole_group_excluded":
				out.WholeGroupExcluded++
			case "held":
				out.Held++
			default:
				return domain.ErrConflict
			}
			return nil
		})
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
