package presentation_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	candidates "dreamecho.local/core/internal/operations/adapters/candidate"
	adapter "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/platform/wire"
)

func stageClone(value any) map[string]any {
	raw, _ := json.Marshal(value)
	var out map[string]any
	json.Unmarshal(raw, &out)
	return out
}
func stageHash(value any) string {
	raw, _ := json.Marshal(value)
	hash, _ := wire.CanonicalHash(raw)
	return hash
}
func stageSeal(a map[string]any, cmd *core.PresentationCommand) {
	for _, value := range a["actorProposals"].([]any) {
		p := value.(map[string]any)
		delete(p, "proposalDigest")
		p["proposalDigest"] = stageHash(p)
	}
	a["contextHash"] = stageHash(a["actorReceipts"])
	delete(a, "proposalDigest")
	a["proposalDigest"] = stageHash(a)
	cmd.CandidateJSON, _ = json.Marshal(a)
}
func stageFixture(t *testing.T, counts []int, hints bool) (*adapter.Compiler, *wire.Validator, core.PresentationCommand, map[string]any) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	validator, e := wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CoreTurnCandidate.json"))
	if e != nil {
		t.Fatal(e)
	}
	var a map[string]any
	if json.Unmarshal(raw, &a) != nil {
		t.Fatal("canonical fixture decode")
	}
	baseP := a["actorProposals"].([]any)[0]
	baseR := a["actorReceipts"].([]any)[0]
	roster := []string{}
	for index := range counts {
		roster = append(roster, fmt.Sprintf("de_character_%026d", index+1))
	}
	audience := stageClone(stageClone(baseP)["outputAudience"])
	audience["participantCharacterIds"] = roster
	proposals, receipts := []any{}, []any{}
	for index, count := range counts {
		p, r := stageClone(baseP), stageClone(baseR)
		actor := roster[index]
		step := fmt.Sprintf("actor-%d", index)
		contextID := fmt.Sprintf("de_context_%026d", index+1)
		contextHash := stageHash([]any{actor, step})
		p["candidateId"] = fmt.Sprintf("de_candidate_%026d", index+1)
		p["stepId"] = step
		p["contextId"] = contextID
		p["contextHash"] = contextHash
		p["outputAudience"] = stageClone(audience)
		r["stepId"] = step
		r["contextId"] = contextID
		r["contextHash"] = contextHash
		r["observerCharacterId"] = actor
		r["outputAudience"] = stageClone(audience)
		r["readScope"].(map[string]any)["observerCharacterId"] = actor
		items := []any{}
		for range count {
			items = append(items, map[string]any{"kind": "dialogue", "speakerCharacterId": actor, "text": "Development fixture response.", "audience": stageClone(audience), "sourceManifest": stageClone(p["sourceManifest"])})
		}
		if hints {
			items = append(items, map[string]any{"kind": "presentation_intent", "speakerCharacterId": actor, "expression": "smile", "gesture": "nod", "intensity": 67})
		}
		p["items"] = items
		proposals = append(proposals, p)
		receipts = append(receipts, r)
	}
	a["actorProposals"], a["actorReceipts"] = proposals, receipts
	var manifest memory.SourceManifest
	raw, _ = json.Marshal(a["sourceManifest"])
	json.Unmarshal(raw, &manifest)
	cmd := core.PresentationCommand{Scope: core.Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "stage-test", InstanceID: "de_instance_" + strings.Repeat("0", 26), BranchID: "de_branch_" + strings.Repeat("0", 26)}, Identity: core.Identity{TurnID: a["turnId"].(string), RunID: a["runId"].(string)}, ReceiptID: "de_receipt_" + strings.Repeat("0", 26), Locale: "en-US", ApprovedWorld: world.WorldState{SceneID: "de_scene_" + strings.Repeat("0", 26), Revision: 1, PresentCharacterIDs: roster}, Manifest: manifest}
	stageSeal(a, &cmd)
	return adapter.NewCompiler(validator, adapter.Config{DevelopmentFixture: true, ContentVersion: "sha256:" + strings.Repeat("a", 64)}), validator, cmd, a
}
func stageAdmitted(t *testing.T, v *wire.Validator, cmd core.PresentationCommand, a map[string]any) {
	t.Helper()
	_, e := candidates.NewDecoder(v).DecodeCandidate(cmd.CandidateJSON, core.CandidateBinding{Identity: cmd.Identity, CandidateID: a["candidateId"].(string), ContextReceiptID: a["contextId"].(string), ContextHash: a["contextHash"].(string), SourceManifestHash: cmd.Manifest.ManifestHash, ExpectedRevision: 0, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1})
	if e != nil {
		t.Fatal("test aggregate was not admitted", e)
	}
}

