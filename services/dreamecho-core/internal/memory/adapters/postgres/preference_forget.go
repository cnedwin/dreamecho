package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"time"
)

func (r *Repository) InspectPreferenceForget(ctx context.Context, s domain.AccountScope, key, fp string) (domain.PreferenceForgetWriteResult, error) {
	if !domain.ValidPreferenceKey(key) || !domain.ValidPreferenceHash(fp) {
		return domain.PreferenceForgetWriteResult{}, domain.ErrInvalid
	}
	tx, err := preferenceSession(ctx, s)
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	record, err := scanPreference(tx.QueryRow(ctx, `SELECT `+preferenceColumns+` FROM dreamecho_memory.account_preference_commands WHERE `+whereAccount+` AND operation_type=$4 AND idempotency_key=$5`, accountArgs(s, domain.PreferenceForgetOperation, key)...))
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	if record.receipt.RequestFingerprint != fp {
		return domain.PreferenceForgetWriteResult{}, domain.ErrConflict
	}
	if len(record.receipt.SupersededFactIDs) != 1 || len(record.receipt.SuppressionIDs) != 1 || record.erasedSourceRevision != 1 {
		return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceUnmigrated
	}
	receipt := domain.PreferenceForgetReceipt{OperationID: record.receipt.OperationID, OperationType: domain.PreferenceForgetOperation, TargetID: domain.PreferenceTarget, IdempotencyKey: record.receipt.IdempotencyKey, RequestFingerprint: record.receipt.RequestFingerprint, PreviousProfileRevision: record.receipt.PreviousProfileRevision, ProfileRevision: record.receipt.ProfileRevision, ErasedFactID: record.receipt.SupersededFactIDs[0], ErasedSourceID: record.erasedSourceID, ErasedSourceRevision: record.erasedSourceRevision, SuppressionID: record.receipt.SuppressionIDs[0], CreatedAt: record.receipt.CreatedAt}
	return domain.PreferenceForgetWriteResult{Receipt: receipt, Replayed: true}, nil
}
func (r *Repository) ApplyAddressPreferenceForget(ctx context.Context, s domain.AccountScope, p domain.PersistAddressPreferenceForget) (domain.PreferenceForgetWriteResult, error) {
	c, d := p.Command, p.Decoded
	if c.Validate() != nil || d.OperationType != domain.PreferenceForgetOperation || d.Reason != "user_requested" || !domain.PreferenceID(d.TargetFactID, "fact") || !domain.ValidPreferenceHash(d.RequestFingerprint) || d.ExpectedProfileRevision > domain.PreferenceMaxCounter {
		return domain.PreferenceForgetWriteResult{}, domain.ErrInvalid
	}
	if err := r.LockPreferenceKey(ctx, s, domain.PreferenceForgetOperation, c.IdempotencyKey); err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	if original, err := r.InspectPreferenceForget(ctx, s, c.IdempotencyKey, d.RequestFingerprint); err == nil {
		return original, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.PreferenceForgetWriteResult{}, err
	}
	tx, err := preferenceSession(ctx, s)
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	state, err := preferenceResidency(ctx, tx, s)
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	if state == "" {
		if d.ExpectedProfileRevision != 0 {
			return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceRevisionConflict
		}
		return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceFactNotActive
	}
	var enabled, ready bool
	if err = tx.QueryRow(ctx, `SELECT learning_enabled,read_ready FROM dreamecho_memory.account_governance WHERE `+whereAccount+` FOR UPDATE`, accountArgs(s)...).Scan(&enabled, &ready); err != nil {
		return domain.PreferenceForgetWriteResult{}, preferenceMissing(err, domain.ErrPreferenceUnmigrated)
	}
	if !enabled || !ready {
		return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceNotReady
	}
	if state == "PROVEN_EMPTY" {
		if d.ExpectedProfileRevision != 0 {
			return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceRevisionConflict
		}
		return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceFactNotActive
	}
	var profileID, previousOperation string
	var previous uint64
	if err = tx.QueryRow(ctx, `SELECT profile_id,profile_revision,current_operation_id FROM dreamecho_memory.account_preference_heads WHERE `+whereAccount+` FOR UPDATE`, accountArgs(s)...).Scan(&profileID, &previous, &previousOperation); err != nil {
		return domain.PreferenceForgetWriteResult{}, preferenceMissing(err, domain.ErrPreferenceUnmigrated)
	}
	if previous != d.ExpectedProfileRevision {
		return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceRevisionConflict
	}
	current, err := r.CurrentPreference(ctx, s)
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	if current.Availability != "available" || current.Fact == nil || current.Fact.FactID != d.TargetFactID {
		return domain.PreferenceForgetWriteResult{}, domain.ErrPreferenceFactNotActive
	}
	nextRevision, nextSequence, gov, err := domain.AdvancePreferenceClock(previous, current.Watermark.SourceSequence, current.GovernanceRevision, false, true)
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	if err = retirePreferenceSource(ctx, tx, s, c.OperationID, current.Fact.FactID, current.Fact.Source.SourceID); err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	var created time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&created); err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,operation_id,operation_type,idempotency_key,request_fingerprint,profile_id,previous_profile_revision,profile_revision,previous_operation_id,fact_id,source_id,source_revision,content_hash,superseded_fact_id,suppressed_source_id,suppression_id,erased_source_revision,source_sequence,scope_revision,source_epoch,deletion_epoch,suppression_epoch,session_epoch,authorization_version,created_at) VALUES($1,$2,$3,$4,'profile.preference.forget',$5,$6,$7,$8,$9,$10,NULL,NULL,NULL,NULL,$11,$12,$13,1,$14,$15,$16,$17,$18,$19,$20,$21)`, accountArgs(s, c.OperationID, c.IdempotencyKey, d.RequestFingerprint, profileID, previous, nextRevision, previousOperation, current.Fact.FactID, current.Fact.Source.SourceID, c.SuppressionID, nextSequence, gov.ScopeRevision, gov.SourceEpoch, gov.DeletionEpoch, gov.SuppressionEpoch, c.SessionEpoch, c.AuthorizationVersion, created)...)
	if err != nil {
		return domain.PreferenceForgetWriteResult{}, storageError(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_heads SET profile_revision=$4,current_operation_id=$5 WHERE `+whereAccount, accountArgs(s, nextRevision, c.OperationID)...); err != nil {
		return domain.PreferenceForgetWriteResult{}, err
	}
	out, err := r.InspectPreferenceForget(ctx, s, c.IdempotencyKey, d.RequestFingerprint)
	out.Replayed = false
	return out, err
}

func retirePreferenceSource(ctx context.Context, tx platform.Executor, s domain.AccountScope, operationID, factID, sourceID string) error {
	fact, err := tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_facts SET text_value=NULL,body_state='ERASED' WHERE `+whereAccount+` AND fact_id=$4 AND body_state='ACTIVE' AND text_value IS NOT NULL`, accountArgs(s, factID)...)
	if err != nil {
		return err
	}
	if fact.RowsAffected() != 1 {
		return domain.ErrPreferenceNotReady
	}
	source, err := tx.Exec(ctx, `UPDATE dreamecho_memory.account_sources SET lifecycle='ERASED',private_body=NULL WHERE `+whereAccount+` AND source_id=$4 AND lifecycle='ACTIVE' AND private_body IS NOT NULL`, accountArgs(s, sourceID)...)
	if err != nil {
		return err
	}
	if source.RowsAffected() != 1 {
		return domain.ErrPreferenceNotReady
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_suppressions(tenant_id,principal_id,region,suppression_id,facet,purpose,source_id) VALUES($1,$2,$3,$4,'__source_correction__','profile_personalization',$5)`, accountArgs(s, operationID, sourceID)...)
	return err
}
