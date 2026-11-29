package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

type PerformancePolicyCatalogStore struct{}

func NewPerformancePolicyCatalogStore() *PerformancePolicyCatalogStore {
	return &PerformancePolicyCatalogStore{}
}

var _ ports.PerformancePolicyCatalogStore = (*PerformancePolicyCatalogStore)(nil)

func policyExecutor(ctx context.Context, s domain.Scope) (platform.Executor, error) {
	if !domain.ValidPerformancePolicyScope(s) {
		return nil, domain.ErrPerformancePolicyInvalid
	}
	return platform.Session(ctx)
}
func policyMissing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrPerformancePolicyNotFound
	}
	return err
}
func (*PerformancePolicyCatalogStore) LockCatalog(ctx context.Context, s domain.Scope, epoch, version uint64) error {
	tx, err := policyExecutor(ctx, s)
	if err != nil {
		return err
	}
	if epoch > domain.MaxPerformancePolicyRevision || version < 1 || version > domain.MaxPerformancePolicyRevision {
		return domain.ErrPerformancePolicyInvalid
	}
	_, err = tx.Exec(ctx, `SELECT dreamecho_operations.lock_performance_policy_operator($1,$2,$3,$4)`, s.TenantID, s.Region, epoch, version)
	return err
}

const policyMetadataColumns = "r.policy_id,r.revision,r.content_hash,r.etag,r.published_by,r.published_at"

