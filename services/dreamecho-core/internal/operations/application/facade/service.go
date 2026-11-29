package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

func (s *Service) ready() bool {
	return s != nil && s.config.UnitOfWork != nil && s.config.Store != nil && s.config.World != nil && s.config.Commerce != nil && s.config.Interaction != nil && s.config.Memory != nil
}
func worldScope(v Scope) world.Scope             { return world.Scope(v) }
func memoryScope(v Scope) memory.Scope           { return memory.Scope(v) }
func interactionScope(v Scope) interaction.Scope { return interaction.Scope(v) }
func commerceScope(v Scope) commerce.Scope       { return commerce.Scope(v) }
func ownIdentity(i Identity) domain.Identity     { return domain.Identity(i) }
func (s *Service) authority(ctx context.Context, v Scope, lock bool) (domain.AuthorityEvidence, error) {
	if s.config.Authority == nil {
		return domain.AuthorityEvidence{}, ErrAuthority
	}
	a, e := s.config.Store.Authority(ctx, v, lock)
	if e != nil {
		return domain.AuthorityEvidence{}, e
	}
	if !a.Ready || !a.ProofExpiresAt.After(s.config.Now()) || a.Attachment.InRecovery {
		return domain.AuthorityEvidence{}, ErrAuthority
	}
	p, e := s.config.Authority.Verify(ctx, v, a)
	if e != nil {
		return p, e
	}
	if p.Generation != a.Generation || !p.HistoryVerified || p.EvidenceHash == "" {
		return p, ErrAuthority
	}
	return p, nil
}

