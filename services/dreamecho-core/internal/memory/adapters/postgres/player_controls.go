package postgres

import (
	"context"
	"crypto/sha256"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

var _ ports.PlayerMemoryControlRepository = (*Repository)(nil)

func hashText(v string) string {
	h := sha256.Sum256([]byte(v))
	return "sha256:" + hex.EncodeToString(h[:])
}

type controlledMemory struct {
	ID, Primary, OriginTurn, OriginRun, Purpose string
	Layer, Facet, ViewKind                      string
	Revision, SourceRevision                    uint64
	Body                                        map[string]any
	Manifest                                    domain.SourceManifest
}

func (r *Repository) readControlledMemory(ctx context.Context, s domain.Scope, id, actor string) (controlledMemory, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return controlledMemory{}, e
	}
	out := controlledMemory{}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT m.memory_id,m.source_id,m.source_revision,m.projection->'body',coalesce(h.revision,m.revision),pr.turn_id,pr.run_id,m.layer FROM dreamecho_memory.records m JOIN dreamecho_memory.committed_memory_provenance pr USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id) LEFT JOIN dreamecho_memory.player_memory_heads h ON h.tenant_id=m.tenant_id AND h.principal_id=m.principal_id AND h.region=m.region AND h.instance_id=m.instance_id AND h.branch_id=m.branch_id AND h.memory_id=$6 AND h.observer_id=$7 WHERE m.tenant_id=$1 AND m.principal_id=$2 AND m.region=$3 AND m.instance_id=$4 AND m.branch_id=$5 AND m.memory_id=coalesce(h.current_memory_id,$6) AND m.observer_id=$7 AND pr.observer_id=$7 AND m.layer IN('L3','L4','L5') AND m.lifecycle='ACTIVE' AND m.valid_from<=clock_timestamp() AND (m.valid_until IS NULL OR m.valid_until>clock_timestamp())`, args(s, id, actor)...).Scan(&out.ID, &out.Primary, &out.SourceRevision, &raw, &out.Revision, &out.OriginTurn, &out.OriginRun, &out.Layer)
	if e != nil {
		return out, storageError(e)
	}
	if json.Unmarshal(raw, &out.Body) != nil {
		return out, domain.ErrInvalid
	}
	b, _ := json.Marshal(out.Body["sourceManifest"])
	if json.Unmarshal(b, &out.Manifest) != nil || len(out.Manifest.Sources) == 0 {
		return out, domain.ErrInvalid
	}
	if out.Layer == "L4" || out.Layer == "L5" {
		return r.readControlledConclusion(ctx, s, actor, out)
	}
	var groups []string
	b, _ = json.Marshal(out.Body["evidenceGroups"])
	if json.Unmarshal(b, &groups) != nil || len(groups) == 0 || len(groups) > 32 {
		return out, domain.ErrBlocked
	}
	seen := map[string]bool{}
	for _, id := range groups {
		if !domain.PreferenceID(id, "evidencegroup") || seen[id] {
			return out, domain.ErrInvalid
		}
		seen[id] = true
	}
	var count, purposes int
	e = tx.QueryRow(ctx, `SELECT count(*),count(DISTINCT purpose),coalesce(min(purpose),'') FROM dreamecho_memory.evidence_groups WHERE `+whereScope+` AND group_id=ANY($6::text[]) AND (public OR observer_id=$7) AND valid_from<=clock_timestamp() AND (valid_until IS NULL OR valid_until>clock_timestamp())`, args(s, groups, actor)...).Scan(&count, &purposes, &out.Purpose)
	if e != nil {
		return out, e
	}
	if count != len(groups) || purposes != 1 {
		return out, domain.ErrBlocked
	}
	return out, nil
}
func (r *Repository) ReadPlayerMemorySource(ctx context.Context, s domain.Scope, id string, q domain.PlayerMemorySourceQuery) (domain.PlayerMemorySourceResult, error) {
	out := domain.PlayerMemorySourceResult{Kind: "unavailable", MemoryID: id, ObserverID: q.ObserverID, Reason: "not_available"}
	e := withMemoryObserver(ctx, q.ObserverID, func(ctx context.Context) error {
		if _, e := r.governance(ctx, s, false); e != nil {
			return e
		}
		m, e := r.readControlledMemory(ctx, s, id, q.ObserverID)
		if e != nil {
			return e
		}
		member := false
		for _, ref := range m.Manifest.Sources {
			if ref.SourceID == q.Source.SourceID && ref.SourceRevision == q.Source.SourceRevision && ref.ContentHash == q.Source.ContentHash {
				member = true
			}
		}
		if !member {
			return domain.ErrBlocked
		}
		body, e := r.ReadSourceBody(ctx, s, q.Source.SourceID)
		if e != nil {
			return e
		}
		if body.Ref != q.Source {
			return domain.ErrConflict
		}
		if body.Kind != "message" && body.Kind != "delivery" && body.Kind != "memory" {
			return domain.ErrBlocked
		}
		tx, _ := platform.Session(ctx)
		var allowed bool
		if body.Kind == "memory" {
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_commands WHERE `+whereScope+` AND observer_id=$6 AND correction_source_id=$7) OR EXISTS(SELECT 1 FROM dreamecho_memory.records m JOIN dreamecho_memory.committed_memory_provenance pr USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id) WHERE m.tenant_id=$1 AND m.principal_id=$2 AND m.region=$3 AND m.instance_id=$4 AND m.branch_id=$5 AND m.observer_id=$6 AND pr.observer_id=$6 AND m.source_id=$7)`, args(s, q.ObserverID, body.Ref.SourceID)...).Scan(&allowed)
			allowed = allowed && (body.ObserverID == q.ObserverID || body.ObserverID == "")
		} else {
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_commitments WHERE `+whereScope+` AND source_id=$6)`, args(s, body.Ref.SourceID)...).Scan(&allowed)
			allowed = allowed && body.ObserverID == ""
		}
		if e != nil {
			return e
		}
		if !allowed {
			return domain.ErrBlocked
		}
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants g WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND valid_until>clock_timestamp() GROUP BY purpose HAVING count(DISTINCT permission) FILTER(WHERE permission IN('metadata.read','private_body.read'))=2)`, args(s, body.Ref.SourceID, body.Ref.SourceRevision, q.ObserverID, m.Purpose)...).Scan(&allowed)
		if e != nil {
			return e
		}
		if !allowed {
			return domain.ErrBlocked
		}
		g, e := r.governance(ctx, s, false)
		if e != nil {
			return e
		}
		refs, e := r.currentRefs(ctx, s, m.Manifest.Sources, g.Revision)
		if e != nil {
			return e
		}
		for n, ref := range refs {
			if m.Manifest.Sources[n].GovernanceRevision != ref.GovernanceRevision {
				return domain.ErrBlocked
			}
		}
		manifest, e := makeManifest(refs, g.Revision)
		if e != nil {
			return e
		}
		primary, e := r.ReadSource(ctx, s, m.Primary)
		if e != nil {
			return e
		}
		selectedCurrent, primaryCurrent := false, false
		for _, ref := range refs {
			if ref == body.Ref {
				selectedCurrent = true
			}
			if ref == primary {
				primaryCurrent = true
			}
		}
		if !selectedCurrent || !primaryCurrent {
			return domain.ErrConflict
		}
		var issued, expires time.Time
		e = tx.QueryRow(ctx, `SELECT issued_at,expires_at FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,$6)`, args(s, sourceIDs(refs))...).Scan(&issued, &expires)
		if e != nil {
			return storageError(e)
		}
		issued = issued.UTC()
		expires = expires.UTC()
		out = domain.PlayerMemorySourceResult{Kind: "available", MemoryID: id, ObserverID: q.ObserverID, MemoryRevision: m.Revision, Source: &body.Ref, PrimarySource: &primary, SourceKind: body.Kind, Purpose: m.Purpose, Text: body.Text, Manifest: &manifest, IssuedAt: &issued, ExpiresAt: &expires}
		return nil
	})
	if errors.Is(e, domain.ErrNotFound) || errors.Is(e, domain.ErrBlocked) || errors.Is(e, domain.ErrConflict) {
		return outUnavailable(id, q.ObserverID), nil
	}
	return out, e
}
func outUnavailable(id, actor string) domain.PlayerMemorySourceResult {
	return domain.PlayerMemorySourceResult{Kind: "unavailable", MemoryID: id, ObserverID: actor, Reason: "not_available"}
}
func (r *Repository) InspectPlayerMemoryControl(ctx context.Context, s domain.Scope, id string, q domain.PlayerMemoryControlOriginalQuery) (domain.PlayerMemoryControlReceipt, error) {
	var out domain.PlayerMemoryControlReceipt
	e := withMemoryObserver(ctx, q.ObserverID, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var replacement, source, hash, erased *string
		e = tx.QueryRow(ctx, `SELECT operation_id,command_kind,idempotency_key,request_fingerprint,previous_revision,revision,replacement_memory_id,correction_source_id,correction_hash,erased_source_id,created_at FROM dreamecho_memory.player_memory_commands WHERE `+whereScope+` AND memory_id=$6 AND observer_id=$7 AND idempotency_key=$8 AND coalesce(to_jsonb(player_memory_commands)->'story_profile_request','null'::jsonb)='null'::jsonb`, args(s, id, q.ObserverID, q.IdempotencyKey)...).Scan(&out.OperationID, &out.Kind, &out.IdempotencyKey, &out.RequestFingerprint, &out.PreviousRevision, &out.Revision, &replacement, &source, &hash, &erased, &out.CreatedAt)
		if e != nil {
			return storageError(e)
		}
		if out.RequestFingerprint != q.RequestFingerprint {
			return domain.ErrConflict
		}
		out.SchemaVersion = "1"
		out.CreatedAt = out.CreatedAt.UTC()
		out.OperationType = domain.PlayerMemoryControlOperation
		out.InstanceID = s.InstanceID
		out.BranchID = s.BranchID
		out.MemoryID = id
		out.ObserverID = q.ObserverID
		out.ReplacementMemoryID = replacement
		out.ErasedSourceID = erased
		if source != nil && hash != nil {
			out.CorrectionSource = &domain.CommittedExperienceSource{SourceID: *source, SourceRevision: 1, ContentHash: *hash}
		}
		return nil
	})
	return out, e
}
func (r *Repository) ApplyPlayerMemoryControl(ctx context.Context, s domain.Scope, c domain.PlayerMemoryControlCommand, d domain.PlayerMemoryControlRequest) (domain.PlayerMemoryControlReceipt, error) {
	var out domain.PlayerMemoryControlReceipt
	e := withMemoryObserver(ctx, d.ObserverID, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		q := domain.PlayerMemoryControlOriginalQuery{SchemaVersion: "1", ObserverID: d.ObserverID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint}
		// Key serialization and original lookup precede current memory/governance.
		_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,54))`, ingressID("record", s.TenantID+s.PrincipalID+s.Region+s.InstanceID+s.BranchID+c.MemoryID+d.ObserverID+c.IdempotencyKey))
		if e != nil {
			return e
		}
		if original, err := r.InspectPlayerMemoryControl(ctx, s, c.MemoryID, q); err == nil {
			out = original
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		g, e := r.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		m, e := r.readControlledMemory(ctx, s, c.MemoryID, d.ObserverID)
		if e != nil {
			return e
		}
		if m.Revision != d.Revision() {
			return domain.ErrConflict
		}
		if m.Purpose != d.Purpose {
			return domain.ErrInvalid
		}
		// Governance is already locked. A corrected root retains its existing
		// head; attempting INSERT again would run its initialization trigger
		// before ON CONFLICT and try to reinitialize from a now-invisible record.
		var headExists bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_heads WHERE `+whereScope+` AND memory_id=$6 AND observer_id=$7)`, args(s, c.MemoryID, d.ObserverID)...).Scan(&headExists)
		if e != nil {
			return e
		}
		if !headExists {
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_heads(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,revision,current_memory_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, args(s, c.MemoryID, d.ObserverID, m.Revision, m.ID)...)
			if e != nil {
				return e
			}
		}
		if e = r.lockSources(ctx, s, sourceIDs(m.Manifest.Sources), true); e != nil {
			return e
		}
		currentRefs, e := r.currentRefs(ctx, s, m.Manifest.Sources, g.Revision)
		if e != nil {
			return e
		}
		for n, ref := range currentRefs {
			if ref.GovernanceRevision != m.Manifest.Sources[n].GovernanceRevision {
				return domain.ErrBlocked
			}
			var authorized bool
			e = tx.QueryRow(ctx, `SELECT count(DISTINCT permission)=3 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission IN('metadata.read','private_body.read','generation.use') AND valid_until>clock_timestamp()`, args(s, ref.SourceID, ref.SourceRevision, d.ObserverID, d.Purpose)...).Scan(&authorized)
			if e != nil {
				return e
			}
			if !authorized {
				return domain.ErrBlocked
			}
		}
		primary, e := r.ReadSourceBody(ctx, s, m.Primary)
		if e != nil {
			return e
		}
		if primary.Kind != "message" && primary.Kind != "delivery" && (primary.Kind != "memory" || (primary.ObserverID != "" && primary.ObserverID != d.ObserverID)) {
			return domain.ErrBlocked
		}
		var replacement, correctionSource, correctionHash, erased *string
		var erasure []playerErasureSource
		if d.Kind == "correct" {
			if m.Body["layer"] != "l3_episodic" || m.Body["schemaVersion"] != "2" {
				return domain.ErrBlocked
			}
			v := ingressID("memory", c.OperationID)
			replacement = &v
			src := ingressID("source", c.OperationID)
			correctionSource = &src
			h := hashText(string(c.RequestJSON))
			correctionHash = &h
			if _, e = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: src, Kind: "memory", ObserverID: d.ObserverID, BodyHash: h, Text: string(c.RequestJSON)}); e != nil {
				return e
			}
			if e = r.AddDependency(ctx, s, m.Primary, src); e != nil {
				return e
			}
		} else {
			if len(d.Erasure.Selection.SourceIDs) != 1 || d.Erasure.Selection.SourceIDs[0] != m.Primary {
				return domain.ErrInvalid
			}
			v := m.Primary
			erased = &v
			erasure, e = r.planPlayerMemoryErasure(ctx, s, m.Primary)
			if e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_commands(tenant_id,principal_id,region,instance_id,branch_id,operation_id,memory_id,observer_id,idempotency_key,request_fingerprint,command_kind,purpose,previous_revision,revision,previous_memory_id,replacement_memory_id,primary_source_id,primary_source_revision,correction_source_id,correction_hash,erased_source_id,origin_turn_id,origin_run_id,session_epoch,authorization_version,subject_expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::bigint,$13::bigint+1,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)`, args(s, c.OperationID, c.MemoryID, d.ObserverID, c.IdempotencyKey, c.RequestFingerprint, d.Kind, d.Purpose, m.Revision, m.ID, replacement, m.Primary, m.SourceRevision, correctionSource, correctionHash, erased, m.OriginTurn, m.OriginRun, c.SessionEpoch, c.AuthorizationVersion, c.SubjectExpiresAt)...)
		if e != nil {
			return e
		}
		out, e = r.InspectPlayerMemoryControl(ctx, s, c.MemoryID, q)
		if e != nil {
			return e
		}
		current := m.ID
		if d.Kind == "correct" {
			if e = r.writePlayerCorrection(ctx, s, c, d, m, *replacement, *correctionSource, out.CreatedAt); e != nil {
				return e
			}
			current = *replacement
		} else {
			if m.Layer == "L4" || m.Layer == "L5" {
				if e = r.writeConclusionSuppressions(ctx, s, c, d, m); e != nil {
					return e
				}
			}
			if e = r.writePlayerMemoryErasure(ctx, s, c, d, erasure, out.CreatedAt); e != nil {
				return e
			}
		}
		if d.Kind == "correct" {
			var retired bool
			e = tx.QueryRow(ctx, `SELECT dreamecho_memory.retire_player_corrected_memory($1,$2,$3,$4,$5,$6,$7)`, args(s, c.OperationID, d.ObserverID)...).Scan(&retired)
			if e != nil {
				return e
			}
			if !retired {
				return domain.ErrConflict
			}
		}
		updated, e := tx.Exec(ctx, `UPDATE dreamecho_memory.player_memory_heads SET revision=$8,current_memory_id=$9,current_operation_id=$10 WHERE `+whereScope+` AND memory_id=$6 AND observer_id=$7 AND revision=$11`, args(s, c.MemoryID, d.ObserverID, out.Revision, current, c.OperationID, m.Revision)...)
		if e != nil {
			return e
		}
		if updated.RowsAffected() != 1 {
			return domain.ErrConflict
		}
		return nil
	})
	if e != nil {
		return domain.PlayerMemoryControlReceipt{}, e
	}
	return out, nil
}

type playerErasureSource struct {
	ID                      string
	Revision, DeletionEpoch uint64
}

// This plan uses the existing branch lock and current observer RLS. A hidden,
// erased or still-reserved source makes the complete plan unavailable; no
// observer switch, role elevation, skipped node or partial receipt is allowed.
func (r *Repository) planPlayerMemoryErasure(ctx context.Context, s domain.Scope, primary string) ([]playerErasureSource, error) {
	if e := lockLineage(ctx, s); e != nil {
		return nil, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var ids []string
	var depth, edges int
	e = tx.QueryRow(ctx, `WITH RECURSIVE graph AS MATERIALIZED(SELECT * FROM dreamecho_memory.actor_erasure_graph_v1($1,$2,$3,$4,$5) LIMIT 16385),walk(id,n) AS(SELECT $6::text,0 UNION SELECT g.child_id,w.n+1 FROM walk w JOIN graph g ON g.parent_id=w.id WHERE w.n<65) SELECT ARRAY(SELECT DISTINCT id FROM walk ORDER BY id),(SELECT max(n) FROM walk),(SELECT count(*) FROM graph)`, args(s, primary)...).Scan(&ids, &depth, &edges)
	if e != nil {
		return nil, e
	}
	if edges > 16384 || len(ids) == 0 || len(ids) > 4096 || depth > 64 {
		return nil, domain.ErrBudget
	}
	rows, e := tx.Query(ctx, `SELECT source_id,revision,deletion_epoch FROM dreamecho_memory.sources WHERE `+whereScope+` AND source_id=ANY($6::text[]) AND lifecycle='ACTIVE' ORDER BY source_id FOR UPDATE`, args(s, ids)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	plan := make([]playerErasureSource, 0, len(ids))
	for rows.Next() {
		var v playerErasureSource
		if e = rows.Scan(&v.ID, &v.Revision, &v.DeletionEpoch); e != nil {
			return nil, e
		}
		plan = append(plan, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(plan) != len(ids) {
		return nil, domain.ErrBlocked
	}
	return plan, nil
}

func (r *Repository) writePlayerMemoryErasure(ctx context.Context, s domain.Scope, c domain.PlayerMemoryControlCommand, d domain.PlayerMemoryControlRequest, plan []playerErasureSource, at time.Time) error {
	if len(plan) == 0 {
		return domain.ErrBlocked
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	g, e := r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	if g.Revision.SuppressionEpoch >= domain.PreferenceMaxCounter {
		return domain.ErrBudget
	}
	epoch := g.Revision.SuppressionEpoch + 1
	for _, v := range plan {
		for _, purpose := range []string{"story_generation", "character_response"} {
			key := ingressID("record", c.OperationID+"\x00"+v.ID+"\x00"+purpose)
			if v.ID == d.Erasure.Selection.SourceIDs[0] && purpose == d.Purpose {
				key = c.OperationID
			}
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.profile_suppressions(tenant_id,principal_id,region,instance_id,branch_id,suppression_id,observer_id,facet,purpose,source_id,policy_version,suppression_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,'__forgotten_source__',$8,$9,1,$10)`, args(s, key, d.ObserverID, purpose, v.ID, epoch)...)
			if e != nil {
				return e
			}
		}
	}
	var erased []string
	if e = tx.QueryRow(ctx, `SELECT dreamecho_memory.erase_source_closure_v1($1,$2,$3,$4,$5,$6,true)`, args(s, d.Erasure.Selection.SourceIDs[0])...).Scan(&erased); e != nil {
		return e
	}
	erasedIDs := make(map[string]struct{}, len(erased))
	for _, id := range erased {
		erasedIDs[id] = struct{}{}
	}
	if len(erasedIDs) != len(plan) {
		return domain.ErrBlocked
	}
	for _, v := range plan {
		if _, completed := erasedIDs[v.ID]; !completed {
			return domain.ErrBlocked
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.tombstones(tenant_id,principal_id,region,instance_id,branch_id,tombstone_id,source_id,source_revision,intake_cutoff,deletion_epoch,physical_state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'PENDING')`, args(s, ingressID("record", c.OperationID+"\x00"+v.ID), v.ID, v.Revision, at, v.DeletionEpoch+1)...)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET suppression_epoch=$6 WHERE `+whereScope, args(s, epoch)...)
	return e
}

