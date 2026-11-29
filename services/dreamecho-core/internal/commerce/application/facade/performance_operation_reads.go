package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
)

func operationQuoteCopy(r PerformanceQuoteRecord) (PerformanceQuoteRecord, error) {
	out := r
	var private domain.PerformanceQuotePrivateSnapshot
	if json.Unmarshal(r.CanonicalPrivateJSON, &private) != nil || json.Unmarshal(r.CanonicalResponseJSON, &out.Result) != nil || json.Unmarshal(r.Command.CanonicalRequestJSON, &out.Command.Request) != nil {
		return PerformanceQuoteRecord{}, ErrPerformanceOperationUnavailable
	}
	out.Actor = private.Actor
	out.Approval = private.Approval
	out.Plan = private.Plan
	out.Usage = private.Usage
	out.Command.CanonicalRequestJSON = append([]byte{}, r.Command.CanonicalRequestJSON...)
	out.CanonicalTermsJSON = append([]byte{}, r.CanonicalTermsJSON...)
	out.CanonicalPrivateJSON = append([]byte{}, r.CanonicalPrivateJSON...)
	out.CanonicalResponseJSON = append([]byte{}, r.CanonicalResponseJSON...)
	out.Result.CanonicalResponseJSON = append([]byte{}, r.CanonicalResponseJSON...)
	out.Result.ResponseHash = r.ResponseHash
	return out, nil
}

