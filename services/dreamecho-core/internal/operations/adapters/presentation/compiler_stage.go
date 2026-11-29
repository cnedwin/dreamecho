package presentation

import (
	"encoding/json"
	"math"

	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
)

type stageHint struct {
	SpeakerCharacterID, Expression, Gesture string
	Intensity                               float64
}
type stageDialogue struct {
	SpeakerCharacterID, Text string
	Audience                 json.RawMessage
	SourceManifest           memory.SourceManifest
}
type stageActor struct {
	observer  string
	hint      *stageHint
	dialogues []stageDialogue
}
type stageAggregate struct {
	TurnID, RunID, ContextHash                                                      string
	ExpectedWorldRevision, ExpectedFence, ExpectedAuthorityGeneration, PlanRevision uint64
	ActorReceipts                                                                   []core.ActorContextReceipt
	ActorProposals                                                                  []json.RawMessage
	SourceManifest                                                                  memory.SourceManifest
}
type stageProposal struct {
	CandidateID, TurnID, RunID, StepID, ContextID, ContextHash                      string
	PlanRevision, ExpectedWorldRevision, ExpectedFence, ExpectedAuthorityGeneration uint64
	OutputAudience                                                                  json.RawMessage
	SourceManifest                                                                  memory.SourceManifest
	GovernanceRevision                                                              memory.GovernanceRevision
	Items                                                                           []json.RawMessage
}