// Accept is TxA. Every write below participates in the caller-independent shared
// unit of work; no model, payment or network call is permitted in this phase.
func (s *Service) Accept(ctx context.Context, v Scope, c AcceptCommand) (AcceptResult, error) {
	out := AcceptResult{Knowledge: KnownNotCommitted}
	if !s.ready() || s.config.PricePolicy == nil {
		return out, ErrPricePolicy
	}
	intentJSON, e := canonical(c.IntentJSON)
	if e != nil {
		return out, e
	}
	intent, e := decodeIntent(intentJSON)
	if e != nil {
		return out, e
	}
	acceptance, e := validateRequest(c)
	if e != nil {
		return out, e
	}
	actorPlanHash, e := actorPrivateTurnPlanHash(c)
	if e != nil {
		return out, e
	}
	fingerprint, e := RequestFingerprint(v, c)
	if e != nil || fingerprint != c.Identity.InputFingerprint || c.Fence == 0 || c.JobID == "" || c.AcceptedEventID == "" {
		return out, ErrInvalid
	}
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		a, e := s.authority(tx, v, true)
		if e != nil {
			return e
		}
		original, e := s.config.Interaction.FindOriginal(tx, interactionScope(v), c.IdempotencyKey, fingerprint)
		if e != nil {
			return e
		}
		if original != nil {
			out.Accepted = *original
			return nil
		}
		var retail *playerRetailPrepared
		if acceptance.Kind == "performance_quote" {
			retail, e = c.playerRetail.prepare(tx, v, c, acceptance, a.Generation)
			if e != nil {
				original, lookupErr := s.config.Interaction.FindOriginal(tx, interactionScope(v), c.IdempotencyKey, fingerprint)
				if lookupErr != nil {
					return lookupErr
				}
				if original != nil {
					out.Accepted = *original
					return nil
				}
				return e
			}
		}
		entry, e := s.admitEntry(tx, v)
		if e != nil {
			// A peer may have committed the exact original while admission waited.
			// Its immutable metadata does not require a new active grant.
			original, lookupErr := s.config.Interaction.FindOriginal(tx, interactionScope(v), c.IdempotencyKey, fingerprint)
			if lookupErr != nil {
				return lookupErr
			}
			if original != nil {
				out.Accepted = *original
				return nil
			}
			return e
		}
		if _, e = s.config.Memory.LockGovernance(tx, memoryScope(v)); e != nil {
			return e
		}
		branch, e := s.config.World.LockBranch(tx, worldScope(v))
		if e != nil {
			return e
		}
		original, e = s.config.Interaction.FindOriginal(tx, interactionScope(v), c.IdempotencyKey, fingerprint)
		if e != nil {
			return e
		}
		if original != nil {
			out.Accepted = *original
			return nil
		}
		if branch.Revision != c.ExpectedRevision || branch.ActiveTurnID != "" {
			return ErrConflict
		}
		if e = s.checkEntryTurnBudget(tx, v, entry); e != nil {
			return e
		}
		if s.config.EntryGate != nil && entry.proof != nil && entry.proof.binding.Kind == "private_playtest" && c.Locale != entry.proof.grant.Metadata.Version.ContentRevision.Locale {
			return playtestUnsupported("locale")
		}
		policy, e := turnPrivateChoicePolicy(c)
		if e != nil {
			return e
		}
		if e = s.preflightPrivateChoice(tx, v, entry, policy, intent); e != nil {
			return e
		}
		approvedPolicy, e := turnApprovedExperimentPolicy(c)
		if e != nil {
			return e
		}
		if e = s.preflightApprovedExperiment(entry, approvedPolicy, intent); e != nil {
			return e
		}
		var price ServerPrice
		var quotes []string
		retailID := ""
		if retail != nil {
			price.Units = retail.units
			price.Currency = "CREDIT"
			retailID = acceptance.RetailQuoteID
		} else {
			price, e = s.config.PricePolicy.Price(tx, v, intent, quoteAction(v, c))
			if e != nil {
				return fmt.Errorf("resolve frozen turn price: %w", e)
			}
			if price.Free {
				if price.Units != 0 || c.QuoteID != "" || acceptance.Kind != "server_free_rule" || price.Version != acceptance.RuleVersion {
					return ErrPricePolicy
				}
			} else {
				if c.QuoteID == "" {
					return ErrPricePolicy
				}
				quote, e := s.config.Commerce.ValidateQuote(tx, commerceScope(v), c.QuoteID, price.Binding, price.Currency, price.Version, s.config.Now())
				if e != nil {
					return fmt.Errorf("validate accepted quote: %w", e)
				}
				if quote.Units != price.Units || quote.AcceptedTurnID != "" || quote.AcceptedRunID != "" {
					return ErrPricePolicy
				}
				quotes = []string{c.QuoteID}
			}
		}
		// The immediate admission FK requires its governed source to exist first.
		if _, e = s.config.Memory.CreateInputSource(tx, memoryScope(v), memory.InputSource{SourceID: c.InputSourceID, Kind: "message", BodyHash: hash(intentJSON), Text: string(intentJSON), OriginTurnID: c.Identity.TurnID, OriginRunID: c.Identity.RunID}); e != nil {
			return e
		}
		out.Accepted, e = s.config.Interaction.Accept(tx, interactionScope(v), interaction.Admission{Identity: c.Identity, OperationID: c.OperationID, ClientMessageID: c.ClientMessageID, IdempotencyKey: c.IdempotencyKey, ExpectedRevision: c.ExpectedRevision, AcceptedRevision: branch.Revision, QuoteID: c.QuoteID, RetailQuoteID: retailID, ReservedUnits: uint64(price.Units), InputSourceID: c.InputSourceID, Locale: c.Locale, AuthorityGeneration: a.Generation, Fence: c.Fence})
		if e != nil {
			return e
		}
		if retail != nil {
			if _, e = c.playerRetail.reserve(tx, retail, v, c); e != nil {
				return e
			}
			if actorPlanHash != "" {
				if e = s.BindAcceptedActorPrivateCastQuote(tx, v, c.Identity, acceptance.RetailQuoteID, actorPlanHash); e != nil {
					return e
				}
			}
		} else {
			reservation, e := s.config.Commerce.Reserve(tx, commerceScope(v), c.Identity.TurnID, c.Identity.RunID, quotes, price.Units)
			if e != nil {
				return fmt.Errorf("reserve accepted turn credits: %w", e)
			}
			if reservation.Reserved != price.Units {
				return ErrInconsistent
			}
		}
		if e = s.config.World.SetActiveTurn(tx, worldScope(v), branch.Revision, "", c.Identity.TurnID); e != nil {
			return e
		}
		if e = s.config.Store.RegisterAccepted(tx, domain.AcceptedWork{Location: domain.Location{Scope: v, Identity: ownIdentity(c.Identity), OperationID: c.OperationID, SessionEpoch: c.SessionEpoch}, JobID: c.JobID, OutboxEventID: c.AcceptedEventID, Fence: c.Fence}); e != nil {
			return e
		}
		if e = s.recordAcceptedInteractionEvidence(tx, v, c.Identity, intent); e != nil {
			return e
		}
		if s.config.WorkerServiceLogin != "" {
			workerStore, ok := s.config.Store.(ports.WorkerStore)
			if !ok || c.AuthorizationVersion == 0 || c.AuthorizationVersion > 9007199254740991 {
				return ErrInvalid
			}
			if e = workerStore.AssignJob(tx, v, ownIdentity(c.Identity), c.JobID, s.config.WorkerServiceLogin, c.AuthorizationVersion); e != nil {
				return e
			}
		}
		return s.tailEntry(tx, v, entry)
	})
	out.Knowledge = k
	if k == KnownNotCommitted && e != nil {
		out.Accepted = interaction.Accepted{}
	}
	return out, e
}
func (s *Service) lockPhase(ctx context.Context, v Scope, i Identity) (domain.AuthorityEvidence, world.BranchSnapshot, interaction.ControlSnapshot, error) {
	a, e := s.authority(ctx, v, true)
	if e != nil {
		return a, world.BranchSnapshot{}, interaction.ControlSnapshot{}, e
	}
	if _, e = s.config.Memory.LockGovernanceMetadata(ctx, memoryScope(v)); e != nil {
		return a, world.BranchSnapshot{}, interaction.ControlSnapshot{}, e
	}
	b, e := s.config.World.LockBranch(ctx, worldScope(v))
	if e != nil {
		return a, b, interaction.ControlSnapshot{}, e
	}
	t, e := s.config.Interaction.LockTurn(ctx, interactionScope(v), i)
	if e == nil && s.worker != nil {
		e = s.worker.authorizePhase(ctx, v, i, t, "execution")
	}
	return a, b, t, e
}
func terminal(v interaction.ControlSnapshot) bool {
	return v.BusinessOutcome == "COMMITTED" || v.BusinessOutcome == "ABORTED"
}
func verifyTerminal(v interaction.ControlSnapshot) error {
	if v.BusinessOutcome == "COMMITTED" && (v.Receipt == nil || v.AbortReceipt != nil) {
		return ErrInconsistent
	}
	if v.BusinessOutcome == "ABORTED" && (v.AbortReceipt == nil || v.Receipt != nil) {
		return ErrInconsistent
	}
	return nil
}
func (s *Service) candidate(ctx context.Context, v Scope, sourceID, bodyHash, proposalDigest string, binding CandidateBinding) (world.Proposal, error) {
	if s.config.CandidateDecoder == nil {
		return world.Proposal{}, ErrInvalid
	}
	b, e := s.config.Memory.ReadSourceBody(ctx, memoryScope(v), sourceID)
	if e != nil {
		return world.Proposal{}, e
	}
	if b.Ref.ContentHash != bodyHash || hash([]byte(b.Text)) != bodyHash {
		return world.Proposal{}, ErrInconsistent
	}
	digest, e := proposalSelfDigest([]byte(b.Text))
	if e != nil || digest != proposalDigest {
		return world.Proposal{}, ErrInconsistent
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(b.Text), &envelope) != nil {
		return world.Proposal{}, ErrInvalid
	}
	if value, exists := envelope["proposalDigest"]; exists {
		var declared string
		if json.Unmarshal(value, &declared) != nil || declared != proposalDigest {
			return world.Proposal{}, ErrInconsistent
		}
	}
	return s.config.CandidateDecoder.DecodeCandidate([]byte(b.Text), binding)
}
func binding(p interaction.PreparedCandidate, contextHash string) CandidateBinding {
	return CandidateBinding{Identity: p.Identity, CandidateID: p.CandidateRef, CommitAttemptID: p.CommitAttemptID, ContextReceiptID: p.ContextReceiptID, ContextHash: contextHash, SourceManifestHash: p.SourceManifestHash, ExpectedRevision: p.ExpectedRevision, Fence: p.Fence, AuthorityGeneration: p.AuthorityGeneration, PlanRevision: p.PlanRevision}
}
func (s *Service) Prepare(ctx context.Context, v Scope, c PrepareCommand) (PhaseResult, error) {
	out := PhaseResult{Knowledge: KnownNotCommitted}
	if !s.ready() {
		return out, ErrInvalid
	}
	observedTerminal := false
	created := false
	var before interaction.ControlSnapshot
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) (phaseErr error) {
		entry, closed, e := s.phaseEntry(tx, v, c.Identity)
		if e != nil {
			return e
		}
		if closed != nil {
			out.Snapshot = *closed
			before = *closed
			observedTerminal = true
			return verifyTerminal(*closed)
		}
		defer func() {
			if phaseErr == nil && !observedTerminal {
				phaseErr = s.tailEntry(tx, v, entry)
			}
		}()
		a, b, t, e := s.lockPhase(tx, v, c.Identity)
		if e != nil {
			return e
		}
		out.Snapshot = t
		before = t
		if terminal(t) {
			observedTerminal = true
			return verifyTerminal(t)
		}
		if _, e = s.config.Memory.LockGovernance(tx, memoryScope(v)); e != nil {
			return e
		}
		if a.Generation != c.AuthorityGeneration || t.AuthorityGeneration != a.Generation || t.Fence != c.Fence || b.ActiveTurnID != c.Identity.TurnID || b.Revision != c.ExpectedRevision || t.Accepted.AcceptedRevision != c.ExpectedRevision {
			return ErrConflict
		}
		foundInput := false
		for _, r := range c.Sources {
			if r.SourceID == t.Accepted.InputSourceID {
				foundInput = true
			}
		}
		if !foundInput {
			return ErrInconsistent
		}
		lineage, e := s.readLineage(tx, v, c.Identity, t)
		if e != nil {
			return e
		}
		if lineage != nil && (lineage.CandidateSourceID != c.CandidateSourceID || lineage.ContextBindingHash != c.ContextHash || !sameLineageSources(lineage.Sources, c.Sources)) {
			return ErrInconsistent
		}
		p := interaction.PreparedCandidate{Identity: c.Identity, CommitAttemptID: c.CommitAttemptID, ProposalDigest: c.ProposalDigest, CandidateRef: c.CandidateID, CandidateContentHash: c.CandidateContentHash, SourceManifestID: c.ManifestID, ContextReceiptID: c.ContextReceiptID, PlanRevision: 1, ExpectedRevision: c.ExpectedRevision, Fence: c.Fence, AuthorityGeneration: c.AuthorityGeneration}
		if t.Prepared != nil {
			m, e := s.config.Memory.ReadManifest(tx, memoryScope(v), c.ManifestID)
			if e != nil {
				return e
			}
			p.SourceManifestHash = m.Manifest.ManifestHash
			if _, e = s.candidate(tx, v, c.CandidateSourceID, c.CandidateContentHash, c.ProposalDigest, binding(p, m.ContextHash)); e != nil {
				return e
			}
			mapping, e := s.config.Store.PreparedSource(tx, v, ownIdentity(c.Identity), c.CommitAttemptID)
			if e != nil {
				return e
			}
			if *t.Prepared != p || mapping.SourceID != c.CandidateSourceID || mapping.CandidateID != c.CandidateID || m.ContextHash != c.ContextHash {
				return interaction.ErrPreparedImmutable
			}
			return nil
		}
		m, e := s.config.Memory.SealManifest(tx, memoryScope(v), memory.ManifestCommand{ManifestID: c.ManifestID, TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, ContextHash: c.ContextHash, Sources: c.Sources, GovernanceRevision: c.ManifestGovernanceRevision})
		if e != nil {
			return e
		}
		p.SourceManifestHash = m.ManifestHash
		if _, e = s.candidate(tx, v, c.CandidateSourceID, c.CandidateContentHash, c.ProposalDigest, binding(p, c.ContextHash)); e != nil {
			return e
		}
		out.Snapshot, e = s.config.Interaction.Prepare(tx, interactionScope(v), p)
		if e != nil {
			return e
		}
		if e = s.config.Store.RegisterPreparedSource(tx, v, domain.PreparedSource{Identity: ownIdentity(c.Identity), AttemptID: c.CommitAttemptID, CandidateID: c.CandidateID, SourceID: c.CandidateSourceID}); e != nil {
			return e
		}
		created = true
		return nil
	})
	out.Knowledge = k
	if k != Committed {
		if observedTerminal {
			out.Snapshot = interaction.ControlSnapshot{}
		} else {
			out.Snapshot = before
		}
	}
	if observedTerminal && k == Committed && e == nil {
		out.Knowledge = Committed
	}
	if created && k == Committed && e == nil {
		out.Permit = &CommitPermit{token: &commitToken{owner: s, identity: c.Identity, attempt: c.CommitAttemptID}}
	}
	return out, e
}
func (s *Service) Commit(ctx context.Context, v Scope, c CommitCommand) (PhaseResult, error) {
	out := PhaseResult{Knowledge: KnownNotCommitted}
	if !s.ready() {
		return out, ErrInvalid
	}
	permit := c.Permit
	if permit == nil || permit.token == nil || permit.token.owner != s || permit.token.identity != c.Identity || permit.token.attempt != c.CommitAttemptID || !permit.token.consumed.CompareAndSwap(false, true) {
		inspection, e := s.InspectOriginalCommit(ctx, v, c.Identity)
		out.Knowledge = inspection.Knowledge
		out.Snapshot = inspection.Snapshot
		if e != nil {
			return out, e
		}
		if terminal(out.Snapshot) {
			return out, nil
		}
		return out, ErrReconciliationRequired
	}
	observedTerminal := false
	var before interaction.ControlSnapshot
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) (phaseErr error) {
		entry, closed, e := s.phaseEntry(tx, v, c.Identity)
		if e != nil {
			return e
		}
		if closed != nil {
			out.Snapshot = *closed
			before = *closed
			observedTerminal = true
			return verifyTerminal(*closed)
		}
		defer func() {
			if phaseErr == nil && !observedTerminal {
				phaseErr = s.tailEntry(tx, v, entry)
			}
		}()
		a, b, t, e := s.lockPhase(tx, v, c.Identity)
		if e != nil {
			return e
		}
		out.Snapshot = t
		before = t
		// Terminal original receipts always win before branch/fence conditions.
		if terminal(t) {
			observedTerminal = true
			return verifyTerminal(t)
		}
		if _, e = s.config.Memory.LockGovernance(tx, memoryScope(v)); e != nil {
			return e
		}
		p := t.Prepared
		if p == nil || p.CommitAttemptID != c.CommitAttemptID || p.AuthorityGeneration != a.Generation || t.AuthorityGeneration != a.Generation || p.Fence != t.Fence || b.ActiveTurnID != c.Identity.TurnID || b.Revision != p.ExpectedRevision {
			return ErrConflict
		}
		manifest, e := s.config.Memory.ReadManifest(tx, memoryScope(v), p.SourceManifestID)
		if e != nil {
			return e
		}
		if manifest.TurnID != c.Identity.TurnID || manifest.RunID != c.Identity.RunID || manifest.Manifest.ManifestHash != p.SourceManifestHash {
			return ErrInconsistent
		}
		mapping, e := s.config.Store.PreparedSource(tx, v, ownIdentity(c.Identity), p.CommitAttemptID)
		if e != nil {
			return e
		}
		if mapping.CandidateID != p.CandidateRef {
			return ErrInconsistent
		}
		lineage, e := s.readLineage(tx, v, c.Identity, t)
		if e != nil {
			return e
		}
		if lineage != nil && (lineage.CandidateSourceID != mapping.SourceID || lineage.ContextBindingHash != manifest.ContextHash || !sameLineageSources(lineage.Sources, manifest.Manifest.Sources)) {
			return ErrInconsistent
		}
		proposal, e := s.candidate(tx, v, mapping.SourceID, p.CandidateContentHash, p.ProposalDigest, binding(*p, manifest.ContextHash))
		if e != nil {
			return e
		}
		input, e := s.config.Memory.ReadSourceBody(tx, memoryScope(v), t.Accepted.InputSourceID)
		if e != nil {
			return e
		}
		intent, e := decodeIntent([]byte(input.Text))
		if e != nil {
			return e
		}
		approved, e := s.config.World.ValidateAction(tx, worldScope(v), intent, proposal)
		if e != nil {
			return e
		}
		if s.config.PresentationCompiler == nil {
			return ErrInvalid
		}
		candidateBody, e := s.config.Memory.ReadSourceBody(tx, memoryScope(v), mapping.SourceID)
		if e != nil {
			return e
		}
		presentationCommand := PresentationCommand{Scope: v, Identity: c.Identity, ReceiptID: c.ReceiptID, EventID: c.WorldEventID, Locale: t.Accepted.Locale, CandidateJSON: []byte(candidateBody.Text), ApprovedWorld: approved.State(), Manifest: manifest.Manifest}
		if e = s.bindPresentationEntry(tx, v, entry, &presentationCommand); e != nil {
			return e
		}
		presentation, e := s.config.PresentationCompiler.CompilePresentation(presentationCommand)
		if e != nil {
			return e
		}
		if presentation.SourceID == mapping.SourceID || presentation.BodyHash != hash(presentation.JSON) || s.config.PresentationCompiler.ValidatePresentation(presentation.JSON) != nil || !verifyPresentationArtifact(presentationCommand, presentation) {
			return ErrInconsistent
		}
		if s.config.PresentationMediaBinder != nil {
			mediaJSON, mediaErr := s.config.PresentationMediaBinder(tx, v, presentation.JSON)
			if mediaErr != nil {
				return mediaErr
			}
			if s.config.PresentationCompiler.ValidatePresentation(mediaJSON) != nil {
				return ErrInvalid
			}
			presentation.JSON, presentation.BodyHash = mediaJSON, hash(mediaJSON)
		}
		if lineage != nil && lineage.DeliverySourceID != presentation.SourceID {
			return ErrInconsistent
		}
		deliveryRef, e := s.config.Memory.CreateInputSource(tx, memoryScope(v), memory.InputSource{SourceID: presentation.SourceID, Kind: "delivery", BodyHash: presentation.BodyHash, Text: string(presentation.JSON), OriginTurnID: c.Identity.TurnID, OriginRunID: c.Identity.RunID})
		if e != nil {
			return e
		}
		parents := map[string]bool{mapping.SourceID: true}
		for _, source := range manifest.Manifest.Sources {
			parents[source.SourceID] = true
		}
		orderedParents := make([]string, 0, len(parents))
		for parent := range parents {
			orderedParents = append(orderedParents, parent)
		}
		sort.Strings(orderedParents)
		for _, parent := range orderedParents {
			if e = s.config.Memory.AddDependency(tx, memoryScope(v), parent, presentation.SourceID); e != nil {
				return e
			}
		}
		worldResult, e := s.config.World.CommitApproved(tx, worldScope(v), world.CommitCommand{ExpectedRevision: p.ExpectedRevision, TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, EventID: c.WorldEventID, Approved: approved})
		if e != nil {
			return e
		}
		var experiences []memory.CommittedExperienceCertificate
		if s.config.CommittedExperienceCaptureEnabled {
			experiences, e = s.captureCommittedExperiences(tx, v, c, p.ExpectedRevision, approved, input.Ref, deliveryRef)
			if e != nil {
				return fmt.Errorf("capture committed experiences: %w", e)
			}
		}
		recentResults, e := s.admitCommittedRecentExperiences(tx, v, entry, experiences)
		if e != nil {
			return fmt.Errorf("admit committed recent experiences: %w", e)
		}
		st, e := s.config.Commerce.Settle(tx, commerceScope(v), c.Identity.TurnID, c.Identity.RunID, commerce.CreditUnits(t.ReservedUnits))
		if e != nil {
			return e
		}
		if uint64(st.Captured) != t.ReservedUnits {
			return ErrInconsistent
		}
		closure, e := s.config.Interaction.Commit(tx, interactionScope(v), interaction.CommitProof{Identity: c.Identity, Prepared: *p, ReceiptID: c.ReceiptID, SettlementID: st.ID, ResultSourceID: presentation.SourceID, AuthorityGeneration: a.Generation, WorldRevisionAfter: worldResult.AfterRevision, CapturedUnits: uint64(st.Captured), ReservationVerified: true, WorldVerified: true, SettlementVerified: true})
		if e != nil {
			return e
		}
		out.Snapshot = closure.Snapshot
		if e = s.config.Memory.RegisterCommittedSources(tx, memoryScope(v), c.Identity.TurnID, c.Identity.RunID, []string{t.Accepted.InputSourceID, mapping.SourceID, presentation.SourceID}); e != nil {
			return e
		}
		var queuedExperiences []memory.CommittedExperienceCertificate
		if s.committedExperienceEntrySupported(v, entry) {
			queuedExperiences = experiences
		}
		if e = s.config.Memory.CommitPrivatePersonas(tx, memoryScope(v), memory.PrivatePersonaBinding{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, PublicCandidateSourceID: mapping.SourceID, Fence: p.Fence, AuthorityGeneration: p.AuthorityGeneration, PlanRevision: p.PlanRevision}); e != nil {
			return fmt.Errorf("commit private persona sources: %w", e)
		}
		if e = s.enqueueCommittedMemory(tx, v, c.Identity, mapping.SourceID, presentation.SourceID, c.WorldEventID, PresentationSceneID(approved.State()), binding(*p, manifest.ContextHash), queuedExperiences); e != nil {
			return fmt.Errorf("enqueue committed memory: %w", e)
		}
		terminalStore, ok := s.config.Store.(ports.TerminalStore)
		if !ok {
			return ErrInvalid
		}
		at, e := s.config.Interaction.TerminalTime(tx, interactionScope(v), c.Identity)
		if e != nil {
			return e
		}
		if e = terminalStore.RegisterTerminal(tx, v, domain.TerminalMetadata{Identity: ownIdentity(c.Identity), Kind: "COMMITTED", ReceiptID: c.ReceiptID, PlanID: strings.Replace(c.ReceiptID, "de_receipt_", "de_plan_", 1), DeliveryID: strings.Replace(c.ReceiptID, "de_receipt_", "de_delivery_", 1), ResultSourceID: presentation.SourceID, EventID: c.WorldEventID, SourceManifestHash: manifest.Manifest.ManifestHash, OccurredAt: at}); e != nil {
			return e
		}
		if e = s.config.Store.AppendEvent(tx, v, ownIdentity(c.Identity), domain.Event{ID: c.OutboxEventID, Type: "dreamecho.world.event_committed.v1", SourceID: presentation.SourceID}); e != nil {
			return e
		}
		if e = s.recordCommittedInteractionEvidence(tx, v, c.Identity, binding(*p, manifest.ContextHash), intent, approved.State(), presentation.JSON, experiences, recentResults); e != nil {
			return e
		}
		if e = s.closeLineage(tx, v, c.Identity, t, "COMMITTED"); e != nil {
			return e
		}
		// CommitApproved atomically advances revision and releases this branch.
		return s.config.Store.FinishJobs(tx, v, ownIdentity(c.Identity))
	})
	out.Knowledge = k
	if k != Committed {
		if observedTerminal {
			out.Snapshot = interaction.ControlSnapshot{}
		} else {
			out.Snapshot = before
		}
	}
	if observedTerminal && k == Committed && e == nil {
		out.Knowledge = Committed
	}
	return out, e
}

