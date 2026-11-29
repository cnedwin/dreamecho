package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"fmt"
	"time"
)

func storyStatementClaim(d domain.StoryProfileCommandRequest) string {
	if d.Action == "relationship_feedback" {
		return "Explicit player feedback about a relationship impression (not a character belief or relationship-value update):\n" + d.Statement
	}
	return "Explicit player roleplay statement (expressed by this player; not independent World or account truth):\n" + d.Statement
}

func (r *Repository) writeStoryProfileStatement(ctx context.Context, s domain.Scope, c domain.StoryProfileCommand, d domain.StoryProfileCommandRequest, target storyCommandTarget, memoryID, source string, at time.Time) error {
	tx, _ := platform.Session(ctx)
	g, e := r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	for _, permission := range []string{"metadata.read", "private_body.read", "generation.use"} {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,$10,'infinity',$11)`, args(s, ingressID("record", c.OperationID+permission), source, d.ObserverID, d.Purpose, permission, g.Revision.PermissionRevision)...)
		if e != nil {
			return e
		}
	}
	observation, acquisition := ingressID("observation", c.OperationID), ingressID("acquisition", c.OperationID)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_command_observations(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,operation_id,source_id,source_revision)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,1)`, args(s, observation, d.ObserverID, c.OperationID, source)...)
	if e != nil {
		return e
	}
	if e = r.RecordAcquisition(ctx, s, domain.Acquisition{AcquisitionID: acquisition, SourceID: source, ObserverID: d.ObserverID, Kind: "explicitly_told", ObservationID: observation, Purpose: d.Purpose, SourceRevision: 1, EventSequence: 0, AcquiredAt: at}); e != nil {
		return e
	}
	ref, e := r.ReadSource(ctx, s, source)
	if e != nil {
		return e
	}
	claim := storyStatementClaim(d)
	group := domain.EvidenceGroup{GroupID: ingressID("evidencegroup", c.OperationID), SceneID: c.SceneID, ObserverID: d.ObserverID, Purpose: d.Purpose, ValidFrom: at, Components: domain.EvidenceComponents{Claim: domain.EvidenceComponent{Source: ref, Role: "claim", Text: claim}, SubjectBinding: domain.EvidenceComponent{Source: ref, Role: "subject_binding", Text: fmt.Sprintf("Authenticated player %s explicitly addressed observer %s in this story scope.", s.PrincipalID, d.ObserverID)}, Corrections: []domain.EvidenceComponent{}, Negations: []domain.EvidenceComponent{}, Conditions: []domain.EvidenceComponent{}, CounterEvidence: []domain.EvidenceComponent{}, TemporalLimits: []domain.EvidenceComponent{{Source: ref, Role: "temporal_limit", Text: "Received at " + at.UTC().Format(time.RFC3339Nano) + ". It records the player statement, not an event or an independently verified character belief."}}}}
	if e = r.PutEvidenceGroup(ctx, s, group); e != nil {
		return e
	}
	g, e = r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	ref, e = r.ReadSource(ctx, s, source)
	if e != nil {
		return e
	}
	manifest, e := makeManifest([]domain.SourceRef{ref}, g.Revision)
	if e != nil {
		return e
	}
	body := map[string]any{"memoryId": memoryID, "ownerPrincipalId": s.PrincipalID, "scope": scopeIdentity(s), "observerCharacterId": d.ObserverID, "sourceManifest": manifest, "governanceRevision": g.Revision, "recordedAt": at.UTC(), "validPeriod": map[string]any{"startsAt": at.UTC()}, "lifecycle": "active", "revision": 2, "evidenceGroups": []string{group.GroupID}}
	layer, view, facet, factID := "L3", "CHARACTER_PERSPECTIVE", "relationship_impression", any(nil)
	if d.Target.Layer == "l4_semantic" {
		old := target.Body["fact"].(map[string]any)
		kind := stringValue(old["subjectKind"])
		facet = stringValue(old["facet"])
		view = "STORY_PERSONA"
		if kind == "character_perspective" {
			view = "CHARACTER_PERSPECTIVE"
		}
		layer = "L4"
		fid := ingressID("fact", c.OperationID)
		factID = fid
		fact := map[string]any{"factId": fid, "subjectKind": kind, "subjectId": s.PrincipalID, "scope": characterReadScope(s, domain.CompileCommand{ObserverID: d.ObserverID, SceneID: c.SceneID, Purpose: d.Purpose, Projection: "private"}, g.Revision), "facet": facet, "value": map[string]any{"kind": "text", "text": claim}, "evidenceStatus": "explicit", "sourceRefs": []domain.SourceRef{ref}, "sourceRevision": 1, "validPeriod": map[string]any{"startsAt": at.UTC()}, "recordedAt": at.UTC(), "purpose": d.Purpose, "visibility": map[string]any{"kind": "private_character", "scope": scopeIdentity(s), "principalId": s.PrincipalID, "observerCharacterId": d.ObserverID, "audienceRevision": d.WorldRevision}, "supportingEvidence": []string{group.GroupID}, "counterEvidence": []string{}, "revision": 1, "deletionEpoch": ref.GovernanceRevision.DeletionEpoch, "lifecycle": "active", "governanceRevision": g.Revision}
		if kind == "character_perspective" {
			fact["observerCharacterId"] = d.ObserverID
		}
		body["layer"] = "l4_semantic"
		body["fact"] = fact
	} else {
		body["layer"] = "l3_episodic"
		body["schemaVersion"] = "2"
		body["eventSequence"] = 0
		body["observationId"] = observation
		body["acquisitionId"] = acquisition
		body["eventSummary"] = claim
	}
	encoded, e := json.Marshal(body)
	if e != nil || r.validator == nil || r.validator.Validate("#/$defs/MemoryRecord", encoded) != nil {
		return domain.ErrInvalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,layer,subject_kind,subject_id,observer_id,source_id,source_revision,evidence_status,projection,event_time,valid_from,revision)VALUES($1,$2,$3,$4,$5,$6,$7,'STORY_PERSONA',$2,$8,$9,1,'claimed',$10,$11,$11,2)`, args(s, memoryID, layer, d.ObserverID, source, mustJSON(map[string]any{"schemaVersion": "1", "body": body}), at)...)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.story_profile_command_records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,operation_id,observer_id,group_id,fact_id,layer,view_kind,facet,purpose)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args(s, memoryID, c.OperationID, d.ObserverID, group.GroupID, factID, layer, view, facet, d.Purpose)...)
	if e != nil {
		return e
	}
	if layer == "L4" {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.profile_facts(tenant_id,principal_id,region,instance_id,branch_id,fact_id,memory_id,observer_id,view_kind,facet,purpose,source_id,source_revision,suppression_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,1,$13)`, args(s, factID, memoryID, d.ObserverID, view, facet, d.Purpose, source, g.Revision.SuppressionEpoch)...)
	}
	return e
}
