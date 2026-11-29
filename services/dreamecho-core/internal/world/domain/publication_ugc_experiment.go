package domain

import "time"

type ApprovedExperimentWorldCommand struct {
	OperationID, GrantID, IdempotencyKey, RequestFingerprint   string
	InstanceID, RootBranchID, IngressSourceID                  string
	OriginJSON, ProjectionJSON, RequestJSON, CompatibilityJSON []byte
}
type ApprovedExperimentWorldReceipt struct {
	OperationID, IdempotencyKey, RequestFingerprint string
	Instance                                        PlaytestInstance
	EntryBindingJSON, JSON                          []byte
	CreatedAt                                       time.Time
	Replayed                                        bool
}