// Abort and ResolveCommitOutcome both establish a fresh control-lock barrier.
// A missing receipt by itself never reaches this write path.
func (s *Service) Abort(ctx context.Context, v Scope, c AbortCommand) (PhaseResult, error) {
	return s.abort(ctx, v, c)
}
func (s *Service) ResolveCommitOutcome(ctx context.Context, v Scope, c AbortCommand) (PhaseResult, error) {
	return s.abort(ctx, v, c)
}
func (s *Service) abort(ctx context.Context, v Scope, c AbortCommand) (PhaseResult, error) {
	out := PhaseResult{Knowledge: KnownNotCommitted}
	if !s.ready() {
		return out, ErrInvalid
	}
	observedTerminal := false
	var before interaction.ControlSnapshot
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		a, b, t, e := s.lockPhase(tx, v, c.Identity)
		if e != nil {
			return e
		}
		if c.workerClose != nil {
			if e = c.workerClose.authorizeScope(tx, s, v, c.Identity); e != nil {
				return e
			}
		}
		out.Snapshot = t
		before = t
		if terminal(t) {
			observedTerminal = true
			return verifyTerminal(t)
		}
		// Automatic execution cleanup may not cancel a peer's prepared work.
		// Check this under the same authority/branch/turn locks as the abort,
		// rather than inspecting and later issuing an unguarded abort.
		if guard := c.AutomaticFailure; guard != nil {
			if guard.owner != s || guard.scope != v || guard.identity != c.Identity ||
				guard.fence == 0 || guard.generation == 0 || c.Reason != "FAILED" ||
				t.Fence != guard.fence || a.Generation != guard.generation ||
				t.AuthorityGeneration != guard.generation || t.Prepared != nil ||
				t.ExecutionStatus == "RECONCILING" || t.CommitStatus == "RECONCILING" {
				return ErrConflict
			}
			if guard.beforeDispatch {
				store, ok := s.config.Store.(ports.DispatchStore)
				if !ok {
					return ErrInvalid
				}
				budget, err := store.DispatchBudget(tx, v, ownIdentity(c.Identity))
				if err != nil {
					return err
				}
				if budget.NormalUsed != 0 || budget.ExtraUsed != 0 {
					return ErrConflict
				}
			}
		}
		if c.workerClose != nil {
			c.Reason, e = c.workerClose.authorize(tx, s, v, c.Identity, t)
			if e != nil {
				return e
			}
		}
		// READ COMMITTED re-read occurs after branch and exclusive turn locks.
		receipt, e := s.config.Interaction.ReadReceipt(tx, interactionScope(v), c.Identity)
		if e != nil {
			return e
		}
		if receipt != nil {
			return ErrInconsistent
		}
		if !a.HistoryVerified || a.Generation != t.AuthorityGeneration || b.ActiveTurnID != c.Identity.TurnID || b.Revision != t.Accepted.AcceptedRevision || t.CapturedUnits != 0 || t.Fence >= 9007199254740991 {
			return ErrInconsistent
		}
		res, e := s.config.Commerce.InspectReservation(tx, commerceScope(v), c.Identity.TurnID, c.Identity.RunID)
		if errors.Is(e, commerce.ErrNotFound) {
			if t.ReservedUnits != 0 || t.Accepted.QuoteID != "" {
				return ErrInconsistent
			}
		} else if e != nil {
			return e
		} else if uint64(res.Reserved) != t.ReservedUnits || res.Captured != 0 || res.Released != 0 || res.Held != res.Reserved || res.CaptureTransactionID != "" || res.SettlementID != "" {
			return ErrInconsistent
		}
		// Commerce independently rejects any actual capture/settlement and checks
		// the held reservation under the same account/reservation locks.
		release, e := s.config.Commerce.AbortRelease(tx, commerceScope(v), c.Identity.TurnID, c.Identity.RunID)
		if e != nil {
			return e
		}
		if uint64(release.Released) != t.ReservedUnits || release.Held != 0 {
			return ErrInconsistent
		}
		proof := interaction.NegativeProof{Identity: c.Identity, DecisionID: c.DecisionID, AbortDecisionID: c.AbortDecisionID, ReleaseOperationID: release.OperationID, AuthorityEvidenceHash: a.EvidenceHash, AuthorityGeneration: a.Generation, ExpectedControlVersion: t.ControlVersion, ClosedFence: t.Fence, NextFence: t.Fence + 1, OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true, NoCommitReceipt: true, NoCommittedEffects: true}
		closure, e := s.config.Interaction.Abort(tx, interactionScope(v), proof, c.Reason)
		if e != nil {
			return e
		}
		out.Snapshot = closure.Snapshot
		terminalStore, ok := s.config.Store.(ports.TerminalStore)
		if !ok {
			return ErrInvalid
		}
		at, e := s.config.Interaction.TerminalTime(tx, interactionScope(v), c.Identity)
		if e != nil {
			return e
		}
		if e = terminalStore.RegisterTerminal(tx, v, domain.TerminalMetadata{Identity: ownIdentity(c.Identity), Kind: "ABORTED", AbortDecisionID: c.AbortDecisionID, OccurredAt: at}); e != nil {
			return e
		}
		digest := jsonHash(struct {
			Identity           Identity
			Reason, DecisionID string
		}{c.Identity, c.Reason, c.DecisionID})
		effect := jsonHash(struct{ Fence, Released uint64 }{proof.NextFence, uint64(release.Released)})
		if e = s.config.Store.RecordDecision(tx, v, domain.Decision{Identity: ownIdentity(c.Identity), DecisionID: c.DecisionID, RequestDigest: digest, EvidenceHash: a.EvidenceHash, EffectDigest: effect, Generation: a.Generation, BeforeControlVersion: t.ControlVersion, AfterControlVersion: closure.Snapshot.ControlVersion, PreviousFence: t.Fence, NewFence: proof.NextFence}); e != nil {
			return e
		}
		if e = s.config.World.SetActiveTurn(tx, worldScope(v), b.Revision, c.Identity.TurnID, ""); e != nil {
			return e
		}
		if e = s.config.Store.AppendEvent(tx, v, ownIdentity(c.Identity), domain.Event{ID: c.OutboxEventID, Type: "dreamecho.interaction.turn_aborted.v1"}); e != nil {
			return e
		}
		if e = s.closeLineage(tx, v, c.Identity, t, "ABORTED"); e != nil {
			return e
		}
		if e = s.config.Store.FinishJobs(tx, v, ownIdentity(c.Identity)); e != nil {
			return e
		}
		if c.workerClose != nil {
			return c.workerClose.owner.store.MarkJobDeadLetter(tx, v, c.workerClose.match, c.workerClose.code)
		}
		return nil
	})
	out.Knowledge = k
	if k != Committed {
		if observedTerminal {
			out.Snapshot = interaction.ControlSnapshot{}
		} else {
			out.Snapshot = before
		}
	}
	if observedTerminal && k == Committed && e == nil {
		out.Knowledge = Committed
	}
	return out, e
}

