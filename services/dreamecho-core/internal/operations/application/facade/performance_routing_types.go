package facade

import "dreamecho.local/core/internal/operations/domain"

// DecodedRoutingAdmission retains the complete accepted metadata and fingerprint.
// A decoded value is not an operation lock, trusted configuration or send permit.
type DecodedRoutingAdmission struct {
	Request              domain.RoutingAdmissionRequest
	CanonicalRequestJSON []byte
	RequestFingerprint   string
}

// DecodedRoutingEvidence verifies the declared envelope hash, not the execution
// claim or the authority of its proof. The later trusted verifier owns that fact.
type DecodedRoutingEvidence struct {
	Receipt              domain.RoutingExecutionEvidenceReceipt
	CanonicalReceiptJSON []byte
}

// DecodedRoutingOriginal is closed original metadata. Absence does not authorize
// another transaction, attempt, hold release or send.
type DecodedRoutingOriginal struct {
	Result              domain.RoutingAttemptOriginalResult
	CanonicalResultJSON []byte
}
