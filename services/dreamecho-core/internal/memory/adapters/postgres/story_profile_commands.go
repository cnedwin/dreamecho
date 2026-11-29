package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"time"
)

var _ ports.StoryProfileCommandRepository = (*Repository)(nil)

type storyCommandTarget struct {
	ResolvedTarget      domain.StoryProfileTarget
	Body                map[string]any
	Primary, OriginKind string
	Manifest            domain.SourceManifest
	OriginalGroups      []any
	BindingHash         string
}

// Only identity/version/content participate in the stable annotation namespace.
// Current read certificates and exact read projection hash remain separate CAS.
func storyProfileTargetBinding(s domain.Scope, q domain.StoryProfileTargetQuery) (string, error) {
	var origin any
	if json.Unmarshal(q.Target.OriginScope, &origin) != nil {
		return "", domain.ErrInvalid
	}
	target := map[string]any{"originScope": origin, "memoryId": q.Target.MemoryID, "memoryRevision": q.Target.MemoryRevision, "layer": q.Target.Layer, "sourceId": q.Target.PrimarySource.SourceID, "sourceRevision": q.Target.PrimarySource.SourceRevision, "contentHash": q.Target.PrimarySource.ContentHash}
	if q.Target.Layer == "l4_semantic" {
		target["factId"] = q.Target.FactID
		target["factRevision"] = q.Target.FactRevision
	} else {
		target["relationshipRevision"] = q.Target.RelationshipRevision
	}
	return wire.CanonicalHash(mustJSON(map[string]any{"kind": domain.StoryProfileCommandProtocol, "scope": scopeIdentity(s), "observerCharacterId": q.ObserverID, "purpose": q.Purpose, "target": target}))
}

func (r *Repository) loadStoryCommandTarget(ctx context.Context, s domain.Scope, q domain.StoryProfileTargetQuery, scene string, g domain.Governance, resolve ...bool) (storyCommandTarget, error) {
	var out storyCommandTarget
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.read_story_profile_command_target($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)`, args(s, q.ObserverID, q.Purpose, q.Target.MemoryID, q.Target.OriginScope)...).Scan(&raw)
	if e != nil {
		return out, storageError(e)
	}
	var row struct {
		Body                map[string]any `json:"body"`
		Primary, OriginKind string
		Groups              []any
	}
	if json.Unmarshal(raw, &row) != nil || row.Body == nil {
		return out, domain.ErrNotFound
	}
	out.Body = row.Body
	out.Primary = row.Primary
	out.OriginKind = row.OriginKind
	out.OriginalGroups = row.Groups
	if out.Body["layer"] != q.Target.Layer || out.Body["observerCharacterId"] != q.ObserverID || out.Body["ownerPrincipalId"] != s.PrincipalID || out.Body["memoryId"] != q.Target.MemoryID || out.Body["revision"] != float64(q.Target.MemoryRevision) {
		return out, domain.ErrConflict
	}
	var original domain.SourceManifest
	if json.Unmarshal(mustJSON(out.Body["sourceManifest"]), &original) != nil || len(original.Sources) < 1 || len(original.Sources) > 256 {
		return out, domain.ErrInvalid
	}
	refs := map[string]domain.SourceRef{}
	selector := domain.CompileCommand{ObserverID: q.ObserverID, Projection: "private", Purpose: q.Purpose, SceneID: scene, World: domain.WorldPerception{SceneID: scene, WorldRevision: q.WorldRevision}}
	for _, old := range original.Sources {
		ref, err := r.ReadSource(ctx, s, old.SourceID)
		if err != nil {
			return out, err
		}
		if ref.SourceRevision != old.SourceRevision || ref.ContentHash != old.ContentHash || (row.OriginKind != "inherited" && ref.GovernanceRevision != old.GovernanceRevision) {
			return out, domain.ErrConflict
		}
		var allowed bool
		err = tx.QueryRow(ctx, `SELECT count(DISTINCT permission)=3 FROM dreamecho_memory.source_grants WHERE `+whereScope+` AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission IN('metadata.read','generation.use','private_body.read')AND valid_until>clock_timestamp()`, args(s, ref.SourceID, ref.SourceRevision, q.ObserverID, q.Purpose)...).Scan(&allowed)
		if err != nil {
			return out, err
		}
		if !allowed {
			return out, domain.ErrBlocked
		}
		if ref.SourceID != out.Primary {
			allowed, err = r.eligible(ctx, s, ref, selector)
			if err != nil {
				return out, err
			}
			if !allowed {
				return out, domain.ErrBlocked
			}
		}
		refs[ref.SourceID] = ref
	}
	if refs[out.Primary] != q.Target.PrimarySource {
		if len(resolve) != 1 || !resolve[0] || refs[q.Target.PrimarySource.SourceID] != q.Target.PrimarySource {
			return out, domain.ErrConflict
		}
		q.Target.PrimarySource = refs[out.Primary]
	}
	for _, entry := range row.Groups {
		group, ok := entry.(map[string]any)
		if !ok {
			return out, domain.ErrInvalid
		}
		var componentsValue domain.EvidenceComponents
		if json.Unmarshal(mustJSON(group["components"]), &componentsValue) != nil {
			return out, domain.ErrInvalid
		}
		for _, component := range components(componentsValue) {
			ref, ok := refs[component.Source.SourceID]
			if !ok || ref.SourceRevision != component.Source.SourceRevision || ref.ContentHash != component.Source.ContentHash {
				return out, domain.ErrBlocked
			}
		}
	}
	current := bindProjection(rewriteProjection(out.Body, refs, g.Revision), s, selector, g.Revision).(map[string]any)
	hash, e := wire.CanonicalHash(mustJSON(current))
	if e != nil || hash != q.Target.RecordHash {
		return out, domain.ErrConflict
	}
	if q.Target.Layer == "l4_semantic" {
		fact, ok := out.Body["fact"].(map[string]any)
		if !ok || fact["factId"] != q.Target.FactID || fact["revision"] != float64(q.Target.FactRevision) || fact["purpose"] != q.Purpose || (fact["subjectKind"] != "player_persona" && fact["subjectKind"] != "character_perspective") {
			return out, domain.ErrConflict
		}
	} else if out.Body["relationshipRevision"] != float64(*q.Target.RelationshipRevision) {
		return out, domain.ErrConflict
	}
	out.Manifest, e = makeManifest(storyProfileRefs(refs), g.Revision)
	if e != nil {
		return out, e
	}
	out.BindingHash, e = storyProfileTargetBinding(s, q)
	out.ResolvedTarget = q.Target
	return out, e
}

func (r *Repository) ReadStoryProfileCommandTarget(ctx context.Context, s domain.Scope, q domain.StoryProfileTargetQuery, scene string) (out domain.StoryProfileCommandPreview, err error) {
	err = withMemoryObserver(ctx, q.ObserverID, func(ctx context.Context) error {
		g, e := r.governance(ctx, s, false)
		if e != nil {
			return e
		}
		target, e := r.loadStoryCommandTarget(ctx, s, q, scene, g, true)
		if e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		out.TargetBindingHash = target.BindingHash
		out.Target = target.ResolvedTarget
		out.Manifest = target.Manifest
		e = tx.QueryRow(ctx, `SELECT coalesce((SELECT annotation_revision FROM dreamecho_memory.story_profile_command_targets WHERE `+whereScope+` AND observer_id=$6 AND target_binding_hash=$7),0)`, args(s, q.ObserverID, target.BindingHash)...).Scan(&out.AnnotationRevision)
		if e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT issued_at,expires_at FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,$6::text[])`, args(s, sourceIDs(target.Manifest.Sources))...).Scan(&out.IssuedAt, &out.ExpiresAt)
	})
	return
}

