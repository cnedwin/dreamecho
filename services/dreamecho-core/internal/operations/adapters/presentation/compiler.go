// Package presentation turns admitted internal candidates into a closed display
// contract. It is deterministic and performs no model, moderation or media I/O.
package presentation

import (
	"crypto/sha256"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"encoding/base32"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"strings"
)

// TextPolicy must be an already loaded deterministic approval policy; invoking
// a remote moderation service inside the commit transaction is prohibited.
type TextPolicy interface {
	Approve(core.Scope, string, string, json.RawMessage) bool
}
type Config struct {
	DevelopmentFixture                       bool
	ContentVersion, FallbackSemanticIdentity string
	TextPolicy                               TextPolicy
}
type Compiler struct {
	validator *wire.Validator
	config    Config
}

func NewCompiler(v *wire.Validator, c Config) *Compiler {
	if c.FallbackSemanticIdentity == "" {
		c.FallbackSemanticIdentity = generated.Static2DSemanticIdentity
	}
	return &Compiler{v, c}
}
func (c *Compiler) ValidatePresentation(raw []byte) error {
	if c == nil || c.validator == nil {
		return core.ErrInvalid
	}
	return c.validator.Validate("#/$defs/PresentationPlan", raw)
}
func objectHash(v any) string { raw, _ := json.Marshal(v); h, _ := wire.CanonicalHash(raw); return h }
func emptyManifest(g memory.GovernanceRevision) map[string]any {
	m := map[string]any{"assets": []any{}, "governanceRevision": g}
	m["manifestVersion"] = objectHash(m)
	return m
}
func same(a, b any) bool { return objectHash(a) == objectHash(b) }

func (c *Compiler) CompilePresentation(cmd core.PresentationCommand) (core.PresentationArtifact, error) {
	if c == nil || c.validator == nil || (!c.config.DevelopmentFixture && c.config.TextPolicy == nil) || !strings.HasPrefix(cmd.ReceiptID, "de_receipt_") {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	contentVersion := cmd.ContentVersion
	if cmd.EntryKind != "" && cmd.EntryKind != "development_fixture" && cmd.EntryKind != "private_playtest" && cmd.EntryKind != "approved_experiment" {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	if (cmd.EntryKind == "private_playtest" || cmd.EntryKind == "approved_experiment") && contentVersion == "" {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	if contentVersion == "" && c.config.DevelopmentFixture {
		contentVersion = c.config.ContentVersion
	}
	versionJSON, _ := json.Marshal(contentVersion)
	if c.validator.Validate("#/$defs/Hash", versionJSON) != nil {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	actors, audience, e := c.approveStageActors(cmd)
	if e != nil {
		return core.PresentationArtifact{}, e
	}
	cues := []any{map[string]any{"cueId": "de_cue_" + stageSuffix(cmd.ReceiptID, "", "scene", 0), "sequence": 0, "startOffsetMs": 0, "durationMs": 0, "type": "scene", "sceneId": core.PresentationSceneID(cmd.ApprovedWorld)}}
	dialogueOrdinal := 0
	hasDirections := false
	for _, actor := range actors {
		if actor.hint != nil {
			hasDirections = true
			for _, kind := range []string{"expression", "gesture"} {
				cue := map[string]any{"cueId": "de_cue_" + stageSuffix(cmd.ReceiptID, actor.observer, kind, dialogueOrdinal), "sequence": len(cues), "startOffsetMs": dialogueOrdinal * 3000, "durationMs": 0, "type": kind, "characterId": actor.observer, "intensity": int(actor.hint.Intensity)}
				if kind == "expression" {
					cue[kind] = actor.hint.Expression
				} else {
					cue[kind] = actor.hint.Gesture
				}
				cues = append(cues, cue)
			}
		}
		for _, dialogue := range actor.dialogues {
			suffix := stageSuffix(cmd.ReceiptID, actor.observer, "dialogue", dialogueOrdinal)
			cues = append(cues, map[string]any{"cueId": "de_cue_" + suffix, "sequence": len(cues), "startOffsetMs": dialogueOrdinal * 3000, "durationMs": 3000, "type": "dialogue", "speakerCharacterId": actor.observer, "approvedText": dialogue.Text, "observationId": "de_observation_" + stageSuffix(cmd.ReceiptID, actor.observer, "observation", dialogueOrdinal), "audience": dialogue.Audience})
			dialogueOrdinal++
		}
	}
	if audience == nil || dialogueOrdinal < 1 || dialogueOrdinal > 16 || len(cues) > 25 {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	points, interactionCues, choicePolicy, e := c.compileAuthoredChoices(cmd, len(cues), dialogueOrdinal*3000)
	if e != nil {
		return core.PresentationArtifact{}, e
	}
	cues = append(cues, interactionCues...)
	if len(cues) > 25 {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	assets := emptyManifest(cmd.Manifest.GovernanceRevision)
	if c.config.FallbackSemanticIdentity != generated.Static2DSemanticIdentity {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	kinds := []string{"scene", "dialogue"}
	if hasDirections || cmd.EntryKind == "private_playtest" || cmd.EntryKind == "approved_experiment" {
		kinds = append(kinds, "expression", "gesture")
	}
	if choicePolicy {
		kinds = append(kinds, "interaction")
	}
	requirements := map[string]any{"minReaderProtocol": "1", "presentationSchemaVersion": "1", "requiredCueKinds": kinds, "decisionSemantics": "core_validated_idempotent_v1", "approvedFallbackSemanticIdentity": c.config.FallbackSemanticIdentity}
	suffix := strings.TrimPrefix(cmd.ReceiptID, "de_receipt_")
	plan := map[string]any{"planId": "de_plan_" + suffix, "schemaVersion": "1", "runId": cmd.Identity.RunID, "turnId": cmd.Identity.TurnID, "worldRevision": cmd.ApprovedWorld.Revision, "contentVersion": contentVersion, "audience": audience, "locale": cmd.Locale, "assetManifestVersion": assets["manifestVersion"], "assetManifest": assets, "orderedCues": cues, "decisionPoints": points, "checkpoints": []any{}, "sourceManifest": cmd.Manifest, "governanceRevision": cmd.Manifest.GovernanceRevision, "compatibilityRequirements": requirements}
	raw, e := json.Marshal(plan)
	if e != nil {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil || c.ValidatePresentation(raw) != nil {
		return core.PresentationArtifact{}, core.ErrInvalid
	}
	h, _ := wire.CanonicalHash(raw)
	return core.PresentationArtifact{SourceID: "de_source_" + suffix, BodyHash: h, JSON: raw}, nil
}

func stageSuffix(receipt, actor, kind string, ordinal int) string {
	// This display identity is not a procurement or mutation idempotency key.
	raw, _ := json.Marshal([]any{receipt, actor, kind, ordinal})
	sum := sha256.Sum256(raw)
	return base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}
