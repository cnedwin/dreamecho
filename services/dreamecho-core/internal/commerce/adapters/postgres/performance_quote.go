package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// PerformanceQuoteStore owns no pool, transaction, provider or funding path.
type PerformanceQuoteStore struct{}

func NewPerformanceQuoteStore() *PerformanceQuoteStore { return &PerformanceQuoteStore{} }

var _ ports.PerformanceQuoteStore = (*PerformanceQuoteStore)(nil)
var quoteQuotaKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func quoteScope(a domain.PerformanceChargeActor) (string, error) {
	raw, e := json.Marshal(map[string]string{"tenantId": a.TenantID, "principalId": a.PrincipalID, "region": a.Region})
	if e != nil {
		return "", e
	}
	return wire.CanonicalHash(raw)
}
func quoteExecutor(ctx context.Context, a domain.PerformanceChargeActor) (platform.Executor, error) {
	if a.RequiredRole != "PLAYER" && a.RequiredRole != "AUTHOR" || a.AuthorizationVersion == 0 || a.AuthorizationVersion > domain.MaxPerformanceAccountCounter || a.SessionEpoch > domain.MaxPerformanceAccountCounter {
		return nil, domain.ErrPerformanceQuoteInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.check_performance_quote_context($1,$2,$3,$4,$5),dreamecho_commerce.require_performance_quote_actor($6,$7,$8,$1,$9,$10)`, a.RequiredRole, a.Intent, a.PurposeKind, a.InstanceID, a.BranchID, a.TenantID, a.PrincipalID, a.Region, a.SessionEpoch, a.AuthorizationVersion); e != nil {
		return nil, e
	}
	return tx, nil
}
func quoteCanonical(raw []byte, max int) error {
	if len(raw) == 0 || len(raw) > max {
		return domain.ErrPerformanceQuoteInvalid
	}
	h, e := wire.CanonicalHash(raw)
	if e != nil || h != performanceRawHash(raw) {
		return domain.ErrPerformanceQuoteInvalid
	}
	return nil
}
func (*PerformanceQuoteStore) ReadPerformanceQuoteClock(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var at time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&at)
	return at.UTC(), e
}

// IssueQuote callers first retain the actual source/purpose prefix in their
// owning Core UOW. This guard serializes issuance after those controls; it does
// not acquire funding G or turn metadata inspection into fresh admission.
func (*PerformanceQuoteStore) LockPerformanceQuoteOwner(ctx context.Context, a domain.PerformanceChargeActor) error {
	tx, e := quoteExecutor(ctx, a)
	if e != nil {
		return e
	}
	if a.Intent != "quote_create" {
		return domain.ErrPerformanceQuoteInvalid
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_quote_owner($1,$2,$3,$4,$5,$6,$7,$8,$9)`, a.TenantID, a.PrincipalID, a.Region, a.RequiredRole, a.SessionEpoch, a.AuthorizationVersion, a.PurposeKind, a.InstanceID, a.BranchID)
	return e
}

