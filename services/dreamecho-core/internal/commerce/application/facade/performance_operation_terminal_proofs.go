package facade

import (
	"bytes"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
)

func (s *PerformanceOperationService) historicalAdmission(r PerformanceAdmissionRecord) (PerformanceAdmissionRecord, error) {
	receipt := r.Write.Receipt
	q := PerformanceAdmissionOriginalQuery{OperationType: receipt.OperationType, TargetID: receipt.TargetID, OwnerScopeHash: receipt.OwnerScopeHash, IdempotencyKey: receipt.IdempotencyKey, RequestFingerprint: receipt.RequestFingerprint}
	// Recorded user identity validates immutable owner/body binding only. This
	// pure proof path makes no live-user or fresh-source authorization query.
	v, e := s.validateAdmission(r.Actor, q, StoredPerformanceAdmissionOriginal{Located: true, Record: &r})
	if e != nil || !v.Located {
		return PerformanceAdmissionRecord{}, ErrPerformanceOperationUnavailable
	}
	return *v.Record, nil
}
func (s *PerformanceOperationService) validateTerminal(q PerformanceTerminalOriginalQuery, v StoredPerformanceTerminalOriginal) (StoredPerformanceTerminalOriginal, error) {
	bad := func() (StoredPerformanceTerminalOriginal, error) {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationUnavailable
	}
	if !v.Located {
		if v.Record != nil {
			return bad()
		}
		return v, nil
	}
	if v.Record == nil {
		return bad()
	}
	r := v.Record
	admission, e := s.historicalAdmission(r.Admission)
	if e != nil {
		return bad()
	}
	b := admission.Write.Admission.Body
	if q.OwnerScopeHash != b.OwnerScopeHash || q.OperationID != b.OperationID || q.AdmissionContentHash != admission.AdmissionHash || q.AdmissionRequestFingerprint != admission.BindingHash {
		return StoredPerformanceTerminalOriginal{}, ErrPerformanceOperationConflict
	}
	if domain.ValidatePerformanceTerminalActor(r.Actor) != nil || r.Actor.TenantID != admission.Actor.TenantID || r.Actor.PrincipalID != admission.Actor.PrincipalID || r.Actor.Region != admission.Actor.Region || r.Actor.OperationID != b.OperationID || r.Actor.ControlVersion >= domain.MaxPerformanceAccountCounter {
		return bad()
	}
	if !s.operationStored(r.CanonicalTerminalJSON, "PerformanceTerminalBodyV1", 262144, json.RawMessage(r.Terminal.Body)) {
		return bad()
	}
	hash, tag, canonical, e := operationTag("perfterm", r.Terminal.Body)
	if e != nil || !bytes.Equal(canonical, r.CanonicalTerminalJSON) || r.TerminalHash != hash || r.TerminalTag != tag || r.Terminal.Metadata.ContentHash != hash || r.Terminal.Metadata.Tag != tag {
		return bad()
	}
	if domain.ValidatePerformanceFunding(r.Funding) != nil || !operationSame(r.Funding.Accepted, admission.Funding.Accepted) {
		return bad()
	}
	_, allocationHash, e := operationAllocationProof(r.Funding)
	if e != nil || allocationHash != admission.AllocationHash || allocationHash != r.AllocationHash || r.AdmissionHash != admission.AdmissionHash {
		return bad()
	}
	acceptedAt, e := domain.ParsePerformanceTimestamp(b.AcceptedAt)
	if e != nil {
		return bad()
	}
	funding, e := operationFundingAt(r.Funding, b.Quote.Terms.Quota.FreeBasisVersion, acceptedAt)
	if e != nil {
		return bad()
	}
	var header struct {
		Kind                        string `json:"kind"`
		OperationID                 string `json:"operationId"`
		OwnerScopeHash              string `json:"ownerScopeHash"`
		AdmissionContentHash        string `json:"admissionContentHash"`
		AdmissionRequestFingerprint string `json:"admissionRequestFingerprint"`
		ControlVersion              uint64 `json:"controlVersion"`
		AuthorityGeneration         uint64 `json:"authorityGeneration"`
		OccurredAt                  string `json:"occurredAt"`
	}
	if json.Unmarshal(r.Terminal.Body, &header) != nil || header.OperationID != b.OperationID || header.OwnerScopeHash != b.OwnerScopeHash || header.AdmissionContentHash != admission.AdmissionHash || header.AdmissionRequestFingerprint != admission.BindingHash || header.ControlVersion != r.Actor.ControlVersion+1 || header.AuthorityGeneration != r.Actor.AuthorityGeneration {
		return bad()
	}
	at, e := domain.ParsePerformanceTimestamp(header.OccurredAt)
	if e != nil || at.Before(acceptedAt) {
		return bad()
	}
	switch header.Kind {
	case "committed":
		var body PerformanceCommittedTerminalBody
		if json.Unmarshal(r.Terminal.Body, &body) != nil || r.Funding.Phase != "COMMITTED" || !operationSame(body.Funding, funding) || body.Fence != r.Actor.Fence || body.CommitKey != admission.Approved.Control.CommitKey || body.GenerationManifestHash != r.Funding.TerminalEvidenceHash || body.Result.Source.OwnerScopeHash != b.OwnerScopeHash || body.Result.Source.ContentHash != body.Result.ContentHash {
			return bad()
		}
		if (b.Binding.Task.Selection.Capability == "ugc_text" && body.Result.Kind != "text") || (b.Binding.Task.Selection.Capability == "ugc_tags" && body.Result.Kind != "tags") || (performanceCapabilityUsesMedia(b.Binding.Task.Selection.Capability) && body.Result.Kind != "media") {
			return bad()
		}
	case "aborted":
		var body PerformanceAbortedTerminalBody
		if json.Unmarshal(r.Terminal.Body, &body) != nil || r.Funding.Phase != "ABORTED" || !operationSame(body.Funding, funding) || body.ClosedFence != r.Actor.Fence || body.ClosedFence >= domain.MaxPerformanceAccountCounter || body.NextFence != body.ClosedFence+1 || body.NegativeEvidenceHash != r.Funding.TerminalEvidenceHash {
			return bad()
		}
	default:
		return bad()
	}
	private, e := accountCanonical(PerformanceTerminalPrivate{SchemaVersion: "1", Actor: r.Actor, Funding: r.Funding})
	if e != nil || accountRawBudget(private, 1048576) != nil || !bytes.Equal(private, r.CanonicalPrivateJSON) || r.PrivateHash != accountHashBytes(private) {
		return bad()
	}
	copy := *r
	copy.Admission = admission
	copy.Funding = domain.ClonePerformanceFunding(r.Funding)
	copy.Terminal.Body = append(json.RawMessage{}, r.Terminal.Body...)
	copy.CanonicalTerminalJSON = append([]byte{}, r.CanonicalTerminalJSON...)
	copy.CanonicalPrivateJSON = append([]byte{}, r.CanonicalPrivateJSON...)
	return StoredPerformanceTerminalOriginal{Located: true, Record: &copy}, nil
}
