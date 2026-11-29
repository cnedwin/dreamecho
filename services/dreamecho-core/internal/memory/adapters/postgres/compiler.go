package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func scopeIdentity(s domain.Scope) map[string]any {
	return map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}
}
func stringsOrEmpty(v []string) []string { return append([]string{}, v...) }
func publicReadScope(s domain.Scope, scene, purpose string, participants []string, g domain.GovernanceRevision) map[string]any {
	return map[string]any{"kind": "public_scene", "scope": scopeIdentity(s), "sceneId": scene, "observerCharacterIds": stringsOrEmpty(participants), "purpose": purpose, "permissions": []string{"metadata.read", "generation.use"}, "governanceRevision": g}
}
func characterReadScope(s domain.Scope, c domain.CompileCommand, g domain.GovernanceRevision) map[string]any {
	permissions := []string{"metadata.read", "generation.use"}
	if c.Projection == "private" {
		permissions = append(permissions, "private_body.read")
	}
	return map[string]any{"kind": "character", "scope": scopeIdentity(s), "sceneId": c.SceneID, "observerCharacterId": c.ObserverID, "purpose": c.Purpose, "permissions": permissions, "governanceRevision": g}
}
func watermark(g domain.Governance) domain.Watermark {
	return domain.Watermark{SourceSequence: g.SourceSequence, ProfileRevision: g.ProfileRevision, GovernanceRevision: g.Revision, CutoffAt: g.CutoffAt}
}
func groupProjection(s domain.Scope, c domain.EvidenceGroup, m domain.SourceManifest, g domain.Governance, read map[string]any) map[string]any {
	period := map[string]any{"startsAt": c.ValidFrom.UTC()}
	if c.ValidUntil != nil {
		period["endsAt"] = c.ValidUntil.UTC()
	}
	return map[string]any{"groupId": c.GroupID, "subjectId": s.PrincipalID, "scope": read, "completeness": "complete", "validPeriod": period, "sourceManifest": m, "governanceRevision": g.Revision, "watermark": watermark(g), "components": c.Components}
}
func normalizeComponents(c domain.EvidenceComponents, refs map[string]domain.SourceRef) domain.EvidenceComponents {
	normal := func(v domain.EvidenceComponent) domain.EvidenceComponent {
		v.Source = refs[v.Source.SourceID]
		return v
	}
	list := func(v []domain.EvidenceComponent) []domain.EvidenceComponent {
		out := []domain.EvidenceComponent{}
		for _, x := range v {
			out = append(out, normal(x))
		}
		return out
	}
	c.Claim = normal(c.Claim)
	c.SubjectBinding = normal(c.SubjectBinding)
	c.Corrections = list(c.Corrections)
	c.Negations = list(c.Negations)
	c.Conditions = list(c.Conditions)
	c.CounterEvidence = list(c.CounterEvidence)
	c.TemporalLimits = list(c.TemporalLimits)
	return c
}
func (r *Repository) eligible(ctx context.Context, s domain.Scope, ref domain.SourceRef, c domain.CompileCommand) (bool, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return false, err
	}
	observers := c.ParticipantCharacterIDs
	if c.Projection == "private" {
		observers = []string{c.ObserverID}
	}
	for _, observer := range observers {
		var acquired, generation, private, disclosed bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions WHERE "+whereScope+" AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND acquired_at<=statement_timestamp() AND observation_id IS NOT NULL),EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE "+whereScope+" AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission='generation.use' AND valid_until>statement_timestamp()),EXISTS(SELECT 1 FROM dreamecho_memory.source_grants WHERE "+whereScope+" AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission='private_body.read' AND valid_until>statement_timestamp()),EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants WHERE "+whereScope+" AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND audience_kind='PUBLIC' AND valid_until>statement_timestamp())", args(s, ref.SourceID, ref.SourceRevision, observer, c.Purpose)...).Scan(&acquired, &generation, &private, &disclosed)
		if err != nil {
			return false, err
		}
		if !acquired {
			acquired, err = r.forkAcquired(ctx, s, ref, observer, c.Purpose)
			if err != nil {
				return false, err
			}
		}
		if !acquired || !generation || (c.Projection == "private" && !private) || (c.Projection == "public" && !disclosed) {
			return false, nil
		}
	}
	return true, nil
}
func (r *Repository) Compile(ctx context.Context, s domain.Scope, c domain.CompileCommand) (domain.CompiledContext, error) {
	if c.RelationshipLearningPolicy != "" && c.RelationshipLearningPolicy != "dreamecho.relationship_learning.public_evidence.v1" {
		return domain.CompiledContext{}, domain.ErrInvalid
	}
	if c.Role == "actor" && c.Projection == "private" {
		var result domain.CompiledContext
		err := withMemoryObserver(ctx, c.ObserverID, func(ctx context.Context) error {
			var err error
			result, err = r.compileWithinObserver(ctx, s, c)
			return err
		})
		return result, err
	}
	return r.compileWithinObserver(ctx, s, c)
}
func (r *Repository) compileWithinObserver(ctx context.Context, s domain.Scope, c domain.CompileCommand) (domain.CompiledContext, error) {
	g, err := r.LockGovernance(ctx, s)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	if r.validator == nil {
		return domain.CompiledContext{}, domain.ErrInvalid
	}
	tx, _ := platform.Session(ctx)
	w := watermark(g)
	read := publicReadScope(s, c.SceneID, c.Purpose, c.ParticipantCharacterIDs, g.Revision)
	if c.Role == "actor" {
		read = characterReadScope(s, c, g.Revision)
	}
	audience := map[string]any{"kind": "public_scene", "scope": scopeIdentity(s), "sceneId": c.SceneID, "participantCharacterIds": stringsOrEmpty(c.ParticipantCharacterIDs), "audienceRevision": c.World.WorldRevision}
	if c.Projection == "private" {
		audience = map[string]any{"kind": "private_character", "scope": scopeIdentity(s), "principalId": s.PrincipalID, "observerCharacterId": c.ObserverID, "audienceRevision": c.World.WorldRevision}
	}
	contentProjection, ingressRef, err := r.mandatoryPlaytestProjection(ctx, s, c, g)
	if err == nil && contentProjection == nil {
		contentProjection, ingressRef, err = r.mandatoryApprovedExperimentProjection(ctx, s, c, g)
	}
	if err != nil {
		return domain.CompiledContext{}, err
	}
	var bootstrap *domain.CharacterBootstrapProjection
	if c.Role == "actor" && c.Projection == "private" && contentProjection != nil && (contentProjection["viewKind"] == "current_scene_v5" || contentProjection["viewKind"] == "current_scene_approved_v2") {
		if c.Purpose != "character_response" {
			return domain.CompiledContext{}, domain.ErrInvalid
		}
		value, e := r.actorBootstrapForContent(ctx, s, c.ObserverID, contentProjection["viewKind"])
		if e != nil {
			if e == domain.ErrNotFound {
				e = domain.ErrBlocked
			}
			return domain.CompiledContext{}, e
		}
		bootstrap = &value
	}
	if ingressRef != nil {
		found := false
		for _, ref := range c.World.Sources {
			if ref.SourceID == ingressRef.SourceID {
				if ref != *ingressRef {
					return domain.CompiledContext{}, domain.ErrConflict
				}
				found = true
			}
		}
		if !found {
			c.World.Sources = append(append([]domain.SourceRef(nil), c.World.Sources...), *ingressRef)
		}
	}
	worldRefs, err := r.currentRefs(ctx, s, c.World.Sources, g.Revision)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	sourceLimit := 256
	if c.Projection == "private" {
		sourceLimit = 128
	}
	if len(worldRefs) > sourceLimit {
		return domain.CompiledContext{}, domain.ErrBudget
	}
	worldManifest, err := makeManifest(worldRefs, g.Revision)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	world := map[string]any{"scope": scopeIdentity(s), "sceneId": c.SceneID, "worldRevision": c.World.WorldRevision, "visibleCharacterIds": stringsOrEmpty(c.World.VisibleCharacterIDs), "visibleItemIds": stringsOrEmpty(c.World.VisibleItemIDs), "allowedActions": stringsOrEmpty(c.World.AllowedActions), "observationRefs": stringsOrEmpty(c.World.ObservationRefs), "sourceManifest": worldManifest, "governanceRevision": g.Revision}
	if c.Role == "actor" {
		world["observerCharacterId"] = c.ObserverID
	}
	rootRefs := map[string]domain.SourceRef{}
	for _, ref := range worldRefs {
		rootRefs[ref.SourceID] = ref
	}
	if err = addBootstrapSources(rootRefs, bootstrap); err != nil {
		return domain.CompiledContext{}, err
	}
	if len(rootRefs) > sourceLimit {
		return domain.CompiledContext{}, domain.ErrBudget
	}
	groups := []any{}
	selections := []any{}
	used, auditUsed := 0, 0
	var candidates []domain.EvidenceGroup
	if recentV5Context(contentProjection) {
		candidates, err = r.recentContextGroups(ctx, s, c)
		if err != nil {
			return domain.CompiledContext{}, err
		}
	} else {
		// Filter before reading evidence bodies: public compilation never reads private groups.
		rows, err := tx.Query(ctx, "SELECT group_id,public,coalesce(observer_id,''),components,valid_from,valid_until FROM dreamecho_memory.evidence_groups WHERE "+whereScope+" AND scene_id=$6 AND purpose=$7 AND valid_from<=statement_timestamp() AND (valid_until IS NULL OR valid_until>statement_timestamp()) AND (public OR ($8='private' AND observer_id=$9)) ORDER BY valid_from DESC,group_id LIMIT 128", args(s, c.SceneID, c.Purpose, c.Projection, c.ObserverID)...)
		if err != nil {
			return domain.CompiledContext{}, err
		}
		candidates = []domain.EvidenceGroup{}
		for rows.Next() {
			var group domain.EvidenceGroup
			var raw []byte
			if err = rows.Scan(&group.GroupID, &group.Public, &group.ObserverID, &raw, &group.ValidFrom, &group.ValidUntil); err != nil {
				rows.Close()
				return domain.CompiledContext{}, err
			}
			if err = json.Unmarshal(raw, &group.Components); err != nil {
				rows.Close()
				return domain.CompiledContext{}, domain.ErrInvalid
			}
			group.SceneID = c.SceneID
			group.Purpose = c.Purpose
			candidates = append(candidates, group)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return domain.CompiledContext{}, err
		}
	}
	ownCount := len(candidates)
	inherited, e := r.forkContextGroupIDs(ctx, s, c)
	if e != nil {
		return domain.CompiledContext{}, e
	}
	candidates = append(candidates, inherited...)
	optionalCtx, err := optionalContextQueryScope(ctx)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	for index, group := range candidates {
		if index >= ownCount {
			loaded, e := r.forkContextGroup(optionalCtx, s, c, group.GroupID)
			if e == platform.ErrQueryBudget {
				break
			}
			if e != nil {
				return domain.CompiledContext{}, e
			}
			if loaded == nil {
				continue
			}
			group = *loaded
		}
		refs, allowed, e := r.compileGroupRefs(optionalCtx, s, c, g, group, recentV5Context(contentProjection))
		if e == platform.ErrQueryBudget {
			break
		}
		if e != nil {
			return domain.CompiledContext{}, e
		}
		// Do not reveal excluded private/permission-denied source identities in model input.
		if !allowed {
			continue
		}
		all := []domain.SourceRef{}
		for _, ref := range refs {
			all = append(all, ref)
		}
		manifest, e := makeManifest(all, g.Revision)
		if e != nil {
			return domain.CompiledContext{}, e
		}
		group.Components = normalizeComponents(group.Components, refs)
		groupRead := publicReadScope(s, c.SceneID, c.Purpose, c.ParticipantCharacterIDs, g.Revision)
		if c.Projection == "private" {
			groupRead = characterReadScope(s, c, g.Revision)
		}
		projected := groupProjection(s, group, manifest, g, groupRead)
		raw, _ := json.Marshal(projected)
		selection := map[string]any{"groupId": group.GroupID, "disposition": "selected", "reason": "relevant", "sourceRefs": manifest.Sources}
		auditBytes := len(mustJSON(selection)) + 32
		if auditUsed+auditBytes > c.MaxBytes/4 {
			break
		}
		auditUsed += auditBytes
		unionCount := len(rootRefs)
		for id := range refs {
			if _, exists := rootRefs[id]; !exists {
				unionCount++
			}
		}
		// Reserve the fixed envelope and select whole groups. The final exact check below
		// removes trailing whole groups if source closure/receipt overhead exceeds budget.
		if used+len(raw) > c.MaxBytes/2 || len(groups) >= domain.ContextSelectedGroupLimit || unionCount > sourceLimit {
			selection["disposition"] = "excluded"
			selection["reason"] = "budget_whole_group_excluded"
			selections = append(selections, selection)
			continue
		}
		used += len(raw)
		groups = append(groups, projected)
		selections = append(selections, selection)
		for _, ref := range manifest.Sources {
			rootRefs[ref.SourceID] = ref
		}
	}
	memoryRecords := []any{}
	profileFacts := []any{}
	if c.Projection == "private" {
		var memoryRefs map[string]domain.SourceRef
		memoryRecords, profileFacts, memoryRefs, err = r.memoryProjections(ctx, s, c, g, groups, rootRefs)
		if err != nil {
			return domain.CompiledContext{}, err
		}
		for id, ref := range memoryRefs {
			rootRefs[id] = ref
		}
	}
	if err = r.appendForkMemoryRecords(ctx, s, c, g, groups, &memoryRecords, rootRefs); err != nil {
		return domain.CompiledContext{}, err
	}
	all := []domain.SourceRef{}
	for _, ref := range rootRefs {
		all = append(all, ref)
	}
	manifest, err := makeManifest(all, g.Revision)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	from := w
	if c.FromWatermark != nil {
		from = *c.FromWatermark
		if from.SourceSequence > w.SourceSequence || from.CutoffAt.After(w.CutoffAt) {
			return domain.CompiledContext{}, domain.ErrInvalid
		}
	}
	invalidated := []string{}
	changeRows, err := tx.Query(ctx, "SELECT DISTINCT source_id FROM dreamecho_memory.source_changes WHERE "+whereScope+" AND sequence>$6 AND sequence<=$7 AND change_kind IN ('BLOCKED','ERASED') ORDER BY source_id LIMIT $8", args(s, from.SourceSequence, w.SourceSequence, domain.ContextInvalidationLimit+1)...)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	for changeRows.Next() {
		var id string
		if err = changeRows.Scan(&id); err != nil {
			changeRows.Close()
			return domain.CompiledContext{}, err
		}
		invalidated = append(invalidated, id)
		if len(invalidated) > domain.ContextInvalidationLimit {
			changeRows.Close()
			return domain.CompiledContext{}, domain.ErrBudget
		}
	}
	err = changeRows.Err()
	changeRows.Close()
	if err != nil {
		return domain.CompiledContext{}, err
	}
	delta := map[string]any{"fromWatermark": from, "toWatermark": w, "invalidatedSourceIds": invalidated}
	// Delta additions contain only exact selected source refs visible to this audience.
	added := []domain.SourceRef{}
	if c.FromWatermark != nil && len(manifest.Sources) > 0 {
		ids := make([]string, 0, len(manifest.Sources))
		for _, ref := range manifest.Sources {
			ids = append(ids, ref.SourceID)
		}
		freshRows, e := tx.Query(ctx, "SELECT DISTINCT source_id FROM dreamecho_memory.source_changes WHERE "+whereScope+" AND source_id=ANY($6::text[]) AND sequence>$7 AND sequence<=$8 AND change_kind IN ('ACTIVE','CORRECTION','ACQUISITION','MEMORY','PROFILE') ORDER BY source_id", args(s, ids, from.SourceSequence, w.SourceSequence)...)
		if e != nil {
			return domain.CompiledContext{}, e
		}
		fresh := map[string]bool{}
		for freshRows.Next() {
			var id string
			if e = freshRows.Scan(&id); e != nil {
				freshRows.Close()
				return domain.CompiledContext{}, e
			}
			fresh[id] = true
		}
		e = freshRows.Err()
		freshRows.Close()
		if e != nil {
			return domain.CompiledContext{}, e
		}
		for _, ref := range manifest.Sources {
			if fresh[ref.SourceID] {
				added = append(added, ref)
			}
		}
	}
	if c.Projection == "private" {
		delta["addedSources"] = added
		delta["updatedFactIds"] = []string{}
	} else {
		delta["addedPublicSources"] = added
	}
	receipt := map[string]any{"contextId": c.ContextID, "selections": selections, "sourceManifest": manifest, "watermark": w, "policyVersion": c.PolicyVersion, "budgetVersion": c.BudgetVersion, "governanceRevision": g.Revision}
	pack := map[string]any{"role": c.Role, "contextId": c.ContextID, "runId": c.RunID, "turnId": c.TurnID, "readScope": read, "outputAudience": audience, "worldPerception": world, "sourceManifest": manifest, "governanceRevision": g.Revision, "watermark": w, "delta": delta, "contextReceipt": receipt}
	if c.RelationshipLearningPolicy == "dreamecho.relationship_learning.public_evidence.v1" && g.LearningEnabled && c.Role == "actor" && c.Projection == "public" && c.Purpose == "character_response" {
		pack["relationshipLearning"] = map[string]any{"schemaVersion": "1", "policyVersion": c.RelationshipLearningPolicy, "observerCharacterId": c.ObserverID, "governanceRevision": g.Revision, "allowedLayers": []string{"l5_relationship"}, "maxCandidates": 1}
	}
	if c.PersonaLearningPolicy != "" && c.PersonaLearningPolicy != "dreamecho.persona_learning.public_evidence_private_output.v1" {
		return domain.CompiledContext{}, domain.ErrInvalid
	}
	if c.PersonaLearningPolicy != "" && g.LearningEnabled && c.Role == "actor" && c.Projection == "public" && c.Purpose == "character_response" {
		if c.RelationshipLearningPolicy != "" {
			return domain.CompiledContext{}, domain.ErrInvalid
		}
		pack["personaLearning"] = map[string]any{"schemaVersion": "1", "policyVersion": c.PersonaLearningPolicy, "observerCharacterId": c.ObserverID, "subjectId": s.PrincipalID, "outputAudience": map[string]any{"kind": "private_character", "scope": scopeIdentity(s), "principalId": s.PrincipalID, "observerCharacterId": c.ObserverID, "audienceRevision": c.World.WorldRevision}, "governanceRevision": g.Revision, "allowedFacets": []string{"current_goal"}, "maxCandidates": 1}
	}
	if contentProjection != nil {
		pack["contentProjection"] = contentProjection
	}
	if bootstrap != nil {
		pack["characterBootstrap"] = bootstrapWire(*bootstrap)
	}
	if c.Role == "actor" {
		pack["projectionKind"] = c.Projection
	}
	if c.Projection == "private" {
		acquisitions, err := r.acquisitionProjection(ctx, s, c, manifest.Sources, g)
		if err != nil {
			return domain.CompiledContext{}, err
		}
		pack["acquisitions"] = acquisitions
		pack["evidenceGroups"] = groups
		pack["memoryRecords"] = memoryRecords
		profileManifest, err := factSourceManifest(profileFacts, g.Revision)
		if err != nil {
			return domain.CompiledContext{}, err
		}
		pack["profileSlice"] = map[string]any{"profileRevision": g.ProfileRevision, "readScope": read, "audience": audience, "purpose": c.Purpose, "facts": profileFacts, "sourceManifest": profileManifest, "watermark": w, "delta": map[string]any{"fromWatermark": from, "toWatermark": w, "addedSources": []any{}, "invalidatedSourceIds": invalidated, "updatedFactIds": []string{}}, "governanceRevision": g.Revision}
	} else {
		pack["publicEvidenceGroups"] = groups
		pack["presentationPreferences"] = map[string]any{"pace": "balanced", "responseLength": "standard", "focus": "dialogue", "governanceRevision": g.Revision}
	}
	if err = r.setForkSourceLineage(ctx, s, pack, manifest.Sources); err != nil {
		return domain.CompiledContext{}, err
	}
	raw, _ := json.Marshal(pack)
	hash, err := wire.CanonicalHash(raw)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	receipt["contextHash"] = hash
	raw, _ = json.Marshal(pack)
	// Envelope, closure, acquisition and audit bytes count toward the same budget.
	// If the final wire projection is too large, remove a whole trailing group and
	// rebuild its entire closure; no correction/condition fragment survives alone.
	for len(raw) > c.MaxBytes {
		dropRecord := len(groups) == 0
		if dropRecord {
			if len(memoryRecords) == 0 {
				return domain.CompiledContext{}, domain.ErrBudget
			}
			removed := memoryRecords[len(memoryRecords)-1].(map[string]any)
			memoryRecords = memoryRecords[:len(memoryRecords)-1]
			if fact, ok := removed["fact"].(map[string]any); ok {
				kept := []any{}
				for _, value := range profileFacts {
					if value.(map[string]any)["factId"] != fact["factId"] {
						kept = append(kept, value)
					}
				}
				profileFacts = kept
			}
		} else {
			removed := groups[len(groups)-1].(map[string]any)["groupId"].(string)
			groups = groups[:len(groups)-1]
			for _, item := range selections {
				selection := item.(map[string]any)
				if selection["groupId"] == removed {
					selection["disposition"] = "excluded"
					selection["reason"] = "budget_whole_group_excluded"
				}
			}
		}
		rootRefs = map[string]domain.SourceRef{}
		for _, ref := range worldRefs {
			rootRefs[ref.SourceID] = ref
		}
		if err = addBootstrapSources(rootRefs, bootstrap); err != nil {
			return domain.CompiledContext{}, err
		}
		for _, item := range groups {
			for _, ref := range item.(map[string]any)["sourceManifest"].(domain.SourceManifest).Sources {
				rootRefs[ref.SourceID] = ref
			}
		}
		if c.Projection == "private" {
			var memoryRefs map[string]domain.SourceRef
			if dropRecord {
				memoryRefs, err = recordSourceClosure(memoryRecords)
			} else {
				memoryRecords, profileFacts, memoryRefs, err = r.memoryProjections(ctx, s, c, g, groups, rootRefs)
			}
			if err != nil {
				return domain.CompiledContext{}, err
			}
			for id, ref := range memoryRefs {
				rootRefs[id] = ref
			}
			if !dropRecord {
				if err = r.appendForkMemoryRecords(ctx, s, c, g, groups, &memoryRecords, rootRefs); err != nil {
					return domain.CompiledContext{}, err
				}
			}
			pack["memoryRecords"] = memoryRecords
			profile := pack["profileSlice"].(map[string]any)
			profile["facts"] = profileFacts
			profileManifest, e := factSourceManifest(profileFacts, g.Revision)
			if e != nil {
				return domain.CompiledContext{}, e
			}
			profile["sourceManifest"] = profileManifest
		}
		all = []domain.SourceRef{}
		for _, ref := range rootRefs {
			all = append(all, ref)
		}
		manifest, err = makeManifest(all, g.Revision)
		if err != nil {
			return domain.CompiledContext{}, err
		}
		pack["sourceManifest"] = manifest
		if err = r.setForkSourceLineage(ctx, s, pack, manifest.Sources); err != nil {
			return domain.CompiledContext{}, err
		}
		receipt["sourceManifest"] = manifest
		filteredAdded := []domain.SourceRef{}
		for _, ref := range added {
			if _, ok := rootRefs[ref.SourceID]; ok {
				filteredAdded = append(filteredAdded, ref)
			}
		}
		if c.Projection == "private" {
			pack["evidenceGroups"] = groups
			delta["addedSources"] = filteredAdded
			acquisitions, e := r.acquisitionProjection(ctx, s, c, manifest.Sources, g)
			if e != nil {
				return domain.CompiledContext{}, e
			}
			pack["acquisitions"] = acquisitions
		} else {
			pack["publicEvidenceGroups"] = groups
			delta["addedPublicSources"] = filteredAdded
		}
		delete(receipt, "contextHash")
		raw, _ = json.Marshal(pack)
		hash, err = wire.CanonicalHash(raw)
		if err != nil {
			return domain.CompiledContext{}, err
		}
		receipt["contextHash"] = hash
		raw, _ = json.Marshal(pack)
	}
	if err = r.validator.Validate("#/$defs/ContextPack", raw); err != nil {
		return domain.CompiledContext{}, fmt.Errorf("%w: compiled ContextPack contract", domain.ErrInvalid)
	}
	if err = r.lockSources(ctx, s, sourceIDs(manifest.Sources), false); err != nil {
		return domain.CompiledContext{}, err
	}
	current, err := r.currentRefs(ctx, s, manifest.Sources, g.Revision)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	for i, ref := range current {
		if ref != manifest.Sources[i] {
			return domain.CompiledContext{}, domain.ErrConflict
		}
	}
	var changedAfterWatermark bool
	err = tx.QueryRow(ctx, "WITH RECURSIVE ancestors(id) AS(SELECT unnest($6::text[]) UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5) SELECT EXISTS(SELECT 1 FROM dreamecho_memory.source_changes WHERE "+whereScope+" AND source_id IN(SELECT id FROM ancestors) AND sequence>$7)", args(s, sourceIDs(manifest.Sources), g.SourceSequence)...).Scan(&changedAfterWatermark)
	if err != nil {
		return domain.CompiledContext{}, err
	}
	if changedAfterWatermark {
		return domain.CompiledContext{}, domain.ErrConflict
	}
	receiptJSON, _ := json.Marshal(receipt)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.context_receipts(tenant_id,principal_id,region,instance_id,branch_id,context_id,turn_id,run_id,context_hash,source_sequence,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", args(s, c.ContextID, c.TurnID, c.RunID, hash, g.SourceSequence, receiptJSON)...)
	if err != nil {
		return domain.CompiledContext{}, storageError(err)
	}
	return domain.CompiledContext{JSON: raw, ContextHash: hash, SourceManifest: manifest, Governance: g, Watermark: w}, nil
}
func (r *Repository) acquisitionProjection(ctx context.Context, s domain.Scope, c domain.CompileCommand, refs []domain.SourceRef, g domain.Governance) ([]any, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	out := []any{}
	kinds := map[string]string{"INITIAL": "initial_knowledge", "OBSERVED": "witnessed", "TOLD": "explicitly_told", "DISCLOSED": "approved_disclosure"}
	for _, ref := range refs {
		rows, err := tx.Query(ctx, "SELECT record_id,acquisition_kind,event_sequence,acquired_at,observation_id FROM dreamecho_memory.acquisitions WHERE "+whereScope+" AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND acquired_at<=statement_timestamp() AND observation_id IS NOT NULL ORDER BY record_id LIMIT 1", args(s, ref.SourceID, ref.SourceRevision, c.ObserverID, c.Purpose)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, kind, observation string
			var seq uint64
			var at time.Time
			if err = rows.Scan(&id, &kind, &seq, &at, &observation); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, map[string]any{"acquisitionId": id, "observerCharacterId": c.ObserverID, "source": ref, "scope": scopeIdentity(s), "acquiredAt": at.UTC(), "eventSequence": seq, "acquisitionKind": kinds[kind], "purposeScope": []string{c.Purpose}, "observationId": observation, "governanceRevision": g.Revision, "lifecycle": "active"})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		inherited, e := r.forkAcquisitionProjection(ctx, s, c, ref, g)
		if e != nil {
			return nil, e
		}
		out = append(out, inherited...)
	}
	return out, nil
}