func (*PerformanceQuoteStore) ReadPerformanceQuotaUsage(ctx context.Context, a domain.PerformanceChargeActor, keys []domain.PerformanceQuotaWindowKey) ([]domain.PerformanceQuotaUsage, error) {
	tx, e := quoteExecutor(ctx, a)
	if e != nil {
		return nil, e
	}
	if a.Intent == "quote_original" || len(keys) > 512 {
		return nil, domain.ErrPerformanceQuotaUnsupported
	}
	logical, kinds, starts := []string{}, []string{}, []string{}
	seen := map[string]bool{}
	pairs := map[string]int{}
	for _, k := range keys {
		start := k.StartsAt.UTC()
		end := start.AddDate(0, 0, 1)
		bit := 1
		if k.Kind == "month" {
			end = start.AddDate(0, 1, 0)
			bit = 2
		}
		id := k.LogicalKey + ":" + k.Kind
		if !quoteQuotaKey.MatchString(k.LogicalKey) || k.Kind != "day" && k.Kind != "month" || seen[id] || start.IsZero() || !start.Equal(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)) || k.Kind == "month" && start.Day() != 1 || !end.Equal(k.EndsAt) {
			return nil, domain.ErrPerformanceQuoteInvalid
		}
		seen[id] = true
		pairs[k.LogicalKey] |= bit
		logical, kinds, starts = append(logical, k.LogicalKey), append(kinds, k.Kind), append(starts, start.Format("2006-01-02"))
	}
	for _, pair := range pairs {
		if pair != 3 {
			return nil, domain.ErrPerformanceQuoteInvalid
		}
	}
	if len(pairs) > 256 {
		return nil, domain.ErrPerformanceQuotaUnsupported
	}
	// Relation/ACL readiness is checked even for an empty applicable key set.
	// An absent namespace or unauthorized actor must never become virtual zero.
	var installed int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_commerce.performance_quota_buckets WHERE false`).Scan(&installed); e != nil {
		return nil, errors.Join(domain.ErrPerformanceQuoteUnavailable, e)
	}
	rows, e := tx.Query(ctx, `WITH instant AS MATERIALIZED(SELECT clock_timestamp() AS at),wanted AS(SELECT * FROM unnest($4::text[],$5::text[],$6::date[])WITH ORDINALITY AS x(logical_key,kind,starts,n)) SELECT w.n,coalesce(b.hard_used,0),coalesce(b.hard_reserved,0),coalesce(b.free_used,0),coalesce(b.free_reserved,0),b.window_end,instant.at FROM wanted w CROSS JOIN instant LEFT JOIN dreamecho_commerce.performance_quota_buckets b ON b.tenant_id=$1 AND b.principal_id=$2 AND b.region=$3 AND b.logical_quota_key=w.logical_key AND b.calendar_kind=w.kind AND b.window_start=w.starts ORDER BY w.n`, a.TenantID, a.PrincipalID, a.Region, logical, kinds, starts)
	if e != nil {
		return nil, errors.Join(domain.ErrPerformanceQuoteUnavailable, e)
	}
	defer rows.Close()
	out := []domain.PerformanceQuotaUsage{}
	for rows.Next() {
		var ordinal uint64
		var u domain.PerformanceQuotaUsage
		var end *time.Time
		var now time.Time
		if e = rows.Scan(&ordinal, &u.HardUsed, &u.HardReserved, &u.FreeUsed, &u.FreeReserved, &end, &now); e != nil {
			return nil, errors.Join(domain.ErrPerformanceQuoteUnavailable, e)
		}
		if ordinal != uint64(len(out)+1) || ordinal > uint64(len(keys)) {
			return nil, domain.ErrPerformanceQuoteUnavailable
		}
		u.Window = keys[ordinal-1]
		current := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
		if u.Window.Kind == "month" {
			current = time.Date(current.Year(), current.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
		if !current.Equal(u.Window.StartsAt) || end != nil && !end.Equal(u.Window.EndsAt) || u.HardUsed > domain.MaxPerformanceAccountCounter || u.HardReserved > domain.MaxPerformanceAccountCounter || u.FreeUsed > domain.MaxPerformanceAccountCounter || u.FreeReserved > domain.MaxPerformanceAccountCounter || u.HardUsed > domain.MaxPerformanceAccountCounter-u.HardReserved || u.FreeUsed > domain.MaxPerformanceAccountCounter-u.FreeReserved || u.FreeUsed > u.HardUsed || u.FreeReserved > u.HardReserved {
			return nil, domain.ErrPerformanceQuoteUnavailable
		}
		out = append(out, u)
	}
	if e = rows.Err(); e != nil {
		return nil, errors.Join(domain.ErrPerformanceQuoteUnavailable, e)
	}
	if len(out) != len(keys) {
		return nil, domain.ErrPerformanceQuoteUnavailable
	}
	return out, nil
}

func quoteOriginal(ctx context.Context, tx platform.Executor, a domain.PerformanceChargeActor, q domain.PerformanceQuoteOriginalQuery) (domain.PerformanceQuoteOriginal, error) {
	var out domain.PerformanceQuoteOriginal
	scope, e := quoteScope(a)
	if e != nil {
		return out, e
	}
	if q.OwnerScopeHash != scope {
		return out, domain.ErrPerformanceQuoteConflict
	}
	if !performanceOriginalKey.MatchString(q.IdempotencyKey) || !performanceDigest.MatchString(q.RequestFingerprint) {
		return out, domain.ErrPerformanceQuoteInvalid
	}
	var opType, target, fp, request, response, rh, terms, th, private, ph string
	e = tx.QueryRow(ctx, `SELECT c.operation_type,c.target_id,c.request_fingerprint,c.request_json,c.response_json,c.response_hash,q.terms_json,q.terms_hash,q.private_json,q.private_hash FROM dreamecho_commerce.performance_retail_quote_commands c JOIN dreamecho_commerce.performance_retail_quotes q USING(tenant_id,principal_id,region,quote_id,operation_id) WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND c.operation_family='performance_retail_quote' AND c.idempotency_key=$4`, a.TenantID, a.PrincipalID, a.Region, q.IdempotencyKey).Scan(&opType, &target, &fp, &request, &response, &rh, &terms, &th, &private, &ph)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if opType != q.OperationType || target != q.TargetID || fp != q.RequestFingerprint {
		return out, domain.ErrPerformanceQuoteConflict
	}
	for _, b := range []struct {
		raw, hash string
		max       int
	}{{request, "", 16384}, {response, rh, 65536}, {terms, th, 65536}, {private, ph, 262144}} {
		if quoteCanonical([]byte(b.raw), b.max) != nil || b.hash != "" && performanceRawHash([]byte(b.raw)) != b.hash {
			return out, domain.ErrPerformanceQuoteUnavailable
		}
	}
	var snap domain.PerformanceQuotePrivateSnapshot
	r := &out.Record
	if json.Unmarshal([]byte(private), &snap) != nil || snap.SchemaVersion != "1" || json.Unmarshal([]byte(request), &r.Command.Request) != nil || json.Unmarshal([]byte(response), &r.Result) != nil {
		return out, domain.ErrPerformanceQuoteUnavailable
	}
	r.Actor, r.Approval, r.Plan, r.Usage = snap.Actor, snap.Approval, snap.Plan, snap.Usage
	r.Command.OperationType, r.Command.TargetID, r.Command.IdempotencyKey, r.Command.RequestFingerprint = opType, target, q.IdempotencyKey, fp
	r.Command.CanonicalRequestJSON = []byte(request)
	r.CanonicalTermsJSON, r.CanonicalPrivateJSON, r.CanonicalResponseJSON = []byte(terms), []byte(private), []byte(response)
	r.TermsHash, r.PrivateHash, r.ResponseHash = th, ph, rh
	r.Result.CanonicalResponseJSON, r.Result.ResponseHash = []byte(response), rh
	r.IssuedAt, e = domain.ParsePerformanceTimestamp(r.Result.Quote.Metadata.IssuedAt)
	if e != nil {
		return out, domain.ErrPerformanceQuoteUnavailable
	}
	r.ExpiresAt, e = domain.ParsePerformanceTimestamp(r.Result.Quote.Metadata.ExpiresAt)
	if e != nil {
		return out, domain.ErrPerformanceQuoteUnavailable
	}
	out.Located = true
	return out, nil
}
func (*PerformanceQuoteStore) InspectOriginalPerformanceQuote(ctx context.Context, a domain.PerformanceChargeActor, q domain.PerformanceQuoteOriginalQuery) (domain.PerformanceQuoteOriginal, error) {
	tx, e := quoteExecutor(ctx, a)
	if e != nil {
		return domain.PerformanceQuoteOriginal{}, e
	}
	if a.Intent != "quote_original" && a.Intent != "quote_create" {
		return domain.PerformanceQuoteOriginal{}, domain.ErrPerformanceQuoteInvalid
	}
	return quoteOriginal(ctx, tx, a, q)
}
func (s *PerformanceQuoteStore) AppendPerformanceQuote(ctx context.Context, a domain.PerformanceChargeActor, p domain.PersistPerformanceQuote) (domain.PerformanceQuoteOriginal, error) {
	var empty domain.PerformanceQuoteOriginal
	tx, e := quoteExecutor(ctx, a)
	if e != nil {
		return empty, e
	}
	if a.Intent != "quote_create" || p.Actor != a {
		return empty, domain.ErrPerformanceQuoteInvalid
	}
	q := domain.PerformanceQuoteOriginalQuery{OperationType: p.Command.OperationType, TargetID: p.Command.TargetID, IdempotencyKey: p.Command.IdempotencyKey, RequestFingerprint: p.Command.RequestFingerprint, OwnerScopeHash: p.Command.Request.OwnerScopeHash}
	if old, e := quoteOriginal(ctx, tx, a, q); e != nil || old.Located {
		return old, e
	}
	for _, raw := range []struct {
		b   []byte
		h   string
		max int
	}{{p.Command.CanonicalRequestJSON, "", 16384}, {p.CanonicalTermsJSON, p.TermsHash, 65536}, {p.CanonicalPrivateJSON, p.PrivateHash, 262144}, {p.CanonicalResponseJSON, p.ResponseHash, 65536}} {
		if quoteCanonical(raw.b, raw.max) != nil || raw.h != "" && raw.h != performanceRawHash(raw.b) {
			return empty, domain.ErrPerformanceQuoteInvalid
		}
	}
	// A direct fresh Append may not have called ReadFundingInputs. Acquire the
	// same source prefix before its first purpose/Branch/content/owner lock.
	// Exact originals above deliberately bypass this live source dependency.
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_quote_source($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.TenantID, a.PrincipalID, a.Region, a.RequiredRole, a.SessionEpoch, a.AuthorizationVersion, a.Intent, a.PurposeKind, a.InstanceID, a.BranchID); e != nil {
		return empty, e
	}
	flag := "off"
	if p.Approval.AllowDevelopmentFixtureBenefits {
		flag = "on"
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.performance_fixture_origin_enabled',$1,true)`, flag); e != nil {
		return empty, e
	}
	// Purpose source rows precede the quote-owner control; normal Core callers
	// already retain them. No fresh S1 catalog/account gate is taken here.
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.performance_quote_source_rows($1,$2,$3,$4,nullif($5,''),nullif($6,''),($7::jsonb)->'task')`, a.TenantID, a.PrincipalID, a.Region, a.RequiredRole, a.InstanceID, a.BranchID, string(p.CanonicalTermsJSON)); e != nil {
		return empty, e
	}
	if e = s.LockPerformanceQuoteOwner(ctx, a); e != nil {
		return empty, e
	}
	if old, e := quoteOriginal(ctx, tx, a, q); e != nil || old.Located {
		return old, e
	}
	meta := p.Result.Quote.Metadata
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_retail_quotes(tenant_id,principal_id,region,quote_id,operation_id,required_role,purpose_kind,instance_id,branch_id,owner_scope_hash,source_policy_id,source_policy_revision,source_policy_hash,source_policy_etag,entitlement_revision,preference_revision,preference_tag,catalog_tag,accepted_session_epoch,accepted_authorization_version,terms_json,terms_hash,private_json,private_hash,issued_at_text,expires_at_text,etag,allow_development_fixture_benefits)VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,''),nullif($9,''),$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28)`, a.TenantID, a.PrincipalID, a.Region, meta.QuoteID, p.Result.Receipt.OperationID, a.RequiredRole, a.PurposeKind, a.InstanceID, a.BranchID, p.Command.Request.OwnerScopeHash, p.Approval.SourcePolicy.PolicyID, p.Approval.SourcePolicy.Revision, p.Approval.SourcePolicy.ContentHash, p.Approval.PolicyETag, p.Approval.EntitlementRevision, p.Approval.PreferenceRevision, p.Approval.PreferenceTag, p.Approval.CatalogTag, a.SessionEpoch, a.AuthorizationVersion, string(p.CanonicalTermsJSON), p.TermsHash, string(p.CanonicalPrivateJSON), p.PrivateHash, meta.IssuedAt, meta.ExpiresAt, meta.ETag, p.Approval.AllowDevelopmentFixtureBenefits)
	if e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "54000" {
			return empty, domain.ErrPerformanceQuotaUnsupported
		}
		return empty, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_retail_quote_commands(tenant_id,principal_id,region,operation_id,operation_type,target_id,idempotency_key,request_fingerprint,quote_id,request_json,response_json,response_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, a.TenantID, a.PrincipalID, a.Region, p.Result.Receipt.OperationID, p.Command.OperationType, p.Command.TargetID, p.Command.IdempotencyKey, p.Command.RequestFingerprint, meta.QuoteID, string(p.Command.CanonicalRequestJSON), string(p.CanonicalResponseJSON), p.ResponseHash)
	if e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "23505" && pe.ConstraintName == "performance_quote_original_key" {
			return empty, domain.ErrPerformanceQuoteConflict
		}
		return empty, e
	}
	return quoteOriginal(ctx, tx, a, q)
}

