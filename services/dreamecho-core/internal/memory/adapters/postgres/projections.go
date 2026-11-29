package postgres

import (
	"context"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// Every nested source reference must be an exact admitted manifest member.
func projectionSourcesMatch(v any, refs map[string]domain.SourceRef) bool {
	switch node := v.(type) {
	case map[string]any:
		if _, ok := node["sourceId"]; ok {
			if _, hasRevision := node["sourceRevision"]; hasRevision {
				raw, _ := json.Marshal(node)
				var ref domain.SourceRef
				if json.Unmarshal(raw, &ref) != nil || refs[ref.SourceID] != ref {
					return false
				}
			}
		}
		for _, child := range node {
			if !projectionSourcesMatch(child, refs) {
				return false
			}
		}
	case []any:
		for _, child := range node {
			if !projectionSourcesMatch(child, refs) {
				return false
			}
		}
	}
	return true
}
func groupDependenciesSelected(v any, groups map[string]bool) bool {
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			if k == "evidenceGroups" || k == "supportingEvidence" || k == "counterEvidence" {
				if ids, ok := child.([]any); ok {
					for _, id := range ids {
						if name, ok := id.(string); ok && !groups[name] {
							return false
						}
					}
				}
			}
			if !groupDependenciesSelected(child, groups) {
				return false
			}
		}
	case []any:
		for _, child := range node {
			if !groupDependenciesSelected(child, groups) {
				return false
			}
		}
	}
	return true
}
func rewriteProjection(v any, refs map[string]domain.SourceRef, g domain.GovernanceRevision) any {
	switch node := v.(type) {
	case map[string]any:
		if id, ok := node["sourceId"].(string); ok {
			if ref, found := refs[id]; found {
				raw, _ := json.Marshal(ref)
				var out map[string]any
				json.Unmarshal(raw, &out)
				return out
			}
		}
		if _, ok := node["manifestHash"]; ok {
			raw, _ := json.Marshal(node)
			var old domain.SourceManifest
			json.Unmarshal(raw, &old)
			current := []domain.SourceRef{}
			for _, ref := range old.Sources {
				current = append(current, refs[ref.SourceID])
			}
			manifest, _ := makeManifest(current, g)
			raw, _ = json.Marshal(manifest)
			var out map[string]any
			json.Unmarshal(raw, &out)
			return out
		}
		out := map[string]any{}
		for k, child := range node {
			if k == "governanceRevision" {
				out[k] = g
			} else {
				out[k] = rewriteProjection(child, refs, g)
			}
		}
		return out
	case []any:
		out := []any{}
		for _, child := range node {
			out = append(out, rewriteProjection(child, refs, g))
		}
		return out
	default:
		return v
	}
}
func (r *Repository) memoryProjections(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance, groups []any, baseRefs map[string]domain.SourceRef) ([]any, []any, map[string]domain.SourceRef, error) {
	records := []any{}
	facts := []any{}
	closure := map[string]domain.SourceRef{}
	tx, _ := platform.Session(ctx)
	selected := map[string]bool{}
	for _, group := range groups {
		selected[group.(map[string]any)["groupId"].(string)] = true
	}
	// The only join is to Memory's provenance relation. Its deferred FK is the
	// cross-module proof; this adapter never reads World or Interaction tables.
	rows, err := tx.Query(ctx, "SELECT m.memory_id,m.layer,m.projection->'body' FROM dreamecho_memory.records m LEFT JOIN dreamecho_memory.committed_memory_provenance p USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id) WHERE m.tenant_id=$1 AND m.principal_id=$2 AND m.region=$3 AND m.instance_id=$4 AND m.branch_id=$5 AND m.observer_id=$6 AND m.lifecycle='ACTIVE' AND m.valid_from<=statement_timestamp() AND (m.valid_until IS NULL OR m.valid_until>statement_timestamp()) AND (m.layer='L1' OR p.memory_id IS NOT NULL OR dreamecho_memory.story_profile_command_record_admitted(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.memory_id,m.observer_id)) ORDER BY m.layer,m.memory_id LIMIT 64", args(s, c.ObserverID)...)
	if err != nil {
		return nil, nil, nil, err
	}
	type candidate struct {
		id, layer string
		raw       []byte
	}
	candidates := []candidate{}
	for rows.Next() {
		var next candidate
		if err = rows.Scan(&next.id, &next.layer, &next.raw); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		candidates = append(candidates, next)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, nil, err
	}
	for _, candidate := range candidates {
		var body map[string]any
		if json.Unmarshal(candidate.raw, &body) != nil {
			return nil, nil, nil, domain.ErrInvalid
		}
		if candidate.layer == "L1" {
			if body["runId"] != c.RunID {
				continue
			}
			expires, err := time.Parse(time.RFC3339Nano, body["expiresAt"].(string))
			if err != nil || !expires.After(g.CutoffAt) {
				continue
			}
		}
		if scene, ok := body["sceneId"].(string); ok && scene != c.SceneID {
			continue
		}
		if !groupDependenciesSelected(body, selected) {
			continue
		}
		if fact, ok := body["fact"].(map[string]any); ok {
			if fact["purpose"] != c.Purpose {
				continue
			}
			var suppressed bool
			err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions WHERE "+whereScope+" AND active AND purpose=$6 AND (facet=$7 OR facet='*' OR source_id IN(SELECT source_id FROM dreamecho_memory.records WHERE "+whereScope+" AND memory_id=$8)))", args(s, c.Purpose, fact["facet"], candidate.id)...).Scan(&suppressed)
			if err != nil {
				return nil, nil, nil, err
			}
			if suppressed {
				continue
			}
		}
		raw, _ := json.Marshal(body["sourceManifest"])
		var manifest domain.SourceManifest
		if json.Unmarshal(raw, &manifest) != nil {
			return nil, nil, nil, domain.ErrInvalid
		}
		refs := map[string]domain.SourceRef{}
		allowed := true
		for _, ref := range manifest.Sources {
			actual, e := r.readSource(ctx, s, ref.SourceID, g.Revision)
			if e != nil {
				if e == domain.ErrNotFound {
					allowed = false
					break
				}
				return nil, nil, nil, e
			}
			if actual.SourceRevision != ref.SourceRevision || actual.ContentHash != ref.ContentHash {
				return nil, nil, nil, domain.ErrConflict
			}
			if actual.GovernanceRevision.SourceEpoch != ref.GovernanceRevision.SourceEpoch || actual.GovernanceRevision.SuppressionEpoch != ref.GovernanceRevision.SuppressionEpoch {
				allowed = false
				break
			}
			ok, e := r.eligible(ctx, s, actual, c)
			// An admitted private cognition is not a new World observation. Its
			// own primary source uses the exact committed memory certificate and
			// explicit reuse grants; every evidence source still requires actual
			// acquisition through the ordinary eligibility path above.
			if e == nil && !ok && c.Projection == "private" {
				var primary string
				if err = tx.QueryRow(ctx, "SELECT source_id FROM dreamecho_memory.records WHERE "+whereScope+" AND memory_id=$6 AND observer_id=$7", args(s, candidate.id, c.ObserverID)...).Scan(&primary); err != nil {
					return nil, nil, nil, err
				}
				if primary == actual.SourceID {
					ok, e = r.ownMemoryPrimaryEligible(ctx, s, primary, c.ObserverID, c.Purpose)
				}
			}
			if e != nil {
				return nil, nil, nil, e
			}
			if !ok {
				allowed = false
				break
			}
			refs[ref.SourceID] = actual
		}
		if !allowed {
			continue
		}
		union := map[string]bool{}
		for id := range baseRefs {
			union[id] = true
		}
		for id := range closure {
			union[id] = true
		}
		for id := range refs {
			union[id] = true
		}
		if len(union) > 128 {
			continue
		}
		current := bindProjection(rewriteProjection(body, refs, g.Revision), s, c, g.Revision).(map[string]any)
		if r.validator.Validate("#/$defs/MemoryRecord", mustJSON(current)) != nil {
			return nil, nil, nil, domain.ErrInvalid
		}
		records = append(records, current)
		for id, ref := range refs {
			closure[id] = ref
		}
		if fact, ok := current["fact"].(map[string]any); ok {
			var registered bool
			err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_facts WHERE "+whereScope+" AND memory_id=$6 AND observer_id=$7 AND purpose=$8)", args(s, candidate.id, c.ObserverID, c.Purpose)...).Scan(&registered)
			if err != nil {
				return nil, nil, nil, err
			}
			if registered && len(facts) < 16 {
				facts = append(facts, fact)
			}
		}
	}
	return records, facts, closure, nil
}
func bindProjection(v any, s domain.Scope, c domain.CompileCommand, g domain.GovernanceRevision) any {
	switch node := v.(type) {
	case map[string]any:
		if kind, ok := node["kind"].(string); ok {
			if kind == "character" || kind == "public_scene" {
				if _, readScope := node["permissions"]; readScope {
					return characterReadScope(s, c, g)
				}
			}
			if kind == "private_character" {
				return map[string]any{"kind": "private_character", "scope": scopeIdentity(s), "principalId": s.PrincipalID, "observerCharacterId": c.ObserverID, "audienceRevision": c.World.WorldRevision}
			}
			if kind == "public_scene" {
				if _, audience := node["participantCharacterIds"]; audience {
					return map[string]any{"kind": "private_character", "scope": scopeIdentity(s), "principalId": s.PrincipalID, "observerCharacterId": c.ObserverID, "audienceRevision": c.World.WorldRevision}
				}
			}
		}
		out := map[string]any{}
		for k, child := range node {
			out[k] = bindProjection(child, s, c, g)
		}
		return out
	case []any:
		out := []any{}
		for _, child := range node {
			out = append(out, bindProjection(child, s, c, g))
		}
		return out
	default:
		return v
	}
}
func recordSourceClosure(records []any) (map[string]domain.SourceRef, error) {
	out := map[string]domain.SourceRef{}
	for _, record := range records {
		raw, _ := json.Marshal(branchForkRecordBody(record)["sourceManifest"])
		var manifest domain.SourceManifest
		if json.Unmarshal(raw, &manifest) != nil {
			return nil, domain.ErrInvalid
		}
		for _, ref := range manifest.Sources {
			out[ref.SourceID] = ref
		}
	}
	return out, nil
}
func factSourceManifest(facts []any, g domain.GovernanceRevision) (domain.SourceManifest, error) {
	byID := map[string]domain.SourceRef{}
	for _, v := range facts {
		fact := v.(map[string]any)
		raw, _ := json.Marshal(fact["sourceRefs"])
		var refs []domain.SourceRef
		if json.Unmarshal(raw, &refs) != nil {
			return domain.SourceManifest{}, domain.ErrInvalid
		}
		for _, ref := range refs {
			byID[ref.SourceID] = ref
		}
	}
	refs := []domain.SourceRef{}
	for _, ref := range byID {
		refs = append(refs, ref)
	}
	return makeManifest(refs, g)
}
func mustJSON(v any) []byte { raw, _ := json.Marshal(v); return raw }