// Locate uses only principal-scoped minimal metadata, then the returned object
// scope is used in a separate transaction. It grants no source-body authority.
func (s *Service) Locate(ctx context.Context, subject Scope, resourceID string) (Location, error) {
	if !s.ready() || subject.InstanceID != "" || subject.BranchID != "" {
		return Location{}, ErrInvalid
	}
	var l Location
	k, e := s.config.UnitOfWork.Within(ctx, subject, func(tx context.Context) error {
		var e error
		l, e = s.config.Store.Locate(tx, subject, resourceID)
		return e
	})
	if e == nil && k != Committed {
		return Location{}, ErrReconciliationRequired
	}
	return l, e
}
func (s *Service) InspectOriginalCommit(ctx context.Context, v Scope, i Identity) (InspectResult, error) {
	out := InspectResult{Knowledge: Reconciling}
	if !s.ready() {
		return out, ErrInvalid
	}
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, false); e != nil {
			return e
		}
		p, e := s.config.Interaction.Inspect(tx, interactionScope(v), i)
		if e != nil {
			return e
		}
		out.Snapshot = p
		if terminal(p) {
			if e = verifyTerminal(p); e != nil {
				return e
			}
			out.Knowledge = Committed
		}
		return nil
	})
	if k != Committed {
		out = InspectResult{Knowledge: Reconciling}
		if e == nil {
			e = ErrReconciliationRequired
		}
	}
	return out, e
}
func (s *Service) ReadEvents(ctx context.Context, v Scope, i Identity, nextSequence uint64) ([]Event, error) {
	if !s.ready() {
		return nil, ErrInvalid
	}
	var events []Event
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, false); e != nil {
			return e
		}
		if _, e := s.config.Interaction.Inspect(tx, interactionScope(v), i); e != nil {
			return e
		}
		var e error
		events, e = s.config.Store.Events(tx, v, ownIdentity(i), nextSequence)
		return e
	})
	if e == nil && k != Committed {
		return nil, ErrReconciliationRequired
	}
	return events, e
}