func (*PerformancePolicyCatalogStore) GetCurrent(ctx context.Context, s domain.Scope) (domain.PerformancePolicySnapshot, error) {
	tx, err := policyExecutor(ctx, s)
	if err != nil {
		return domain.PerformancePolicySnapshot{}, err
	}
	var v domain.PerformancePolicySnapshot
	var raw string
	err = tx.QueryRow(ctx, `SELECT `+policyMetadataColumns+`,b.definition_json FROM dreamecho_operations.performance_policy_heads h JOIN dreamecho_operations.performance_policy_revisions r USING(tenant_id,region,policy_id,revision,operation_id) JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash) WHERE h.tenant_id=$1 AND h.region=$2`, s.TenantID, s.Region).Scan(&v.Metadata.PolicyID, &v.Metadata.Revision, &v.Metadata.ContentHash, &v.Metadata.ETag, &v.Metadata.PublishedBy, &v.Metadata.PublishedAt, &raw)
	if err != nil {
		return v, policyMissing(err)
	}
	v.Metadata.PublishedAt = v.Metadata.PublishedAt.UTC()
	v.DefinitionJSON = []byte(raw)
	return v, v.Validate()
}
func (*PerformancePolicyCatalogStore) InspectOriginal(ctx context.Context, s domain.Scope, q domain.PerformancePolicyOriginalQuery) (domain.PerformancePolicyWrite, error) {
	if q.Validate() != nil {
		return domain.PerformancePolicyWrite{}, domain.ErrPerformancePolicyInvalid
	}
	tx, err := policyExecutor(ctx, s)
	if err != nil {
		return domain.PerformancePolicyWrite{}, err
	}
	var v domain.PerformancePolicyWrite
	var raw string
	var previous *uint64
	r := &v.Receipt
	m := &v.Snapshot.Metadata
	err = tx.QueryRow(ctx, `SELECT c.operation_id,c.operation_kind,c.idempotency_key,c.request_fingerprint,c.previous_revision,`+policyMetadataColumns+`,b.definition_json FROM dreamecho_operations.performance_policy_commands c JOIN dreamecho_operations.performance_policy_revisions r USING(tenant_id,region,policy_id,revision,operation_id) JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash) WHERE c.tenant_id=$1 AND c.region=$2 AND c.principal_id=$3 AND c.idempotency_key=$4`, s.TenantID, s.Region, s.PrincipalID, q.IdempotencyKey).Scan(&r.OperationID, &r.OperationType, &r.IdempotencyKey, &r.RequestFingerprint, &previous, &m.PolicyID, &m.Revision, &m.ContentHash, &m.ETag, &m.PublishedBy, &m.PublishedAt, &raw)
	if err != nil {
		return v, policyMissing(err)
	}
	r.TargetID = m.PolicyID
	if r.OperationType == domain.PerformancePolicyCreate {
		r.TargetID = "performance-policies"
	}
	if r.OperationType != q.OperationType || r.TargetID != q.TargetID || r.RequestFingerprint != q.RequestFingerprint {
		return domain.PerformancePolicyWrite{}, domain.ErrPerformancePolicyConflict
	}
	m.PublishedAt = m.PublishedAt.UTC()
	r.Metadata = *m
	v.Snapshot.DefinitionJSON = []byte(raw)
	v.Replayed = true
	if previous != nil {
		p := new(domain.PerformancePolicyMetadata)
		err = tx.QueryRow(ctx, `SELECT `+policyMetadataColumns+` FROM dreamecho_operations.performance_policy_revisions r WHERE r.tenant_id=$1 AND r.region=$2 AND r.policy_id=$3 AND r.revision=$4`, s.TenantID, s.Region, m.PolicyID, *previous).Scan(&p.PolicyID, &p.Revision, &p.ContentHash, &p.ETag, &p.PublishedBy, &p.PublishedAt)
		if err != nil {
			return domain.PerformancePolicyWrite{}, err
		}
		p.PublishedAt = p.PublishedAt.UTC()
		r.PreviousMetadata = p
	}
	return v, v.Snapshot.Validate()
}
func (st *PerformancePolicyCatalogStore) Write(ctx context.Context, s domain.Scope, p domain.PersistPerformancePolicy) (domain.PerformancePolicyWrite, error) {
	empty := domain.PerformancePolicyWrite{}
	c := p.Command
	if p.Kind != domain.PerformancePolicyCreate && p.Kind != domain.PerformancePolicyUpdate {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	if !domain.ValidPerformancePolicyID(c.PolicyID, "policy") || !domain.ValidPerformancePolicyID(c.OperationID, "operation") {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	if err := st.LockCatalog(ctx, s, c.SessionEpoch, c.AuthorizationVersion); err != nil {
		return empty, err
	}
	target := c.PolicyID
	if p.Kind == domain.PerformancePolicyCreate {
		target = "performance-policies"
	}
	q := domain.PerformancePolicyOriginalQuery{OperationType: p.Kind, TargetID: target, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: p.Decoded.RequestFingerprint}
	if v, err := st.InspectOriginal(ctx, s, q); err == nil {
		return v, nil
	} else if !errors.Is(err, domain.ErrPerformancePolicyNotFound) {
		return empty, err
	}
	current, err := st.GetCurrent(ctx, s)
	meta := domain.PerformancePolicyMetadata{PolicyID: c.PolicyID, Revision: 1, ContentHash: p.Decoded.ContentHash, PublishedBy: s.PrincipalID}
	var previous any
	var tag any
	if p.Kind == domain.PerformancePolicyCreate {
		if err == nil {
			return empty, domain.ErrPerformancePolicyAlreadyExists
		}
		if !errors.Is(err, domain.ErrPerformancePolicyNotFound) {
			return empty, err
		}
	} else {
		if err != nil {
			return empty, err
		}
		if current.Metadata.PolicyID != c.PolicyID {
			return empty, domain.ErrPerformancePolicyNotFound
		}
		if current.Metadata.ETag != c.IfMatch {
			return empty, domain.ErrPerformancePolicyETagConflict
		}
		if current.Metadata.Revision >= domain.MaxPerformancePolicyRevision {
			return empty, domain.ErrPerformancePolicyRevisionExhausted
		}
		meta.Revision = current.Metadata.Revision + 1
		previous = current.Metadata.Revision
		tag = c.IfMatch
	}
	body := p.Decoded.CanonicalDefinitionJSON
	if !json.Valid(body) || len(body) > domain.MaxPerformancePolicyBytes || domain.PerformancePolicyRawHash(body) != meta.ContentHash {
		return empty, domain.ErrPerformancePolicyInvalid
	}
	fingerprint := p.Decoded.RequestFingerprint
	tx, err := policyExecutor(ctx, s)
	if err != nil {
		return empty, err
	}
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&meta.PublishedAt); err != nil {
		return empty, err
	}
	meta.PublishedAt = meta.PublishedAt.UTC()
	meta.ETag = domain.PerformancePolicyETag(meta)
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_bodies(tenant_id,region,content_hash,definition_json)VALUES($1,$2,$3,$4)ON CONFLICT DO NOTHING`, s.TenantID, s.Region, meta.ContentHash, string(body)); err != nil {
		return empty, err
	}
	var stored string
	if err = tx.QueryRow(ctx, `SELECT definition_json FROM dreamecho_operations.performance_policy_bodies WHERE tenant_id=$1 AND region=$2 AND content_hash=$3`, s.TenantID, s.Region, meta.ContentHash).Scan(&stored); err != nil {
		return empty, err
	}
	if stored != string(body) {
		return empty, domain.ErrPerformancePolicyUnavailable
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision,content_hash,etag,published_by,published_at,operation_id,operation_kind)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, s.TenantID, s.Region, meta.PolicyID, meta.Revision, meta.ContentHash, meta.ETag, meta.PublishedBy, meta.PublishedAt, c.OperationID, p.Kind); err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_commands(tenant_id,region,principal_id,operation_id,operation_kind,idempotency_key,request_fingerprint,policy_id,previous_revision,previous_etag,revision,accepted_session_epoch,accepted_authorization_version,published_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, s.TenantID, s.Region, s.PrincipalID, c.OperationID, p.Kind, c.IdempotencyKey, fingerprint, c.PolicyID, previous, tag, meta.Revision, c.SessionEpoch, c.AuthorizationVersion, meta.PublishedAt); err != nil {
		return empty, err
	}
	if previous == nil {
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_heads(tenant_id,region,policy_id,revision,operation_id)VALUES($1,$2,$3,$4,$5)`, s.TenantID, s.Region, meta.PolicyID, meta.Revision, c.OperationID)
	} else {
		var changed int64
		result, e := tx.Exec(ctx, `UPDATE dreamecho_operations.performance_policy_heads SET revision=$4,operation_id=$5 WHERE tenant_id=$1 AND region=$2 AND policy_id=$3 AND revision=$6`, s.TenantID, s.Region, meta.PolicyID, meta.Revision, c.OperationID, previous)
		err = e
		if err == nil {
			changed = result.RowsAffected()
			if changed != 1 {
				err = domain.ErrPerformancePolicyETagConflict
			}
		}
	}
	if err != nil {
		return empty, err
	}
	result, err := st.InspectOriginal(ctx, s, q)
	result.Replayed = false
	return result, err
}