type stageCue struct {
	Type, CueID, ObservationID, CharacterID, SpeakerCharacterID, Expression, Gesture, ApprovedText string
	Sequence, StartOffsetMs, DurationMs, Intensity                                                 int
}
type stagePlan struct {
	OrderedCues               []stageCue
	CompatibilityRequirements struct{ RequiredCueKinds []string }
}

func stageDecode(t *testing.T, raw []byte) stagePlan {
	t.Helper()
	var plan stagePlan
	if json.Unmarshal(raw, &plan) != nil {
		t.Fatal("plan decode")
	}
	return plan
}

func TestDisplayCompilerStageUsesActorReceiptAndDialogueOrdinal(t *testing.T) {
	c, v, cmd, a := stageFixture(t, []int{2, 1}, true)
	stageAdmitted(t, v, cmd, a)
	out, e := c.CompilePresentation(cmd)
	if e != nil {
		t.Fatal(e)
	}
	plan := stageDecode(t, out.JSON)
	if len(plan.OrderedCues) != 8 {
		t.Fatal("finite hint did not produce its two actor decorations", len(plan.OrderedCues))
	}
	if want := []string{"scene", "expression", "gesture", "dialogue", "dialogue", "expression", "gesture", "dialogue"}; len(want) != len(plan.OrderedCues) {
		t.Fatal("cue count")
	} else {
		for n, cue := range plan.OrderedCues {
			if cue.Type != want[n] || cue.Sequence != n {
				t.Fatal("sequence order", n, cue.Type)
			}
		}
	}
	for _, n := range []int{1, 2, 3} {
		if plan.OrderedCues[n].StartOffsetMs != 0 {
			t.Fatal("actor one start")
		}
	}
	if plan.OrderedCues[4].StartOffsetMs != 3000 || plan.OrderedCues[5].StartOffsetMs != 6000 || plan.OrderedCues[6].StartOffsetMs != 6000 || plan.OrderedCues[7].StartOffsetMs != 6000 {
		t.Fatal("decorations shifted dialogue ordinals")
	}
	seen := map[string]bool{}
	for _, cue := range plan.OrderedCues {
		if seen[cue.CueID] {
			t.Fatal("duplicate deterministic cue identity")
		}
		seen[cue.CueID] = true
		if cue.Type == "expression" || cue.Type == "gesture" {
			if cue.DurationMs != 0 || cue.Intensity != 67 {
				t.Fatal("stage span/intensity", cue)
			}
		}
	}
	repeat, e := c.CompilePresentation(cmd)
	if e != nil || string(out.JSON) != string(repeat.JSON) || out.BodyHash != repeat.BodyHash {
		t.Fatal("same original compilation changed", e)
	}
}

func TestDisplayCompilerStageBudgetsAndStableDialogueIDs(t *testing.T) {
	c, v, cmd, a := stageFixture(t, []int{4, 4, 4, 4}, true)
	stageAdmitted(t, v, cmd, a)
	out, e := c.CompilePresentation(cmd)
	if e != nil {
		t.Fatal(e)
	}
	plan := stageDecode(t, out.JSON)
	if len(plan.OrderedCues) != 25 {
		t.Fatal("four actors/sixteen dialogues/eight directions did not reach exact bound", len(plan.OrderedCues))
	}
	with := map[string]stageCue{}
	for _, cue := range plan.OrderedCues {
		if cue.Type == "dialogue" {
			with[cue.CueID] = cue
		}
	}
	for _, value := range a["actorProposals"].([]any) {
		p := value.(map[string]any)
		items := p["items"].([]any)
		p["items"] = items[:len(items)-1]
	}
	stageSeal(a, &cmd)
	plain, e := c.CompilePresentation(cmd)
	if e != nil {
		t.Fatal(e)
	}
	for _, cue := range stageDecode(t, plain.JSON).OrderedCues {
		if cue.Type == "dialogue" {
			prior, ok := with[cue.CueID]
			if !ok || prior.StartOffsetMs != cue.StartOffsetMs || prior.ObservationID != cue.ObservationID || prior.ApprovedText != cue.ApprovedText {
				t.Fatal("adding decorations rewrote dialogue identity/timing")
			}
		}
	}
	for _, counts := range [][]int{{5, 4, 4, 4}, {1, 1, 1, 1, 1}} {
		other, _, command, _ := stageFixture(t, counts, true)
		if _, e := other.CompilePresentation(command); e == nil {
			t.Fatal("stage hard budget silently truncated", counts)
		}
	}
}