// PendingWork deliberately requires a known object scope. It is no global
// queue discovery privilege and grants no provider dispatch authorization.
func (s *Service) PendingWork(ctx context.Context, v Scope) ([]PendingWork, error) {
	if !s.ready() || v.InstanceID == "" || v.BranchID == "" {
		return nil, ErrInvalid
	}
	var jobs []PendingWork
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, false); e != nil {
			return e
		}
		var e error
		jobs, e = s.config.Store.PendingWork(tx, v)
		return e
	})
	if e == nil && k != Committed {
		return nil, ErrReconciliationRequired
	}
	return jobs, e
}

// ReadResult is a separate current-permission read. A valid commit receipt never
// causes erased/revoked source bodies to be reconstructed or made readable.
func (s *Service) ReadResult(ctx context.Context, v Scope, i Identity) (memory.SourceContent, error) {
	if !s.ready() {
		return memory.SourceContent{}, ErrInvalid
	}
	var body memory.SourceContent
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		entry, e := s.admitEntry(tx, v)
		if e != nil {
			return e
		}
		if _, e := s.authority(tx, v, false); e != nil {
			return e
		}
		state, e := s.config.Interaction.Inspect(tx, interactionScope(v), i)
		if e != nil {
			return e
		}
		if state.Receipt == nil || state.Receipt.ResultSourceID == "" {
			return ErrNotFound
		}
		if state.Prepared == nil {
			return ErrInconsistent
		}
		// A fresh certificate is insufficient: its actual source closure must
		// still match the original committed authorization, including persistent
		// grant expiry and relevant corrections that do not increment a scope
		// deletion/permission counter. Metadata receipts remain independent.
		manifest, e := s.config.Memory.ReadManifest(tx, memoryScope(v), state.Prepared.SourceManifestID)
		if e != nil {
			return e
		}
		if manifest.TurnID != i.TurnID || manifest.RunID != i.RunID || manifest.Manifest.ManifestHash != state.Prepared.SourceManifestHash {
			return ErrInconsistent
		}
		body, e = s.config.Memory.ReadSourceBody(tx, memoryScope(v), state.Receipt.ResultSourceID)
		if e != nil {
			return e
		}
		if body.Kind != "delivery" || s.config.PresentationCompiler == nil || s.config.PresentationCompiler.ValidatePresentation([]byte(body.Text)) != nil {
			body = memory.SourceContent{}
			return ErrInconsistent
		}
		return s.tailEntry(tx, v, entry)
	})
	if e == nil && k != Committed {
		return memory.SourceContent{}, ErrReconciliationRequired
	}
	return body, e
}
