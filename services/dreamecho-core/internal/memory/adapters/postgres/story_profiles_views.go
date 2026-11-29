package postgres

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"

	"dreamecho.local/core/internal/memory/domain"
)

func storyProfileID(s domain.Scope, observer, kind string) string {
	raw, _ := json.Marshal(struct {
		Scope          domain.Scope
		Observer, Kind string
	}{s, observer, kind})
	sum := sha256.Sum256(raw)
	return "de_profile_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}

// Existing ProfileView schemas are reused. The independent outer envelope
// binds both views to one observer; persona is never an account-level claim.
func buildStoryProfileSnapshot(s domain.Scope, q domain.StoryProfilesQuery, g domain.Governance, evidence []map[string]any, manifest domain.SourceManifest) ([]byte, error) {
	if len(evidence) > 64 || len(manifest.Sources) > 256 {
		return nil, domain.ErrBudget
	}
	facts := map[string][]any{"player_persona": {}, "character_perspective": {}}
	refs := map[string]map[string]domain.SourceRef{"player_persona": {}, "character_perspective": {}}
	seen := map[string]bool{}
	for _, wrapper := range evidence {
		body, ok := wrapper["memory"].(map[string]any)
		if !ok {
			return nil, domain.ErrInvalid
		}
		fact, ok := body["fact"].(map[string]any)
		if !ok {
			return nil, domain.ErrInvalid
		}
		kind, _ := fact["subjectKind"].(string)
		if _, ok := facts[kind]; !ok || fact["subjectId"] != s.PrincipalID || body["observerCharacterId"] != q.ObserverID {
			return nil, domain.ErrInvalid
		}
		if kind == "character_perspective" && fact["observerCharacterId"] != q.ObserverID {
			return nil, domain.ErrInvalid
		}
		// A repeated fact identity is an inconsistent lineage rather than a
		// silently selected winner. No confidence/status merging occurs here.
		key := stringValue(fact["factId"])
		if key == "" || seen[key] {
			return nil, domain.ErrConflict
		}
		seen[key] = true
		facts[kind] = append(facts[kind], fact)
		var m domain.SourceManifest
		if json.Unmarshal(mustJSON(body["sourceManifest"]), &m) != nil {
			return nil, domain.ErrInvalid
		}
		for _, ref := range m.Sources {
			refs[kind][ref.SourceID] = ref
		}
	}
	views := map[string]any{}
	for _, kind := range []string{"player_persona", "character_perspective"} {
		m, err := makeManifest(storyProfileRefs(refs[kind]), g.Revision)
		if err != nil {
			return nil, err
		}
		view := map[string]any{"kind": kind, "profileId": storyProfileID(s, q.ObserverID, kind), "principalId": s.PrincipalID, "scope": scopeIdentity(s), "profileRevision": g.ProfileRevision, "facts": facts[kind], "sourceManifest": m, "watermark": watermark(g), "governanceRevision": g.Revision}
		if kind == "character_perspective" {
			view["observerCharacterId"] = q.ObserverID
		}
		views[kind] = view
	}
	return json.Marshal(map[string]any{"schemaVersion": "1", "protocol": domain.StoryProfilesProtocol, "scope": scopeIdentity(s), "observerCharacterId": q.ObserverID, "worldRevision": q.WorldRevision, "completeness": "complete", "playerPersona": views["player_persona"], "characterPerspective": views["character_perspective"], "evidence": evidence, "sourceManifest": manifest, "watermark": watermark(g), "governanceRevision": g.Revision})
}
