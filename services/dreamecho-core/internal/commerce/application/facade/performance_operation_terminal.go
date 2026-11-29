package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"fmt"
	"time"
)

func terminalQuery(r PerformanceAdmissionRecord) PerformanceTerminalOriginalQuery {
	return PerformanceTerminalOriginalQuery{OwnerScopeHash: r.Write.Receipt.OwnerScopeHash, OperationID: r.Write.Receipt.OperationID, AdmissionContentHash: r.AdmissionHash, AdmissionRequestFingerprint: r.BindingHash}
}
func terminalKind(r PerformanceTerminalRecord) string {
	var h struct {
		Kind string `json:"kind"`
	}
	_ = json.Unmarshal(r.Terminal.Body, &h)
	return h.Kind
}

// terminalResultSchema binds visual payloads and envelopes to the admitted task,
// rather than choosing a role from the caller-provided result body.
func terminalResultSchema(task domain.PerformanceQuoteTask, base string) (string, bool) {
	switch task.Selection.Capability {
	case "ugc_image", "ugc_video", "story_image", "story_video":
		var purpose struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(task.Purpose, &purpose) != nil {
			return "", false
		}
		switch task.Selection.Capability {
		case "ugc_image", "ugc_video":
			if purpose.Kind != "account_generation" || task.Selection.ModeKey != nil {
				return "", false
			}
			return "ImageVideoAuthor" + base + "V2", true
		default:
			if purpose.Kind != "world_derivative" || task.Selection.ModeKey == nil {
				return "", false
			}
			return "ImageVideoPlayer" + base + "V2", true
		}
	default:
		return base, true
	}
}

func (s *PerformanceOperationService) terminalResultValid(task domain.PerformanceQuoteTask, base string, raw []byte, max int) bool {
	name, ok := terminalResultSchema(task, base)
	if !ok || s == nil || s.validator == nil || accountRawBudget(raw, max) != nil {
		return false
	}
	if name == base {
		return s.operationSchema(base, raw, max)
	}
	return s.validator.Validate("#/$defs/"+name, raw) == nil
}

