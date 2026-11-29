package postgres

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// Every support, counterexample and main evidence group must be whole. Reading
// an admitted conclusion does not invent knowledge or promote its confidence.
func (r *Repository) admitStoryProfileGroups(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance, body map[string]any, refs map[string]domain.SourceRef, inherited bool) (time.Time, bool, error) {
	needed := map[string]bool{}
	var collect func(any)
	collect = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			for key, child := range node {
				if key == "evidenceGroups" || key == "supportingEvidence" || key == "counterEvidence" {
					if ids, ok := child.([]any); ok {
						for _, id := range ids {
							if name, ok := id.(string); ok {
								needed[name] = true
							}
						}
					}
				}
				collect(child)
			}
		case []any:
			for _, child := range node {
				collect(child)
			}
		}
	}
	collect(body)
	if len(needed) < 1 {
		return time.Time{}, false, domain.ErrInvalid
	}
	ids := make([]string, 0, len(needed))
	for id := range needed {
		if !domain.PreferenceID(id, "evidencegroup") {
			return time.Time{}, false, domain.ErrInvalid
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	groups := []domain.EvidenceGroup{}
	if inherited {
		tx, err := platform.Session(ctx)
		if err != nil {
			return time.Time{}, false, err
		}
		var installed bool
		if err = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_memory.read_branch_fork_group(text,text,text,text,text,text,text,text,text)') IS NOT NULL`).Scan(&installed); err != nil {
			return time.Time{}, false, err
		}
		if !installed {
			return time.Time{}, false, nil
		}
		for _, id := range ids {
			group, err := r.forkContextGroup(ctx, s, c, id)
			if err != nil {
				return time.Time{}, false, err
			}
			if group == nil {
				return time.Time{}, false, nil
			}
			groups = append(groups, *group)
		}
	} else {
		tx, err := platform.Session(ctx)
		if err != nil {
			return time.Time{}, false, err
		}
		rows, err := tx.Query(ctx, "SELECT group_id,scene_id,public,coalesce(observer_id,''),purpose,components,valid_from,valid_until FROM dreamecho_memory.evidence_groups WHERE "+whereScope+" AND group_id=ANY($6::text[]) AND purpose=$7 AND (public OR observer_id=$8) AND valid_from<=statement_timestamp() AND (valid_until IS NULL OR valid_until>statement_timestamp())", args(s, ids, c.Purpose, c.ObserverID)...)
		if err != nil {
			return time.Time{}, false, err
		}
		for rows.Next() {
			var group domain.EvidenceGroup
			var raw []byte
			if err = rows.Scan(&group.GroupID, &group.SceneID, &group.Public, &group.ObserverID, &group.Purpose, &raw, &group.ValidFrom, &group.ValidUntil); err != nil {
				rows.Close()
				return time.Time{}, false, err
			}
			if json.Unmarshal(raw, &group.Components) != nil {
				rows.Close()
				return time.Time{}, false, domain.ErrInvalid
			}
			groups = append(groups, group)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return time.Time{}, false, err
		}
	}
	selected := map[string]bool{}
	var deadline time.Time
	for _, group := range groups {
		if !needed[group.GroupID] {
			continue
		}
		if group.Purpose != c.Purpose || (!group.Public && group.ObserverID != c.ObserverID) || group.ValidFrom.After(g.CutoffAt) || (group.ValidUntil != nil && !group.ValidUntil.After(g.CutoffAt)) {
			continue
		}
		for _, component := range components(group.Components) {
			actual, ok := refs[component.Source.SourceID]
			if !ok || actual.SourceRevision != component.Source.SourceRevision || actual.ContentHash != component.Source.ContentHash {
				return time.Time{}, false, nil
			}
		}
		selected[group.GroupID] = true
		if group.ValidUntil != nil && (deadline.IsZero() || group.ValidUntil.Before(deadline)) {
			deadline = *group.ValidUntil
		}
	}
	return deadline, groupDependenciesSelected(body, selected), nil
}

// The read lease intersects both the memory validity and the original fact's
// validity. Original timestamps/status are preserved in the response.
func storyProfileValidUntil(body map[string]any, now time.Time) (time.Time, bool) {
	var deadline time.Time
	objects := []map[string]any{body}
	if fact, ok := body["fact"].(map[string]any); ok {
		objects = append(objects, fact)
	} else {
		return deadline, false
	}
	for _, object := range objects {
		if object["lifecycle"] != "active" {
			return deadline, false
		}
		period, ok := object["validPeriod"].(map[string]any)
		if !ok {
			return deadline, false
		}
		starts, err := time.Parse(time.RFC3339Nano, stringValue(period["startsAt"]))
		if err != nil || starts.After(now) {
			return deadline, false
		}
		if end, ok := period["endsAt"]; ok {
			until, err := time.Parse(time.RFC3339Nano, stringValue(end))
			if err != nil || !until.After(now) {
				return deadline, false
			}
			if deadline.IsZero() || until.Before(deadline) {
				deadline = until
			}
		}
	}
	return deadline, true
}
