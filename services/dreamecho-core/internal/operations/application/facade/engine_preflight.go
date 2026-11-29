package facade

import (
	"context"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

// preflightPresentation runs under the existing authority/branch/turn and
// governance locks, before storing the candidate or making PREPARED immutable.
// It performs no world/ledger/presentation write and grants no commit permit.
// Commit independently revalidates all inputs and compiles its actual artifact.
func (s *Service) preflightPresentation(ctx context.Context, v Scope, entry EntryAdmission, b CandidateBinding, raw []byte, manifest memory.SourceManifest, locale, receiptID, eventID string) error {
	if s.config.CandidateDecoder == nil || s.config.PresentationCompiler == nil {
		return ErrInvalid
	}
	proposal, err := s.config.CandidateDecoder.DecodeCandidate(raw, b)
	if err != nil {
		return err
	}
	control, err := s.config.Interaction.Inspect(ctx, interactionScope(v), b.Identity)
	if err != nil {
		return err
	}
	input, err := s.config.Memory.ReadSourceBody(ctx, memoryScope(v), control.Accepted.InputSourceID)
	if err != nil {
		return err
	}
	intent, err := decodeIntent([]byte(input.Text))
	if err != nil {
		return err
	}
	approved, err := s.config.World.ValidateAction(ctx, worldScope(v), intent, proposal)
	if err != nil {
		return err
	}
	command := PresentationCommand{Scope: v, Identity: b.Identity, ReceiptID: receiptID, EventID: eventID, Locale: locale, CandidateJSON: raw, ApprovedWorld: approved.State(), Manifest: manifest}
	if err = s.bindPresentationEntry(ctx, v, entry, &command); err != nil {
		return err
	}
	artifact, err := s.config.PresentationCompiler.CompilePresentation(command)
	if err != nil {
		return err
	}
	if artifact.SourceID != engineID("source", b.Identity.TurnID, "commit") || artifact.BodyHash != hash(artifact.JSON) || s.config.PresentationCompiler.ValidatePresentation(artifact.JSON) != nil || !verifyPresentationArtifact(command, artifact) {
		return ErrInconsistent
	}
	return nil
}
