// Package candidate admits Core-created aggregates of isolated actor proposals.
// It does not apply rules or promote generated memory/profile claims to facts.
package candidate

import (
	"bytes"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"sort"
)

type ActorReceipt = core.ActorContextReceipt
type Aggregate struct {
	SchemaVersion               string                `json:"schemaVersion"`
	CandidateID                 string                `json:"candidateId"`
	TurnID                      string                `json:"turnId"`
	RunID                       string                `json:"runId"`
	ContextID                   string                `json:"contextId"`
	ContextHash                 string                `json:"contextHash"`
	ExpectedWorldRevision       uint64                `json:"expectedWorldRevision"`
	ExpectedFence               uint64                `json:"expectedFence"`
	ExpectedAuthorityGeneration uint64                `json:"expectedAuthorityGeneration"`
	PlanRevision                uint64                `json:"planRevision"`
	ActorReceipts               []ActorReceipt        `json:"actorReceipts"`
	ActorProposals              []json.RawMessage     `json:"actorProposals"`
	SourceManifest              memory.SourceManifest `json:"sourceManifest"`
	ProposalDigest              string                `json:"proposalDigest"`
}
type actorProposal struct {
	CandidateID, TurnID, RunID, ContextID, ContextHash, StepID, ProposalDigest      string
	PlanRevision, ExpectedWorldRevision, ExpectedFence, ExpectedAuthorityGeneration uint64
	OutputAudience                                                                  json.RawMessage
	Items                                                                           []json.RawMessage
	SourceManifest                                                                  memory.SourceManifest
	GovernanceRevision                                                              memory.GovernanceRevision
}
type item struct {
	Kind, SpeakerCharacterID, Text, Action, TargetID string
	ObserverCharacterID                              string
	EvidenceGroupIDs                                 []string
	Fact                                             json.RawMessage
	ExpectedWorldRevision                            uint64
	Audience                                         json.RawMessage
	SourceManifest                                   *memory.SourceManifest
}
type Decoder struct{ validator *wire.Validator }

func NewDecoder(v *wire.Validator) *Decoder { return &Decoder{v} }
func encoded(v any) []byte                  { b, _ := json.Marshal(v); return b }
func jhash(v any) string                    { h, _ := wire.CanonicalHash(encoded(v)); return h }
func same(a, b any) bool                    { return jhash(a) == jhash(b) }
func digest(raw []byte) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	delete(m, "proposalDigest")
	return jhash(m)
}
func manifestHash(m memory.SourceManifest) string {
	return jhash(struct {
		Sources    []memory.SourceRef        `json:"sources"`
		Governance memory.GovernanceRevision `json:"governanceRevision"`
	}{m.Sources, m.GovernanceRevision})
}