func (r *Repository) InspectStoryProfileCommand(ctx context.Context, s domain.Scope, q domain.StoryProfileCommandOriginalQuery) (out domain.StoryProfileCommandReceipt, err error) {
	err = withMemoryObserver(ctx, q.ObserverID, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT dreamecho_memory.story_profile_command_receipt($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, q.ObserverID, q.TargetBindingHash, q.IdempotencyKey)...).Scan(&raw)
		if e != nil {
			return storageError(e)
		}
		if len(raw) == 0 || string(raw) == "null" {
			return domain.ErrNotFound
		}
		if json.Unmarshal(raw, &out) != nil {
			return domain.ErrInvalid
		}
		if out.RequestFingerprint != q.RequestFingerprint {
			return domain.ErrConflict
		}
		return nil
	})
	return
}

func (r *Repository) ApplyStoryProfileCommand(ctx context.Context, s domain.Scope, c domain.StoryProfileCommand, d domain.StoryProfileCommandRequest) (out domain.StoryProfileCommandReceipt, err error) {
	err = withMemoryObserver(ctx, d.ObserverID, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		binding, e := storyProfileTargetBinding(s, d.StoryProfileTargetQuery)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,59))`, s.TenantID+s.PrincipalID+s.Region+s.InstanceID+s.BranchID+d.ObserverID+binding+c.IdempotencyKey); e != nil {
			return e
		}
		q := domain.StoryProfileCommandOriginalQuery{SchemaVersion: "1", Protocol: domain.StoryProfileCommandProtocol, ObserverID: d.ObserverID, TargetBindingHash: binding, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint}
		if found, e := r.InspectStoryProfileCommand(ctx, s, q); e == nil {
			out = found
			return nil
		} else if !errors.Is(e, domain.ErrNotFound) {
			return e
		}
		g, e := r.LockGovernance(ctx, s)
		if e != nil {
			return e
		}
		target, e := r.loadStoryCommandTarget(ctx, s, d.StoryProfileTargetQuery, c.SceneID, g)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.story_profile_command_targets(tenant_id,principal_id,region,instance_id,branch_id,observer_id,target_binding_hash)VALUES($1,$2,$3,$4,$5,$6,$7)ON CONFLICT DO NOTHING`, args(s, d.ObserverID, binding)...)
		if e != nil {
			return e
		}
		var revision uint64
		var priorAnnotation string
		e = tx.QueryRow(ctx, `SELECT annotation_revision,coalesce(current_memory_id,'') FROM dreamecho_memory.story_profile_command_targets WHERE `+whereScope+` AND observer_id=$6 AND target_binding_hash=$7 FOR UPDATE`, args(s, d.ObserverID, binding)...).Scan(&revision, &priorAnnotation)
		if e != nil {
			return e
		}
		if revision != d.AnnotationRevision {
			return domain.ErrConflict
		}
		source, memoryID := ingressID("source", c.OperationID), ingressID("memory", c.OperationID)
		bodyHash := hashText(string(c.RequestJSON))
		if _, e = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: source, Kind: "memory", ObserverID: d.ObserverID, Text: string(c.RequestJSON), BodyHash: bodyHash}); e != nil {
			return e
		}
		// No old-inference dependency is added. Erasing historical inference must
		// not erase a newly and independently submitted player statement.
		groupRefs := []any{}
		for _, raw := range target.OriginalGroups {
			group := raw.(map[string]any)
			groupRefs = append(groupRefs, map[string]any{"groupId": group["groupId"], "originScope": group["originScope"], "groupHash": group["groupHash"]})
		}
		metadata := map[string]any{"request": json.RawMessage(c.RequestJSON), "targetBindingHash": binding, "originKind": target.OriginKind, "originalManifest": target.Manifest, "originalGroups": groupRefs}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_commands(tenant_id,principal_id,region,instance_id,branch_id,operation_id,memory_id,observer_id,idempotency_key,request_fingerprint,command_kind,purpose,previous_revision,revision,previous_memory_id,replacement_memory_id,primary_source_id,primary_source_revision,correction_source_id,correction_hash,origin_turn_id,origin_run_id,session_epoch,authorization_version,subject_expires_at,story_profile_request)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'correct',$11,1,2,NULL,$7,$12,$13,$14,$15,NULL,NULL,$16,$17,$18,$19::jsonb)`, args(s, c.OperationID, memoryID, d.ObserverID, c.IdempotencyKey, c.RequestFingerprint, d.Purpose, target.Primary, d.Target.PrimarySource.SourceRevision, source, bodyHash, c.SessionEpoch, c.AuthorizationVersion, c.SubjectExpiresAt, mustJSON(metadata))...)
		if e != nil {
			return e
		}
		var at time.Time
		if e = tx.QueryRow(ctx, `SELECT created_at FROM dreamecho_memory.player_memory_commands WHERE `+whereScope+` AND operation_id=$6`, args(s, c.OperationID)...).Scan(&at); e != nil {
			return e
		}
		if e = r.writeStoryProfileStatement(ctx, s, c, d, target, memoryID, source, at); e != nil {
			return e
		}
		if d.Target.Layer == "l4_semantic" {
			oldRecords := []string{}
			if priorAnnotation != "" {
				oldRecords = append(oldRecords, priorAnnotation)
			}
			if target.OriginKind == "native_command" {
				oldRecords = append(oldRecords, d.Target.MemoryID)
			}
			if len(oldRecords) > 0 {
				if _, e = tx.Exec(ctx, `UPDATE dreamecho_memory.records m SET lifecycle='BLOCKED'WHERE m.tenant_id=$1 AND m.principal_id=$2 AND m.region=$3 AND m.instance_id=$4 AND m.branch_id=$5 AND m.observer_id=$6 AND m.memory_id=ANY($7::text[])AND m.layer='L4'AND m.lifecycle='ACTIVE'AND EXISTS(SELECT 1 FROM dreamecho_memory.story_profile_command_records cr WHERE(cr.tenant_id,cr.principal_id,cr.region,cr.instance_id,cr.branch_id,cr.memory_id,cr.observer_id)=(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.memory_id,m.observer_id))`, args(s, d.ObserverID, oldRecords)...); e != nil {
					return e
				}
			}
			// Only prior command semantic projections become historical. Their
			// original source, TOLD group, timestamps and text remain unchanged.
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.player_memory_heads(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,revision,current_memory_id,current_operation_id)VALUES($1,$2,$3,$4,$5,$6,$7,2,$6,$8)`, args(s, memoryID, d.ObserverID, c.OperationID)...); e != nil {
			return e
		}
		changed, e := tx.Exec(ctx, `UPDATE dreamecho_memory.story_profile_command_targets SET annotation_revision=annotation_revision+1,current_memory_id=$8,current_operation_id=$9 WHERE `+whereScope+` AND observer_id=$6 AND target_binding_hash=$7 AND annotation_revision=$10`, args(s, d.ObserverID, binding, memoryID, c.OperationID, d.AnnotationRevision)...)
		if e != nil {
			return e
		}
		if changed.RowsAffected() != 1 {
			return domain.ErrConflict
		}
		out, e = r.InspectStoryProfileCommand(ctx, s, q)
		return e
	})
	return
}
