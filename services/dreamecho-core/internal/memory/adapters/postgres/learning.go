package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.LearningRepository = (*Repository)(nil)
var _ ports.CommittedSourceRepository = (*Repository)(nil)

func learningBodyHash(text string) string {
	value := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(value[:])
}

func (r *Repository) CommittedLearningStatus(ctx context.Context, s domain.Scope, sourceID, turnID, runID string) (bool, error) {
	g, err := r.LockGovernanceMetadata(ctx, s)
	if err != nil {
		return false, err
	}
	if !g.LearningEnabled {
		return false, nil
	}
	tx, _ := platform.Session(ctx)
	var ready bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_commitments WHERE "+whereScope+" AND source_id=$6 AND turn_id=$7 AND run_id=$8)", args(s, sourceID, turnID, runID)...).Scan(&ready)
	return ready, err
}

func (r *Repository) RegisterCommittedSources(ctx context.Context, s domain.Scope, turnID, runID string, ids []string) error {
	if _, err := r.LockGovernance(ctx, s); err != nil {
		return err
	}
	tx, _ := platform.Session(ctx)
	for _, id := range ids {
		_, err := tx.Exec(ctx, "INSERT INTO dreamecho_memory.source_commitments(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,turn_id,run_id) SELECT tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,turn_id,run_id FROM dreamecho_memory.source_origins WHERE "+whereScope+" AND source_id=$6 AND turn_id=$7 AND run_id=$8 ON CONFLICT DO NOTHING", args(s, id, turnID, runID)...)
		if err != nil {
			return storageError(err)
		}
	}
	return nil
}

func (r *Repository) InspectLearning(ctx context.Context, s domain.Scope, c domain.LearningCommand, fingerprint string) (result domain.LearningReceipt, err error) {
	err = withMemoryObserver(ctx, c.Candidate.ObserverID, func(tx context.Context) error {
		var e error
		result, e = r.inspectLearning(tx, s, c, fingerprint)
		return e
	})
	return
}

func (r *Repository) inspectLearning(ctx context.Context, s domain.Scope, c domain.LearningCommand, fingerprint string) (domain.LearningReceipt, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LearningReceipt{}, err
	}
	out := domain.LearningReceipt{CandidateID: c.Candidate.CandidateID, ObserverID: c.Candidate.ObserverID}
	err = tx.QueryRow(ctx, "SELECT request_fingerprint,policy_version,disposition,reason,coalesce(memory_id,''),coalesce(fact_id,''),recorded_at FROM dreamecho_memory.learning_receipts WHERE "+whereScope+" AND candidate_id=$6 AND observer_id=$7", args(s, c.Candidate.CandidateID, c.Candidate.ObserverID)...).Scan(&out.RequestFingerprint, &out.PolicyVersion, &out.Disposition, &out.Reason, &out.MemoryID, &out.FactID, &out.RecordedAt)
	if err != nil {
		return out, storageError(err)
	}
	if out.RequestFingerprint != fingerprint {
		return domain.LearningReceipt{}, domain.ErrConflict
	}
	return out, nil
}

func (r *Repository) LoadLearningSnapshot(ctx context.Context, s domain.Scope, c domain.LearningCommand) (result domain.LearningSnapshot, err error) {
	err = withMemoryObserver(ctx, c.Candidate.ObserverID, func(tx context.Context) error { var e error; result, e = r.loadLearningSnapshot(tx, s, c); return e })
	return
}