// Immutable owner quote proof only. No fresh policy/account/source/backend read
// or funding lock is performed, including when preparing an original query.
func (s *PerformanceOperationService) ReadQuoteForAcceptance(ctx context.Context, a PerformanceOperationActor, quoteID string) (PerformanceQuoteRecord, error) {
	if !s.ready() {
		return PerformanceQuoteRecord{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil || !accountValidID(quoteID, "perfquote") {
		return PerformanceQuoteRecord{}, ErrPerformanceOperationInvalid
	}
	q, e := s.store.ReadPerformanceQuoteForAcceptance(ctx, a, quoteID)
	if e != nil {
		return PerformanceQuoteRecord{}, e
	}
	if q.Result.Quote.Metadata.QuoteID != quoteID || s.validateOperationQuote(a, q) != nil {
		return PerformanceQuoteRecord{}, ErrPerformanceOperationUnavailable
	}
	return operationQuoteCopy(q)
}

// Actual input is rehashed before immutable lookup. A located matching original
// is independent of today's policy, source bodies, quota backend and readiness.
func (s *PerformanceOperationService) FindAdmissionForCommand(ctx context.Context, a PerformanceOperationActor, c CreateAuthoringPerformanceCommand) (StoredPerformanceAdmissionOriginal, error) {
	if !s.ready() {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationInvalid
	}
	c, e := s.operationCommand(c)
	if e != nil {
		return StoredPerformanceAdmissionOriginal{}, e
	}
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || owner != c.Request.OwnerScopeHash {
		return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationInvalid
	}
	v, e := s.store.FindPerformanceAdmissionByKey(ctx, a, c.IdempotencyKey)
	if e != nil {
		return StoredPerformanceAdmissionOriginal{}, e
	}
	if !v.Located {
		if v.Record != nil {
			return StoredPerformanceAdmissionOriginal{}, ErrPerformanceOperationUnavailable
		}
		return v, nil
	}
	if _, e = s.acceptOriginal(a, c, v); e != nil {
		return StoredPerformanceAdmissionOriginal{}, e
	}
	q := PerformanceAdmissionOriginalQuery{OperationType: v.Record.Write.Receipt.OperationType, TargetID: v.Record.Write.Receipt.TargetID, OwnerScopeHash: owner, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: v.Record.Write.Receipt.RequestFingerprint}
	return s.validateAdmission(a, q, v)
}
func (s *PerformanceOperationService) ReadWallet(ctx context.Context, a PerformanceOperationActor) (PerformanceAuthorWallet, error) {
	if !s.ready() {
		return PerformanceAuthorWallet{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil {
		return PerformanceAuthorWallet{}, ErrPerformanceOperationInvalid
	}
	a.Intent = "wallet_view"
	w, e := s.store.ReadPerformanceOperationWallet(ctx, a)
	if e != nil {
		return PerformanceAuthorWallet{}, e
	}
	if w.Currency != "CREDIT" || w.Balance.Validate() != nil || w.Held.Validate() != nil || w.Available.Validate() != nil || w.Revision > domain.MaxPerformanceAccountCounter {
		return PerformanceAuthorWallet{}, ErrPerformanceOperationUnavailable
	}
	out := PerformanceAuthorWallet{Kind: "absent"}
	zero := domain.CreditUnits(0)
	revision := uint64(0)
	if !w.Exists {
		if w.AccountID != "" || w.Balance != 0 || w.Held != 0 || w.Available != 0 || w.Revision != 0 {
			return PerformanceAuthorWallet{}, ErrPerformanceOperationUnavailable
		}
		out.CreditUnit = "dreamecho_credit"
		out.PostedBalance = &zero
		out.AvailableUnits = &zero
		out.HeldUnits = &zero
		out.Revision = &revision
	} else {
		available, e := w.Balance.Sub(w.Held)
		if e != nil || available != w.Available || !accountValidID(w.AccountID, "wallet") {
			return PerformanceAuthorWallet{}, ErrPerformanceOperationUnavailable
		}
		out.Kind = "existing"
		out.Wallet, e = accountCanonical(map[string]any{"walletId": w.AccountID, "creditUnit": "dreamecho_credit", "postedBalance": w.Balance, "availableUnits": w.Available, "heldUnits": w.Held, "revision": w.Revision})
		if e != nil {
			return PerformanceAuthorWallet{}, ErrPerformanceOperationUnavailable
		}
	}
	if !s.operationSchema("PerformanceAuthorWalletV1", accountJSON(out), 4096) {
		return PerformanceAuthorWallet{}, ErrPerformanceOperationUnavailable
	}
	return out, nil
}
func (s *PerformanceOperationService) ReadCurrent(ctx context.Context, a PerformanceOperationActor, operationID string) (PerformanceOperationState, error) {
	if !s.ready() {
		return PerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil || !accountValidID(operationID, "perfop") {
		return PerformanceOperationState{}, ErrPerformanceOperationInvalid
	}
	a.Intent = "operation_current"
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil {
		return PerformanceOperationState{}, e
	}
	v, e := s.store.ReadPerformanceOperationState(ctx, a, operationID)
	if e != nil {
		return PerformanceOperationState{}, e
	}
	checked, e := s.validateCurrentState(v, owner, operationID)
	return checked.State, e
}

// Cancellation's first mutable-control read uses its own op-advisory/update
// prefix. It must not first retain a shared current-read control lock.
func (s *PerformanceOperationService) ReadCancellationCurrent(ctx context.Context, a PerformanceOperationActor, operationID string) (PerformanceOperationState, error) {
	if !s.ready() {
		return PerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil || !accountValidID(operationID, "perfop") {
		return PerformanceOperationState{}, ErrPerformanceOperationInvalid
	}
	a.Intent = "cancellation_create"
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil {
		return PerformanceOperationState{}, e
	}
	v, e := s.store.ReadPerformanceOperationState(ctx, a, operationID)
	if e != nil {
		return PerformanceOperationState{}, e
	}
	checked, e := s.validateCurrentState(v, owner, operationID)
	return checked.State, e
}
func (s *PerformanceOperationService) validateCurrentState(v StoredPerformanceOperationState, owner, operationID string) (StoredPerformanceOperationState, error) {
	admission, e := s.historicalAdmission(v.Admission)
	if e != nil {
		return StoredPerformanceOperationState{}, e
	}
	if admission.Write.Admission.Body.OwnerScopeHash != owner || admission.Write.Admission.Body.OperationID != operationID {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	if !s.operationStored(v.CanonicalStateJSON, "PerformanceOperationStateBodyV1", 262144, v.State.Body) || !operationSame(v.State.Body.Admission, admission.Write.Admission) || domain.ValidatePerformanceControlWitness(v.Control) != nil || v.Control.OperationID != operationID || v.State.Body.ControlVersion != v.Control.ControlVersion || v.State.Body.Fence != v.Control.Fence || v.State.Body.AuthorityGeneration != v.Control.AuthorityGeneration || v.State.Body.Status != v.Control.Status {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	initial := admission.Approved.Control
	if v.Control.CommitKey != initial.CommitKey || v.Control.ExecutionDeadlineAt != initial.ExecutionDeadlineAt || v.Control.ControlVersion < initial.ControlVersion || v.Control.Fence < initial.Fence || v.Control.AuthorityGeneration < initial.AuthorityGeneration {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	if v.Control.PreparedResult != nil {
		result := v.Control.PreparedResult
		capability := admission.Write.Admission.Body.Binding.Task.Selection.Capability
		if result.Source.OwnerScopeHash != owner || (capability == "ugc_text" && result.Kind != "text") || (capability == "ugc_tags" && result.Kind != "tags") || (performanceCapabilityUsesMedia(capability) && result.Kind != "media") {
			return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
		}
		at, e := domain.ParsePerformanceTimestamp(*v.Control.PreparedAt)
		start, other := domain.ParsePerformanceTimestamp(admission.Write.Admission.Body.AcceptedAt)
		if e != nil || other != nil || at.Before(start) {
			return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
		}
	}
	hash, tag, raw, e := operationTag("perfstate", v.State.Body)
	if e != nil || !bytes.Equal(raw, v.CanonicalStateJSON) || v.State.Metadata.ContentHash != hash || v.State.Metadata.Tag != tag {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	if !operationSame(v.Funding.Accepted, admission.Funding.Accepted) {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	acceptedAt, _ := domain.ParsePerformanceTimestamp(admission.Write.Admission.Body.AcceptedAt)
	funding, e := operationFundingAt(v.Funding, admission.Write.Admission.Body.Quote.Terms.Quota.FreeBasisVersion, acceptedAt)
	if e != nil || !operationSame(funding, v.State.Body.Funding) {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	switch v.State.Body.Status {
	case "accepted", "running", "prepared", "reconciling":
		if v.Funding.Phase != "OPEN" || v.Terminal != nil || v.State.Body.Terminal != nil {
			return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
		}
	case "committed", "aborted":
		if v.Terminal == nil || v.State.Body.Terminal == nil {
			return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
		}
		r := admission.Write.Receipt
		q := PerformanceTerminalOriginalQuery{OwnerScopeHash: owner, OperationID: operationID, AdmissionContentHash: r.AdmissionContentHash, AdmissionRequestFingerprint: r.RequestFingerprint}
		terminal, e := s.validateTerminal(q, StoredPerformanceTerminalOriginal{Located: true, Record: v.Terminal})
		if e != nil || !operationSame(terminal.Record.Terminal, *v.State.Body.Terminal) || !operationSame(terminal.Record.Funding, v.Funding) {
			return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
		}
		v.Terminal = terminal.Record
		if (v.State.Body.Status == "committed" && v.Funding.Phase != "COMMITTED") || (v.State.Body.Status == "aborted" && v.Funding.Phase != "ABORTED") {
			return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
		}
	default:
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	var detached PerformanceOperationState
	if json.Unmarshal(accountJSON(v.State), &detached) != nil {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	v.State = detached
	v.Admission = admission
	v.Funding = domain.ClonePerformanceFunding(v.Funding)
	v.CanonicalStateJSON = append([]byte{}, v.CanonicalStateJSON...)
	var control PerformanceControlWitness
	if json.Unmarshal(accountJSON(v.Control), &control) != nil {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	v.Control = control
	return v, nil
}
func (s *PerformanceOperationService) ReadWorkerCurrent(ctx context.Context, a PerformanceTerminalActor, operationID string) (StoredPerformanceOperationState, error) {
	if !s.ready() {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceTerminalActor(a) != nil || a.OperationID != operationID {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationInvalid
	}
	raw, e := accountCanonical(map[string]any{"tenantId": a.TenantID, "principalId": a.PrincipalID, "region": a.Region})
	if e != nil {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationInvalid
	}
	v, e := s.store.ReadPerformanceWorkerOperationState(ctx, a, operationID)
	if e != nil {
		return StoredPerformanceOperationState{}, e
	}
	v, e = s.validateCurrentState(v, accountHashBytes(raw), operationID)
	if e != nil {
		return v, e
	}
	c := v.Control
	if c.WorkerID != a.WorkerID || c.AssignmentID != a.AssignmentID || c.AssignedServiceLogin != a.AssignedServiceLogin || c.WriterID != a.WriterID || c.WriterEvidenceHash != a.WriterEvidenceHash {
		return StoredPerformanceOperationState{}, ErrPerformanceOperationUnavailable
	}
	return v, nil
}
func (s *PerformanceOperationService) InspectTerminal(ctx context.Context, a PerformanceOperationActor, q PerformanceTerminalOriginalQuery) (StoredPerformanceTerminalOriginal, error) {
	if !s.ready() {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationInvalid
	}
	q, e := s.DecodeTerminalOriginal(accountJSON(q))
	if e != nil {
		return StoredPerformanceTerminalOriginal{}, e
	}
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || q.OwnerScopeHash != owner {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationInvalid
	}
	a.Intent = "terminal_original"
	v, e := s.store.InspectPerformanceTerminal(ctx, a, q)
	if e != nil {
		return StoredPerformanceTerminalOriginal{}, e
	}
	return s.validateTerminal(q, v)
}
func (s *PerformanceOperationService) InspectWorkerTerminal(ctx context.Context, a PerformanceTerminalActor, q PerformanceTerminalOriginalQuery) (StoredPerformanceTerminalOriginal, error) {
	if !s.ready() {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceTerminalActor(a) != nil || a.OperationID != q.OperationID {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationInvalid
	}
	q, e := s.DecodeTerminalOriginal(accountJSON(q))
	if e != nil {
		return StoredPerformanceTerminalOriginal{}, e
	}
	owner, e := accountCanonical(map[string]any{"tenantId": a.TenantID, "principalId": a.PrincipalID, "region": a.Region})
	if e != nil || q.OwnerScopeHash != accountHashBytes(owner) {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationInvalid
	}
	v, e := s.store.InspectPerformanceWorkerTerminal(ctx, a, q)
	if e != nil {
		return StoredPerformanceTerminalOriginal{}, e
	}
	v, e = s.validateTerminal(q, v)
	if e != nil || !v.Located {
		return v, e
	}
	old := v.Record.Actor
	if old.TenantID != a.TenantID || old.PrincipalID != a.PrincipalID || old.Region != a.Region || old.OperationID != a.OperationID || old.WorkerID != a.WorkerID || old.AssignmentID != a.AssignmentID || old.AssignedServiceLogin != a.AssignedServiceLogin || old.WriterID != a.WriterID || old.WriterEvidenceHash != a.WriterEvidenceHash {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationUnavailable
	}
	return v, nil
}