// DecodeCandidate checks both contract shape and the independently provided
// prepared bindings. The returned value contains optional claims only; Core's
// World facade derives and validates the actual player action and rule effects.
func (d *Decoder) DecodeCandidate(raw []byte, b core.CandidateBinding) (world.Proposal, error) {
	if d == nil || d.validator == nil || d.validator.Validate("#/$defs/CoreTurnCandidate", raw) != nil {
		return world.Proposal{}, core.ErrInvalid
	}
	var a Aggregate
	if json.Unmarshal(raw, &a) != nil {
		return world.Proposal{}, core.ErrInvalid
	}
	if a.CandidateID != b.CandidateID || a.TurnID != b.Identity.TurnID || a.RunID != b.Identity.RunID || a.ContextID != b.ContextReceiptID || a.ContextHash != b.ContextHash || a.ExpectedWorldRevision != b.ExpectedRevision || a.ExpectedFence != b.Fence || a.ExpectedAuthorityGeneration != b.AuthorityGeneration || a.PlanRevision != b.PlanRevision || a.PlanRevision != 1 || a.ExpectedFence == 0 || a.ExpectedAuthorityGeneration == 0 || a.SourceManifest.ManifestHash != b.SourceManifestHash || a.ProposalDigest != digest(raw) || a.ContextHash != jhash(a.ActorReceipts) || len(a.ActorReceipts) != len(a.ActorProposals) {
		return world.Proposal{}, core.ErrInconsistent
	}
	sources := map[string]memory.SourceRef{}
	steps := map[string]bool{}
	observers := map[string]bool{}
	candidates := map[string]bool{}
	result := world.Proposal{}
	actionClaims := map[world.Action]bool{}
	publicDialogueCount := 0
	for n, receipt := range a.ActorReceipts {
		var p actorProposal
		if json.Unmarshal(a.ActorProposals[n], &p) != nil {
			return world.Proposal{}, core.ErrInvalid
		}
		if steps[receipt.StepID] || observers[receipt.ObserverCharacterID] || candidates[p.CandidateID] || p.TurnID != a.TurnID || p.RunID != a.RunID || p.PlanRevision != a.PlanRevision || p.StepID != receipt.StepID || p.ContextID != receipt.ContextID || p.ContextHash != receipt.ContextHash || p.ExpectedWorldRevision != a.ExpectedWorldRevision || p.ExpectedFence != a.ExpectedFence || p.ExpectedAuthorityGeneration != a.ExpectedAuthorityGeneration || p.ProposalDigest != digest(a.ActorProposals[n]) || !same(p.OutputAudience, receipt.OutputAudience) || !same(p.SourceManifest, receipt.SourceManifest) || p.GovernanceRevision != receipt.SourceManifest.GovernanceRevision || receipt.SourceManifest.GovernanceRevision != a.SourceManifest.GovernanceRevision || manifestHash(receipt.SourceManifest) != receipt.SourceManifest.ManifestHash {
			return world.Proposal{}, core.ErrInconsistent
		}
		steps[receipt.StepID] = true
		observers[receipt.ObserverCharacterID] = true
		candidates[p.CandidateID] = true
		var audience struct {
			Kind, ObserverCharacterID, PrincipalID string
			Scope                                  json.RawMessage
			ParticipantCharacterIDs                []string
		}
		if json.Unmarshal(receipt.OutputAudience, &audience) != nil {
			return world.Proposal{}, core.ErrInvalid
		}
		if audience.Kind == "private_character" {
			if audience.ObserverCharacterID != receipt.ObserverCharacterID {
				return world.Proposal{}, core.ErrInconsistent
			}
		} else if audience.Kind == "public_scene" {
			found := false
			for _, id := range audience.ParticipantCharacterIDs {
				if id == receipt.ObserverCharacterID {
					found = true
				}
			}
			if !found {
				return world.Proposal{}, core.ErrInconsistent
			}
		} else {
			return world.Proposal{}, core.ErrInvalid
		}
		var read struct {
			Kind, ObserverCharacterID, Purpose string
			Scope                              json.RawMessage
			GovernanceRevision                 memory.GovernanceRevision
		}
		if json.Unmarshal(receipt.ReadScope, &read) != nil || read.Kind != "character" || read.ObserverCharacterID != receipt.ObserverCharacterID || !same(read.Scope, audience.Scope) || read.GovernanceRevision != p.GovernanceRevision || (read.Purpose != "story_generation" && read.Purpose != "character_response") {
			return world.Proposal{}, core.ErrInconsistent
		}
		groupIDs := map[string]bool{}
		for _, id := range receipt.EvidenceGroupIDs {
			if groupIDs[id] {
				return world.Proposal{}, core.ErrInconsistent
			}
			groupIDs[id] = true
		}
		actorSources := map[string]memory.SourceRef{}
		for _, s := range receipt.SourceManifest.Sources {
			if _, ok := actorSources[s.SourceID]; ok {
				return world.Proposal{}, core.ErrInconsistent
			}
			actorSources[s.SourceID] = s
			if old, ok := sources[s.SourceID]; ok && old != s {
				return world.Proposal{}, core.ErrInconsistent
			}
			sources[s.SourceID] = s
		}
		publicHints, actorDialogues := 0, 0
		for _, rawItem := range p.Items {
			var i item
			if json.Unmarshal(rawItem, &i) != nil {
				return world.Proposal{}, core.ErrInvalid
			}
			if i.SourceManifest != nil {
				for _, s := range i.SourceManifest.Sources {
					found := false
					for _, allowed := range receipt.SourceManifest.Sources {
						if s == allowed {
							found = true
						}
					}
					if !found {
						return world.Proposal{}, core.ErrInconsistent
					}
				}
				if manifestHash(*i.SourceManifest) != i.SourceManifest.ManifestHash || i.SourceManifest.GovernanceRevision != p.GovernanceRevision {
					return world.Proposal{}, core.ErrInconsistent
				}
			}
			switch i.Kind {
			case "dialogue":
				if i.SpeakerCharacterID != receipt.ObserverCharacterID || !same(i.Audience, receipt.OutputAudience) || i.SourceManifest == nil || !same(*i.SourceManifest, receipt.SourceManifest) {
					return world.Proposal{}, core.ErrInconsistent
				}
				actorDialogues++
				if audience.Kind == "public_scene" {
					publicDialogueCount++
					if publicDialogueCount > 16 {
						return world.Proposal{}, core.ErrInvalid
					}
				}
			case "presentation_intent":
				if i.SpeakerCharacterID != receipt.ObserverCharacterID {
					return world.Proposal{}, core.ErrInconsistent
				}
				if audience.Kind == "public_scene" {
					publicHints++
					if publicHints > 1 {
						return world.Proposal{}, core.ErrInvalid
					}
				}
			case "world_action":
				if i.ExpectedWorldRevision != a.ExpectedWorldRevision {
					return world.Proposal{}, core.ErrInconsistent
				}
				claim := world.Action{ObjectID: i.TargetID}
				switch i.Action {
				case "acknowledge_choice":
					claim.Kind = "chose"
				case "record_observation":
					claim.Kind = "observed"
				default:
					return world.Proposal{}, world.ErrUnjustifiedProposal
				}
				if !actionClaims[claim] {
					actionClaims[claim] = true
					result.PerformedActions = append(result.PerformedActions, claim)
				}
			case "memory_candidate":
				if i.ObserverCharacterID != receipt.ObserverCharacterID {
					return world.Proposal{}, core.ErrInconsistent
				}
				for _, id := range i.EvidenceGroupIDs {
					if !groupIDs[id] {
						return world.Proposal{}, core.ErrInconsistent
					}
				}
			case "profile_candidate":
				var fact struct {
					SubjectKind, SubjectID, ObserverCharacterID, Purpose, Lifecycle string
					Scope, Visibility                                               json.RawMessage
					SourceRefs                                                      []memory.SourceRef
					SupportingEvidence, CounterEvidence                             []string
					GovernanceRevision                                              memory.GovernanceRevision
				}
				if json.Unmarshal(i.Fact, &fact) != nil || audience.Kind != "private_character" || fact.SubjectKind != "character_perspective" || fact.SubjectID != audience.PrincipalID || fact.ObserverCharacterID != receipt.ObserverCharacterID || fact.Purpose != read.Purpose || fact.Lifecycle != "active" || !same(fact.Scope, receipt.ReadScope) || !same(fact.Visibility, receipt.OutputAudience) || fact.GovernanceRevision != p.GovernanceRevision {
					return world.Proposal{}, core.ErrInconsistent
				}
				for _, source := range fact.SourceRefs {
					if allowed, ok := actorSources[source.SourceID]; !ok || allowed != source {
						return world.Proposal{}, core.ErrInconsistent
					}
				}
				for _, id := range append(fact.SupportingEvidence, fact.CounterEvidence...) {
					if !groupIDs[id] {
						return world.Proposal{}, core.ErrInconsistent
					}
				}
			default:
				return world.Proposal{}, core.ErrInvalid
			}
		}
		// A public decorative hint needs a bound dialogue, and must be rejected
		// before immutable PREPARED state. Text approval remains Core policy.
		if publicHints != 0 && actorDialogues == 0 {
			return world.Proposal{}, core.ErrInvalid
		}
	}
	union := make([]memory.SourceRef, 0, len(sources))
	for _, s := range sources {
		union = append(union, s)
	}
	sort.Slice(union, func(i, j int) bool { return union[i].SourceID < union[j].SourceID })
	if !same(union, a.SourceManifest.Sources) || manifestHash(a.SourceManifest) != a.SourceManifest.ManifestHash {
		return world.Proposal{}, core.ErrInconsistent
	}
	return result, nil
}