func (r *Repository) loadLearningSnapshot(ctx context.Context, s domain.Scope, c domain.LearningCommand) (domain.LearningSnapshot, error) {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return domain.LearningSnapshot{}, err
	}
	out := domain.LearningSnapshot{Scope: s, ObserverID: c.Candidate.ObserverID, TurnID: c.TurnID, RunID: c.RunID, Now: g.CutoffAt, RunDeadline: c.RunDeadline, Governance: g}
	tx, _ := platform.Session(ctx)
	// A source origin is insufficient: the commitment's deferred FK proves the
	// original business receipt. No query crosses into Interaction's tables.
	var committed bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_commitments WHERE "+whereScope+" AND source_id=$6 AND turn_id=$7 AND run_id=$8)", args(s, c.CandidateSourceID, c.TurnID, c.RunID)...).Scan(&committed)
	if err != nil {
		return out, err
	}
	if !committed {
		return out, domain.ErrConflict
	}
	if _, err = r.ReadSource(ctx, s, c.CandidateSourceID); err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, "SELECT facet,purpose,coalesce(source_id,'') FROM dreamecho_memory.profile_suppressions WHERE "+whereScope+" AND active AND (observer_id IS NULL OR observer_id=$6) ORDER BY suppression_id LIMIT 1025", args(s, c.Candidate.ObserverID)...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var x domain.LearningSuppression
		if err = rows.Scan(&x.Facet, &x.Purpose, &x.SourceID); err != nil {
			rows.Close()
			return out, err
		}
		out.Suppressions = append(out.Suppressions, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Suppressions) > 1024 {
		return out, domain.ErrBudget
	}
	if err = r.loadConclusionSuppressions(ctx, s, c.Candidate, &out); err != nil {
		return out, err
	}
	// Load each complete, governed group before reading source bodies. A missing
	// qualifier is represented as an unadmitted basis and holds the whole group.
	for _, id := range c.Candidate.EvidenceGroupIDs {
		var raw []byte
		var groupUntil *time.Time
		err = tx.QueryRow(ctx, "SELECT components,valid_until FROM dreamecho_memory.evidence_groups WHERE "+whereScope+" AND group_id=$6 AND scene_id=$7 AND purpose=$8 AND (public OR observer_id=$9) AND valid_from<=statement_timestamp() AND (valid_until IS NULL OR valid_until>statement_timestamp())", args(s, id, c.SceneID, c.Candidate.Purpose, c.Candidate.ObserverID)...).Scan(&raw, &groupUntil)
		if err != nil {
			if errors.Is(storageError(err), domain.ErrNotFound) {
				continue
			}
			return out, err
		}
		var all domain.EvidenceComponents
		if json.Unmarshal(raw, &all) != nil {
			return out, domain.ErrInvalid
		}
		for _, component := range components(all) {
			if len(out.Evidence) >= domain.MaxLearningEvidence {
				return out, domain.ErrBudget
			}
			basis := domain.LearningEvidence{Source: component.Source, EvidenceGroupID: id, CounterEvidence: component.Role == "counterexample" || component.Role == "correction", EventSequence: component.EventSequence}
			basis.ValidUntil = groupUntil
			current, e := r.ReadSource(ctx, s, component.Source.SourceID)
			if e != nil {
				if !errors.Is(e, domain.ErrNotFound) && !errors.Is(e, domain.ErrBlocked) {
					return out, e
				}
				out.Evidence = append(out.Evidence, basis)
				continue
			}
			basis.Source = current
			if current.SourceRevision != component.Source.SourceRevision || current.ContentHash != component.Source.ContentHash {
				out.Evidence = append(out.Evidence, basis)
				continue
			}
			e = tx.QueryRow(ctx, "SELECT a.record_id,a.observation_id,a.event_sequence,a.acquired_at,x.source_kind,o.turn_id,o.run_id FROM dreamecho_memory.acquisitions a JOIN dreamecho_memory.sources x USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) JOIN dreamecho_memory.source_commitments o USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) WHERE a.tenant_id=$1 AND a.principal_id=$2 AND a.region=$3 AND a.instance_id=$4 AND a.branch_id=$5 AND a.source_id=$6 AND a.source_revision=$7 AND a.observer_id=$8 AND a.purpose=$9 AND a.observation_id IS NOT NULL AND a.acquired_at<=statement_timestamp() ORDER BY a.acquired_at,a.record_id LIMIT 1", args(s, current.SourceID, current.SourceRevision, c.Candidate.ObserverID, c.Candidate.Purpose)...).Scan(&basis.AcquisitionID, &basis.ObservationID, &basis.EventSequence, &basis.ObservedAt, &basis.Kind, &basis.OriginTurnID, &basis.OriginRunID)
			if e != nil {
				if !errors.Is(storageError(e), domain.ErrNotFound) {
					return out, e
				}
				allowed, commandErr := r.loadStoryStatementEvidence(ctx, s, current, c.Candidate.ObserverID, c.Candidate.Purpose, &basis)
				if commandErr != nil { return out, commandErr }
				if !allowed { basis.Complete = false }
				out.Evidence = append(out.Evidence, basis)
				continue
			}
			basis.Acquired = true
			basis.Complete = true
			basis.GenerationAllowed, e = r.eligible(ctx, s, current, domain.CompileCommand{ObserverID: c.Candidate.ObserverID, Projection: "private", Purpose: c.Candidate.Purpose})
			if e != nil {
				return out, e
			}
			out.Evidence = append(out.Evidence, basis)
		}
	}
	return out, nil
}

