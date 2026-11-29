package postgres

import (
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func branchForkRecordBody(record any) map[string]any {
	value, ok := record.(map[string]any)
	if !ok {
		return nil
	}
	if value["kind"] == "inherited_cognition" {
		body, _ := value["memory"].(map[string]any)
		return body
	}
	return value
}

// appendForkMemoryRecords retains original record identity/classification and
// time. Only current SourceRefs/read audience are rebound. Original private
// cognition is a separately marked reference, never a new World observation.
func (r *Repository) appendForkMemoryRecords(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance, groups []any, records *[]any, refs map[string]domain.SourceRef) error {
	if c.Projection != "private" {
		return nil
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.read_branch_fork_records(text,text,text,text,text,text,text)')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.read_branch_fork_records($1,$2,$3,$4,$5,$6,$7)`, args(s, c.ObserverID, c.Purpose)...).Scan(&raw)
	if e != nil {
		return storageError(e)
	}
	var values []map[string]any
	if json.Unmarshal(raw, &values) != nil {
		return domain.ErrInvalid
	}
	selected := map[string]bool{}
	for _, v := range groups {
		selected[v.(map[string]any)["groupId"].(string)] = true
	}
	for _, wrapper := range values {
		if len(*records) >= 64 {
			break
		}
		body, ok := wrapper["memory"].(map[string]any)
		if !ok {
			return domain.ErrInvalid
		}
		if !groupDependenciesSelected(body, selected) {
			continue
		}
		if fact, ok := body["fact"].(map[string]any); ok && fact["purpose"] != c.Purpose {
			continue
		}
		var original domain.SourceManifest
		if json.Unmarshal(mustJSON(body["sourceManifest"]), &original) != nil {
			return domain.ErrInvalid
		}
		current := map[string]domain.SourceRef{}
		allowed := true
		primary, _ := wrapper["primarySourceId"].(string)
		for _, ref := range original.Sources {
			actual, e := r.readSource(ctx, s, ref.SourceID, g.Revision)
			if e != nil {
				if e == domain.ErrNotFound {
					allowed = false
					break
				}
				return e
			}
			if actual.SourceRevision != ref.SourceRevision || actual.ContentHash != ref.ContentHash {
				return domain.ErrConflict
			}
			if actual.SourceID != primary {
				ok, e := r.recentContextEligible(ctx, s, actual, c)
				if e != nil {
					return e
				}
				if !ok {
					allowed = false
					break
				}
			}
			current[actual.SourceID] = actual
		}
		if !allowed {
			continue
		}
		if _, exists := current[primary]; !exists {
			return domain.ErrInvalid
		}
		count := len(refs)
		for id := range current {
			if _, ok := refs[id]; !ok {
				count++
			}
		}
		if count > 128 {
			continue
		}
		body = bindProjection(rewriteProjection(body, current, g.Revision), s, c, g.Revision).(map[string]any)
		if r.validator == nil || r.validator.Validate("#/$defs/MemoryRecord", mustJSON(body)) != nil {
			return domain.ErrInvalid
		}
		wrapper["kind"] = "inherited_cognition"
		wrapper["memory"] = body
		path, ok := wrapper["inheritedVia"].([]any)
		if !ok {
			return domain.ErrInvalid
		}
		lineage, err := forkLineageWire(path)
		if err != nil {
			return err
		}
		wrapper["inheritedVia"] = lineage
		if r.validator.Validate("#/$defs/BranchForkInheritedMemoryV1", mustJSON(wrapper)) != nil {
			return domain.ErrInvalid
		}
		*records = append(*records, wrapper)
		for id, ref := range current {
			refs[id] = ref
		}
	}
	return nil
}