func TestDisplayCompilerStageRejectsSpoofedUnpairedDuplicateOrMalformedPublicHints(t *testing.T) {
	for _, mode := range []string{"duplicate", "unpaired", "wrong_actor", "off_roster", "unknown_expression", "unknown_gesture", "fraction", "high", "negative", "step", "context", "observer", "manifest", "audience", "rejected_dialogue"} {
		t.Run(mode, func(t *testing.T) {
			c, _, cmd, a := stageFixture(t, []int{1, 1}, true)
			p := a["actorProposals"].([]any)[0].(map[string]any)
			r := a["actorReceipts"].([]any)[0].(map[string]any)
			items := p["items"].([]any)
			hint := items[1].(map[string]any)
			switch mode {
			case "duplicate":
				p["items"] = append(items, stageClone(hint))
			case "unpaired":
				p["items"] = items[1:]
			case "wrong_actor":
				hint["speakerCharacterId"] = cmd.ApprovedWorld.PresentCharacterIDs[1]
			case "off_roster":
				hint["speakerCharacterId"] = "de_character_" + strings.Repeat("9", 26)
			case "unknown_expression":
				hint["expression"] = "url(private)"
			case "unknown_gesture":
				hint["gesture"] = "execute"
			case "fraction":
				hint["intensity"] = 0.7
			case "high":
				hint["intensity"] = 101
			case "negative":
				hint["intensity"] = -1
			case "step":
				p["stepId"] = "other-step"
			case "context":
				p["contextHash"] = "sha256:" + strings.Repeat("a", 64)
			case "observer":
				r["observerCharacterId"] = cmd.ApprovedWorld.PresentCharacterIDs[1]
			case "manifest":
				p["sourceManifest"].(map[string]any)["manifestHash"] = "sha256:" + strings.Repeat("a", 64)
			case "audience":
				p["outputAudience"].(map[string]any)["audienceRevision"] = 1
			case "rejected_dialogue":
				items[0].(map[string]any)["text"] = "Unreviewed model text"
			}
			stageSeal(a, &cmd)
			if _, e := c.CompilePresentation(cmd); e == nil {
				t.Fatal("public hint escaped deterministic actor/text/budget admission", mode)
			}
		})
	}
}

func TestDisplayCompilerStagePrivateProposalIsOpaqueAndCannotDecorateTheScene(t *testing.T) {
	c, _, cmd, a := stageFixture(t, []int{1, 1}, true)
	p := a["actorProposals"].([]any)[1].(map[string]any)
	p["outputAudience"] = map[string]any{"kind": "private_character"}
	p["items"] = []any{map[string]any{"kind": "presentation_intent", "speakerCharacterId": cmd.ApprovedWorld.PresentCharacterIDs[0], "expression": "PRIVATE MALFORMED SECRET", "intensity": 999}, map[string]any{"kind": "dialogue", "text": "PRIVATE GENERATED TEXT"}}
	stageSeal(a, &cmd)
	out, e := c.CompilePresentation(cmd)
	if e != nil {
		t.Fatal("private presentation was inspected instead of skipped", e)
	}
	if strings.Contains(string(out.JSON), "PRIVATE") {
		t.Fatal("private data escaped")
	}
	plan := stageDecode(t, out.JSON)
	if len(plan.OrderedCues) != 4 {
		t.Fatal("private actor decorated public output", len(plan.OrderedCues))
	}
	want := []string{"scene", "dialogue", "expression", "gesture"}
	got := append([]string{}, plan.CompatibilityRequirements.RequiredCueKinds...)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("actual required kinds mismatch", got)
	}
}
