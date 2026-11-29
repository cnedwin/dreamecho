package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func preferenceSession(ctx context.Context, s domain.AccountScope) (platform.Executor, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return nil, err
	}
	var matches bool
	if err = tx.QueryRow(ctx, `SELECT dreamecho_operations.context_matches($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region).Scan(&matches); err != nil {
		return nil, err
	}
	if !matches {
		return nil, domain.ErrBlocked
	}
	return tx, nil
}
func lockPreferenceOwner(ctx context.Context, s domain.AccountScope) error {
	tx, err := preferenceSession(ctx, s)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "dreamecho.account.preference.owner:"+s.TenantID+":"+s.PrincipalID)
	return err
}
func (r *Repository) LockPreferenceKey(ctx context.Context, s domain.AccountScope, kind, key string) error {
	if !domain.PreferenceOperation(kind) || !domain.ValidPreferenceKey(key) {
		return domain.ErrInvalid
	}
	if err := lockPreferenceOwner(ctx, s); err != nil {
		return err
	}
	tx, _ := platform.Session(ctx)
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "dreamecho.account.preference.key:"+s.TenantID+":"+s.PrincipalID+":"+kind+":"+key)
	return err
}

type preferenceRecord struct {
	receipt                domain.PreferenceReceipt
	profileID, contentHash string
	sourceSequence         uint64
	governance             domain.GovernanceRevision
	erasedSourceID         string
	erasedSourceRevision   uint64
}

func preferenceMissing(err, errorIfAbsent error) error {
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrNotFound) {
		return errorIfAbsent
	}
	return err
}

const preferenceColumns = `operation_id,operation_type,idempotency_key,request_fingerprint,previous_profile_revision,profile_revision,coalesce(fact_id,''),coalesce(source_id,''),coalesce(source_revision,0),coalesce(superseded_fact_id,''),coalesce(suppression_id,''),created_at,profile_id,coalesce(content_hash,''),source_sequence,scope_revision,source_epoch,deletion_epoch,suppression_epoch,purpose_control_revision,permission_revision,coalesce(suppressed_source_id,''),coalesce(erased_source_revision,0)`

func scanPreference(row pgx.Row) (preferenceRecord, error) {
	var out preferenceRecord
	var oldFact, suppression string
	err := row.Scan(&out.receipt.OperationID, &out.receipt.OperationType, &out.receipt.IdempotencyKey, &out.receipt.RequestFingerprint, &out.receipt.PreviousProfileRevision, &out.receipt.ProfileRevision, &out.receipt.FactID, &out.receipt.SourceID, &out.receipt.SourceRevision, &oldFact, &suppression, &out.receipt.CreatedAt, &out.profileID, &out.contentHash, &out.sourceSequence, &out.governance.ScopeRevision, &out.governance.SourceEpoch, &out.governance.DeletionEpoch, &out.governance.SuppressionEpoch, &out.governance.PurposeControlRevision, &out.governance.PermissionRevision, &out.erasedSourceID, &out.erasedSourceRevision)
	out.receipt.TargetID = domain.PreferenceTarget
	out.receipt.SupersededFactIDs = []string{}
	out.receipt.SuppressionIDs = []string{}
	if oldFact != "" {
		out.receipt.SupersededFactIDs = append(out.receipt.SupersededFactIDs, oldFact)
	}
	if suppression != "" {
		out.receipt.SuppressionIDs = append(out.receipt.SuppressionIDs, suppression)
	}
	return out, storageError(err)
}
func (p preferenceRecord) source() domain.SourceRef {
	return domain.SourceRef{SourceID: p.receipt.SourceID, SourceRevision: p.receipt.SourceRevision, ContentHash: p.contentHash, GovernanceRevision: p.governance}
}
func (r *Repository) InspectPreference(ctx context.Context, s domain.AccountScope, kind, key, fp string) (domain.PreferenceWriteResult, error) {
	if !domain.PreferenceValueOperation(kind) || !domain.ValidPreferenceKey(key) || !domain.ValidPreferenceHash(fp) {
		return domain.PreferenceWriteResult{}, domain.ErrInvalid
	}
	tx, err := preferenceSession(ctx, s)
	if err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	row, err := scanPreference(tx.QueryRow(ctx, `SELECT `+preferenceColumns+` FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_type=$4 AND idempotency_key=$5`, accountArgs(s, kind, key)...))
	if err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	if row.receipt.RequestFingerprint != fp {
		return domain.PreferenceWriteResult{}, domain.ErrConflict
	}
	return domain.PreferenceWriteResult{Receipt: row.receipt, Replayed: true}, nil
}
func preferenceResidency(ctx context.Context, tx platform.Executor, s domain.AccountScope) (string, error) {
	var region, state string
	err := tx.QueryRow(ctx, `SELECT coalesce(region,''),metadata_state FROM dreamecho_memory.account_preference_residencies WHERE tenant_id=$1 AND principal_id=$2`, s.TenantID, s.PrincipalID).Scan(&region, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if state == "UNPROVEN_METADATA" {
		return "", domain.ErrPreferenceUnmigrated
	}
	if region != s.Region {
		return "", domain.ErrPreferenceRegionMismatch
	}
	return state, nil
}
func (r *Repository) ApplyAddressPreference(ctx context.Context, s domain.AccountScope, p domain.PersistAddressPreference) (domain.PreferenceWriteResult, error) {
	c, d := p.Command, p.Decoded
	if c.Validate() != nil || !domain.PreferenceValueOperation(d.OperationType) || !domain.ValidAddress(d.Text) || !domain.ValidPreferenceHash(d.RequestFingerprint) || !domain.ValidPreferenceHash(d.ContentHash) {
		return domain.PreferenceWriteResult{}, domain.ErrInvalid
	}
	if err := r.LockPreferenceKey(ctx, s, d.OperationType, c.IdempotencyKey); err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	if original, err := r.InspectPreference(ctx, s, d.OperationType, c.IdempotencyKey, d.RequestFingerprint); err == nil {
		return original, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.PreferenceWriteResult{}, err
	}
	tx, err := preferenceSession(ctx, s)
	if err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	state, err := preferenceResidency(ctx, tx, s)
	if err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	if state == "" {
		if d.ExpectedProfileRevision != 0 || d.OperationType == domain.PreferenceCorrectionOperation {
			return domain.PreferenceWriteResult{}, domain.ErrPreferenceRevisionConflict
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_residencies VALUES($1,$2,$3,'BOUND')`, accountArgs(s)...); err != nil {
			return domain.PreferenceWriteResult{}, storageError(err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES($1,$2,$3,true,true)`, accountArgs(s)...); err != nil {
			return domain.PreferenceWriteResult{}, storageError(err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_heads(tenant_id,principal_id,region,profile_id) VALUES($1,$2,$3,$4)`, accountArgs(s, c.ProfileID)...); err != nil {
			return domain.PreferenceWriteResult{}, storageError(err)
		}
	}
	var enabled, ready bool
	var suppressionEpoch uint64
	if err = tx.QueryRow(ctx, `SELECT learning_enabled,read_ready,suppression_epoch FROM dreamecho_memory.account_governance WHERE `+whereAccount+` FOR UPDATE`, accountArgs(s)...).Scan(&enabled, &ready, &suppressionEpoch); err != nil {
		return domain.PreferenceWriteResult{}, storageError(err)
	}
	if !enabled || !ready {
		return domain.PreferenceWriteResult{}, domain.ErrPreferenceNotReady
	}
	if state == "PROVEN_EMPTY" {
		if d.ExpectedProfileRevision != 0 || d.OperationType == domain.PreferenceCorrectionOperation {
			return domain.PreferenceWriteResult{}, domain.ErrPreferenceRevisionConflict
		}
		state, err = preferenceResidency(ctx, tx, s)
		if err != nil {
			return domain.PreferenceWriteResult{}, err
		}
		if state != "PROVEN_EMPTY" {
			return domain.PreferenceWriteResult{}, domain.ErrPreferenceUnmigrated
		}
		if _, err = tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_residencies SET metadata_state='BOUND' WHERE tenant_id=$1 AND principal_id=$2`, s.TenantID, s.PrincipalID); err != nil {
			return domain.PreferenceWriteResult{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_heads(tenant_id,principal_id,region,profile_id) VALUES($1,$2,$3,$4)`, accountArgs(s, c.ProfileID)...); err != nil {
			return domain.PreferenceWriteResult{}, storageError(err)
		}
	}
	var profileID string
	var previous uint64
	var previousOperation string
	if err = tx.QueryRow(ctx, `SELECT profile_id,profile_revision,coalesce(current_operation_id,'') FROM dreamecho_memory.account_preference_heads WHERE `+whereAccount+` FOR UPDATE`, accountArgs(s)...).Scan(&profileID, &previous, &previousOperation); err != nil {
		return domain.PreferenceWriteResult{}, preferenceMissing(err, domain.ErrPreferenceUnmigrated)
	}
	if previous != d.ExpectedProfileRevision {
		return domain.PreferenceWriteResult{}, domain.ErrPreferenceRevisionConflict
	}
	var oldFact, oldSource string
	var oldSequence uint64
	var oldGovernance domain.GovernanceRevision
	if previous > 0 {
		prior, e := r.CurrentPreference(ctx, s)
		if e != nil {
			return domain.PreferenceWriteResult{}, preferenceMissing(e, domain.ErrPreferenceUnmigrated)
		}
		if prior.ProfileRevision != previous {
			return domain.PreferenceWriteResult{}, domain.ErrPreferenceNotReady
		}
		oldSequence, oldGovernance = prior.Watermark.SourceSequence, prior.GovernanceRevision
		if prior.Fact != nil {
			oldFact, oldSource = prior.Fact.FactID, prior.Fact.Source.SourceID
		}
	}
	if d.OperationType == domain.PreferenceCorrectionOperation && (oldFact == "" || d.TargetFactID != oldFact) {
		return domain.PreferenceWriteResult{}, domain.ErrPreferenceFactNotActive
	}
	nextRevision, nextSequence, nextGovernance, err := domain.AdvancePreferenceClock(previous, oldSequence, oldGovernance, true, oldFact != "")
	if err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	if oldGovernance.SuppressionEpoch != suppressionEpoch {
		return domain.PreferenceWriteResult{}, domain.ErrPreferenceNotReady
	}
	if oldFact != "" {
		if err = retirePreferenceSource(ctx, tx, s, c.OperationID, oldFact, oldSource); err != nil {
			return domain.PreferenceWriteResult{}, err
		}
	}
	var created time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&created); err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash,private_body) VALUES($1,$2,$3,$4,'EXPLICIT_SETTING',$5,$6)`, accountArgs(s, c.SourceID, d.ContentHash, d.Text)...); err != nil {
		return domain.PreferenceWriteResult{}, storageError(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_facts(tenant_id,principal_id,region,fact_id,source_id,source_revision,facet,purpose,value_kind,text_value,evidence_status,recorded_at) VALUES($1,$2,$3,$4,$5,1,'address','profile_personalization','TEXT',$6,'EXPLICIT_SETTING',$7)`, accountArgs(s, c.FactID, c.SourceID, d.Text, created)...); err != nil {
		return domain.PreferenceWriteResult{}, storageError(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,operation_id,operation_type,idempotency_key,request_fingerprint,profile_id,previous_profile_revision,profile_revision,previous_operation_id,fact_id,source_id,content_hash,superseded_fact_id,suppressed_source_id,suppression_id,correction_reason,source_sequence,scope_revision,source_epoch,deletion_epoch,suppression_epoch,session_epoch,authorization_version,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::bigint,$9::bigint+1,nullif($10,''),$11,$12,$13,nullif($14,''),nullif($15,''),CASE WHEN $14::text<>'' THEN $16 ELSE NULL END,nullif($17,''),$18,$19,$20,$21,$22,$23,$24,$25)`, accountArgs(s, c.OperationID, d.OperationType, c.IdempotencyKey, d.RequestFingerprint, profileID, previous, previousOperation, c.FactID, c.SourceID, d.ContentHash, oldFact, oldSource, c.SuppressionID, d.CorrectionReason, nextSequence, nextGovernance.ScopeRevision, nextGovernance.SourceEpoch, nextGovernance.DeletionEpoch, nextGovernance.SuppressionEpoch, c.SessionEpoch, c.AuthorizationVersion, created)...)
	if err != nil {
		return domain.PreferenceWriteResult{}, storageError(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE dreamecho_memory.account_preference_heads SET profile_revision=$4,current_operation_id=$5 WHERE `+whereAccount, accountArgs(s, nextRevision, c.OperationID)...); err != nil {
		return domain.PreferenceWriteResult{}, err
	}
	result, err := r.InspectPreference(ctx, s, d.OperationType, c.IdempotencyKey, d.RequestFingerprint)
	result.Replayed = false
	return result, err
}