func (r *Repository) writePlayerCorrection(ctx context.Context, s domain.Scope, c domain.PlayerMemoryControlCommand, d domain.PlayerMemoryControlRequest, m controlledMemory, memoryID, sourceID string, at time.Time) error {
	tx, _ := platform.Session(ctx)
	g, e := r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	for _, permission := range []string{"metadata.read", "private_body.read", "generation.use"} {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,$10,'infinity',$11)`, args(s, ingressID("record", c.OperationID+permission), sourceID, d.ObserverID, d.Purpose, permission, g.Revision.PermissionRevision)...)
		if e != nil {
			return e
		}
	}
	observationID, acquisitionID := ingressID("observation", c.OperationID), ingressID("acquisition", c.OperationID)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_command_observations(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,operation_id,source_id,source_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,1)`, args(s, observationID, d.ObserverID, c.OperationID, sourceID)...)
	if e != nil {
		return e
	}
	sequence := uint64(0)
	if n, ok := m.Body["eventSequence"].(float64); ok {
		sequence = uint64(n)
	}
	if e = r.RecordAcquisition(ctx, s, domain.Acquisition{AcquisitionID: acquisitionID, SourceID: sourceID, ObserverID: d.ObserverID, Kind: "explicitly_told", ObservationID: observationID, Purpose: d.Purpose, SourceRevision: 1, EventSequence: sequence, AcquiredAt: at}); e != nil {
		return e
	}
	correction, e := r.ReadSource(ctx, s, sourceID)
	if e != nil {
		return e
	}
	ids, ok := m.Body["evidenceGroups"].([]any)
	if !ok || len(ids) == 0 || len(ids) > 32 {
		return domain.ErrBlocked
	}
	newGroups := []string{}
	for _, id := range ids {
		oldID, ok := id.(string)
		if !ok {
			return domain.ErrInvalid
		}
		var group domain.EvidenceGroup
		var componentsRaw []byte
		e = tx.QueryRow(ctx, `SELECT scene_id,purpose,components,valid_from,valid_until FROM dreamecho_memory.evidence_groups WHERE `+whereScope+` AND group_id=$6 AND (public OR observer_id=$7)`, args(s, oldID, d.ObserverID)...).Scan(&group.SceneID, &group.Purpose, &componentsRaw, &group.ValidFrom, &group.ValidUntil)
		if e != nil {
			return storageError(e)
		}
		if group.Purpose != d.Purpose {
			return domain.ErrInvalid
		}
		if json.Unmarshal(componentsRaw, &group.Components) != nil {
			return domain.ErrInvalid
		}
		if len(group.Components.Corrections) >= 16 || len(group.Components.TemporalLimits) >= 16 {
			return domain.ErrBudget
		}
		group.GroupID = ingressID("evidencegroup", c.OperationID+oldID)
		group.Public = false
		group.ObserverID = d.ObserverID
		group.Components.Corrections = append(group.Components.Corrections, domain.EvidenceComponent{Source: correction, Role: "correction", Text: d.Correction.Correction, EventSequence: sequence})
		group.Components.TemporalLimits = append(group.Components.TemporalLimits, domain.EvidenceComponent{Source: correction, Role: "temporal_limit", Text: "Explicit player correction was received at " + at.UTC().Format(time.RFC3339Nano) + ". It annotates the original witnessed roleplay; it does not backdate a World action or verify a real account fact.", EventSequence: sequence})
		if e = r.PutEvidenceGroup(ctx, s, group); e != nil {
			return e
		}
		newGroups = append(newGroups, group.GroupID)
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_correction_groups(tenant_id,principal_id,region,instance_id,branch_id,operation_id,observer_id,previous_group_id,group_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, c.OperationID, d.ObserverID, oldID, group.GroupID)...)
		if e != nil {
			return e
		}
	}
	refs := append([]domain.SourceRef{}, m.Manifest.Sources...)
	refs = append(refs, correction)
	g, e = r.LockGovernance(ctx, s)
	if e != nil {
		return e
	}
	refs, e = r.currentRefs(ctx, s, refs, g.Revision)
	if e != nil {
		return e
	}
	manifest, e := makeManifest(refs, g.Revision)
	if e != nil {
		return e
	}
	oldSummary, ok := m.Body["eventSummary"].(string)
	if !ok {
		return domain.ErrInvalid
	}
	summary := fmt.Sprintf("Original witnessed roleplay (unchanged World history):\n%s\nExplicit player correction (%s):\n%s", oldSummary, d.Correction.Reason, d.Correction.Correction)
	if utf8.RuneCountInString(summary) > 16384 {
		return domain.ErrBudget
	}
	body := m.Body
	body["memoryId"] = memoryID
	body["revision"] = m.Revision + 1
	body["recordedAt"] = at.UTC()
	body["validPeriod"] = map[string]any{"startsAt": at.UTC()}
	body["sourceManifest"] = manifest
	body["governanceRevision"] = g.Revision
	body["eventSummary"] = summary
	body["evidenceGroups"] = newGroups
	raw, _ := json.Marshal(body)
	if r.validator == nil || r.validator.Validate("#/$defs/MemoryRecord", raw) != nil {
		return domain.ErrInvalid
	}
	// This derivative keeps the original real committed primary provenance.
	// The additional source is certified by the explicit player command; it is
	// not assigned a fabricated World event or an old turn source origin.
	envelope := mustJSON(map[string]any{"schemaVersion": "1", "body": body})
	// Scope and observer come from the original scoped row; this also avoids
	// PostgreSQL inferring one parameter as both text and an opaque_id domain.
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,layer,subject_kind,subject_id,observer_id,source_id,source_revision,evidence_status,projection,event_time,valid_from,revision) SELECT tenant_id,principal_id,region,instance_id,branch_id,$6,'L3','CHARACTER',observer_id,observer_id,$8,$9,'disputed',$10,event_time,$11,$12 FROM dreamecho_memory.records WHERE `+whereScope+` AND memory_id=$13 AND observer_id=$7`, args(s, memoryID, d.ObserverID, m.Primary, m.SourceRevision, envelope, at, m.Revision+1, m.ID)...)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.committed_memory_provenance(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id,observer_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, memoryID, m.Primary, d.ObserverID, m.OriginTurn, m.OriginRun)...)
	return e
}
