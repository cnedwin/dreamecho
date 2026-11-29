package facade

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

const InitialOpeningProtocol = "dreamecho.initial_opening.v1"

type InitialOpeningCommand struct {
	// Scope is the real root entry, even when requested while viewing a child.
	Scope                                    Scope
	ContentVersion, EntryBindingHash, Locale string
	Evidence                                 memory.InitialOpeningEvidence
	FallbackSemanticIdentity                 string
}
type InitialOpeningArtifact struct {
	JSON     []byte
	BodyHash string
}
type InitialOpeningCompiler interface {
	CompileInitialOpening(InitialOpeningCommand) (InitialOpeningArtifact, error)
}

func openingID(kind string, seed any) string {
	raw, _ := json.Marshal(seed)
	sum := sha256.Sum256(raw)
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}
func openingText(v string, max int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= max
}

// PublicOpeningDirection maps only exact public authored action tokens into
// the same closed static-stage vocabulary used by turn PresentationPlan.
// Free-form prose stays readable action text; it is never a private instruction.
func PublicOpeningDirection(action string) (string, string, int) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "smile", "微笑":
		return "smile", "none", 50
	case "sad", "难过":
		return "sad", "none", 50
	case "surprised", "惊讶":
		return "surprised", "none", 50
	case "concerned", "担忧":
		return "concerned", "none", 50
	case "angry", "生气":
		return "angry", "none", 50
	case "nod", "点头":
		return "neutral", "nod", 50
	case "shake_head", "摇头":
		return "neutral", "shake_head", 50
	case "wave", "挥手":
		return "neutral", "wave", 50
	case "point", "指向":
		return "neutral", "point", 50
	default:
		return "neutral", "none", 0
	}
}

