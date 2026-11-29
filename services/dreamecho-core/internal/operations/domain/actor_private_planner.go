package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
)

var ErrActorPrivateUnavailable = errors.New("dreamecho_actor_private_unavailable")
var ErrActorPrivateRejected = errors.New("dreamecho_actor_private_rejected")
var ErrActorPrivateStale = errors.New("dreamecho_actor_private_stale")

const ActorPrivateProtocol = "dreamecho.actor_private_planner.v1"

// Option IDs themselves convey information. Only independently disclosed public
// instructions may cross this boundary; finite output is not proof of privacy.
type ActorPrivateOption struct {
	OptionID          string `json:"optionId"`
	ActionID          string `json:"actionId"`
	TargetID          string `json:"targetId"`
	PublicInstruction string `json:"publicInstruction"`
}

type ActorPrivateSelection struct {
	SchemaVersion string   `json:"schemaVersion"`
	OptionIDs     []string `json:"optionIds"`
}

// Public certificate deliberately has no private plan/context/source/dispatch
// identifiers or hashes. Its random certificate identity is allocated by Core.
type ActorPublicCertificate struct {
	SchemaVersion    string                   `json:"schemaVersion"`
	CertificateID    string                   `json:"certificateId"`
	ActorCharacterID string                   `json:"actorCharacterId"`
	SceneID          string                   `json:"sceneId"`
	WorldRevision    uint64                   `json:"worldRevision"`
	OutputAudience   string                   `json:"outputAudience"`
	Instructions     []ActorPublicInstruction `json:"instructions"`
}
type ActorPublicInstruction struct {
	ActionID    string `json:"actionId"`
	TargetID    string `json:"targetId"`
	Instruction string `json:"instruction"`
}

// Approval is trusted server evidence reconstructed inside the guarded UOW.
// Never deserialize this type from Runtime or a player/author request.
type ActorPrivateApproval struct {
	ActorCharacterID, SceneID                                           string
	WorldRevision, Fence, AuthorityGeneration                           uint64
	ReleaseHash, RoleConsentHash, ContextHash, ManifestHash, DispatchID string
	PrivateReadConsentHash, PrivatePlanningConsentHash                  string
	PrivateReadAllowed, PrivatePlanningAllowed                          bool
	DisclosurePolicyHash                                                string
	ValidUntil                                                          time.Time
	Options                                                             []ActorPrivateOption
	DisclosedOptionIDs                                                  []string
}

func ActorPrivateInstructionAllowed(s string) bool {
	switch s {
	case "ACKNOWLEDGE", "ASK_PUBLIC_QUESTION", "DECLINE_POLITELY", "EXPRESS_CAUTION", "OFFER_PUBLIC_HELP":
		return true
	}
	return false
}

func DecodeActorPrivateSelection(raw []byte, options []ActorPrivateOption) (ActorPrivateSelection, error) {
	var out ActorPrivateSelection
	if len(raw) == 0 || len(raw) > 4096 {
		return out, ErrActorPrivateRejected
	}
	// Reject duplicate JSON object keys as well as unknown keys. encoding/json's
	// last-key-wins behavior is not acceptable at the private disclosure boundary.
	d := json.NewDecoder(bytes.NewReader(raw))
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return out, ErrActorPrivateRejected
	}
	seen := map[string]bool{}
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return out, ErrActorPrivateRejected
		}
		k, ok := key.(string)
		if !ok || seen[k] {
			return out, ErrActorPrivateRejected
		}
		seen[k] = true
		switch k {
		case "schemaVersion":
			e = d.Decode(&out.SchemaVersion)
		case "optionIds":
			e = d.Decode(&out.OptionIDs)
		default:
			return out, ErrActorPrivateRejected
		}
		if e != nil {
			return out, ErrActorPrivateRejected
		}
	}
	if _, e = d.Token(); e != nil {
		return out, ErrActorPrivateRejected
	}
	if _, e = d.Token(); e != io.EOF {
		return out, ErrActorPrivateRejected
	}
	if len(seen) != 2 || out.SchemaVersion != "1" || len(out.OptionIDs) != 1 {
		return out, ErrActorPrivateRejected
	}
	allowed := map[string]bool{}
	instructions := map[string]bool{}
	for _, o := range options {
		if allowed[o.OptionID] || instructions[o.PublicInstruction] || o.TargetID != "" || !ValidPerformancePolicyID(o.OptionID, "option") || !ActorPrivateInstructionAllowed(o.PublicInstruction) {
			return out, ErrActorPrivateRejected
		}
		allowed[o.OptionID] = true
		instructions[o.PublicInstruction] = true
	}
	chosen := map[string]bool{}
	for _, id := range out.OptionIDs {
		if !allowed[id] || chosen[id] {
			return out, ErrActorPrivateRejected
		}
		chosen[id] = true
	}
	return out, nil
}

func ApproveActorPrivateSelection(raw []byte, a ActorPrivateApproval, certificateID string, now time.Time) (ActorPublicCertificate, error) {
	var out ActorPublicCertificate
	if !a.PrivateReadAllowed || !a.PrivatePlanningAllowed || now.IsZero() || !now.Before(a.ValidUntil) || a.WorldRevision > 9007199254740991 || a.Fence == 0 || a.AuthorityGeneration == 0 || !ValidPerformancePolicyID(a.ActorCharacterID, "character") || !ValidPerformancePolicyID(a.SceneID, "scene") || !ValidPerformancePolicyID(certificateID, "publiccert") || !ValidPerformancePolicyID(a.DispatchID, "dispatch") || len(a.Options) < 1 || len(a.Options) > 32 {
		return out, ErrActorPrivateUnavailable
	}
	for _, h := range []string{a.ReleaseHash, a.RoleConsentHash, a.ContextHash, a.ManifestHash, a.DisclosurePolicyHash, a.PrivateReadConsentHash, a.PrivatePlanningConsentHash} {
		if !validCapabilityProcurementHash(h) {
			return out, ErrActorPrivateRejected
		}
	}
	selection, e := DecodeActorPrivateSelection(raw, a.Options)
	if e != nil {
		return out, e
	}
	disclosed := map[string]bool{}
	for _, id := range a.DisclosedOptionIDs {
		if disclosed[id] {
			return out, ErrActorPrivateRejected
		}
		disclosed[id] = true
	}
	options := map[string]ActorPrivateOption{}
	for _, o := range a.Options {
		if !ValidPerformancePolicyID(o.ActionID, "action") || o.TargetID != "" {
			return out, ErrActorPrivateRejected
		}
		options[o.OptionID] = o
	}
	out = ActorPublicCertificate{"1", certificateID, a.ActorCharacterID, a.SceneID, a.WorldRevision, "PUBLIC", []ActorPublicInstruction{}}
	for _, id := range selection.OptionIDs {
		if !disclosed[id] {
			return ActorPublicCertificate{}, ErrActorPrivateRejected
		}
		o := options[id]
		out.Instructions = append(out.Instructions, ActorPublicInstruction{o.ActionID, o.TargetID, o.PublicInstruction})
	}
	return out, nil
}
