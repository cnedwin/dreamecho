package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.StoryProfilesReader = (*Repository)(nil)

// Layer-aware cursors retain the exact historical cursor hash for old callers.
func storyRecordCursorScope(s domain.Scope, query domain.RecordPageQuery) string {
	if query.Layer == "" {
		return recordCursorScope(s, query.ObserverID)
	}
	raw, _ := json.Marshal(struct{ ScopeHash, Layer string }{recordCursorScope(s, query.ObserverID), query.Layer})
	return learningBodyHash(string(raw))
}

func (r *Repository) ReadStoryProfiles(ctx context.Context, s domain.Scope, query domain.StoryProfilesQuery) (result domain.StoryProfilesSnapshot, err error) {
	err = withMemoryObserver(ctx, query.ObserverID, func(ctx context.Context) error {
		var e error
		result, e = r.readStoryProfiles(ctx, s, query)
		return e
	})
	return
}

func (r *Repository) readStoryProfiles(ctx context.Context, s domain.Scope, query domain.StoryProfilesQuery) (domain.StoryProfilesSnapshot, error) {
	g, err := r.governance(ctx, s, false)
	if err != nil {
		return domain.StoryProfilesSnapshot{}, err
	}
	// RequireComplete rejects a scan/byte/source boundary, including one reached
	// before the first emitted row. L4 filtering occurs in SQL before LIMIT.
	page, err := r.listRecords(ctx, s, domain.RecordPageQuery{ObserverID: query.ObserverID, Limit: 65, Layer: "L4", RequireComplete: true})
	if err != nil {
		return domain.StoryProfilesSnapshot{}, err
	}
	if page.NextCursor != "" || len(page.Records) > 64 {
		return domain.StoryProfilesSnapshot{}, domain.ErrBudget
	}
	if page.GovernanceRevision != g.Revision {
		return domain.StoryProfilesSnapshot{}, domain.ErrConflict
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.StoryProfilesSnapshot{}, err
	}
	evidence := []map[string]any{}
	for _, raw := range page.Records {
		var body map[string]any
		if json.Unmarshal(raw, &body) != nil {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		var primary string
		err = tx.QueryRow(ctx, "SELECT source_id FROM dreamecho_memory.records WHERE "+whereScope+" AND memory_id=$6 AND observer_id=$7 AND layer='L4'", args(s, body["memoryId"], query.ObserverID)...).Scan(&primary)
		if err != nil {
			return domain.StoryProfilesSnapshot{}, storageError(err)
		}
		evidence = append(evidence, map[string]any{"kind": "native_cognition", "memory": body, "primarySourceId": primary})
	}
	// This SQL returns references to original accepted cognition, never copies a
	// record or manufactures INITIAL acquisition. It is independent of whether
	// future learning is enabled. Missing additive capability means no lineage
	// exists on legacy databases, not permission to invent parent records.
	var installed bool
	if err = tx.QueryRow(ctx, "SELECT to_regprocedure('dreamecho_memory.read_branch_fork_records(text,text,text,text,text,text,text)') IS NOT NULL").Scan(&installed); err != nil {
		return domain.StoryProfilesSnapshot{}, err
	}
	if !installed {
		var aliasTable, hasInheritedScope bool
		if err = tx.QueryRow(ctx, "SELECT to_regclass('dreamecho_memory.branch_fork_sources') IS NOT NULL").Scan(&aliasTable); err != nil {
			return domain.StoryProfilesSnapshot{}, err
		}
		if aliasTable {
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_sources WHERE "+whereScope+")", args(s)...).Scan(&hasInheritedScope); err != nil {
				return domain.StoryProfilesSnapshot{}, err
			}
			if hasInheritedScope {
				return domain.StoryProfilesSnapshot{}, domain.ErrNotFound
			}
		}
	}
	if installed {
		var groupsInstalled bool
		if err = tx.QueryRow(ctx, "SELECT to_regprocedure('dreamecho_memory.read_branch_fork_groups(text,text,text,text,text,text,text,text)') IS NOT NULL").Scan(&groupsInstalled); err != nil {
			return domain.StoryProfilesSnapshot{}, err
		}
		if !groupsInstalled {
			return domain.StoryProfilesSnapshot{}, domain.ErrNotFound
		}
		for _, purpose := range []string{"story_generation", "character_response"} {
			var raw []byte
			if err = tx.QueryRow(ctx, "SELECT dreamecho_memory.read_branch_fork_records($1,$2,$3,$4,$5,$6,$7)", args(s, query.ObserverID, purpose)...).Scan(&raw); err != nil {
				return domain.StoryProfilesSnapshot{}, storageError(err)
			}
			var wrappers []map[string]any
			if json.Unmarshal(raw, &wrappers) != nil {
				return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
			}
			for _, wrapper := range wrappers {
				body, ok := wrapper["memory"].(map[string]any)
				if !ok {
					return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
				}
				if body["layer"] != "l4_semantic" {
					continue
				}
				wrapper["kind"] = "inherited_cognition"
				evidence = append(evidence, wrapper)
			}
		}
	}
	admitted := []map[string]any{}
	roots := map[string]domain.SourceRef{}
	seen := map[string]bool{}
	deadline := page.ExpiresAt
	for _, wrapper := range evidence {
		body, ok := wrapper["memory"].(map[string]any)
		if !ok {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		fact, ok := body["fact"].(map[string]any)
		if !ok || body["layer"] != "l4_semantic" || body["ownerPrincipalId"] != s.PrincipalID || body["observerCharacterId"] != query.ObserverID || fact["subjectId"] != s.PrincipalID {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		if fact["subjectKind"] == "real_user" {
			continue
		}
		if fact["subjectKind"] != "player_persona" && fact["subjectKind"] != "character_perspective" {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		if fact["subjectKind"] == "character_perspective" && fact["observerCharacterId"] != query.ObserverID {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		readScope, ok := fact["scope"].(map[string]any)
		if !ok || readScope["kind"] != "character" || readScope["observerCharacterId"] != query.ObserverID {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		audience, ok := fact["visibility"].(map[string]any)
		if !ok || audience["kind"] != "private_character" || audience["principalId"] != s.PrincipalID || audience["observerCharacterId"] != query.ObserverID {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		purpose, _ := fact["purpose"].(string)
		if purpose != "story_generation" && purpose != "character_response" {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		identity := string(mustJSON(body["scope"])) + "/" + stringValue(body["memoryId"])
		if seen[identity] {
			continue
		}
		seen[identity] = true
		if len(admitted) == 64 {
			return domain.StoryProfilesSnapshot{}, domain.ErrBudget
		}
		// CompileCommand is only an existing permission selector here: it carries
		// the actual scene/revision and no context, turn or run ID. No compiler,
		// receipt, acquisition or generation entry point is invoked by this read.
		selector := domain.CompileCommand{ObserverID: query.ObserverID, SceneID: query.SceneID, Purpose: purpose, Projection: "private", World: domain.WorldPerception{SceneID: query.SceneID, WorldRevision: query.WorldRevision}}
		current, until, allowed, e := r.admitStoryProfileRecord(ctx, s, selector, g, wrapper)
		if e != nil {
			return domain.StoryProfilesSnapshot{}, e
		}
		if !allowed {
			continue
		}
		if !until.IsZero() && until.Before(deadline) {
			deadline = until
		}
		for id, ref := range current {
			if old, ok := roots[id]; ok && old != ref {
				return domain.StoryProfilesSnapshot{}, domain.ErrConflict
			}
			roots[id] = ref
		}
		if len(roots) > 256 {
			return domain.StoryProfilesSnapshot{}, domain.ErrBudget
		}
		body = bindProjection(rewriteProjection(body, current, g.Revision), s, selector, g.Revision).(map[string]any)
		wrapper["memory"] = body
		if r.validator == nil || r.validator.Validate("#/$defs/SemanticMemory", mustJSON(body)) != nil {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		if wrapper["kind"] == "inherited_cognition" && r.validator.Validate("#/$defs/BranchForkInheritedMemoryV1", mustJSON(wrapper)) != nil {
			return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
		}
		admitted = append(admitted, wrapper)
	}
	sort.Slice(admitted, func(i, j int) bool {
		return storyProfileEvidenceKey(admitted[i]) < storyProfileEvidenceKey(admitted[j])
	})
	manifest, err := makeManifest(storyProfileRefs(roots), g.Revision)
	if err != nil {
		return domain.StoryProfilesSnapshot{}, err
	}
	issued := g.CutoffAt
	if len(roots) > 0 {
		var deadlineFromSources time.Time
		if err = tx.QueryRow(ctx, "SELECT issued_at,expires_at FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,$6::text[])", args(s, sourceIDs(manifest.Sources))...).Scan(&issued, &deadlineFromSources); err != nil {
			return domain.StoryProfilesSnapshot{}, storageError(err)
		}
		if deadlineFromSources.Before(deadline) {
			deadline = deadlineFromSources
		}
	}
	if max := issued.Add(30 * time.Second); max.Before(deadline) {
		deadline = max
	}
	if !deadline.After(issued) {
		return domain.StoryProfilesSnapshot{}, domain.ErrBlocked
	}
	jsonBody, err := buildStoryProfileSnapshot(s, query, g, admitted, manifest)
	if err != nil {
		return domain.StoryProfilesSnapshot{}, err
	}
	// Reserve room for the owner-bound lease/hash/result envelope.
	if len(jsonBody) > 1044480 {
		return domain.StoryProfilesSnapshot{}, domain.ErrBudget
	}
	if r.validator.Validate("#/$defs/StoryProfilesSnapshotV1", jsonBody) != nil {
		return domain.StoryProfilesSnapshot{}, domain.ErrInvalid
	}
	return domain.StoryProfilesSnapshot{JSON: jsonBody, SourceManifest: manifest, Watermark: watermark(g), IssuedAt: issued.UTC(), ExpiresAt: deadline.UTC()}, nil
}

func stringValue(v any) string { s, _ := v.(string); return s }
func storyProfileEvidenceKey(v map[string]any) string {
	b, _ := v["memory"].(map[string]any)
	return string(mustJSON(b["scope"])) + "/" + stringValue(b["memoryId"])
}
func storyProfileRefs(v map[string]domain.SourceRef) []domain.SourceRef {
	out := make([]domain.SourceRef, 0, len(v))
	for _, ref := range v {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SourceID < out[j].SourceID })
	return out
}

func (r *Repository) admitStoryProfileRecord(ctx context.Context, s domain.Scope, c domain.CompileCommand, g domain.Governance, wrapper map[string]any) (map[string]domain.SourceRef, time.Time, bool, error) {
	body := wrapper["memory"].(map[string]any)
	fact := body["fact"].(map[string]any)
	var original domain.SourceManifest
	if json.Unmarshal(mustJSON(body["sourceManifest"]), &original) != nil || len(original.Sources) < 1 || len(original.Sources) > 256 {
		return nil, time.Time{}, false, domain.ErrInvalid
	}
	primary, _ := wrapper["primarySourceId"].(string)
	current := map[string]domain.SourceRef{}
	inherited := wrapper["kind"] == "inherited_cognition"
	for _, ref := range original.Sources {
		actual, err := r.ReadSource(ctx, s, ref.SourceID)
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrBlocked) {
			return nil, time.Time{}, false, nil
		}
		if err != nil {
			return nil, time.Time{}, false, err
		}
		if actual.SourceRevision != ref.SourceRevision || actual.ContentHash != ref.ContentHash {
			return nil, time.Time{}, false, domain.ErrConflict
		}
		if !inherited && actual.GovernanceRevision != ref.GovernanceRevision {
			return nil, time.Time{}, false, nil
		}
		var allowed bool
		if actual.SourceID == primary {
			// Inherited SQL has already proved the original committed primary and
			// current observer's complete three-permission alias certificate.
			tx, _ := platform.Session(ctx)
			err = tx.QueryRow(ctx, "SELECT count(DISTINCT permission)=3 FROM dreamecho_memory.source_grants WHERE "+whereScope+" AND source_id=$6 AND source_revision=$7 AND observer_id=$8 AND purpose=$9 AND permission IN('metadata.read','generation.use','private_body.read') AND valid_until>statement_timestamp()", args(s, primary, actual.SourceRevision, c.ObserverID, c.Purpose)...).Scan(&allowed)
			if err == nil && allowed && !inherited {
				allowed, err = r.ownMemoryPrimaryEligible(ctx, s, primary, c.ObserverID, c.Purpose)
			}
		} else {
			allowed, err = r.eligible(ctx, s, actual, c)
		}
		if err != nil {
			return nil, time.Time{}, false, err
		}
		if !allowed {
			return nil, time.Time{}, false, nil
		}
		current[actual.SourceID] = actual
	}
	if _, ok := current[primary]; !ok {
		return nil, time.Time{}, false, domain.ErrInvalid
	}
	if !projectionSourcesMatch(body, storyOriginalRefs(original)) {
		return nil, time.Time{}, false, domain.ErrInvalid
	}
	until, active := storyProfileValidUntil(body, g.CutoffAt)
	if !active {
		return nil, time.Time{}, false, nil
	}
	tx, _ := platform.Session(ctx)
	var suppressed bool
	if !inherited {
		var registered bool
		view := "STORY_PERSONA"
		if fact["subjectKind"] == "character_perspective" {
			view = "CHARACTER_PERSPECTIVE"
		}
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_facts WHERE "+whereScope+" AND memory_id=$6 AND observer_id=$7 AND purpose=$8 AND fact_id=$9 AND view_kind=$10 AND facet=$11 AND source_id=$12 AND source_revision=$13 AND revision=$14)", args(s, body["memoryId"], c.ObserverID, c.Purpose, fact["factId"], view, fact["facet"], primary, current[primary].SourceRevision, fact["revision"])...).Scan(&registered); err != nil {
			return nil, time.Time{}, false, err
		}
		if !registered {
			return nil, time.Time{}, false, nil
		}
	}
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions WHERE "+whereScope+" AND active AND (observer_id IS NULL OR observer_id=$6) AND purpose=$7 AND (facet IN('*','all',$8) OR source_id=ANY($9::text[])))", args(s, c.ObserverID, c.Purpose, fact["facet"], sourceIDs(original.Sources))...).Scan(&suppressed)
	if err != nil || suppressed {
		return nil, time.Time{}, false, err
	}
	groupUntil, allowed, err := r.admitStoryProfileGroups(ctx, s, c, g, body, current, inherited)
	if !groupUntil.IsZero() && (until.IsZero() || groupUntil.Before(until)) {
		until = groupUntil
	}
	return current, until, allowed, err
}

func storyOriginalRefs(m domain.SourceManifest) map[string]domain.SourceRef {
	out := map[string]domain.SourceRef{}
	for _, v := range m.Sources {
		out[v.SourceID] = v
	}
	return out
}
