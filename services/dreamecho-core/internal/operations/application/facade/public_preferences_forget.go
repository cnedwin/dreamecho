package facade

import (
	"context"
	"errors"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

func preferenceForgetReceiptJSON(receipt memory.PreferenceForgetReceipt) map[string]any {
	return map[string]any{
		"operationId": receipt.OperationID, "operationType": receipt.OperationType,
		"targetId": receipt.TargetID, "idempotencyKey": receipt.IdempotencyKey,
		"requestFingerprint":      receipt.RequestFingerprint,
		"previousProfileRevision": receipt.PreviousProfileRevision, "profileRevision": receipt.ProfileRevision,
		"erasedFactId": receipt.ErasedFactID, "erasedSourceId": receipt.ErasedSourceID,
		"erasedSourceRevision": receipt.ErasedSourceRevision, "suppressionId": receipt.SuppressionID,
		"createdAt": stamp(receipt.CreatedAt),
	}
}

func (p *PublicCore) forgetExplicitPreference(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.preferencesReady() {
		return PublicResponse{}, unavailable()
	}
	decoded, err := p.config.Preferences.DecodeForget(r.Body)
	if err != nil {
		return PublicResponse{}, preferencePublicError(err)
	}
	if decoded.OperationType != memory.PreferenceForgetOperation || decoded.Reason != "user_requested" {
		return PublicResponse{}, unavailable()
	}
	operationID, err := newPublicID("operation")
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	suppressionID, err := newPublicID("suppression")
	if err != nil {
		return PublicResponse{}, unavailable()
	}
	command := memory.ForgetAddressPreferenceCommand{OperationID: operationID, SuppressionID: suppressionID, IdempotencyKey: r.IdempotencyKey, RequestJSON: r.Body, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
	var response PublicResponse
	knowledge, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if err := p.preferenceAuthorize(tx, r); err != nil {
			return err
		}
		if err := p.contentAuthority(tx, r, true); err != nil {
			return err
		}
		if err := p.config.Preferences.LockPreferenceKey(tx, preferenceAccount(r), memory.PreferenceForgetOperation, r.IdempotencyKey); err != nil {
			return err
		}
		if err := p.preferenceAdmission(tx, r); err != nil {
			return err
		}
		original, err := p.config.Preferences.InspectPreferenceForget(tx, preferenceAccount(r), r.IdempotencyKey, decoded.RequestFingerprint)
		if errors.Is(err, memory.ErrNotFound) {
			original, err = p.config.Preferences.ForgetAddressPreference(tx, preferenceAccount(r), command)
		}
		if err != nil {
			return err
		}
		receipt := original.Receipt
		if receipt.OperationType != memory.PreferenceForgetOperation || receipt.TargetID != "current-user-preferences" || receipt.IdempotencyKey != r.IdempotencyKey || receipt.RequestFingerprint != decoded.RequestFingerprint || receipt.PreviousProfileRevision != decoded.ExpectedProfileRevision || receipt.PreviousProfileRevision >= 9007199254740991 || receipt.ProfileRevision != receipt.PreviousProfileRevision+1 || receipt.ErasedFactID != decoded.TargetFactID || receipt.ErasedSourceRevision != 1 || receipt.CreatedAt.IsZero() {
			return memory.ErrConflict
		}
		value := preferenceForgetReceiptJSON(receipt)
		if _, err = p.preferenceResponse(200, "ExplicitPreferenceCommandReadResult", map[string]any{"kind": "located", "receipt": value}); err != nil {
			return err
		}
		if !original.Replayed {
			current, err := p.config.Preferences.CurrentPreference(tx, preferenceAccount(r))
			if err != nil {
				return err
			}
			if current.Availability != "cleared" || current.Fact != nil || current.ProfileRevision != receipt.ProfileRevision || !current.Watermark.CutoffAt.Equal(receipt.CreatedAt) {
				return memory.ErrPreferenceNotReady
			}
			projected, err := preferenceCurrentJSON(r, current)
			if err != nil {
				return err
			}
			if _, err = p.preferenceResponse(200, "ClearedCurrentProfiles", projected); err != nil {
				return err
			}
		}
		response, err = p.preferenceResponse(201, "ExplicitPreferenceForgetReceipt", value)
		if err != nil {
			return err
		}
		return p.preferenceAdmission(tx, r)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if err != nil {
		return PublicResponse{}, preferencePublicError(err)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