func (*PerformanceQuoteStore) ReadFundingInputs(ctx context.Context, a domain.PerformanceChargeActor) (domain.PerformanceAccountRows, error) {
	var out domain.PerformanceAccountRows
	tx, e := quoteExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	if a.Intent == "quote_original" {
		return out, domain.ErrPerformanceQuoteInvalid
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_quote_source($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.TenantID, a.PrincipalID, a.Region, a.RequiredRole, a.SessionEpoch, a.AuthorizationVersion, a.Intent, a.PurposeKind, a.InstanceID, a.BranchID)
	if e != nil {
		return out, e
	}
	out.TargetPrincipalID = a.PrincipalID
	out.OwnerScopeHash, e = quoteScope(a)
	if e != nil {
		return out, e
	}
	out.Control.OwnerScopeHash = out.OwnerScopeHash
	out.Control.RetainedPeriodOperationIDs = []string{}
	out.Periods = []domain.PerformanceEntitlementPeriod{}
	c := &out.Control
	e = tx.QueryRow(ctx, `SELECT owner_scope_hash,entitlement_revision,entitlement_event_operation_id,preference_revision,preference_operation_id,retained_period_operation_ids FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, a.TenantID, a.PrincipalID, a.Region).Scan(&c.OwnerScopeHash, &c.EntitlementRevision, &c.EntitlementOperationID, &c.PreferenceRevision, &c.PreferenceOperationID, &c.RetainedPeriodOperationIDs)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	c.Exists = true
	if c.OwnerScopeHash != out.OwnerScopeHash || len(c.RetainedPeriodOperationIDs) > 128 {
		return out, domain.ErrPerformanceQuoteUnavailable
	}
	rows, e := tx.Query(ctx, `SELECT g.operation_id,g.event_json,g.event_hash,z.event_json,z.event_hash FROM dreamecho_commerce.performance_entitlement_events g LEFT JOIN dreamecho_commerce.performance_entitlement_events z ON z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.revoked_grant_operation_id=g.operation_id WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.operation_id=ANY($4) AND g.event_kind='grant' ORDER BY g.operation_id`, a.TenantID, a.PrincipalID, a.Region, c.RetainedPeriodOperationIDs)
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
			return out, domain.ErrPerformanceQuoteUnavailable
		}
		if rev != nil {
			p.Revocation = new(domain.AccountEntitlementEvent)
			if revHash == nil || performanceRawHash([]byte(*rev)) != *revHash || json.Unmarshal([]byte(*rev), p.Revocation) != nil {
				return out, domain.ErrPerformanceQuoteUnavailable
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
		return out, domain.ErrPerformanceQuoteUnavailable
	}
	if c.PreferenceRevision > 0 {
		var def, h, tag string
		var at time.Time
		e = tx.QueryRow(ctx, `SELECT definition_json,content_hash,etag,updated_at FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND revision=$4 AND operation_id=$5`, a.TenantID, a.PrincipalID, a.Region, c.PreferenceRevision, c.PreferenceOperationID).Scan(&def, &h, &tag, &at)
		if e != nil {
			return out, e
		}
		p := new(domain.PerformancePreferenceSnapshot)
		if performanceRawHash([]byte(def)) != h || json.Unmarshal([]byte(def), &p.Definition) != nil {
			return out, domain.ErrPerformanceQuoteUnavailable
		}
		stamp := at.UTC().Format(time.RFC3339Nano)
		p.Metadata = domain.PerformancePreferenceMetadata{PrincipalID: a.PrincipalID, Revision: c.PreferenceRevision, ContentHash: h, ETag: tag, UpdatedAt: &stamp, OwnerScopeHash: out.OwnerScopeHash}
		out.Preferences = p
		out.PreferenceDefinitionJSON = []byte(def)
	}
	return out, nil
}