// This sink consumes an already admitted aggregate, and independently keeps
// public directions bound to its exact actor receipt and approved dialogue.
// A private proposal is opaque: even its item array is not inspected here.
func (c *Compiler) approveStageActors(cmd core.PresentationCommand) ([]stageActor, json.RawMessage, error) {
	var a stageAggregate
	if json.Unmarshal(cmd.CandidateJSON, &a) != nil || len(a.ActorProposals) < 1 || len(a.ActorProposals) > 4 || len(a.ActorReceipts) != len(a.ActorProposals) {
		return nil, nil, core.ErrInvalid
	}
	if cmd.ApprovedWorld.Revision == 0 || a.TurnID != cmd.Identity.TurnID || a.RunID != cmd.Identity.RunID || a.ExpectedWorldRevision != cmd.ApprovedWorld.Revision-1 || a.ExpectedFence == 0 || a.ExpectedAuthorityGeneration == 0 || a.PlanRevision != 1 || a.ContextHash != objectHash(a.ActorReceipts) || !same(a.SourceManifest, cmd.Manifest) {
		return nil, nil, core.ErrInconsistent
	}
	if len(core.PresentationCharacterIDs(cmd.ApprovedWorld)) < 1 || len(core.PresentationCharacterIDs(cmd.ApprovedWorld)) > 32 {
		return nil, nil, core.ErrInvalid
	}
	roster := map[string]bool{}
	for _, actor := range core.PresentationCharacterIDs(cmd.ApprovedWorld) {
		if roster[actor] {
			return nil, nil, core.ErrInconsistent
		}
		roster[actor] = true
	}
	actors := []stageActor{}
	var audience json.RawMessage
	seenActor, seenStep, seenCandidate := map[string]bool{}, map[string]bool{}, map[string]bool{}
	dialogueCount := 0
	for index, raw := range a.ActorProposals {
		var header struct{ OutputAudience json.RawMessage }
		var target struct {
			Kind, SceneID           string
			Scope                   struct{ TenantID, InstanceID, BranchID string }
			AudienceRevision        uint64
			ParticipantCharacterIDs []string
		}
		if json.Unmarshal(raw, &header) != nil || json.Unmarshal(header.OutputAudience, &target) != nil {
			return nil, nil, core.ErrInvalid
		}
		if target.Kind != "public_scene" {
			continue
		}
		var p stageProposal
		if json.Unmarshal(raw, &p) != nil {
			return nil, nil, core.ErrInvalid
		}
		r := a.ActorReceipts[index]
		if !roster[r.ObserverCharacterID] || seenActor[r.ObserverCharacterID] || seenStep[r.StepID] || seenCandidate[p.CandidateID] || r.StepID == "" || r.ContextID == "" || r.ContextHash == "" || p.StepID != r.StepID || p.ContextID != r.ContextID || p.ContextHash != r.ContextHash || p.TurnID != a.TurnID || p.RunID != a.RunID || p.ExpectedWorldRevision != a.ExpectedWorldRevision || p.ExpectedFence != a.ExpectedFence || p.ExpectedAuthorityGeneration != a.ExpectedAuthorityGeneration || p.PlanRevision != a.PlanRevision || !same(p.OutputAudience, r.OutputAudience) || !same(p.SourceManifest, r.SourceManifest) || p.GovernanceRevision != r.SourceManifest.GovernanceRevision || r.SourceManifest.GovernanceRevision != cmd.Manifest.GovernanceRevision {
			return nil, nil, core.ErrInconsistent
		}
		seenActor[r.ObserverCharacterID], seenStep[r.StepID], seenCandidate[p.CandidateID] = true, true, true
		var read struct {
			Kind, ObserverCharacterID, Purpose, SceneID string
			Scope                                       json.RawMessage
			GovernanceRevision                          memory.GovernanceRevision
		}
		var output struct{ Scope json.RawMessage }
		if json.Unmarshal(r.ReadScope, &read) != nil || json.Unmarshal(r.OutputAudience, &output) != nil || read.Kind != "character" || read.ObserverCharacterID != r.ObserverCharacterID || read.GovernanceRevision != r.SourceManifest.GovernanceRevision || !same(read.Scope, output.Scope) || (read.Purpose != "story_generation" && read.Purpose != "character_response") || (read.SceneID != "" && read.SceneID != core.PresentationSceneID(cmd.ApprovedWorld)) {
			return nil, nil, core.ErrInconsistent
		}
		if target.Scope.TenantID != cmd.Scope.TenantID || target.Scope.InstanceID != cmd.Scope.InstanceID || target.Scope.BranchID != cmd.Scope.BranchID || target.SceneID != core.PresentationSceneID(cmd.ApprovedWorld) || target.AudienceRevision != cmd.ApprovedWorld.Revision-1 || len(target.ParticipantCharacterIDs) != len(roster) {
			return nil, nil, core.ErrInconsistent
		}
		participants := map[string]bool{}
		for _, id := range target.ParticipantCharacterIDs {
			if !roster[id] || participants[id] {
				return nil, nil, core.ErrInconsistent
			}
			participants[id] = true
		}
		if audience == nil {
			audience = p.OutputAudience
		} else if !same(audience, p.OutputAudience) {
			return nil, nil, core.ErrInconsistent
		}
		actor := stageActor{observer: r.ObserverCharacterID, dialogues: []stageDialogue{}}
		for _, item := range p.Items {
			var kind struct{ Kind string }
			if json.Unmarshal(item, &kind) != nil {
				return nil, nil, core.ErrInvalid
			}
			switch kind.Kind {
			case "presentation_intent":
				if actor.hint != nil || c.validator.Validate("#/$defs/PresentationIntentProposal", item) != nil {
					return nil, nil, core.ErrInvalid
				}
				var hint stageHint
				if json.Unmarshal(item, &hint) != nil || hint.SpeakerCharacterID != r.ObserverCharacterID || math.Trunc(hint.Intensity) != hint.Intensity || hint.Intensity < 0 || hint.Intensity > 100 {
					return nil, nil, core.ErrInconsistent
				}
				actor.hint = &hint
			case "dialogue":
				if c.validator.Validate("#/$defs/DialogueProposal", item) != nil {
					return nil, nil, core.ErrInvalid
				}
				var dialogue stageDialogue
				if json.Unmarshal(item, &dialogue) != nil || dialogue.SpeakerCharacterID != r.ObserverCharacterID || !same(dialogue.Audience, p.OutputAudience) || !same(dialogue.SourceManifest, r.SourceManifest) {
					return nil, nil, core.ErrInconsistent
				}
				approved := c.config.DevelopmentFixture && dialogue.Text == "Development fixture response."
				if c.config.TextPolicy != nil {
					approved = c.config.TextPolicy.Approve(cmd.Scope, dialogue.SpeakerCharacterID, dialogue.Text, dialogue.Audience)
				}
				if !approved {
					return nil, nil, core.ErrInvalid
				}
				dialogueCount++
				if dialogueCount > 16 {
					return nil, nil, core.ErrInvalid
				}
				actor.dialogues = append(actor.dialogues, dialogue)
			}
		}
		if actor.hint != nil && len(actor.dialogues) == 0 {
			return nil, nil, core.ErrInvalid
		}
		actors = append(actors, actor)
	}
	return actors, audience, nil
}