// Build assembles the trusted receipt order and Runtime output. It never copies
// a model's declared aggregate identity or manifest into Core control bindings.
func (d *Decoder) Build(b core.CandidateBinding, receipts []ActorReceipt, proposals []json.RawMessage, manifest memory.SourceManifest) (Aggregate, []byte, error) {
	a := Aggregate{SchemaVersion: "1", CandidateID: b.CandidateID, TurnID: b.Identity.TurnID, RunID: b.Identity.RunID, ContextID: b.ContextReceiptID, ContextHash: jhash(receipts), ExpectedWorldRevision: b.ExpectedRevision, ExpectedFence: b.Fence, ExpectedAuthorityGeneration: b.AuthorityGeneration, PlanRevision: b.PlanRevision, ActorReceipts: receipts, ActorProposals: proposals, SourceManifest: manifest}
	a.ProposalDigest = digest(encoded(a))
	raw := encoded(a)
	// ContextHash is produced from the actual trusted receipts, never supplied by Runtime.
	if b.ContextHash != "" && b.ContextHash != a.ContextHash {
		return Aggregate{}, nil, core.ErrInconsistent
	}
	b.ContextHash = a.ContextHash
	if _, e := d.DecodeCandidate(raw, b); e != nil {
		return Aggregate{}, nil, e
	}
	// Detach all nested caller-owned maps, RawMessages and slices.
	var copy Aggregate
	if json.Unmarshal(raw, &copy) != nil {
		return Aggregate{}, nil, core.ErrInvalid
	}
	return copy, bytes.Clone(raw), nil
}
func (d *Decoder) BuildCandidate(b core.CandidateBinding, r []core.ActorContextReceipt, p []json.RawMessage, m memory.SourceManifest) ([]byte, error) {
	_, raw, e := d.Build(b, r, p, m)
	return raw, e
}
