package facade

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
)

// The manifest contains immutable identities plus the actual Content dependency
// manifest. A source hash is not an authority grant; Root/SQL validate current
// source ownership/body/DAG and the assigned worker separately.
func PerformanceGenerationManifestHash(operationID string, input PerformanceGenerationSourceReference, result PerformanceGeneratedResultReference, dependencyManifestHash string) (string, error) {
	if !accountValidID(operationID, "perfop") || !accountValidID(input.SourceID, "gensource") || input.SourceRevision == 0 || !accountHash.MatchString(input.OwnerScopeHash) || !accountHash.MatchString(input.ContentHash) || result.Source.OwnerScopeHash != input.OwnerScopeHash || !accountValidID(result.ResultID, "perfresult") || !accountValidID(result.Source.SourceID, "gensource") || result.Source.SourceID == input.SourceID || result.Source.SourceRevision == 0 || result.Source.ContentHash != result.ContentHash || !accountHash.MatchString(result.ContentHash) || result.CanonicalBytes == 0 || result.CanonicalBytes > 1048576 || (result.Kind != "text" && result.Kind != "tags" && result.Kind != "media") || !accountHash.MatchString(dependencyManifestHash) {
		return "", ErrPerformanceOperationInvalid
	}
	raw, e := accountCanonical(map[string]any{"kind": "dreamecho.performance.generation.manifest.v1", "operationId": operationID, "inputSource": input, "result": result, "dependencyManifestHash": dependencyManifestHash})
	if e != nil {
		return "", ErrPerformanceOperationInvalid
	}
	return accountHashBytes(raw), nil
}
func PerformanceNegativeEvidenceHash(p domain.PerformanceNegativeEvidence) (string, error) {
	raw, e := accountCanonical(map[string]any{"kind": "dreamecho.performance.negative_evidence.v1", "operationId": p.OperationID, "admissionHash": p.AdmissionHash, "controlVersion": p.ControlVersion, "fence": p.Fence, "authorityGeneration": p.AuthorityGeneration, "closedFence": p.ClosedFence, "nextFence": p.NextFence, "reason": p.Reason, "exclusionHash": p.ExclusionHash})
	if e != nil {
		return "", ErrPerformanceOperationInvalid
	}
	return accountHashBytes(raw), nil
}
func (s *PerformanceOperationService) PrepareResult(ctx context.Context, a PerformanceTerminalActor, result PerformanceGeneratedResultReference, manifestHash string) (PerformanceControlWitness, error) {
	if !s.ready() {
		return PerformanceControlWitness{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceTerminalActor(a) != nil || !s.operationSchema("PerformanceGeneratedResultReferenceV1", accountJSON(result), 4096) || !accountHash.MatchString(manifestHash) {
		return PerformanceControlWitness{}, ErrPerformanceOperationInvalid
	}
	current, e := s.ReadWorkerCurrent(ctx, a, a.OperationID)
	if e != nil {
		return PerformanceControlWitness{}, e
	}
	owner := current.Admission.Write.Admission.Body.OwnerScopeHash
	if result.Source.OwnerScopeHash != owner || result.Source.ContentHash != result.ContentHash {
		return PerformanceControlWitness{}, ErrPerformanceOperationInvalid
	}
	if current.Control.Fence != a.Fence || current.Control.AuthorityGeneration != a.AuthorityGeneration {
		return PerformanceControlWitness{}, ErrPerformanceOperationStateConflict
	}
	capability := current.Admission.Write.Admission.Body.Binding.Task.Selection.Capability
	if (capability == "ugc_text" && result.Kind != "text") || (capability == "ugc_tags" && result.Kind != "tags") || (performanceCapabilityUsesMedia(capability) && result.Kind != "media") {
		return PerformanceControlWitness{}, ErrPerformanceOperationInvalid
	}
	if current.Control.Status == "prepared" {
		if current.Control.PreparedResult != nil && operationSame(*current.Control.PreparedResult, result) && current.Control.PreparedManifestHash != nil && *current.Control.PreparedManifestHash == manifestHash {
			copy, e := operationClone(current.Control)
			return copy, e
		}
		return PerformanceControlWitness{}, ErrPerformanceOperationStateConflict
	}
	if (current.Control.Status != "accepted" && current.Control.Status != "running") || current.Control.ControlVersion != a.ControlVersion || a.ControlVersion >= domain.MaxPerformanceAccountCounter {
		return PerformanceControlWitness{}, ErrPerformanceOperationStateConflict
	}
	c, e := s.store.PreparePerformanceOperationResult(ctx, a, result, manifestHash)
	if e != nil {
		return PerformanceControlWitness{}, e
	}
	if domain.ValidatePerformanceControlWitness(c) != nil || c.Status != "prepared" || c.ControlVersion != a.ControlVersion+1 || c.Fence != a.Fence || c.OperationID != a.OperationID || c.WorkerID != a.WorkerID || c.AssignmentID != a.AssignmentID || c.AssignedServiceLogin != a.AssignedServiceLogin || c.WriterID != a.WriterID || c.AuthorityGeneration != a.AuthorityGeneration || c.WriterEvidenceHash != a.WriterEvidenceHash || c.CommitKey != current.Control.CommitKey || c.ExecutionDeadlineAt != current.Control.ExecutionDeadlineAt || c.PreparedResult == nil || !operationSame(*c.PreparedResult, result) || c.PreparedManifestHash == nil || *c.PreparedManifestHash != manifestHash {
		return PerformanceControlWitness{}, ErrPerformanceOperationUnavailable
	}
	copy, e := operationClone(c)
	return copy, e
}
