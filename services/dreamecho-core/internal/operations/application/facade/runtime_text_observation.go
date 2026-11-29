package facade

// RuntimeTextObservation is a detached, dispatch-bound candidate from the
// authenticated Runtime transport. It is never a booked supplier receipt, cost
// finality proof, execution authority, retry grant or customer settlement.
type RuntimeTextObservation struct {
	ProviderIdentity, ProviderCallID, DispatchAuthorizationID, RuntimeRequestHash string
	ExecutionFence, AuthorityGeneration                                           uint64
	Transport                                                                     RuntimeTextTransportObservation
}

// Exactly one branch is populated by the raw canonical decoder. These internal
// DTOs have no public JSON marshaling or authority-bearing constructor.
type RuntimeTextTransportObservation struct {
	NotSent  *RuntimeTextNotSentObservation
	Response *RuntimeTextResponseObservation
	Unknown  *RuntimeTextUnknownObservation
}
type RuntimeTextNotSentObservation struct {
	Reason              string
	ProviderRequestHash *string
}
type RuntimeTextUnknownObservation struct {
	OutputState, Reason                            string
	ProviderRequestHash, ObservedResponseBytesHash *string
	ObservedResponseBytes                          uint64
}
type RuntimeTextResponseObservation struct {
	OutputState, ProviderRequestHash, ProviderResponseHash string
	HTTPStatus                                             uint16
	BillingItemID                                          *string
	Usage                                                  RuntimeTextUsageObservation
}
type RuntimeTextUsageObservation struct {
	Absent   bool
	Reported *RuntimeTextReportedUsage
}
type RuntimeTextReportedUsage struct {
	InputTokens, OutputTokens, TotalTokens uint64
	CachedInputTokens                      *uint64
}
