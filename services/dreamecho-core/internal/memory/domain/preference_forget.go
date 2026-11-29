package domain

import "time"

type DecodedAddressPreferenceForget struct {
	OperationType, TargetFactID, Reason, RequestFingerprint string
	ExpectedProfileRevision                                 uint64
}
type ForgetAddressPreferenceCommand struct {
	OperationID, SuppressionID, IdempotencyKey string
	RequestJSON                                []byte
	SessionEpoch, AuthorizationVersion         uint64
}

func (c ForgetAddressPreferenceCommand) Validate() error {
	if !PreferenceID(c.OperationID, "operation") || !PreferenceID(c.SuppressionID, "suppression") || !ValidPreferenceKey(c.IdempotencyKey) || len(c.RequestJSON) == 0 || len(c.RequestJSON) > MaxPreferenceRequestBytes || c.SessionEpoch > PreferenceMaxCounter || c.AuthorizationVersion < 1 || c.AuthorizationVersion > PreferenceMaxCounter {
		return ErrInvalid
	}
	return nil
}

type PersistAddressPreferenceForget struct {
	Command ForgetAddressPreferenceCommand
	Decoded DecodedAddressPreferenceForget
}

// A withdrawal has no new source or fact. Its immutable proof never contains text.
type PreferenceForgetReceipt struct {
	OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint string
	PreviousProfileRevision, ProfileRevision                                 uint64
	ErasedFactID, ErasedSourceID                                             string
	ErasedSourceRevision                                                     uint64
	SuppressionID                                                            string
	CreatedAt                                                                time.Time
}
type PreferenceForgetWriteResult struct {
	Receipt  PreferenceForgetReceipt
	Replayed bool
}
