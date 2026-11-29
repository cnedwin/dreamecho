package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.LearningSettingsRepository = (*Repository)(nil)

func (r *Repository) ReadLearningSettings(ctx context.Context, s domain.Scope) (domain.LearningSettings, error) {
	g, err := r.LockGovernanceMetadata(ctx, s)
	return domain.LearningSettings{LearningEnabled: g.LearningEnabled, GovernanceRevision: g.Revision, Watermark: watermark(g)}, err
}

func (r *Repository) InspectLearningSettings(ctx context.Context, s domain.Scope, key, fingerprint string) (domain.LearningSettingsReceipt, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LearningSettingsReceipt{}, err
	}
	var storedFingerprint string
	var raw []byte
	err = tx.QueryRow(ctx, "SELECT request_fingerprint,receipt FROM dreamecho_memory.learning_setting_receipts WHERE "+whereScope+" AND idempotency_key=$6", args(s, key)...).Scan(&storedFingerprint, &raw)
	if err != nil {
		return domain.LearningSettingsReceipt{}, storageError(err)
	}
	if storedFingerprint != fingerprint {
		return domain.LearningSettingsReceipt{}, domain.ErrConflict
	}
	var receipt domain.LearningSettingsReceipt
	if json.Unmarshal(raw, &receipt) != nil || receipt.RequestFingerprint != fingerprint || receipt.IdempotencyKey != key {
		return domain.LearningSettingsReceipt{}, domain.ErrInvalid
	}
	return receipt, nil
}

func (r *Repository) SetLearningSettings(ctx context.Context, s domain.Scope, c domain.LearningSettingsCommand) (domain.LearningSettingsReceipt, error) {
	if prior, err := r.InspectLearningSettings(ctx, s, c.IdempotencyKey, c.RequestFingerprint); err == nil {
		return prior, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.LearningSettingsReceipt{}, err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LearningSettingsReceipt{}, err
	}
	var epoch, head uint64
	var digest string
	var readReady, generationReady bool
	// Take the exclusive governance gate before the lineage mutex. Upgrading a
	// shared gate while another reader waits on that mutex would deadlock.
	err = tx.QueryRow(ctx, "SELECT governance_epoch,journal_head,journal_digest,read_ready,generation_ready FROM dreamecho_memory.governance_controls WHERE "+whereScope+" FOR UPDATE", args(s)...).Scan(&epoch, &head, &digest, &readReady, &generationReady)
	if err != nil {
		return domain.LearningSettingsReceipt{}, storageError(err)
	}
	if !readReady || !generationReady {
		return domain.LearningSettingsReceipt{}, domain.ErrBlocked
	}
	if err = lockLineage(ctx, s); err != nil {
		return domain.LearningSettingsReceipt{}, err
	}
	if prior, e := r.InspectLearningSettings(ctx, s, c.IdempotencyKey, c.RequestFingerprint); e == nil {
		return prior, nil
	} else if !errors.Is(e, domain.ErrNotFound) {
		return domain.LearningSettingsReceipt{}, e
	}
	before, err := r.LockGovernanceMetadata(ctx, s)
	if err != nil {
		return domain.LearningSettingsReceipt{}, err
	}
	if before.Revision != c.ExpectedGovernanceRevision {
		return domain.LearningSettingsReceipt{}, domain.ErrConflict
	}
	if epoch >= domain.PreferenceMaxCounter || head >= domain.PreferenceMaxCounter {
		return domain.LearningSettingsReceipt{}, domain.ErrConflict
	}
	effect, _ := json.Marshal(struct {
		Previous string
		Command  domain.LearningSettingsCommand
	}{digest, c})
	kind := "PURPOSE_DISABLE"
	if c.LearningEnabled {
		kind = "AUTHORIZED_REENABLE"
	}
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.governance_journal(tenant_id,principal_id,region,instance_id,branch_id,sequence,operation_id,operation_kind,previous_digest,effect_digest,governance_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", args(s, head+1, c.OperationID, kind, digest, learningBodyHash(string(effect)), epoch+1)...)
	if err != nil {
		return domain.LearningSettingsReceipt{}, storageError(err)
	}
	// Restore only this transaction's previously authorized gates; enabling
	// cognition cannot repair a deletion block or remove a profile suppression.
	_, err = tx.Exec(ctx, "UPDATE dreamecho_memory.governance_controls SET learning_enabled=$6,read_ready=$7,generation_ready=$8 WHERE "+whereScope, args(s, c.LearningEnabled, readReady, generationReady)...)
	if err != nil {
		return domain.LearningSettingsReceipt{}, err
	}
	after, err := r.LockGovernanceMetadata(ctx, s)
	if err != nil {
		return domain.LearningSettingsReceipt{}, err
	}
	receipt := domain.LearningSettingsReceipt{OperationID: c.OperationID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, LearningEnabled: c.LearningEnabled, PreviousGovernanceRevision: before.Revision, GovernanceRevision: after.Revision, Watermark: watermark(after), CreatedAt: after.CutoffAt}
	raw, _ := json.Marshal(receipt)
	_, err = tx.Exec(ctx, "INSERT INTO dreamecho_memory.learning_setting_receipts(tenant_id,principal_id,region,instance_id,branch_id,idempotency_key,operation_id,request_fingerprint,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", args(s, c.IdempotencyKey, c.OperationID, c.RequestFingerprint, raw)...)
	return receipt, storageError(err)
}