func learningPeriod(d domain.LearningDecision) map[string]any {
	v := map[string]any{"startsAt": d.ValidFrom.UTC()}
	if d.ValidUntil != nil {
		v["endsAt"] = d.ValidUntil.UTC()
	}
	return v
}

func (r *Repository) StoreLearning(ctx context.Context, s domain.Scope, w domain.LearningWrite) (result domain.LearningReceipt, err error) {
	err = withMemoryObserver(ctx, w.Command.Candidate.ObserverID, func(tx context.Context) error { var e error; result, e = r.storeLearning(tx, s, w); return e })
	return
}

func (r *Repository) storeLearning(ctx context.Context, s domain.Scope, w domain.LearningWrite) (domain.LearningReceipt, error) {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return domain.LearningReceipt{}, err
	}
	if g.Revision != w.Governance.Revision || g.SourceSequence != w.Governance.SourceSequence || g.ProfileRevision != w.Governance.ProfileRevision {
		return domain.LearningReceipt{}, domain.ErrConflict
	}
	c, d := w.Command, w.Decision
	out := domain.LearningReceipt{CandidateID: c.Candidate.CandidateID, ObserverID: c.Candidate.ObserverID, RequestFingerprint: w.RequestFingerprint, PolicyVersion: "dreamecho.memory.learning.v1", Disposition: d.Disposition, Reason: d.Reason}
	if prior, e := r.InspectLearning(ctx, s, c, w.RequestFingerprint); e == nil {
		return prior, nil
	} else if !errors.Is(e, domain.ErrNotFound) {
		return out, e
	}
	if d.Disposition == "accepted" {
		if !g.LearningEnabled || d.MemoryID == "" || len(d.Sources) == 0 || len(d.Sources) > 32 {
			return out, domain.ErrInvalid
		}
		sourceID := domain.LearningDerivedSourceID(d.MemoryID)
		_, err = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: sourceID, Kind: "memory", ObserverID: c.Candidate.ObserverID, BodyHash: learningBodyHash(d.Summary), Text: d.Summary, OriginTurnID: c.TurnID, OriginRunID: c.RunID})
		if err != nil {
			return out, err
		}
		parents := map[string]bool{c.CandidateSourceID: true}
		for _, ref := range d.Sources {
			parents[ref.SourceID] = true
		}
		ordered := []string{}
		for id := range parents {
			ordered = append(ordered, id)
		}
		sort.Strings(ordered)
		for _, id := range ordered {
			if err = r.AddDependency(ctx, s, id, sourceID); err != nil {
				return out, err
			}
		}
		g, err = r.LockGovernance(ctx, s)
		if err != nil {
			return out, err
		}
		// Admit positive rights before sealing the immutable record manifest.
		// Later PERMISSION changes invalidate old SourceRefs; a newly learned
		// record must not be born with a stale governance certificate.
		bornSource, err := r.ReadSource(ctx, s, sourceID)
		if err != nil {
			return out, err
		}
		// Permission to reuse the accepted private cognition is explicit. This
		// does not manufacture a new World observation or KnowledgeAcquisition.
		for _, permission := range []string{"metadata.read", "generation.use", "private_body.read"} {
			current, e := r.LockGovernance(ctx, s)
			if e != nil {
				return out, e
			}
			if err = r.GrantSource(ctx, s, domain.SourceGrant{GrantID: domain.LearningGrantID(d.MemoryID, permission), SourceID: sourceID, ObserverID: c.Candidate.ObserverID, Purpose: d.Purpose, Permission: permission, SourceRevision: bornSource.SourceRevision, PermissionRevision: current.Revision.PermissionRevision, ValidUntil: *d.ValidUntil}); err != nil {
				return out, err
			}
		}
		g, err = r.LockGovernance(ctx, s)
		if err != nil {
			return out, err
		}
		// The raw multi-actor candidate stays an erasure ancestor, not an actor
		// context source. It may contain other actors' private proposals.
		refs := []domain.SourceRef{}
		for _, basis := range d.Sources {
			ref, e := r.ReadSource(ctx, s, basis.SourceID)
			if e != nil {
				return out, e
			}
			refs = append(refs, ref)
		}
		primaryRef, e := r.ReadSource(ctx, s, sourceID)
		if e != nil {
			return out, e
		}
		refs = append(refs, primaryRef)
		manifest, e := makeManifest(refs, g.Revision)
		if e != nil {
			return out, e
		}
		primary := domain.SourceRef{}
		for _, ref := range refs {
			if ref.SourceID == sourceID {
				primary = ref
			}
		}
		currentByID := map[string]domain.SourceRef{}
		for _, ref := range refs {
			currentByID[ref.SourceID] = ref
		}
		factSources := []domain.SourceRef{}
		for _, ref := range d.Sources {
			factSources = append(factSources, currentByID[ref.SourceID])
		}
		projection := map[string]any{"memoryId": d.MemoryID, "ownerPrincipalId": s.PrincipalID, "scope": scopeIdentity(s), "observerCharacterId": c.Candidate.ObserverID, "sourceManifest": manifest, "governanceRevision": g.Revision, "recordedAt": g.CutoffAt.UTC(), "validPeriod": learningPeriod(d), "lifecycle": "active", "revision": 1}
		switch d.Layer {
		case "L1":
			projection["layer"] = "l1_working"
			projection["runId"] = c.RunID
			projection["currentIntent"] = d.Summary
			projection["expiresAt"] = d.ValidUntil.UTC()
		case "L2":
			projection["layer"] = "l2_session"
			projection["sceneId"] = c.SceneID
			projection["summary"] = d.Summary
			projection["evidenceGroups"] = stringsOrEmpty(d.EvidenceGroupIDs)
			projection["watermark"] = watermark(g)
		case "L3":
			projection["layer"] = "l3_episodic"
			projection["schemaVersion"] = "2"
			projection["evidenceGroups"] = stringsOrEmpty(d.EvidenceGroupIDs)
			projection["eventSequence"] = d.EventSequence
			projection["observationId"] = d.AnchorObservationID
			projection["acquisitionId"] = d.AnchorAcquisitionID
			projection["eventSummary"] = d.Summary
		case "L4":
			projection["layer"] = "l4_semantic"
			projection["evidenceGroups"] = stringsOrEmpty(d.EvidenceGroupIDs)
			kind := "player_persona"
			if d.ViewKind == "CHARACTER_PERSPECTIVE" {
				kind = "character_perspective"
			}
			fact := map[string]any{"factId": d.FactID, "subjectKind": kind, "subjectId": s.PrincipalID, "scope": characterReadScope(s, domain.CompileCommand{ObserverID: c.Candidate.ObserverID, SceneID: c.SceneID, Purpose: d.Purpose, Projection: "private"}, g.Revision), "facet": d.Facet, "value": map[string]any{"kind": "text", "text": d.Summary}, "evidenceStatus": d.EvidenceStatus, "sourceRefs": factSources, "sourceRevision": primary.SourceRevision, "validPeriod": learningPeriod(d), "recordedAt": g.CutoffAt.UTC(), "purpose": d.Purpose, "visibility": map[string]any{"kind": "private_character", "scope": scopeIdentity(s), "principalId": s.PrincipalID, "observerCharacterId": c.Candidate.ObserverID, "audienceRevision": g.ProfileRevision}, "supportingEvidence": stringsOrEmpty(d.EvidenceGroupIDs), "counterEvidence": []string{}, "revision": 1, "deletionEpoch": g.Revision.DeletionEpoch, "lifecycle": "active", "governanceRevision": g.Revision}
			if kind == "character_perspective" {
				fact["observerCharacterId"] = c.Candidate.ObserverID
			}
			if len(c.Candidate.Value) > 0 {
				var value any
				if json.Unmarshal(c.Candidate.Value, &value) != nil {
					return out, domain.ErrInvalid
				}
				fact["value"] = value
			}
			projection["fact"] = fact
		case "L5":
			projection["layer"] = "l5_relationship"
			projection["targetPrincipalId"] = s.PrincipalID
			projection["impression"] = d.Summary
			projection["basisObservationIds"] = stringsOrEmpty(d.ObservationIDs)
			projection["relationshipRevision"] = g.ProfileRevision
		default:
			return out, domain.ErrInvalid
		}
		raw, _ := json.Marshal(projection)
		if err = r.PutMemoryRecord(ctx, s, domain.MemoryRecord{Purpose: d.Purpose, MemoryID: d.MemoryID, Layer: d.Layer, SubjectKind: "STORY_PERSONA", SubjectID: s.PrincipalID, ObserverID: c.Candidate.ObserverID, SourceID: sourceID, SourceRevision: primary.SourceRevision, EvidenceStatus: d.EvidenceStatus, Projection: raw, EventTime: g.CutoffAt, ValidFrom: d.ValidFrom, ValidUntil: d.ValidUntil, CommitTurnID: c.TurnID, CommitRunID: c.RunID}); err != nil {
			return out, err
		}
		if d.Layer == "L4" {
			if err = r.PutStoryProfileFact(ctx, s, domain.StoryProfileFact{FactID: d.FactID, MemoryID: d.MemoryID, ObserverID: c.Candidate.ObserverID, ViewKind: d.ViewKind, Facet: d.Facet, Purpose: d.Purpose, SourceID: sourceID, SourceRevision: primary.SourceRevision}); err != nil {
				return out, err
			}
		}
		out.MemoryID = d.MemoryID
		out.FactID = d.FactID
	}
	tx, _ := platform.Session(ctx)
	err = tx.QueryRow(ctx, "INSERT INTO dreamecho_memory.learning_receipts(tenant_id,principal_id,region,instance_id,branch_id,candidate_id,observer_id,turn_id,run_id,candidate_source_id,request_fingerprint,policy_version,disposition,reason,memory_id,fact_id,layer,view_kind,facet,purpose) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,nullif($15,''),nullif($16,''),$17,$18,$19,$20) RETURNING recorded_at", args(s, out.CandidateID, out.ObserverID, c.TurnID, c.RunID, c.CandidateSourceID, w.RequestFingerprint, out.PolicyVersion, out.Disposition, out.Reason, out.MemoryID, out.FactID, c.Candidate.Layer, learningReceiptView(c.Candidate.ViewKind), c.Candidate.Facet, c.Candidate.Purpose)...).Scan(&out.RecordedAt)
	return out, storageError(err)
}