// BuildInitialOpeningPlan is a pure source-bound Core approval. It accepts no
// draft, candidate, template, speechDirection, hidden motives or state patch.
// Existing INITIAL evidence is cited unchanged, never minted by playback.
func BuildInitialOpeningPlan(c InitialOpeningCommand) (InitialOpeningArtifact, error) {
	var p content.PublicWorldProjectionV5
	evidence, ingress := c.Evidence, c.Evidence.Ingress
	raw, err := canonical(ingress.ProjectionJSON)
	if err != nil || !bytes.Equal(raw, ingress.ProjectionJSON) || json.Unmarshal(raw, &p) != nil || p.SchemaVersion != "5" || p.CompilerPolicy != content.PlaytestProjectionPolicyV5 || p.Scene.SceneID == "" || p.Scene.SceneID != ingress.SceneID || ingress.Source.SourceRevision != 1 || ingress.Source.ContentHash != hash(raw) || len(ingress.Manifest.Sources) != 1 || ingress.Manifest.Sources[0] != ingress.Source || ingress.Manifest.ManifestHash != jsonHash(map[string]any{"sources": ingress.Manifest.Sources, "governanceRevision": ingress.Manifest.GovernanceRevision}) || c.ContentVersion == "" || c.EntryBindingHash == "" || c.Locale == "" || !openingText(p.WorldStory.Opening.Narration, 1500) || len(p.WorldStory.Opening.Lines) > 64 {
		return InitialOpeningArtifact{}, ErrInconsistent
	}
	actors := append([]string{}, p.Scene.CharacterIDs...)
	sort.Strings(actors)
	if len(actors) < 1 || len(actors) > 32 || len(evidence.Witnesses) != len(actors)*2 {
		return InitialOpeningArtifact{}, ErrInconsistent
	}
	witnesses := append([]memory.InitialOpeningWitness{}, evidence.Witnesses...)
	sort.Slice(witnesses, func(i, j int) bool {
		if witnesses[i].ObserverCharacterID != witnesses[j].ObserverCharacterID {
			return witnesses[i].ObserverCharacterID < witnesses[j].ObserverCharacterID
		}
		return witnesses[i].Purpose < witnesses[j].Purpose
	})
	observation := map[string]string{}
	seenAcquisition := map[string]bool{}
	seenObservation := map[string]string{}
	var originalAcquiredAt time.Time
	for i, actor := range actors {
		if i > 0 && actor == actors[i-1] {
			return InitialOpeningArtifact{}, ErrInconsistent
		}
		for j, purpose := range []string{"character_response", "story_generation"} {
			w := witnesses[i*2+j]
			when, e := time.Parse(time.RFC3339Nano, w.AcquiredAt)
			if e != nil || when.IsZero() || w.ObserverCharacterID != actor || w.Purpose != purpose || w.AcquisitionKind != "INITIAL" || w.EventSequence != 0 || w.AcquisitionID == "" || w.ObservationID == "" || seenAcquisition[w.AcquisitionID] {
				return InitialOpeningArtifact{}, ErrInconsistent
			}
			if prior, ok := observation[actor]; ok && prior != w.ObservationID {
				return InitialOpeningArtifact{}, ErrInconsistent
			}
			if prior, ok := seenObservation[w.ObservationID]; ok && prior != actor {
				return InitialOpeningArtifact{}, ErrInconsistent
			}
			if originalAcquiredAt.IsZero() {
				originalAcquiredAt = when
			} else if !originalAcquiredAt.Equal(when) {
				return InitialOpeningArtifact{}, ErrInconsistent
			}
			seenAcquisition[w.AcquisitionID] = true
			seenObservation[w.ObservationID] = actor
			observation[actor] = w.ObservationID
		}
	}
	openingHash := jsonHash(p.WorldStory.Opening)
	// Immutable fields form the stable identity; changing governance/admission
	// changes the current read certificate/plan hash but never creates a new event.
	certificate := map[string]any{"kind": "existing_initial_entry", "protocol": InitialOpeningProtocol, "initialScope": playtestScopeIdentity(c.Scope), "principalId": c.Scope.PrincipalID, "contentVersion": c.ContentVersion, "entryBindingHash": c.EntryBindingHash, "sourceId": ingress.Source.SourceID, "sourceRevision": ingress.Source.SourceRevision, "sourceContentHash": ingress.Source.ContentHash, "sceneId": ingress.SceneID, "openingHash": openingHash, "witnesses": witnesses}
	certificateHash := jsonHash(certificate)
	planID := openingID("plan", []any{InitialOpeningProtocol, certificateHash})
	audience := map[string]any{"kind": "public_scene", "scope": playtestScopeIdentity(c.Scope), "sceneId": ingress.SceneID, "participantCharacterIds": actors, "audienceRevision": 0}
	cues, bindings := []any{}, []any{}
	appendCue := func(kind string, offset int, fields map[string]any, pointer string) {
		id := openingID("cue", []any{planID, len(cues), kind})
		cue := map[string]any{"cueId": id, "sequence": len(cues), "startOffsetMs": offset, "durationMs": 0, "type": kind}
		if kind == "narration" || kind == "action" || kind == "dialogue" {
			cue["durationMs"] = 3000
		}
		for k, v := range fields {
			cue[k] = v
		}
		cues = append(cues, cue)
		if pointer != "" {
			bindings = append(bindings, map[string]any{"cueId": id, "sourcePointer": pointer})
		}
	}
	appendCue("scene", 0, map[string]any{"sceneId": ingress.SceneID}, "")
	offset := 0
	if strings.TrimSpace(p.WorldStory.Opening.Narration) != "" {
		appendCue("narration", offset, map[string]any{"approvedText": p.WorldStory.Opening.Narration}, "/worldStory/opening/narration")
		offset += 3000
	}
	for index, line := range p.WorldStory.Opening.Lines {
		obs, ok := observation[line.CharacterID]
		if !ok || !openingText(line.Action, 600) || !openingText(line.Dialogue, 2000) {
			return InitialOpeningArtifact{}, ErrInconsistent
		}
		if strings.TrimSpace(line.Action) != "" {
			expression, gesture, intensity := PublicOpeningDirection(line.Action)
			pointer := fmt.Sprintf("/worldStory/opening/lines/%d/action", index)
			appendCue("expression", offset, map[string]any{"characterId": line.CharacterID, "expression": expression, "intensity": intensity}, pointer)
			appendCue("gesture", offset, map[string]any{"characterId": line.CharacterID, "gesture": gesture, "intensity": intensity}, pointer)
			appendCue("action", offset, map[string]any{"characterId": line.CharacterID, "approvedText": line.Action, "observationId": obs}, pointer)
			offset += 3000
		}
		if strings.TrimSpace(line.Dialogue) != "" {
			appendCue("dialogue", offset, map[string]any{"speakerCharacterId": line.CharacterID, "approvedText": line.Dialogue, "observationId": obs, "audience": audience}, fmt.Sprintf("/worldStory/opening/lines/%d/dialogue", index))
			offset += 3000
		}
	}
	assets := map[string]any{"assets": []any{}, "governanceRevision": ingress.Manifest.GovernanceRevision}
	assets["manifestVersion"] = jsonHash(assets)
	requirements := map[string]any{"minReaderProtocol": "1", "presentationSchemaVersion": "1", "requiredCueKinds": []string{"scene", "dialogue", "expression", "gesture"}, "decisionSemantics": "core_validated_idempotent_v1", "approvedFallbackSemanticIdentity": c.FallbackSemanticIdentity}
	plan := map[string]any{"planId": planID, "schemaVersion": "1", "openingProtocol": InitialOpeningProtocol, "initialScope": playtestScopeIdentity(c.Scope), "initialWorldRevision": 0, "contentVersion": c.ContentVersion, "entryBindingHash": c.EntryBindingHash, "audience": audience, "locale": c.Locale, "knowledgeBasis": "existing_initial_entry", "certificate": certificate, "certificateHash": certificateHash, "openingHash": openingHash, "orderedCues": cues, "sourceBindings": bindings, "sourceManifest": ingress.Manifest, "governanceRevision": ingress.Manifest.GovernanceRevision, "assetManifest": assets, "assetManifestVersion": assets["manifestVersion"], "compatibilityRequirements": requirements}
	encoded, err := json.Marshal(plan)
	if err != nil {
		return InitialOpeningArtifact{}, ErrInvalid
	}
	encoded, err = canonical(encoded)
	if err != nil || len(encoded) > 524288 {
		return InitialOpeningArtifact{}, ErrInvalid
	}
	return InitialOpeningArtifact{JSON: encoded, BodyHash: hash(encoded)}, nil
}