func (r *Repository) CurrentPreference(ctx context.Context, s domain.AccountScope) (domain.CurrentPreference, error) {
	if err := lockPreferenceOwner(ctx, s); err != nil {
		return domain.CurrentPreference{}, err
	}
	tx, _ := platform.Session(ctx)
	state, err := preferenceResidency(ctx, tx, s)
	if err != nil {
		return domain.CurrentPreference{}, err
	}
	var cutoff time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&cutoff); err != nil {
		return domain.CurrentPreference{}, err
	}
	if state == "" {
		return domain.CurrentPreference{Availability: "not_initialized", SourceManifest: domain.SourceManifest{Sources: []domain.SourceRef{}}, Watermark: domain.Watermark{CutoffAt: cutoff}}, nil
	}
	var enabled, ready bool
	var epoch uint64
	if err = tx.QueryRow(ctx, `SELECT learning_enabled,read_ready,suppression_epoch FROM dreamecho_memory.account_governance WHERE `+whereAccount+` FOR SHARE`, accountArgs(s)...).Scan(&enabled, &ready, &epoch); err != nil {
		return domain.CurrentPreference{}, preferenceMissing(err, domain.ErrPreferenceUnmigrated)
	}
	if !enabled || !ready {
		return domain.CurrentPreference{}, domain.ErrPreferenceNotReady
	}
	state, err = preferenceResidency(ctx, tx, s)
	if err != nil {
		return domain.CurrentPreference{}, err
	}
	if state == "PROVEN_EMPTY" {
		return domain.CurrentPreference{Availability: "not_initialized", SourceManifest: domain.SourceManifest{Sources: []domain.SourceRef{}}, Watermark: domain.Watermark{CutoffAt: cutoff}}, nil
	}
	var operation string
	if err = tx.QueryRow(ctx, `SELECT current_operation_id FROM dreamecho_memory.account_preference_heads WHERE `+whereAccount, accountArgs(s)...).Scan(&operation); err != nil {
		return domain.CurrentPreference{}, preferenceMissing(err, domain.ErrPreferenceUnmigrated)
	}
	record, err := scanPreference(tx.QueryRow(ctx, `SELECT `+preferenceColumns+` FROM dreamecho_memory.account_preference_commands WHERE `+whereAccount+` AND operation_id=$4`, accountArgs(s, operation)...))
	if err != nil {
		return domain.CurrentPreference{}, preferenceMissing(err, domain.ErrPreferenceUnmigrated)
	}
	if record.governance.SuppressionEpoch != epoch {
		return domain.CurrentPreference{}, domain.ErrPreferenceNotReady
	}
	if record.receipt.OperationType == domain.PreferenceForgetOperation {
		manifest, e := makeManifest([]domain.SourceRef{}, record.governance)
		if e != nil {
			return domain.CurrentPreference{}, e
		}
		return domain.CurrentPreference{Availability: "cleared", ProfileID: record.profileID, ProfileRevision: record.receipt.ProfileRevision, SourceManifest: manifest, GovernanceRevision: record.governance, Watermark: domain.Watermark{SourceSequence: record.sourceSequence, ProfileRevision: record.receipt.ProfileRevision, GovernanceRevision: record.governance, CutoffAt: record.receipt.CreatedAt}}, nil
	}
	var text string
	var at time.Time
	if err = tx.QueryRow(ctx, `SELECT s.private_body,f.recorded_at FROM dreamecho_memory.account_sources s JOIN dreamecho_memory.account_preference_facts f USING(tenant_id,principal_id,region,source_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.source_id=$4 AND s.lifecycle='ACTIVE' AND f.fact_id=$5 AND f.body_state='ACTIVE' AND f.text_value=s.private_body AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions x WHERE x.tenant_id=s.tenant_id AND x.principal_id=s.principal_id AND x.region=s.region AND x.active AND x.purpose='profile_personalization' AND (x.source_id=s.source_id OR x.facet IN('address','*')))`, accountArgs(s, record.receipt.SourceID, record.receipt.FactID)...).Scan(&text, &at); err != nil {
		return domain.CurrentPreference{}, preferenceMissing(err, domain.ErrPreferenceNotReady)
	}
	manifest, err := makeManifest([]domain.SourceRef{record.source()}, record.governance)
	if err != nil {
		return domain.CurrentPreference{}, err
	}
	return domain.CurrentPreference{Availability: "available", ProfileID: record.profileID, ProfileRevision: record.receipt.ProfileRevision, Fact: &domain.AddressPreferenceFact{FactID: record.receipt.FactID, Source: record.source(), Text: text, Revision: 1, RecordedAt: at}, SourceManifest: manifest, GovernanceRevision: record.governance, Watermark: domain.Watermark{SourceSequence: record.sourceSequence, ProfileRevision: record.receipt.ProfileRevision, GovernanceRevision: record.governance, CutoffAt: record.receipt.CreatedAt}}, nil
}
func (r *Repository) ReadPreferenceSource(ctx context.Context, s domain.AccountScope, q domain.PreferenceSourceQuery) (domain.PreferenceSourceResult, error) {
	out := domain.PreferenceSourceResult{Availability: "unavailable", FactID: q.FactID, SourceID: q.Source.SourceID}
	current, err := r.CurrentPreference(ctx, s)
	if errors.Is(err, domain.ErrPreferenceNotReady) || errors.Is(err, domain.ErrPreferenceUnmigrated) || errors.Is(err, domain.ErrPreferenceRegionMismatch) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if current.Fact == nil || current.Fact.FactID != q.FactID || current.Fact.Source != q.Source {
		return out, nil
	}
	out.Availability = "available"
	out.Text = current.Fact.Text
	out.Source = current.Fact.Source
	out.RecordedAt = current.Fact.RecordedAt
	return out, nil
}
