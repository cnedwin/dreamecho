package domain

// RecoveryStatus contains durable dispatch evidence for a public read projection.
// It does not decide the business outcome or authorize execution or settlement.
type RecoveryStatus struct {
	HasConsumedDispatch bool
	HasUnknownDispatch  bool
	HasReconcilingJob   bool
}
