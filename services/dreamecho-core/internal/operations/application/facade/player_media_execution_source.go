package facade

import (
	"context"
	"encoding/json"
	"time"

	identity "dreamecho.local/core/internal/identity/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type PlayerMediaCommittedSource struct {
	Coordinator *Service
	Validator   CanonicalValidator
}

var _ PlayerMediaSourceAuthority = (*PlayerMediaCommittedSource)(nil)

func (s *PlayerMediaCommittedSource) LockGeneration(ctx context.Context, v Scope) error {
	if s == nil || s.Coordinator == nil || s.Coordinator.config.Memory == nil {
		return ErrPlayerMediaUnavailable
	}
	_, e := s.Coordinator.config.Memory.LockGovernance(ctx, memoryScope(v))
	return e
}

func (s *PlayerMediaCommittedSource) Locate(ctx context.Context, sub identity.Subject, run string) (Scope, error) {
	if s == nil || s.Coordinator == nil {
		return Scope{}, ErrPlayerMediaUnavailable
	}
	l, e := s.Coordinator.Locate(ctx, ownerScope(sub), run)
	if e != nil {
		return Scope{}, e
	}
	return l.Scope, nil
}
func (s *PlayerMediaCommittedSource) CheckWriter(ctx context.Context, v Scope, lock bool) (uint64, string, error) {
	if s == nil || s.Coordinator == nil {
		return 0, "", ErrPlayerMediaUnavailable
	}
	a, e := s.Coordinator.authority(ctx, v, lock)
	return a.Generation, a.EvidenceHash, e
}
func (s *PlayerMediaCommittedSource) Current(ctx context.Context, v Scope, q PlayerMediaSelector) (PlayerMediaSource, error) {
	var out PlayerMediaSource
	if s == nil || s.Coordinator == nil || s.Validator == nil || !mediaSelectionValid(q) {
		return out, ErrPlayerMediaUnavailable
	}
	c := s.Coordinator
	cfx := c.config
	if _, e := c.authority(ctx, v, false); e != nil {
		return out, e
	}
	entry, e := c.admitEntry(ctx, v)
	if e != nil {
		return out, e
	}
	if _, e = cfx.Memory.LockGovernanceMetadata(ctx, memoryScope(v)); e != nil {
		return out, e
	}
	location, e := cfx.Store.Locate(ctx, v, q.SourceRunID)
	if e != nil || location.Scope != v {
		return out, ErrPlayerMediaInvalid
	}
	state, e := cfx.Interaction.Inspect(ctx, interactionScope(v), Identity(location.Identity))
	if e != nil {
		return out, e
	}
	if state.BusinessOutcome != "COMMITTED" || state.Receipt == nil || state.Prepared == nil {
		return out, ErrPlayerMediaUnavailable
	}
	terminal, ok := cfx.Store.(ports.TerminalStore)
	if !ok {
		return out, ErrPlayerMediaUnavailable
	}
	meta, e := terminal.TerminalMetadata(ctx, v, location.Identity)
	if e != nil {
		return out, e
	}
	if meta.Kind != "COMMITTED" || meta.PlanID != q.PlanID || meta.ReceiptID != state.Receipt.ReceiptID || meta.SourceManifestHash != state.Prepared.SourceManifestHash {
		return out, ErrPlayerMediaConflict
	}
	original, e := cfx.Memory.ReadManifest(ctx, memoryScope(v), state.Prepared.SourceManifestID)
	if e != nil {
		return out, e
	}
	if original.TurnID != location.Identity.TurnID || original.RunID != q.SourceRunID || original.Manifest.ManifestHash != meta.SourceManifestHash {
		return out, ErrInconsistent
	}
	body, e := cfx.Memory.ReadSourceBody(ctx, memoryScope(v), meta.ResultSourceID)
	if e != nil {
		return out, e
	}
	if body.Kind != "delivery" || body.Ref.ContentHash != q.DeliveryHash || s.Validator.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
		return out, ErrPlayerMediaConflict
	}
	var plan struct {
		PlanID, RunID, TurnID, Locale string
		SourceManifest                memory.SourceManifest
		Audience                      json.RawMessage
		OrderedCues                   []struct{ CueID, Type, SpeakerCharacterID, ApprovedText string }
	}
	if json.Unmarshal([]byte(body.Text), &plan) != nil || plan.PlanID != q.PlanID || plan.RunID != q.SourceRunID || plan.TurnID != location.Identity.TurnID || jsonHash(plan.SourceManifest) != jsonHash(original.Manifest) {
		return out, ErrInconsistent
	}
	text := ""
	found := 0
	for _, cue := range plan.OrderedCues {
		if cue.Type == "dialogue" && cue.CueID == q.DialogueCueID && cue.SpeakerCharacterID == q.SpeakerCharacterID {
			text = cue.ApprovedText
			found++
		}
	}
	if found != 1 || len(text) < 1 || len(text) > 32768 {
		return out, ErrPlayerMediaInvalid
	}
	now := cfx.Now().UTC()
	until := now.Add(120 * time.Second)
	if entry.proof != nil && entry.proof.binding.Kind == "private_playtest" {
		until = mediaLeaseLimit(now, until, entry.proof.authorizationExpiresAt, entry.proof.grant.Metadata.ExpiresAt)
	}
	if e = c.tailEntry(ctx, v, entry); e != nil {
		return out, e
	}
	out = domain.PlayerMediaSource{Scope: v, Selector: q, TurnID: location.Identity.TurnID, ManifestID: state.Prepared.SourceManifestID, DeliverySourceID: body.Ref.SourceID, DeliverySourceRevision: body.Ref.SourceRevision, DeliverySource: mustPolicyJSON(body.Ref), SourceManifest: mustPolicyJSON(original.Manifest), Audience: plan.Audience, TextHash: domain.PerformancePolicyRawHash([]byte(text)), Locale: plan.Locale, Text: text, ValidUntil: until}
	out.SourceManifest, e = canonical(out.SourceManifest)
	if e != nil {
		return PlayerMediaSource{}, e
	}
	out.DeliverySource, e = canonical(out.DeliverySource)
	if e != nil {
		return PlayerMediaSource{}, e
	}
	out.InputJSON, e = mediaInputJSON(out)
	if e != nil || len(out.InputJSON) > domain.MaxPlayerMediaInputBytes {
		return PlayerMediaSource{}, ErrPlayerMediaInvalid
	}
	out.InputHash = domain.PerformancePolicyRawHash(out.InputJSON)
	return out, nil
}
