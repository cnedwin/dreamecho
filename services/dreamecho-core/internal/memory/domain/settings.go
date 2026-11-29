package domain

import "time"

type LearningSettings struct {
	LearningEnabled    bool
	GovernanceRevision GovernanceRevision
	Watermark          Watermark
}
type LearningSettingsCommand struct {
	OperationID, IdempotencyKey, RequestFingerprint string
	LearningEnabled                                 bool
	ExpectedGovernanceRevision                      GovernanceRevision
}
type LearningSettingsReceipt struct {
	OperationID, IdempotencyKey, RequestFingerprint string
	LearningEnabled                                 bool
	PreviousGovernanceRevision, GovernanceRevision  GovernanceRevision
	Watermark                                       Watermark
	CreatedAt                                       time.Time
}