func (r *Repository) ownMemoryPrimaryEligible(ctx context.Context, s domain.Scope, id, observer, purpose string) (bool, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.records m JOIN dreamecho_memory.sources x USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) LEFT JOIN dreamecho_memory.committed_memory_provenance p USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id) WHERE m.tenant_id=$1 AND m.principal_id=$2 AND m.region=$3 AND m.instance_id=$4 AND m.branch_id=$5 AND m.source_id=$6 AND m.observer_id=$7 AND x.observer_id=$7 AND x.source_kind='memory' AND m.lifecycle='ACTIVE' AND (m.layer='L1' OR p.memory_id IS NOT NULL OR dreamecho_memory.story_profile_command_record_admitted(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.memory_id,m.observer_id)) AND (SELECT count(DISTINCT g.permission) FROM dreamecho_memory.source_grants g WHERE g.tenant_id=m.tenant_id AND g.principal_id=m.principal_id AND g.region=m.region AND g.instance_id=m.instance_id AND g.branch_id=m.branch_id AND g.source_id=m.source_id AND g.source_revision=m.source_revision AND g.observer_id=$7 AND g.purpose=$8 AND g.permission IN('generation.use','private_body.read') AND g.valid_until>statement_timestamp())=2)", args(s, id, observer, purpose)...).Scan(&allowed)
	return allowed, err
}

// Rejected unsupported views remain auditable metadata, never admitted facts.
func learningReceiptView(view string) string {
	switch view {
	case "STORY_PERSONA", "CHARACTER_PERSPECTIVE", "ACCOUNT_PREFERENCE":
		return view
	default:
		return "UNSUPPORTED"
	}
}