func (s *PerformanceOperationService) buildTerminal(a PerformanceTerminalActor, p ApprovedPerformanceTerminal, current StoredPerformanceOperationState, at time.Time) (PersistPerformanceTerminal, error) {
	empty := PersistPerformanceTerminal{}
	if domain.ValidatePerformanceTerminalActor(a) != nil || a.ControlVersion >= domain.MaxPerformanceAccountCounter || current.Funding.Phase != "OPEN" || current.Control.ControlVersion != a.ControlVersion || current.Control.Fence != a.Fence || current.Control.AuthorityGeneration != a.AuthorityGeneration {
		return empty, ErrPerformanceOperationStateConflict
	}
	admission := current.Admission
	b := admission.Write.Admission.Body
	acceptedAt, e := domain.ParsePerformanceTimestamp(b.AcceptedAt)
	if e != nil || at.IsZero() || at.Before(acceptedAt) {
		return empty, ErrPerformanceOperationInvalid
	}
	if p.Admission.Write.Receipt.OperationID != "" && !operationSame(p.Admission.Write, admission.Write) {
		return empty, ErrPerformanceOperationInvalid
	}
	p.Actor = a
	p.Current = current
	p.Admission = admission
	p.OccurredAt = at.UTC().Format(time.RFC3339Nano)
	var funding PerformanceFunding
	var body any
	switch p.Kind {
	case "committed":
		if current.Control.Status != "prepared" || current.Control.PreparedResult == nil || current.Control.PreparedManifestHash == nil || current.Control.PreparedAt == nil || p.Result == nil || p.ResultWitness == nil || !operationSame(*current.Control.PreparedResult, *p.Result) || *current.Control.PreparedManifestHash != p.GenerationManifestHash {
			return empty, ErrPerformanceOperationStateConflict
		}
		preparedAt, e := domain.ParsePerformanceTimestamp(*current.Control.PreparedAt)
		if e != nil || at.Before(preparedAt) {
			return empty, ErrPerformanceOperationInvalid
		}
		if !operationSame(p.Input.Source, b.InputSource) || !contentWitnessValid(p.Input, b.OwnerScopeHash, b.OperationID, "INPUT", b.Binding.Task.InputHash, b.Binding.Task.InputCanonicalBytes) || !contentWitnessValid(*p.ResultWitness, b.OwnerScopeHash, b.OperationID, "RESULT", p.Result.ContentHash, p.Result.CanonicalBytes) || !operationSame(p.Result.Source, p.ResultWitness.Source) {
			return empty, ErrPerformanceOperationUnavailable
		}
		if !s.terminalResultValid(b.Binding.Task, "PerformanceAuthorResultPayloadV1", p.CanonicalResultJSON, 1048576) {
			return empty, fmt.Errorf("terminal payload schema: %w", ErrPerformanceOperationInvalid)
		}
		payload, e := accountCanonicalRaw(p.CanonicalResultJSON)
		if e != nil || !bytes.Equal(payload, p.CanonicalResultJSON) || uint64(len(payload)) != p.Result.CanonicalBytes || accountHashBytes(payload) != p.Result.ContentHash {
			return empty, fmt.Errorf("terminal payload identity: %w", ErrPerformanceOperationInvalid)
		}
		var resultKind struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(payload, &resultKind) != nil || resultKind.Kind != p.Result.Kind || (b.Binding.Task.Selection.Capability == "ugc_text" && p.Result.Kind != "text") || (b.Binding.Task.Selection.Capability == "ugc_tags" && p.Result.Kind != "tags") || (performanceCapabilityUsesMedia(b.Binding.Task.Selection.Capability) && p.Result.Kind != "media") {
			return empty, ErrPerformanceOperationInvalid
		}
		if p.Result.Kind == "tags" {
			var parameters struct {
				Kind             string `json:"kind"`
				MaxTags          uint64 `json:"maxTags"`
				MaxTagCharacters uint64 `json:"maxTagCharacters"`
			}
			var tags struct {
				Tags []string `json:"tags"`
			}
			if json.Unmarshal(b.Binding.Task.Parameters, &parameters) != nil || json.Unmarshal(payload, &tags) != nil || parameters.Kind != "tags" || parameters.MaxTags < 1 || parameters.MaxTags > 16 || parameters.MaxTagCharacters != 40 || uint64(len(tags.Tags)) > parameters.MaxTags {
				return empty, ErrPerformanceOperationInvalid
			}
		}
		manifest, e := PerformanceGenerationManifestHash(b.OperationID, b.InputSource, *p.Result, p.ResultWitness.DependencyManifestHash)
		if e != nil || manifest != p.GenerationManifestHash {
			return empty, ErrPerformanceOperationInvalid
		}
		evidence := domain.PerformanceCommitEvidence{PerformanceFundingEvidence: domain.PerformanceFundingEvidence{OperationID: b.OperationID, AdmissionHash: admission.AdmissionHash, ControlVersion: a.ControlVersion + 1, Fence: a.Fence, AuthorityGeneration: a.AuthorityGeneration, EvidenceHash: manifest}, Result: *p.Result}
		funding, e = domain.CommitPerformanceFunding(current.Funding, evidence)
		if e != nil {
			return empty, e
		}
		fs, e := operationFundingAt(funding, b.Quote.Terms.Quota.FreeBasisVersion, acceptedAt)
		if e != nil {
			return empty, e
		}
		if p.SettlementID == "" {
			p.SettlementID = s.options.NewID("settlement")
		}
		body = PerformanceCommittedTerminalBody{Kind: "committed", OperationID: b.OperationID, OwnerScopeHash: b.OwnerScopeHash, AdmissionContentHash: admission.AdmissionHash, AdmissionRequestFingerprint: admission.BindingHash, CommitKey: admission.Approved.Control.CommitKey, ControlVersion: a.ControlVersion + 1, Fence: a.Fence, AuthorityGeneration: a.AuthorityGeneration, GenerationManifestHash: manifest, SettlementID: p.SettlementID, Result: *p.Result, Funding: fs, OccurredAt: p.OccurredAt}
	case "aborted":
		if p.Negative == nil || p.Negative.OperationID != b.OperationID || p.Negative.AdmissionHash != admission.AdmissionHash || p.Negative.ControlVersion != a.ControlVersion+1 || p.Negative.Fence != a.Fence || p.Negative.ClosedFence != a.Fence || p.Negative.AuthorityGeneration != a.AuthorityGeneration {
			return empty, ErrPerformanceOperationInvalid
		}
		negative := *p.Negative
		h, e := PerformanceNegativeEvidenceHash(negative)
		if e != nil || negative.EvidenceHash != "" && negative.EvidenceHash != h {
			return empty, ErrPerformanceOperationInvalid
		}
		negative.EvidenceHash = h
		p.Negative = &negative
		funding, e = domain.AbortPerformanceFunding(current.Funding, negative)
		if e != nil {
			return empty, e
		}
		fs, e := operationFundingAt(funding, b.Quote.Terms.Quota.FreeBasisVersion, acceptedAt)
		if e != nil {
			return empty, e
		}
		if p.DecisionID == "" {
			p.DecisionID = s.options.NewID("decision")
		}
		if p.ReleaseOperationID == "" {
			p.ReleaseOperationID = s.options.NewID("operation")
		}
		body = PerformanceAbortedTerminalBody{Kind: "aborted", OperationID: b.OperationID, OwnerScopeHash: b.OwnerScopeHash, AdmissionContentHash: admission.AdmissionHash, AdmissionRequestFingerprint: admission.BindingHash, DecisionID: p.DecisionID, ReleaseOperationID: p.ReleaseOperationID, NegativeEvidenceHash: h, Reason: negative.Reason, ControlVersion: a.ControlVersion + 1, ClosedFence: negative.ClosedFence, NextFence: negative.NextFence, AuthorityGeneration: a.AuthorityGeneration, Funding: fs, OccurredAt: p.OccurredAt}
	default:
		return empty, ErrPerformanceOperationInvalid
	}
	hash, tag, raw, e := operationTag("perfterm", body)
	if e != nil || !s.operationSchema("PerformanceTerminalBodyV1", raw, 262144) {
		return empty, ErrPerformanceOperationUnavailable
	}
	terminal := PerformanceTerminal{Body: append(json.RawMessage{}, raw...), Metadata: PerformanceTerminalMetadata{ContentHash: hash, Tag: tag}}
	if p.Kind == "committed" {
		envelope, e := accountCanonical(map[string]any{"operationId": b.OperationID, "admissionContentHash": admission.AdmissionHash, "terminalContentHash": hash, "result": p.Result, "payload": json.RawMessage(p.CanonicalResultJSON)})
		if e != nil || !s.terminalResultValid(b.Binding.Task, "PerformanceAuthorResultBodyV1", envelope, 1052672) {
			return empty, fmt.Errorf("terminal envelope schema: %w", ErrPerformanceOperationInvalid)
		}
	}
	private, e := accountCanonical(PerformanceTerminalPrivate{SchemaVersion: "1", Actor: a, Funding: funding})
	if e != nil || accountRawBudget(private, 1048576) != nil {
		return empty, ErrPerformanceQuotaUnsupported
	}
	record := PerformanceTerminalRecord{Terminal: terminal, Admission: admission, Funding: funding, Actor: a, CanonicalTerminalJSON: raw, CanonicalPrivateJSON: private, TerminalHash: hash, PrivateHash: accountHashBytes(private), TerminalTag: tag, AdmissionHash: admission.AdmissionHash, AllocationHash: admission.AllocationHash}
	checked, e := s.validateTerminal(terminalQuery(admission), StoredPerformanceTerminalOriginal{Located: true, Record: &record})
	if e != nil {
		return empty, e
	}
	return PersistPerformanceTerminal{Approved: p, Record: *checked.Record, PreviousFunding: domain.ClonePerformanceFunding(current.Funding)}, nil
}
func (s *PerformanceOperationService) PrepareTerminal(ctx context.Context, a PerformanceTerminalActor, p ApprovedPerformanceTerminal) (PersistPerformanceTerminal, error) {
	if !s.ready() {
		return PersistPerformanceTerminal{}, ErrPerformanceOperationUnavailable
	}
	current, e := s.ReadWorkerCurrent(ctx, a, a.OperationID)
	if e != nil {
		return PersistPerformanceTerminal{}, fmt.Errorf("terminal current state: %w", e)
	}
	now, e := s.store.ReadPerformanceOperationClock(ctx)
	if e != nil {
		return PersistPerformanceTerminal{}, e
	}
	return s.buildTerminal(a, p, current, now.UTC())
}
func (s *PerformanceOperationService) CommitPrepared(ctx context.Context, a PerformanceTerminalActor, p PersistPerformanceTerminal) (PerformanceTerminal, error) {
	if !s.ready() {
		return PerformanceTerminal{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceTerminalActor(a) != nil || !operationSame(a, p.Record.Actor) {
		return PerformanceTerminal{}, ErrPerformanceOperationInvalid
	}
	q := terminalQuery(p.Record.Admission)
	original, e := s.InspectWorkerTerminal(ctx, a, q)
	if e != nil {
		return PerformanceTerminal{}, e
	}
	if original.Located {
		if !bytes.Equal(original.Record.CanonicalTerminalJSON, p.Record.CanonicalTerminalJSON) {
			return PerformanceTerminal{}, ErrPerformanceOperationStateConflict
		}
		return original.Record.Terminal, nil
	}
	current, e := s.ReadWorkerCurrent(ctx, a, a.OperationID)
	if e != nil {
		return PerformanceTerminal{}, e
	}
	var header struct {
		OccurredAt string `json:"occurredAt"`
	}
	if json.Unmarshal(p.Record.CanonicalTerminalJSON, &header) != nil {
		return PerformanceTerminal{}, ErrPerformanceOperationInvalid
	}
	at, e := domain.ParsePerformanceTimestamp(header.OccurredAt)
	if e != nil {
		return PerformanceTerminal{}, ErrPerformanceOperationInvalid
	}
	rebuilt, e := s.buildTerminal(a, p.Approved, current, at)
	if e != nil {
		return PerformanceTerminal{}, e
	}
	if !bytes.Equal(rebuilt.Record.CanonicalTerminalJSON, p.Record.CanonicalTerminalJSON) || !operationSame(rebuilt.Record.Funding, p.Record.Funding) || !operationSame(rebuilt.Approved.Current.State, p.Approved.Current.State) {
		return PerformanceTerminal{}, ErrPerformanceOperationInvalid
	}
	checked, e := s.validateTerminal(q, StoredPerformanceTerminalOriginal{Located: true, Record: &p.Record})
	if e != nil || !bytes.Equal(p.Record.CanonicalPrivateJSON, rebuilt.Record.CanonicalPrivateJSON) {
		return PerformanceTerminal{}, ErrPerformanceOperationInvalid
	}
	p.Record = *checked.Record
	p.Approved = rebuilt.Approved
	p.PreviousFunding = rebuilt.PreviousFunding
	saved, e := s.store.ApplyPerformanceTerminal(ctx, a, p)
	if e != nil {
		return PerformanceTerminal{}, e
	}
	saved, e = s.validateTerminal(q, saved)
	if e != nil || !saved.Located || !bytes.Equal(saved.Record.CanonicalTerminalJSON, p.Record.CanonicalTerminalJSON) {
		return PerformanceTerminal{}, ErrPerformanceOperationUnavailable
	}
	return saved.Record.Terminal, nil
}
func (s *PerformanceOperationService) ApplyTerminal(ctx context.Context, a PerformanceTerminalActor, p ApprovedPerformanceTerminal) (PerformanceTerminal, error) {
	if !s.ready() {
		return PerformanceTerminal{}, ErrPerformanceOperationUnavailable
	}
	if p.Admission.Write.Receipt.OperationID != "" {
		old, e := s.InspectWorkerTerminal(ctx, a, terminalQuery(p.Admission))
		if e != nil {
			return PerformanceTerminal{}, e
		}
		if old.Located {
			if terminalKind(*old.Record) != p.Kind {
				return PerformanceTerminal{}, ErrPerformanceOperationStateConflict
			}
			if p.Kind == "committed" {
				var body PerformanceCommittedTerminalBody
				if p.Result == nil || json.Unmarshal(old.Record.Terminal.Body, &body) != nil || !operationSame(body.Result, *p.Result) || body.GenerationManifestHash != p.GenerationManifestHash {
					return PerformanceTerminal{}, ErrPerformanceOperationStateConflict
				}
			} else {
				var body PerformanceAbortedTerminalBody
				if p.Negative == nil || json.Unmarshal(old.Record.Terminal.Body, &body) != nil {
					return PerformanceTerminal{}, ErrPerformanceOperationStateConflict
				}
				hash, e := PerformanceNegativeEvidenceHash(*p.Negative)
				if e != nil || hash != body.NegativeEvidenceHash {
					return PerformanceTerminal{}, ErrPerformanceOperationStateConflict
				}
			}
			return old.Record.Terminal, nil
		}
	}
	prepared, e := s.PrepareTerminal(ctx, a, p)
	if e != nil {
		return PerformanceTerminal{}, e
	}
	return s.CommitPrepared(ctx, a, prepared)
}
func (s *PerformanceOperationService) AbortKnown(ctx context.Context, a PerformanceTerminalActor, p ApprovedPerformanceTerminal) (PerformanceTerminal, error) {
	if p.Kind != "aborted" || p.Negative == nil {
		return PerformanceTerminal{}, ErrPerformanceOperationInvalid
	}
	return s.ApplyTerminal(ctx, a, p)
}
