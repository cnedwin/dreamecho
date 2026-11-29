package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// PerformanceAccountStore has no pool/transaction ownership or financial path.
type PerformanceAccountStore struct{}

func NewPerformanceAccountStore() *PerformanceAccountStore { return &PerformanceAccountStore{} }

var _ ports.PerformanceAccountStore = (*PerformanceAccountStore)(nil)

var performanceOriginalKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var performanceOperationID = regexp.MustCompile(`^de_operation_[0-9a-hjkmnp-tv-z]{26}$`)
var performancePeriodID = regexp.MustCompile(`^de_entitlement_period_[0-9a-hjkmnp-tv-z]{26}$`)
var performanceDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func performanceRawHash(raw []byte) string {
	h := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(h[:])
}
func performanceScope(a domain.PerformanceActor, p string) (string, error) {
	raw, e := json.Marshal(map[string]string{"tenantId": a.TenantID, "principalId": p, "region": a.Region})
	if e != nil {
		return "", e
	}
	return wire.CanonicalHash(raw)
}
func performanceCanonical(raw []byte, max int) error {
	if len(raw) == 0 || len(raw) > max {
		return domain.ErrPerformanceAccountInvalid
	}
	h, e := wire.CanonicalHash(raw)
	if e != nil || h != performanceRawHash(raw) {
		return domain.ErrPerformanceAccountInvalid
	}
	return nil
}
func performanceExecutor(ctx context.Context, a domain.PerformanceActor) (platform.Executor, error) {
	if domain.ValidatePerformanceActor(a) != nil {
		return nil, domain.ErrPerformanceAccountInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var same bool
	e = tx.QueryRow(ctx, `SELECT nullif(current_setting('dreamecho.tenant_id',true),'')=$1 AND nullif(current_setting('dreamecho.principal_id',true),'')=$2 AND nullif(current_setting('dreamecho.region',true),'')=$3`, a.TenantID, a.PrincipalID, a.Region).Scan(&same)
	if e != nil {
		return nil, e
	}
	if !same {
		return nil, domain.ErrPerformanceAccountInvalid
	}
	return tx, nil
}
func (*PerformanceAccountStore) LockAccount(ctx context.Context, a domain.PerformanceActor, target string, mode domain.AccountLockMode) error {
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return e
	}
	if mode != domain.AccountReadLock && mode != domain.AccountWriteLock {
		return domain.ErrPerformanceAccountInvalid
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_account($1,$2,$3,$4,$5,$6,$7)`, a.TenantID, target, a.Region, a.RequiredRole, a.SessionEpoch, a.AuthorizationVersion, mode == domain.AccountWriteLock)
	if e != nil {
		return e
	}
	suffix := " FOR SHARE"
	if mode == domain.AccountWriteLock {
		suffix = " FOR UPDATE"
	}
	var revision uint64
	e = tx.QueryRow(ctx, `SELECT entitlement_revision FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`+suffix, a.TenantID, target, a.Region).Scan(&revision)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	return e
}
func (*PerformanceAccountStore) ReadClock(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), e
}
func (s *PerformanceAccountStore) ReadAccount(ctx context.Context, a domain.PerformanceActor, target string) (domain.PerformanceAccountRows, error) {
	var out domain.PerformanceAccountRows
	if e := s.LockAccount(ctx, a, target, domain.AccountReadLock); e != nil {
		return out, e
	}
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	out.TargetPrincipalID = target
	out.OwnerScopeHash, e = performanceScope(a, target)
	if e != nil {
		return out, e
	}
	out.Control.OwnerScopeHash = out.OwnerScopeHash
	out.Control.RetainedPeriodOperationIDs = []string{}
	out.Periods = []domain.PerformanceEntitlementPeriod{}
	c := &out.Control
	e = tx.QueryRow(ctx, `SELECT owner_scope_hash,entitlement_revision,entitlement_event_operation_id,preference_revision,preference_operation_id,retained_period_operation_ids FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, a.TenantID, target, a.Region).Scan(&c.OwnerScopeHash, &c.EntitlementRevision, &c.EntitlementOperationID, &c.PreferenceRevision, &c.PreferenceOperationID, &c.RetainedPeriodOperationIDs)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	c.Exists = true
	if c.OwnerScopeHash != out.OwnerScopeHash || len(c.RetainedPeriodOperationIDs) > 128 {
		return out, domain.ErrPerformanceAccountUnavailable
	}
	rows, e := tx.Query(ctx, `SELECT g.operation_id,g.event_json,g.event_hash,z.event_json,z.event_hash FROM dreamecho_commerce.performance_entitlement_events g LEFT JOIN dreamecho_commerce.performance_entitlement_events z ON z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.revoked_grant_operation_id=g.operation_id WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.operation_id=ANY($4) AND g.event_kind='grant' ORDER BY g.operation_id`, a.TenantID, target, a.Region, c.RetainedPeriodOperationIDs)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var p domain.PerformanceEntitlementPeriod
		var raw, h string
		var rev, revHash *string
		if e = rows.Scan(&p.GrantOperationID, &raw, &h, &rev, &revHash); e != nil {
			return out, e
		}
		if performanceRawHash([]byte(raw)) != h || json.Unmarshal([]byte(raw), &p.Grant) != nil {
			return out, domain.ErrPerformanceAccountUnavailable
		}
		if rev != nil {
			p.Revocation = new(domain.AccountEntitlementEvent)
			if revHash == nil || performanceRawHash([]byte(*rev)) != *revHash || json.Unmarshal([]byte(*rev), p.Revocation) != nil {
				return out, domain.ErrPerformanceAccountUnavailable
			}
		}
		p.GrantEventJSON = []byte(raw)
		if rev != nil {
			p.RevocationEventJSON = []byte(*rev)
		}
		out.Periods = append(out.Periods, p)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Periods) != len(c.RetainedPeriodOperationIDs) {
		return out, domain.ErrPerformanceAccountUnavailable
	}
	if c.PreferenceRevision > 0 {
		var def, h, tag string
		var at time.Time
		e = tx.QueryRow(ctx, `SELECT definition_json,content_hash,etag,updated_at FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND revision=$4 AND operation_id=$5`, a.TenantID, target, a.Region, c.PreferenceRevision, c.PreferenceOperationID).Scan(&def, &h, &tag, &at)
		if e != nil {
			return out, e
		}
		p := new(domain.PerformancePreferenceSnapshot)
		if performanceRawHash([]byte(def)) != h || json.Unmarshal([]byte(def), &p.Definition) != nil {
			return out, domain.ErrPerformanceAccountUnavailable
		}
		stamp := at.UTC().Format(time.RFC3339Nano)
		p.Metadata = domain.PerformancePreferenceMetadata{PrincipalID: target, Revision: c.PreferenceRevision, ContentHash: h, ETag: tag, UpdatedAt: &stamp, OwnerScopeHash: out.OwnerScopeHash}
		out.Preferences = p
		out.PreferenceDefinitionJSON = []byte(def)
	}
	return out, nil
}
func (s *PerformanceAccountStore) ReadPeriod(ctx context.Context, a domain.PerformanceActor, target, id string) (domain.PerformanceEntitlementPeriod, error) {
	var out domain.PerformanceEntitlementPeriod
	if !performancePeriodID.MatchString(id) {
		return out, domain.ErrPerformanceAccountInvalid
	}
	if e := s.LockAccount(ctx, a, target, domain.AccountReadLock); e != nil {
		return out, e
	}
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	var raw, h string
	var rev, rh *string
	e = tx.QueryRow(ctx, `SELECT g.operation_id,g.event_json,g.event_hash,z.event_json,z.event_hash FROM dreamecho_commerce.performance_entitlement_events g LEFT JOIN dreamecho_commerce.performance_entitlement_events z ON z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.revoked_grant_operation_id=g.operation_id WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.grant_period_id=$4 AND g.event_kind='grant'`, a.TenantID, target, a.Region, id).Scan(&out.GrantOperationID, &raw, &h, &rev, &rh)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.ErrPerformanceAccountNotFound
	}
	if e != nil {
		return out, e
	}
	if performanceRawHash([]byte(raw)) != h || json.Unmarshal([]byte(raw), &out.Grant) != nil {
		return out, domain.ErrPerformanceAccountUnavailable
	}
	if rev != nil {
		out.Revocation = new(domain.AccountEntitlementEvent)
		if rh == nil || performanceRawHash([]byte(*rev)) != *rh || json.Unmarshal([]byte(*rev), out.Revocation) != nil {
			return out, domain.ErrPerformanceAccountUnavailable
		}
	}
	out.GrantEventJSON = []byte(raw)
	if rev != nil {
		out.RevocationEventJSON = []byte(*rev)
	}
	return out, nil
}
func (s *PerformanceAccountStore) InspectOriginal(ctx context.Context, a domain.PerformanceActor, q domain.PerformanceAccountOriginalQuery) (domain.PerformanceAccountOriginal, error) {
	var out domain.PerformanceAccountOriginal
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	role := "OPERATOR"
	scope := q.IssuerScopeHash
	if q.OperationType == "performance_preferences.replace" {
		role = "PLAYER"
		scope = q.OwnerScopeHash
	}
	if q.OperationType != "entitlement.grant" && q.OperationType != "entitlement.revoke" && q.OperationType != "performance_preferences.replace" || a.RequiredRole != role || !performanceOriginalKey.MatchString(q.IdempotencyKey) || !performanceDigest.MatchString(q.RequestFingerprint) {
		return out, domain.ErrPerformanceAccountInvalid
	}
	want, e := performanceScope(a, a.PrincipalID)
	if e != nil {
		return out, e
	}
	if scope != want {
		return out, domain.ErrPerformanceAccountConflict
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_account_actor($1,$2,$3,$4,$5)`, a.TenantID, a.Region, role, a.SessionEpoch, a.AuthorizationVersion); e != nil {
		return out, e
	}
	var request, response string
	e = tx.QueryRow(ctx, `SELECT operation_kind,target_id,idempotency_key,request_fingerprint,target_principal_id,owner_scope_hash,issuer_scope_hash,if_match,request_json,response_json,response_hash FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=$1 AND region=$2 AND issuer_principal_id=$3 AND idempotency_key=$4`, a.TenantID, a.Region, a.PrincipalID, q.IdempotencyKey).Scan(&out.OperationType, &out.TargetID, &out.IdempotencyKey, &out.RequestFingerprint, &out.TargetPrincipalID, &out.OwnerScopeHash, &out.IssuerScopeHash, &out.IfMatch, &request, &response, &out.ResponseHash)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if out.OperationType != q.OperationType || out.TargetID != q.TargetID || out.RequestFingerprint != q.RequestFingerprint || out.IssuerScopeHash != want || (role == "PLAYER" && out.OwnerScopeHash != want) {
		return domain.PerformanceAccountOriginal{}, domain.ErrPerformanceAccountConflict
	}
	if performanceRawHash([]byte(response)) != out.ResponseHash || performanceCanonical([]byte(response), 65536) != nil || performanceCanonical([]byte(request), 16384) != nil {
		return out, domain.ErrPerformanceAccountUnavailable
	}
	out.Located = true
	out.CanonicalRequestJSON = []byte(request)
	out.CanonicalResponseJSON = []byte(response)
	return out, nil
}

func performancePointerEqual(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
func performanceControlEqual(a, b domain.PerformanceAccountControl) bool {
	return a.Exists == b.Exists && a.OwnerScopeHash == b.OwnerScopeHash && a.EntitlementRevision == b.EntitlementRevision && a.PreferenceRevision == b.PreferenceRevision && performancePointerEqual(a.EntitlementOperationID, b.EntitlementOperationID) && performancePointerEqual(a.PreferenceOperationID, b.PreferenceOperationID) && slices.Equal(a.RetainedPeriodOperationIDs, b.RetainedPeriodOperationIDs)
}
func (s *PerformanceAccountStore) prepareWrite(ctx context.Context, a domain.PerformanceActor, r domain.PerformanceAccountWriteRecord, kind string) (domain.PerformanceAccountOriginal, error) {
	var empty domain.PerformanceAccountOriginal
	role := "OPERATOR"
	if kind == "performance_preferences.replace" {
		role = "PLAYER"
	}
	if r.OperationType != kind || a.RequiredRole != role || !performanceOperationID.MatchString(r.OperationID) || !performanceOriginalKey.MatchString(r.IdempotencyKey) || !performanceDigest.MatchString(r.RequestFingerprint) || r.RecordedAt.IsZero() || performanceCanonical(r.CanonicalRequestJSON, 16384) != nil || performanceCanonical(r.CanonicalResponseJSON, 65536) != nil || r.ResponseHash != performanceRawHash(r.CanonicalResponseJSON) {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	owner, e := performanceScope(a, r.TargetPrincipalID)
	if e != nil {
		return empty, e
	}
	issuer, e := performanceScope(a, a.PrincipalID)
	if e != nil {
		return empty, e
	}
	if r.OwnerScopeHash != owner || r.IssuerScopeHash != issuer {
		return empty, domain.ErrPerformanceAccountConflict
	}
	if e = s.LockAccount(ctx, a, r.TargetPrincipalID, domain.AccountWriteLock); e != nil {
		return empty, e
	}
	q := domain.PerformanceAccountOriginalQuery{OperationType: kind, TargetID: r.TargetID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: r.RequestFingerprint, OwnerScopeHash: owner, IssuerScopeHash: issuer}
	original, e := s.InspectOriginal(ctx, a, q)
	if e != nil || original.Located {
		return original, e
	}
	rows, e := s.ReadAccount(ctx, a, r.TargetPrincipalID)
	if e != nil {
		return empty, e
	}
	if !performanceControlEqual(rows.Control, r.ExpectedControl) {
		if kind == "performance_preferences.replace" {
			return empty, domain.ErrPerformancePreferenceConflict
		}
		return empty, domain.ErrPerformanceEntitlementConflict
	}
	if r.NextControl.OwnerScopeHash != owner || !r.NextControl.Exists || len(r.NextControl.RetainedPeriodOperationIDs) > 128 {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	if r.NextControl.EntitlementRevision > domain.MaxPerformanceAccountCounter || r.NextControl.PreferenceRevision > domain.MaxPerformanceAccountCounter {
		return empty, domain.ErrPerformanceAccountExhausted
	}
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return empty, e
	}
	flag := "off"
	if r.AllowDevelopmentFixtureBenefits {
		flag = "on"
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.performance_fixture_origin_enabled',$1,true)`, flag); e != nil {
		return empty, e
	}
	if !rows.Control.Exists {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_account_controls(tenant_id,principal_id,region,owner_scope_hash,entitlement_revision,preference_revision,retained_period_operation_ids)VALUES($1,$2,$3,$4,0,0,ARRAY[]::text[])`, a.TenantID, r.TargetPrincipalID, a.Region, owner)
		if e != nil {
			var server *pgconn.PgError
			if errors.As(e, &server) && server.Code == "23503" {
				return empty, domain.ErrPerformanceAccountNotFound
			}
			return empty, e
		}
	}
	return empty, nil
}
func performanceEntitlementResult(raw []byte, h string) (domain.AccountEntitlementWrite, error) {
	var out domain.AccountEntitlementWrite
	if json.Unmarshal(raw, &out) != nil {
		return out, domain.ErrPerformanceAccountUnavailable
	}
	out.CanonicalResponseJSON = append([]byte{}, raw...)
	out.ResponseHash = h
	return out, nil
}
func performancePreferenceResult(raw []byte, h string) (domain.PerformancePreferenceWrite, error) {
	var out domain.PerformancePreferenceWrite
	if json.Unmarshal(raw, &out) != nil {
		return out, domain.ErrPerformanceAccountUnavailable
	}
	out.CanonicalResponseJSON = append([]byte{}, raw...)
	out.ResponseHash = h
	return out, nil
}

func (s *PerformanceAccountStore) WriteGrant(ctx context.Context, a domain.PerformanceActor, p domain.PersistEntitlementGrant) (domain.AccountEntitlementWrite, error) {
	var empty domain.AccountEntitlementWrite
	r := p.Record
	old, e := s.prepareWrite(ctx, a, r, "entitlement.grant")
	if e != nil {
		return empty, e
	}
	if old.Located {
		return performanceEntitlementResult(old.CanonicalResponseJSON, old.ResponseHash)
	}
	if performanceCanonical(p.EventJSON, 65536) != nil || performanceCanonical(p.BenefitsJSON, 32768) != nil {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	var event domain.AccountEntitlementEvent
	if json.Unmarshal(p.EventJSON, &event) != nil {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	_, e = domain.ParsePerformanceTimestamp(event.ValidFrom)
	if e != nil {
		return empty, e
	}
	_, e = domain.ParsePerformanceTimestamp(event.ValidUntil)
	if e != nil {
		return empty, e
	}
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return empty, e
	}
	// Bind the original UTC strings so PostgreSQL parses both projections exactly
	// as its raw-event guard does. pgx binary time.Time encoding truncates nanos.
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id,issuer_principal_id,owner_scope_hash,issuer_scope_hash,entitlement_revision,event_kind,grant_period_id,grant_origin,valid_from,valid_until,event_json,event_hash,source_policy_id,source_policy_revision,source_policy_hash,benefits_json,benefits_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'grant',$9,$10,$11::text::timestamptz,$12::text::timestamptz,$13,$14,$15,$16,$17,$18,$19)`, a.TenantID, r.TargetPrincipalID, a.Region, r.OperationID, a.PrincipalID, r.OwnerScopeHash, r.IssuerScopeHash, r.NextControl.EntitlementRevision, event.PeriodID, event.Origin, event.ValidFrom, event.ValidUntil, string(p.EventJSON), performanceRawHash(p.EventJSON), p.SourcePolicy.PolicyID, p.SourcePolicy.Revision, p.SourcePolicy.ContentHash, string(p.BenefitsJSON), performanceRawHash(p.BenefitsJSON))
	if e != nil {
		return empty, e
	}
	if e = s.finishWrite(ctx, a, r); e != nil {
		return empty, e
	}
	return performanceEntitlementResult(r.CanonicalResponseJSON, r.ResponseHash)
}
func (s *PerformanceAccountStore) WriteRevocation(ctx context.Context, a domain.PerformanceActor, p domain.PersistEntitlementRevocation) (domain.AccountEntitlementWrite, error) {
	var empty domain.AccountEntitlementWrite
	r := p.Record
	old, e := s.prepareWrite(ctx, a, r, "entitlement.revoke")
	if e != nil {
		return empty, e
	}
	if old.Located {
		return performanceEntitlementResult(old.CanonicalResponseJSON, old.ResponseHash)
	}
	if performanceCanonical(p.EventJSON, 65536) != nil {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	var event domain.AccountEntitlementEvent
	if json.Unmarshal(p.EventJSON, &event) != nil {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	at, e := domain.ParsePerformanceTimestamp(event.EffectiveAt)
	if e != nil {
		return empty, e
	}
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return empty, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id,issuer_principal_id,owner_scope_hash,issuer_scope_hash,entitlement_revision,event_kind,revoked_grant_operation_id,effective_at,event_json,event_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'revoke',$9,$10,$11,$12)`, a.TenantID, r.TargetPrincipalID, a.Region, r.OperationID, a.PrincipalID, r.OwnerScopeHash, r.IssuerScopeHash, r.NextControl.EntitlementRevision, p.RevokedGrantOperationID, at, string(p.EventJSON), performanceRawHash(p.EventJSON))
	if e != nil {
		return empty, e
	}
	if e = s.finishWrite(ctx, a, r); e != nil {
		return empty, e
	}
	return performanceEntitlementResult(r.CanonicalResponseJSON, r.ResponseHash)
}
func (s *PerformanceAccountStore) WritePreferences(ctx context.Context, a domain.PerformanceActor, p domain.PersistPerformancePreferences) (domain.PerformancePreferenceWrite, error) {
	var empty domain.PerformancePreferenceWrite
	r := p.Record
	old, e := s.prepareWrite(ctx, a, r, "performance_preferences.replace")
	if e != nil {
		return empty, e
	}
	if old.Located {
		return performancePreferenceResult(old.CanonicalResponseJSON, old.ResponseHash)
	}
	if performanceCanonical(p.DefinitionJSON, 8192) != nil || performanceCanonical(p.CanonicalCatalogJSON, 262144) != nil {
		return empty, domain.ErrPerformanceAccountInvalid
	}
	var id, revision, hash any
	if p.AcceptedPolicy != nil {
		id = p.AcceptedPolicy.PolicyID
		revision = p.AcceptedPolicy.Revision
		hash = p.AcceptedPolicy.ContentHash
	}
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return empty, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_preference_revisions(tenant_id,principal_id,region,revision,operation_id,owner_scope_hash,definition_json,content_hash,etag,updated_at,accepted_catalog_tag,accepted_entitlement_revision,accepted_policy_id,accepted_policy_revision,accepted_policy_hash,catalog_json,admission_valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, a.TenantID, r.TargetPrincipalID, a.Region, r.NextControl.PreferenceRevision, r.OperationID, r.OwnerScopeHash, string(p.DefinitionJSON), performanceRawHash(p.DefinitionJSON), p.Result.Snapshot.Metadata.ETag, r.RecordedAt, p.Result.Receipt.AcceptedCatalogTag, p.Result.Receipt.AcceptedEntitlementRevision, id, revision, hash, string(p.CanonicalCatalogJSON), p.AdmissionValidUntil)
	if e != nil {
		return empty, e
	}
	if e = s.finishWrite(ctx, a, r); e != nil {
		return empty, e
	}
	return performancePreferenceResult(r.CanonicalResponseJSON, r.ResponseHash)
}
func (s *PerformanceAccountStore) finishWrite(ctx context.Context, a domain.PerformanceActor, r domain.PerformanceAccountWriteRecord) error {
	tx, e := performanceExecutor(ctx, a)
	if e != nil {
		return e
	}
	var previousEnt, nextEnt, previousPref, nextPref any
	if r.OperationType == "performance_preferences.replace" {
		previousPref = r.ExpectedControl.PreferenceRevision
		nextPref = r.NextControl.PreferenceRevision
	} else {
		previousEnt = r.ExpectedControl.EntitlementRevision
		nextEnt = r.NextControl.EntitlementRevision
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_account_commands(tenant_id,region,issuer_principal_id,operation_id,target_principal_id,owner_scope_hash,issuer_scope_hash,operation_kind,target_id,idempotency_key,request_json,if_match,request_fingerprint,accepted_session_epoch,accepted_authorization_version,previous_entitlement_revision,result_entitlement_revision,previous_preference_revision,result_preference_revision,response_json,response_hash,recorded_at,allow_development_fixture_benefits)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)`, a.TenantID, a.Region, a.PrincipalID, r.OperationID, r.TargetPrincipalID, r.OwnerScopeHash, r.IssuerScopeHash, r.OperationType, r.TargetID, r.IdempotencyKey, string(r.CanonicalRequestJSON), r.IfMatch, r.RequestFingerprint, a.SessionEpoch, a.AuthorizationVersion, previousEnt, nextEnt, previousPref, nextPref, string(r.CanonicalResponseJSON), r.ResponseHash, r.RecordedAt, r.AllowDevelopmentFixtureBenefits)
	if e != nil {
		var server *pgconn.PgError
		if errors.As(e, &server) && server.Code == "23505" && server.ConstraintName == "performance_account_original_key" {
			return domain.ErrPerformanceAccountConflict
		}
		return e
	}
	var changed pgconn.CommandTag
	if r.OperationType == "performance_preferences.replace" {
		changed, e = tx.Exec(ctx, `UPDATE dreamecho_commerce.performance_account_controls SET preference_revision=$4,preference_operation_id=$5 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND preference_revision=$6 AND preference_operation_id IS NOT DISTINCT FROM $7 AND entitlement_revision=$8 AND entitlement_event_operation_id IS NOT DISTINCT FROM $9 AND retained_period_operation_ids=$10`, a.TenantID, r.TargetPrincipalID, a.Region, r.NextControl.PreferenceRevision, r.NextControl.PreferenceOperationID, r.ExpectedControl.PreferenceRevision, r.ExpectedControl.PreferenceOperationID, r.ExpectedControl.EntitlementRevision, r.ExpectedControl.EntitlementOperationID, r.ExpectedControl.RetainedPeriodOperationIDs)
	} else {
		changed, e = tx.Exec(ctx, `UPDATE dreamecho_commerce.performance_account_controls SET entitlement_revision=$4,entitlement_event_operation_id=$5,retained_period_operation_ids=$6 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND entitlement_revision=$7 AND entitlement_event_operation_id IS NOT DISTINCT FROM $8 AND preference_revision=$9 AND preference_operation_id IS NOT DISTINCT FROM $10 AND retained_period_operation_ids=$11`, a.TenantID, r.TargetPrincipalID, a.Region, r.NextControl.EntitlementRevision, r.NextControl.EntitlementOperationID, r.NextControl.RetainedPeriodOperationIDs, r.ExpectedControl.EntitlementRevision, r.ExpectedControl.EntitlementOperationID, r.ExpectedControl.PreferenceRevision, r.ExpectedControl.PreferenceOperationID, r.ExpectedControl.RetainedPeriodOperationIDs)
	}
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return domain.ErrPerformanceAccountConflict
	}
	return nil
}
