package facade

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

const privatePersonaPolicy = "dreamecho.persona_learning.public_evidence_private_output.v1"

type personaObject = map[string]json.RawMessage

func personaObjectFields(raw json.RawMessage, required []string, optional ...string) (personaObject, bool) {
	var m personaObject
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, false
	}
	allowed := map[string]bool{}
	for _, k := range required {
		allowed[k] = true
		if _, ok := m[k]; !ok {
			return nil, false
		}
	}
	for _, k := range optional {
		allowed[k] = true
	}
	for k, v := range m {
		if !allowed[k] || string(v) == "null" {
			return nil, false
		}
	}
	return m, true
}
func personaString(raw json.RawMessage) string { var s string; _ = json.Unmarshal(raw, &s); return s }
func personaEqual(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
func personaStrings(raw json.RawMessage, min, max int) ([]string, bool) {
	var s []string
	if json.Unmarshal(raw, &s) != nil || s == nil || len(s) < min || len(s) > max {
		return nil, false
	}
	for i, v := range s {
		if !relationshipGroupID.MatchString(v) || i > 0 && s[i-1] >= v {
			return nil, false
		}
	}
	return s, true
}
func personaManifest(raw json.RawMessage, g memory.GovernanceRevision) (memory.SourceManifest, bool) {
	var m memory.SourceManifest
	o, ok := personaObjectFields(raw, []string{"manifestHash", "sources", "governanceRevision"})
	if !ok || json.Unmarshal(raw, &m) != nil || !relationshipManifestValid(m, g) || len(m.Sources) > 256 {
		return m, false
	}
	var refs []json.RawMessage
	if json.Unmarshal(o["sources"], &refs) != nil || refs == nil {
		return m, false
	}
	for _, r := range refs {
		ref, ok := personaObjectFields(r, []string{"sourceId", "sourceRevision", "contentHash", "governanceRevision"})
		if !ok || !personaGovernance(ref["governanceRevision"]) {
			return m, false
		}
	}
	return m, personaGovernance(o["governanceRevision"])
}
func personaGovernance(raw json.RawMessage) bool {
	m, ok := personaObjectFields(raw, []string{"scopeRevision", "sourceEpoch", "deletionEpoch", "suppressionEpoch", "purposeControlRevision", "permissionRevision"})
	if !ok {
		return false
	}
	for _, v := range m {
		var n uint64
		if json.Unmarshal(v, &n) != nil {
			return false
		}
	}
	return true
}
func personaScope(raw json.RawMessage) bool {
	m, ok := personaObjectFields(raw, []string{"tenantId", "instanceId", "branchId"})
	if !ok {
		return false
	}
	for _, v := range m {
		if personaString(v) == "" {
			return false
		}
	}
	return true
}
func personaAudience(raw json.RawMessage) (personaObject, bool) {
	m, ok := personaObjectFields(raw, []string{"kind", "scope", "principalId", "observerCharacterId", "audienceRevision"})
	var n uint64
	return m, ok && personaString(m["kind"]) == "private_character" && personaScope(m["scope"]) && personaString(m["principalId"]) != "" && relationshipCharacterID.MatchString(personaString(m["observerCharacterId"])) && json.Unmarshal(m["audienceRevision"], &n) == nil
}
func personaComponents(raw json.RawMessage, manifest memory.SourceManifest, g memory.GovernanceRevision) bool {
	m, ok := personaObjectFields(raw, []string{"claim", "corrections", "negations", "conditions", "counterEvidence", "subjectBinding", "temporalLimits"})
	if !ok || !relationshipComponentsMatch(raw, manifest, g) {
		return false
	}
	roles := map[string]string{"claim": "claim", "corrections": "correction", "negations": "negation", "conditions": "condition", "counterEvidence": "counterexample", "subjectBinding": "subject_binding", "temporalLimits": "temporal_limit"}
	check := func(r json.RawMessage, role string) bool {
		c, ok := personaObjectFields(r, []string{"source", "role", "text", "eventSequence"})
		var n uint64
		source, sourceOK := personaObjectFields(c["source"], []string{"sourceId", "sourceRevision", "contentHash", "governanceRevision"})
		return ok && sourceOK && personaGovernance(source["governanceRevision"]) && personaString(c["role"]) == role && strings.TrimSpace(personaString(c["text"])) != "" && json.Unmarshal(c["eventSequence"], &n) == nil
	}
	for k, r := range m {
		if k == "claim" || k == "subjectBinding" {
			if !check(r, roles[k]) {
				return false
			}
			continue
		}
		var a []json.RawMessage
		if json.Unmarshal(r, &a) != nil || a == nil || len(a) > 16 {
			return false
		}
		for _, v := range a {
			if !check(v, roles[k]) {
				return false
			}
		}
	}
	return true
}

// This independent gate only validates the private result; it does not admit it to a production route.
func validatePrivatePersonaResult(contextJSON, resultJSON []byte) error {
	fail := func() error { return fmt.Errorf("private persona protocol: %w", ErrInvalid) }
	if _, e := canonicalHash(contextJSON); e != nil {
		return fail()
	}
	if _, e := canonicalHash(resultJSON); e != nil {
		return fail()
	}
	c, ok := personaObjectFields(contextJSON, []string{"role", "contextId", "runId", "turnId", "readScope", "outputAudience", "worldPerception", "sourceManifest", "governanceRevision", "watermark", "delta", "contextReceipt", "projectionKind", "publicEvidenceGroups", "presentationPreferences", "personaLearning"}, "contentProjection", "inheritedSourceLineage", "relationshipLearning")
	if !ok || personaString(c["role"]) != "actor" || personaString(c["projectionKind"]) != "public" {
		return fail()
	}
	d, ok := personaObjectFields(c["personaLearning"], []string{"schemaVersion", "policyVersion", "observerCharacterId", "subjectId", "outputAudience", "governanceRevision", "allowedFacets", "maxCandidates"})
	if !ok || personaString(d["schemaVersion"]) != "1" || personaString(d["policyVersion"]) != privatePersonaPolicy || !personaEqual(d["allowedFacets"], json.RawMessage(`["current_goal"]`)) || string(d["maxCandidates"]) != "1" {
		return fail()
	}
	r, ok := personaObjectFields(resultJSON, []string{"schemaVersion", "policyVersion", "contextId", "contextHash", "turnId", "runId", "observerCharacterId", "subjectId", "outputAudience", "governanceRevision", "candidates"})
	if !ok || personaString(r["schemaVersion"]) != "1" || personaString(r["policyVersion"]) != privatePersonaPolicy {
		return fail()
	}
	for _, k := range []string{"contextId", "runId", "turnId"} {
		if personaString(c[k]) == "" || !personaEqual(c[k], r[k]) {
			return fail()
		}
	}
	for _, k := range []string{"observerCharacterId", "subjectId", "outputAudience", "governanceRevision"} {
		if !personaEqual(d[k], r[k]) {
			return fail()
		}
	}
	if !personaEqual(c["governanceRevision"], d["governanceRevision"]) || !personaGovernance(c["governanceRevision"]) {
		return fail()
	}
	var g memory.GovernanceRevision
	if json.Unmarshal(c["governanceRevision"], &g) != nil {
		return fail()
	}
	aud, ok := personaAudience(d["outputAudience"])
	if !ok || personaString(aud["principalId"]) != personaString(d["subjectId"]) || personaString(aud["observerCharacterId"]) != personaString(d["observerCharacterId"]) {
		return fail()
	}
	read, ok := personaObjectFields(c["readScope"], []string{"kind", "scope", "sceneId", "observerCharacterId", "purpose", "permissions", "governanceRevision"})
	if !ok || personaString(read["kind"]) != "character" || personaString(read["purpose"]) != "character_response" || !personaEqual(read["observerCharacterId"], d["observerCharacterId"]) || !personaEqual(read["scope"], aud["scope"]) || !personaEqual(read["governanceRevision"], c["governanceRevision"]) {
		return fail()
	}
	public, ok := personaObjectFields(c["outputAudience"], []string{"kind", "scope", "sceneId", "participantCharacterIds", "audienceRevision"})
	var participants []string
	if !ok || personaString(public["kind"]) != "public_scene" || !personaEqual(public["scope"], read["scope"]) || !personaEqual(public["sceneId"], read["sceneId"]) || json.Unmarshal(public["participantCharacterIds"], &participants) != nil || !relationshipParticipant(participants, personaString(d["observerCharacterId"])) {
		return fail()
	}
	world, ok := personaObjectFields(c["worldPerception"], []string{"scope", "sceneId", "worldRevision", "visibleCharacterIds", "visibleItemIds", "allowedActions", "observationRefs", "sourceManifest", "governanceRevision", "observerCharacterId"})
	if !ok || !personaEqual(world["scope"], read["scope"]) || !personaEqual(world["sceneId"], read["sceneId"]) || !personaEqual(world["observerCharacterId"], d["observerCharacterId"]) || !personaEqual(world["governanceRevision"], c["governanceRevision"]) || !personaEqual(world["worldRevision"], aud["audienceRevision"]) {
		return fail()
	}
	receipt, ok := personaObjectFields(c["contextReceipt"], []string{"contextId", "contextHash", "selections", "sourceManifest", "watermark", "policyVersion", "budgetVersion", "governanceRevision"})
	if !ok || !personaEqual(receipt["contextId"], c["contextId"]) || !personaEqual(receipt["contextHash"], r["contextHash"]) || !relationshipHash.MatchString(personaString(r["contextHash"])) || !personaEqual(receipt["governanceRevision"], c["governanceRevision"]) || !personaEqual(receipt["sourceManifest"], c["sourceManifest"]) {
		return fail()
	}
	receiptWithoutHash := make(personaObject, len(receipt))
	for key, value := range receipt {
		if key != "contextHash" {
			receiptWithoutHash[key] = value
		}
	}
	contextWithoutHash := make(personaObject, len(c))
	for key, value := range c {
		contextWithoutHash[key] = value
	}
	cleanReceipt, err := json.Marshal(receiptWithoutHash)
	if err != nil {
		return fail()
	}
	contextWithoutHash["contextReceipt"] = cleanReceipt
	cleanContext, err := json.Marshal(contextWithoutHash)
	if err != nil {
		return fail()
	}
	actualHash, err := canonicalHash(cleanContext)
	if err != nil || actualHash != personaString(receipt["contextHash"]) {
		return fail()
	}
	authorized, ok := personaManifest(c["sourceManifest"], g)
	if !ok {
		return fail()
	}
	wm, ok := personaObjectFields(receipt["watermark"], []string{"sourceSequence", "profileRevision", "governanceRevision", "cutoffAt"})
	if !ok || !personaEqual(wm["governanceRevision"], c["governanceRevision"]) || !personaEqual(receipt["watermark"], c["watermark"]) {
		return fail()
	}
	cutoff, e := time.Parse(time.RFC3339Nano, personaString(wm["cutoffAt"]))
	if e != nil {
		return fail()
	}
	var candidates []json.RawMessage
	if json.Unmarshal(r["candidates"], &candidates) != nil || candidates == nil || len(candidates) > 1 {
		return fail()
	}
	var groups []json.RawMessage
	if json.Unmarshal(c["publicEvidenceGroups"], &groups) != nil || groups == nil || len(groups) > 64 {
		return fail()
	}
	byID := map[string]json.RawMessage{}
	for _, raw := range groups {
		var v struct {
			GroupID string `json:"groupId"`
		}
		if json.Unmarshal(raw, &v) != nil || !relationshipGroupID.MatchString(v.GroupID) || byID[v.GroupID] != nil {
			return fail()
		}
		byID[v.GroupID] = raw
	}
	var selections []json.RawMessage
	if json.Unmarshal(receipt["selections"], &selections) != nil || selections == nil || len(selections) > 128 {
		return fail()
	}
	seenSelections := map[string]bool{}
	selectedCount := 0
	for _, raw := range selections {
		selection, ok := personaObjectFields(raw, []string{"groupId", "disposition", "reason", "sourceRefs"})
		if !ok {
			return fail()
		}
		id := personaString(selection["groupId"])
		if !relationshipGroupID.MatchString(id) || seenSelections[id] {
			return fail()
		}
		seenSelections[id] = true
		disposition := personaString(selection["disposition"])
		reason := personaString(selection["reason"])
		if disposition != "selected" && disposition != "excluded" {
			return fail()
		}
		if reason != "required" && reason != "relevant" && reason != "budget_whole_group_excluded" && reason != "revoked" && reason != "purpose_denied" && reason != "audience_denied" {
			return fail()
		}
		var sourceRefs []json.RawMessage
		if json.Unmarshal(selection["sourceRefs"], &sourceRefs) != nil || sourceRefs == nil || len(sourceRefs) > 32 {
			return fail()
		}
		if disposition == "selected" {
			selectedCount++
			groupRaw, exists := byID[id]
			if !exists {
				return fail()
			}
			var group struct {
				SourceManifest struct {
					Sources json.RawMessage `json:"sources"`
				} `json:"sourceManifest"`
			}
			if json.Unmarshal(groupRaw, &group) != nil || !personaEqual(selection["sourceRefs"], group.SourceManifest.Sources) {
				return fail()
			}
		} else if byID[id] != nil {
			return fail()
		}
	}
	if selectedCount != len(groups) {
		return fail()
	}
	if len(candidates) == 0 {
		return nil
	}
	candidate, ok := personaObjectFields(candidates[0], []string{"kind", "facet", "value", "supportingEvidence", "counterEvidence", "sourceManifest"})
	if !ok || personaString(candidate["kind"]) != "story_persona_candidate" || personaString(candidate["facet"]) != "current_goal" {
		return fail()
	}
	value, ok := personaObjectFields(candidate["value"], []string{"kind", "text"})
	text := personaString(value["text"])
	if !ok || personaString(value["kind"]) != "text" || utf8.RuneCountInString(text) < 1 || utf8.RuneCountInString(text) > 512 {
		return fail()
	}
	support, ok := personaStrings(candidate["supportingEvidence"], 1, 32)
	if !ok {
		return fail()
	}
	counter, ok := personaStrings(candidate["counterEvidence"], 0, 32)
	if !ok {
		return fail()
	}
	selected := map[string]bool{}
	refs := map[string]memory.SourceRef{}
	auth := map[string]memory.SourceRef{}
	for _, ref := range authorized.Sources {
		auth[ref.SourceID] = ref
	}
	for _, id := range append(support, counter...) {
		if selected[id] || byID[id] == nil {
			return fail()
		}
		selected[id] = true
		group, ok := personaObjectFields(byID[id], []string{"groupId", "subjectId", "scope", "completeness", "validPeriod", "sourceManifest", "governanceRevision", "watermark", "components"})
		if !ok || personaString(group["subjectId"]) != personaString(d["subjectId"]) || personaString(group["completeness"]) != "complete" || !personaEqual(group["governanceRevision"], c["governanceRevision"]) {
			return fail()
		}
		scope, ok := personaObjectFields(group["scope"], []string{"kind", "scope", "sceneId", "observerCharacterIds", "purpose", "permissions", "governanceRevision"})
		var observers []string
		if !ok || personaString(scope["kind"]) != "public_scene" || personaString(scope["purpose"]) != "character_response" || !personaEqual(scope["scope"], read["scope"]) || !personaEqual(scope["sceneId"], read["sceneId"]) || !personaEqual(scope["governanceRevision"], c["governanceRevision"]) || json.Unmarshal(scope["observerCharacterIds"], &observers) != nil || !relationshipParticipant(observers, personaString(d["observerCharacterId"])) {
			return fail()
		}
		groupWM, wmOK := personaObjectFields(group["watermark"], []string{"sourceSequence", "profileRevision", "governanceRevision", "cutoffAt"})
		var seq, rev uint64
		if !wmOK || !personaEqual(groupWM["governanceRevision"], c["governanceRevision"]) || json.Unmarshal(groupWM["sourceSequence"], &seq) != nil || json.Unmarshal(groupWM["profileRevision"], &rev) != nil {
			return fail()
		}
		if _, e := time.Parse(time.RFC3339Nano, personaString(groupWM["cutoffAt"])); e != nil {
			return fail()
		}
		period, ok := personaObjectFields(group["validPeriod"], []string{"startsAt"}, "endsAt")
		if !ok {
			return fail()
		}
		start, e := time.Parse(time.RFC3339Nano, personaString(period["startsAt"]))
		if e != nil || start.After(cutoff) {
			return fail()
		}
		if end, exists := period["endsAt"]; exists {
			t, e := time.Parse(time.RFC3339Nano, personaString(end))
			if e != nil || !t.After(cutoff) || !t.After(start) {
				return fail()
			}
		}
		m, ok := personaManifest(group["sourceManifest"], g)
		if !ok || len(m.Sources) == 0 || !personaComponents(group["components"], m, g) {
			return fail()
		}
		for _, ref := range m.Sources {
			if auth[ref.SourceID] != ref {
				return fail()
			}
			if old, exists := refs[ref.SourceID]; exists && old != ref {
				return fail()
			}
			refs[ref.SourceID] = ref
		}
	}
	m, ok := personaManifest(candidate["sourceManifest"], g)
	if !ok || len(m.Sources) != len(refs) {
		return fail()
	}
	ids := make([]string, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for i, id := range ids {
		if m.Sources[i] != refs[id] {
			return fail()
		}
	}
	return nil
}
