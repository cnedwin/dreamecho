package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	pg "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The caller owns the UOW, current source prefix and actual executor assignment.
// This adapter never opens a transaction or retains input/result bodies.
type PerformanceOperationStore struct{}

func NewPerformanceOperationStore() *PerformanceOperationStore { return &PerformanceOperationStore{} }

var _ ports.PerformanceOperationStore = (*PerformanceOperationStore)(nil)

func operationExecutor(ctx context.Context, a domain.PerformanceOperationActor) (pg.Executor, error) {
	if domain.ValidatePerformanceOperationActor(a)!=nil || a.Intent == "" {
		return nil, domain.ErrPerformanceOperationInvalid
	}
	tx, e := pg.Session(ctx)
	if e != nil {
		return nil, e
	}
	if a.RequiredRole=="PLAYER" { _,e=tx.Exec(ctx,`SELECT dreamecho_commerce.require_player_media_actor($1,$2,$3,$4,$5,$6,$7,$8)`,a.TenantID,a.PrincipalID,a.Region,a.InstanceID,a.BranchID,a.SessionEpoch,a.AuthorizationVersion,a.SubjectExpiresAt); return tx,e }; _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_operation_actor($1,$2,$3,$4,$5,$6)`, a.TenantID, a.PrincipalID, a.Region, a.SessionEpoch, a.AuthorizationVersion, a.SubjectExpiresAt)
	return tx, e
}
func operationScope(a domain.PerformanceOperationActor) ports.Scope {
	return ports.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}
}
func operationWorkerExecutor(ctx context.Context, a domain.PerformanceTerminalActor) (pg.Executor, error) {
	if domain.ValidatePerformanceTerminalActor(a) != nil {
		return nil, domain.ErrPerformanceOperationInvalid
	}
	tx, e := pg.Session(ctx)
	if e != nil {
		return nil, e
	}
	raw, e := operationJSON(a)
	if e != nil {
		return nil, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_worker_read($1,$2,$3,$4::jsonb)`, a.TenantID, a.PrincipalID, a.Region, string(raw))
	return tx, e
}
func operationScopeHash(a domain.PerformanceOperationActor) (string, error) {
	return quoteScope(domain.PerformanceChargeActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region})
}
func operationArgs(a domain.PerformanceOperationActor, extra ...any) []any {
	return append([]any{a.TenantID, a.PrincipalID, a.Region}, extra...)
}
func operationJSON(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return jsoncanonicalizer.Transform(raw)
}
func operationBytes(raw []byte, h string, max int) error {
	if quoteCanonical(raw, max) != nil || h != "" && performanceRawHash(raw) != h {
		return domain.ErrPerformanceOperationInvalid
	}
	return nil
}

func (s *PerformanceOperationStore) ReadPerformanceOperationClock(ctx context.Context) (time.Time, error) {
	return NewPerformanceQuoteStore().ReadPerformanceQuoteClock(ctx)
}

func operationQuote(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, id string) (domain.PerformanceQuoteRecord, error) {
	var q domain.PerformanceQuoteOriginalQuery
	err := tx.QueryRow(ctx, `SELECT operation_type,target_id,idempotency_key,request_fingerprint FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4`, operationArgs(a, id)...).Scan(&q.OperationType, &q.TargetID, &q.IdempotencyKey, &q.RequestFingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PerformanceQuoteRecord{}, ports.ErrNotFound
	}
	if err != nil {
		return domain.PerformanceQuoteRecord{}, err
	}
	q.OwnerScopeHash, err = operationScopeHash(a)
	if err != nil {
		return domain.PerformanceQuoteRecord{}, err
	}
	old, err := quoteOriginal(ctx, tx, domain.PerformanceChargeActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, q)
	if err != nil {
		return domain.PerformanceQuoteRecord{}, err
	}
	if !old.Located {
		return domain.PerformanceQuoteRecord{}, ports.ErrNotFound
	}
	return old.Record, nil
}
func (s *PerformanceOperationStore) ReadPerformanceQuoteForAcceptance(ctx context.Context, a domain.PerformanceOperationActor, id string) (domain.PerformanceQuoteRecord, error) {
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return domain.PerformanceQuoteRecord{}, e
	}
	return operationQuote(ctx, tx, a, id)
}

func operationAdmission(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, key, op string) (domain.StoredPerformanceAdmissionOriginal, error) {
	var out domain.StoredPerformanceAdmissionOriginal
	var binding, body, response, private, alloc, bh, ah, rh, ph, alh, qid string
	e := tx.QueryRow(ctx, `SELECT request_json,admission_json,response_json,private_json,allocations_json,request_fingerprint,content_hash,response_hash,private_hash,allocation_hash,quote_id FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND (($4<>'' AND operation_family='performance_admission' AND idempotency_key=$4) OR ($5<>'' AND operation_id=$5))`, operationArgs(a, key, op)...).Scan(&binding, &body, &response, &private, &alloc, &bh, &ah, &rh, &ph, &alh, &qid)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	for _, b := range []struct {
		raw, hash string
		max       int
	}{{binding, "", 16384}, {body, ah, 262144}, {response, rh, 262144}, {private, ph, 1048576}, {alloc, alh, 262144}} {
		if operationBytes([]byte(b.raw), b.hash, b.max) != nil {
			return out, domain.ErrPerformanceOperationUnavailable
		}
	}
	var p domain.PerformanceAcceptedPrivate
	r := new(domain.PerformanceAdmissionRecord)
	if json.Unmarshal([]byte(private), &p) != nil || p.SchemaVersion != "1" || json.Unmarshal([]byte(response), &r.Write) != nil {
		return out, domain.ErrPerformanceOperationUnavailable
	}
	r.Actor, r.Approved, r.Funding = p.Actor, p.Approved, p.Funding
	r.CanonicalBindingJSON, r.CanonicalAdmissionJSON, r.CanonicalResponseJSON, r.CanonicalPrivateJSON, r.CanonicalAllocationsJSON = []byte(binding), []byte(body), []byte(response), []byte(private), []byte(alloc)
	r.BindingHash, r.AdmissionHash, r.ResponseHash, r.PrivateHash, r.AllocationHash = bh, ah, rh, ph, alh
	r.Quote, e = operationQuote(ctx, tx, a, qid)
	if e != nil {
		return out, e
	}
	out.Located, out.Record = true, r
	return out, nil
}
func (s *PerformanceOperationStore) FindPerformanceAdmissionByKey(ctx context.Context, a domain.PerformanceOperationActor, key string) (domain.StoredPerformanceAdmissionOriginal, error) {
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return domain.StoredPerformanceAdmissionOriginal{}, e
	}
	if !performanceOriginalKey.MatchString(key) {
		return domain.StoredPerformanceAdmissionOriginal{}, domain.ErrPerformanceOperationInvalid
	}
	return operationAdmission(ctx, tx, a, key, "")
}
func (s *PerformanceOperationStore) InspectPerformanceAdmission(ctx context.Context, a domain.PerformanceOperationActor, q domain.PerformanceAdmissionOriginalQuery) (domain.StoredPerformanceAdmissionOriginal, error) {
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return domain.StoredPerformanceAdmissionOriginal{}, e
	}
	scope, e := operationScopeHash(a)
	if e != nil {
		return domain.StoredPerformanceAdmissionOriginal{}, e
	}
	if q.OwnerScopeHash != scope || !((a.RequiredRole=="AUTHOR" && q.OperationType=="authoring_performance_operation.create" && q.TargetID=="authoring-performance-operations") || (a.RequiredRole=="PLAYER" && q.OperationType=="player_media_operation.create" && q.TargetID=="player-media-operations")) || !performanceOriginalKey.MatchString(q.IdempotencyKey) || !performanceDigest.MatchString(q.RequestFingerprint) {
		return domain.StoredPerformanceAdmissionOriginal{}, domain.ErrPerformanceOperationInvalid
	}
	o, e := operationAdmission(ctx, tx, a, q.IdempotencyKey, "")
	if e == nil && o.Located && o.Record.BindingHash != q.RequestFingerprint {
		return domain.StoredPerformanceAdmissionOriginal{}, domain.ErrPerformanceOperationConflict
	}
	return o, e
}

func operationWallet(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, lock bool) (domain.PerformanceWalletSnapshot, error) {
	var out domain.PerformanceWalletSnapshot
	user, _ := accountIDs(operationScope(a), "CREDIT")
	if lock {
		if e := lockAccountsExisting(ctx, tx, operationScope(a), "CREDIT"); e != nil {
			return out, e
		}
	}
	var balance, held string
	e := tx.QueryRow(ctx, `SELECT a.account_id,a.currency,coalesce((SELECT sum(e.units) FROM dreamecho_commerce.ledger_entries e WHERE e.tenant_id=a.tenant_id AND e.principal_id=a.principal_id AND e.region=a.region AND e.account_id=a.account_id),0)::text,coalesce((SELECT sum(h.held_units) FROM dreamecho_commerce.account_holds h WHERE h.tenant_id=a.tenant_id AND h.principal_id=a.principal_id AND h.region=a.region AND h.account_id=a.account_id),0)::text,coalesce(c.revision,0) FROM dreamecho_commerce.accounts a LEFT JOIN dreamecho_commerce.wallet_clocks c USING(tenant_id,principal_id,region,account_id) WHERE a.tenant_id=$1 AND a.principal_id=$2 AND a.region=$3 AND a.account_id=$4 AND a.currency='CREDIT' AND NOT a.allow_negative`, operationArgs(a, user)...).Scan(&out.AccountID, &out.Currency, &balance, &held, &out.Revision)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.PerformanceWalletSnapshot{Currency: "CREDIT"}, nil
	}
	if e != nil {
		return out, e
	}
	out.Balance, e = domain.ParseCreditUnits(balance)
	if e != nil {
		return out, e
	}
	out.Held, e = domain.ParseCreditUnits(held)
	if e != nil {
		return out, e
	}
	out.Available, e = out.Balance.Sub(out.Held)
	out.Exists = e == nil
	return out, e
}
func lockAccountsExisting(ctx context.Context, tx pg.Executor, s ports.Scope, currency string) error {
	rows, e := tx.Query(ctx, `SELECT account_id FROM dreamecho_commerce.accounts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND currency=$4 ORDER BY currency,account_id FOR UPDATE`, append(ownerArgs(s), currency)...)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return e
		}
	}
	return rows.Err()
}
func (s *PerformanceOperationStore) ReadPerformanceOperationWallet(ctx context.Context, a domain.PerformanceOperationActor) (ports.PerformanceWalletRead, error) {
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return ports.PerformanceWalletRead{}, e
	}
	return operationWallet(ctx, tx, a, false)
}

func operationControl(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, id string) (domain.PerformanceControlWitness, error) {
	var c domain.PerformanceControlWitness
	var result *string
	var sid *string
	var rev *uint64
	var h *string
	var size *uint64
	e := tx.QueryRow(ctx, `SELECT c.operation_id,c.status,c.control_version,c.fence,c.authority_generation,c.writer_id,c.worker_id,c.assignment_id,c.assigned_service_login::text,c.writer_evidence_hash,c.commit_key,c.deadline_text,c.prepared_result_id::text,c.prepared_source_id::text,c.prepared_source_revision,c.prepared_source_hash,g.canonical_bytes,c.prepared_manifest_hash,c.prepared_at_text FROM dreamecho_commerce.performance_operation_controls c LEFT JOIN dreamecho_content.generation_sources g ON g.tenant_id=c.tenant_id AND g.principal_id=c.principal_id AND g.region=c.region AND g.source_id=c.prepared_source_id AND g.source_revision=c.prepared_source_revision WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND c.operation_id=$4`, operationArgs(a, id)...).Scan(&c.OperationID, &c.Status, &c.ControlVersion, &c.Fence, &c.AuthorityGeneration, &c.WriterID, &c.WorkerID, &c.AssignmentID, &c.AssignedServiceLogin, &c.WriterEvidenceHash, &c.CommitKey, &c.ExecutionDeadlineAt, &result, &sid, &rev, &h, &size, &c.PreparedManifestHash, &c.PreparedAt)
	if e != nil {
		return c, e
	}
	if result != nil {
		if sid == nil || rev == nil || h == nil || size == nil {
			return c, domain.ErrPerformanceOperationUnavailable
		}
		scope, e := operationScopeHash(a)
		if e != nil {
			return c, e
		}
		kind := "text"
		var capability string
		if e = tx.QueryRow(ctx, `SELECT admission_json::jsonb->'binding'->'task'->'selection'->>'capability' FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, operationArgs(a, id)...).Scan(&capability); e != nil {
			return c, e
		}
		if capability == "ugc_tags" {
			kind = "tags"
		}; if capability=="chat_tts" || capability=="story_image" || capability=="story_video" || capability=="ugc_image" || capability=="ugc_video" { kind="media" }
		c.PreparedResult = &domain.PerformanceGeneratedResultReference{ResultID: *result, Kind: kind, Source: domain.PerformanceGenerationSourceReference{OwnerScopeHash: scope, SourceID: *sid, SourceRevision: *rev, ContentHash: *h}, ContentHash: *h, CanonicalBytes: *size}
	}
	return c, e
}
func operationLock(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, id string) error {
	_, e := tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_operation_funding($1,$2,$3,$4)`, operationArgs(a, id)...)
	return e
}
func operationQuota(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, allocations []domain.PerformanceQuotaAllocation, seed bool) ([]domain.PerformanceQuotaCounterSnapshot, error) {
	alloc := append([]domain.PerformanceQuotaAllocation{}, allocations...)
	sort.Slice(alloc, func(i, j int) bool {
		if alloc[i].Window.LogicalKey != alloc[j].Window.LogicalKey {
			return alloc[i].Window.LogicalKey < alloc[j].Window.LogicalKey
		}
		return alloc[i].Window.Kind < alloc[j].Window.Kind
	})
	out := []domain.PerformanceQuotaCounterSnapshot{}
	for _, v := range alloc {
		k := v.Window
		if seed {
			if _, e := tx.Exec(ctx, `SELECT dreamecho_commerce.ensure_performance_quota_bucket($1,$2,$3,$4,$5,$6::date,$7::date)`, operationArgs(a, k.LogicalKey, k.Kind, k.StartsAt.UTC().Format("2006-01-02"), k.EndsAt.UTC().Format("2006-01-02"))...); e != nil {
				return nil, e
			}
		}
		var u domain.PerformanceQuotaCounterSnapshot
		u.Usage.Window = k
		e := tx.QueryRow(ctx, `SELECT hard_used,hard_reserved,free_used,free_reserved,counter_revision FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND logical_quota_key=$4 AND calendar_kind=$5 AND window_start=$6::date FOR UPDATE`, operationArgs(a, k.LogicalKey, k.Kind, k.StartsAt.UTC().Format("2006-01-02"))...).Scan(&u.Usage.HardUsed, &u.Usage.HardReserved, &u.Usage.FreeUsed, &u.Usage.FreeReserved, &u.Revision)
		if errors.Is(e, pgx.ErrNoRows) && !seed {
			u = domain.PerformanceQuotaCounterSnapshot{Usage: domain.PerformanceQuotaUsage{Window: k}}
			e = nil
		}
		if e != nil {
			return nil, e
		}
		out = append(out, u)
	}
	return out, nil
}
func (s *PerformanceOperationStore) LockPerformanceAdmissionFunding(ctx context.Context, a domain.PerformanceOperationActor, p domain.PerformanceAdmissionFundingRequest) (domain.LockedPerformanceAdmissionFunding, error) {
	var out domain.LockedPerformanceAdmissionFunding
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	if old, e := operationAdmission(ctx, tx, a, p.Command.IdempotencyKey, ""); e != nil || old.Located {
		out.ExistingOriginal = old.Record
		return out, e
	}
	// Fresh direct callers retain Source before any operation/funding control.
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_admission_source($1,$2,$3,$4,$5,$6)`, operationArgs(a, a.SessionEpoch, a.AuthorizationVersion, a.SubjectExpiresAt)...); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_admission_purpose($1,$2,$3,$4)`, operationArgs(a, p.Command.Acceptance.QuoteID)...); e != nil {
		return out, e
	}
	if e = operationLock(ctx, tx, a, p.Approved.OperationID); e != nil {
		return out, e
	}
	if old, e := operationAdmission(ctx, tx, a, p.Command.IdempotencyKey, ""); e != nil || old.Located {
		out.ExistingOriginal = old.Record
		return out, e
	}
	var unused string
	if e = tx.QueryRow(ctx, `SELECT quote_id FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4 FOR UPDATE`, operationArgs(a, p.Command.Acceptance.QuoteID)...).Scan(&unused); e != nil {
		return out, e
	}
	var accepted string
	e = tx.QueryRow(ctx, `SELECT operation_id FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4`, operationArgs(a, p.Command.Acceptance.QuoteID)...).Scan(&accepted)
	if e == nil {
		out.QuoteAcceptedOperationID = &accepted
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out.Quote, e = operationQuote(ctx, tx, a, p.Command.Acceptance.QuoteID)
	if e != nil {
		return out, e
	}
	out.Now, e = s.ReadPerformanceOperationClock(ctx)
	if e != nil {
		return out, e
	}
	out.Control = p.Approved.Control
	out.Usage, e = operationQuota(ctx, tx, a, p.Funding.Allocations, false)
	if e != nil {
		return out, e
	}
	out.Wallet, e = operationWallet(ctx, tx, a, true)
	return out, e
}

func (s *PerformanceOperationStore) AppendPerformanceAdmission(ctx context.Context, a domain.PerformanceOperationActor, p domain.PersistPerformanceAdmission) (domain.StoredPerformanceAdmissionOriginal, error) {
	var out domain.StoredPerformanceAdmissionOriginal
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	r := p.Record
	if old, e := operationAdmission(ctx, tx, a, p.Command.IdempotencyKey, ""); e != nil || old.Located {
		return old, e
	}
	if r.Actor != a || r.BindingHash != p.Command.RequestFingerprint {
		return out, domain.ErrPerformanceOperationInvalid
	}
	for _, v := range []struct {
		raw  []byte
		hash string
		max  int
	}{{r.CanonicalBindingJSON, r.BindingHash, 16384}, {r.CanonicalAdmissionJSON, r.AdmissionHash, 262144}, {r.CanonicalResponseJSON, r.ResponseHash, 262144}, {r.CanonicalPrivateJSON, r.PrivateHash, 1048576}, {r.CanonicalAllocationsJSON, r.AllocationHash, 262144}} {
		if e = operationBytes(v.raw, v.hash, v.max); e != nil {
			return out, e
		}
	}
	// Reenter exactly the same Source -> purpose -> actual control -> G prefix.
	locked, e := s.LockPerformanceAdmissionFunding(ctx, a, domain.PerformanceAdmissionFundingRequest{Actor: a, Command: p.Command, Approved: r.Approved, Quote: r.Quote, Funding: r.Funding})
	if e != nil {
		return out, e
	}
	if locked.ExistingOriginal != nil {
		return domain.StoredPerformanceAdmissionOriginal{Located: true, Record: locked.ExistingOriginal}, nil
	}
	if locked.QuoteAcceptedOperationID != nil {
		return out, domain.ErrPerformanceOperationStateConflict
	}
	if r.Funding.Accepted.Units > 0 && (!locked.Wallet.Exists || locked.Wallet.Available < r.Funding.Accepted.Units) {
		return out, domain.ErrInsufficientCredits
	}
	flag := "off"
	if r.Approved.Source.AllowDevelopmentFixtureBenefits {
		flag = "on"
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.performance_fixture_origin_enabled',$1,true)`, flag); e != nil {
		return out, e
	}
	b := r.Write.Admission.Body
	m := r.Write.Admission.Metadata
	ref := b.InputSource
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_admissions(tenant_id,principal_id,region,operation_id,owner_scope_hash,operation_type,target_id,idempotency_key,request_fingerprint,request_json,quote_id,quote_hash,quote_tag,task_hash,input_source_id,input_source_revision,input_hash,input_canonical_bytes,reservation_id,private_json,private_hash,admission_json,content_hash,tag,response_json,response_hash,accepted_at_text,accepted_session_epoch,accepted_authorization_version,accepted_subject_expires_at,allocations_json,allocation_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32)`, operationArgs(a, b.OperationID, b.OwnerScopeHash, b.Binding.OperationType, b.Binding.TargetID, p.Command.IdempotencyKey, r.BindingHash, string(r.CanonicalBindingJSON), b.Binding.Acceptance.QuoteID, b.Quote.Metadata.ContentHash, b.Binding.Acceptance.QuoteTag, b.Binding.Acceptance.TaskHash, ref.SourceID, ref.SourceRevision, ref.ContentHash, p.Command.InputCanonicalBytes, r.Funding.Accepted.ReservationID, string(r.CanonicalPrivateJSON), r.PrivateHash, string(r.CanonicalAdmissionJSON), m.ContentHash, m.Tag, string(r.CanonicalResponseJSON), r.ResponseHash, b.AcceptedAt, a.SessionEpoch, a.AuthorizationVersion, a.SubjectExpiresAt, string(r.CanonicalAllocationsJSON), r.AllocationHash)...)
	if e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "54000" {
			return out, errors.Join(domain.ErrPerformanceOperationCapacity, e)
		}
		return out, e
	}
	c := r.Approved.Control
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_operation_controls(tenant_id,principal_id,region,operation_id,control_version,fence,authority_generation,status,business_outcome,assigned_service_login,worker_id,assignment_id,writer_id,writer_evidence_hash,commit_key,deadline_text)VALUES($1,$2,$3,$4,$5,$6,$7,'accepted','OPEN',$8,$9,$10,$11,$12,$13,$14)`, operationArgs(a, b.OperationID, c.ControlVersion, c.Fence, c.AuthorityGeneration, c.AssignedServiceLogin, c.WorkerID, c.AssignmentID, c.WriterID, c.WriterEvidenceHash, c.CommitKey, c.ExecutionDeadlineAt)...)
	if e != nil {
		return out, e
	}
	var account any
	if r.Funding.Accepted.Units > 0 {
		account = locked.Wallet.AccountID
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.reservation_anchors(tenant_id,principal_id,region,reservation_id,anchor_kind,account_id,currency,operation_id)VALUES($1,$2,$3,$4,'account_operation',$5,'CREDIT',$6)`, operationArgs(a, r.Funding.Accepted.ReservationID, account, b.OperationID)...)
	if e != nil {
		return out, e
	}
	// Quota counters precede wallet/hold mutation. Both original windows are
	// reserved even when one configured limit is null.
	for _, v := range r.Funding.Allocations {
		k := v.Window
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_quota_allocations(tenant_id,principal_id,region,operation_id,reservation_id,logical_quota_key,calendar_kind,window_start,window_end,hard_quantity,free_quantity,allocation_state)VALUES($1,$2,$3,$4,$5,$6,$7,$8::date,$9::date,$10,$11,'RESERVED')`, operationArgs(a, b.OperationID, r.Funding.Accepted.ReservationID, k.LogicalKey, k.Kind, k.StartsAt.UTC().Format("2006-01-02"), k.EndsAt.UTC().Format("2006-01-02"), v.HardQuantity, v.FreeQuantity)...)
		if e != nil {
			return out, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.account_money_reservations(tenant_id,principal_id,region,reservation_id,operation_id,account_id,currency,reserved_units,held_units)VALUES($1,$2,$3,$4,$5,$6,'CREDIT',$7::numeric,$7::numeric)`, operationArgs(a, r.Funding.Accepted.ReservationID, b.OperationID, account, r.Funding.Accepted.Units.String())...)
	if e != nil {
		return out, e
	}
	return operationAdmission(ctx, tx, a, p.Command.IdempotencyKey, "")
}

func terminalRead(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, id string) (domain.StoredPerformanceTerminalOriginal, error) {
	var out domain.StoredPerformanceTerminalOriginal
	var raw, private, privateHash, h, tag, ah, alh string
	e := tx.QueryRow(ctx, `SELECT terminal_json,private_json,private_hash,content_hash,tag,admission_hash,allocation_hash FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, operationArgs(a, id)...).Scan(&raw, &private, &privateHash, &h, &tag, &ah, &alh)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if operationBytes([]byte(raw), h, 262144) != nil || operationBytes([]byte(private), privateHash, 1048576) != nil {
		return out, domain.ErrPerformanceOperationUnavailable
	}
	r := new(domain.PerformanceTerminalRecord)
	r.Terminal = domain.PerformanceTerminal{Body: json.RawMessage(raw), Metadata: domain.PerformanceTerminalMetadata{ContentHash: h, Tag: tag}}
	r.CanonicalTerminalJSON, r.CanonicalPrivateJSON = []byte(raw), []byte(private)
	r.TerminalHash, r.TerminalTag, r.AdmissionHash, r.AllocationHash, r.PrivateHash = h, tag, ah, alh, privateHash
	var saved struct {
		Actor   domain.PerformanceTerminalActor `json:"actor"`
		Funding domain.PerformanceFunding       `json:"funding"`
	}
	if json.Unmarshal([]byte(private), &saved) != nil {
		return out, domain.ErrPerformanceOperationUnavailable
	}
	r.Actor, r.Funding = saved.Actor, saved.Funding
	ad, e := operationAdmission(ctx, tx, a, "", id)
	if e != nil || !ad.Located {
		if e == nil {
			e = domain.ErrPerformanceOperationUnavailable
		}
		return out, e
	}
	r.Admission = *ad.Record
	out.Located, out.Record = true, r
	return out, nil
}
func terminalQuery(a domain.PerformanceOperationActor, q domain.PerformanceTerminalOriginalQuery, r domain.StoredPerformanceTerminalOriginal) error {
	scope, e := operationScopeHash(a)
	if e != nil {
		return e
	}
	if scope != q.OwnerScopeHash {
		return domain.ErrPerformanceOperationConflict
	}
	if r.Located && (r.Record.AdmissionHash != q.AdmissionContentHash || r.Record.Admission.BindingHash != q.AdmissionRequestFingerprint) {
		return domain.ErrPerformanceOperationConflict
	}
	return nil
}
func (s *PerformanceOperationStore) InspectPerformanceTerminal(ctx context.Context, a domain.PerformanceOperationActor, q domain.PerformanceTerminalOriginalQuery) (domain.StoredPerformanceTerminalOriginal, error) {
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return domain.StoredPerformanceTerminalOriginal{}, e
	}
	r, e := terminalRead(ctx, tx, a, q.OperationID)
	if e == nil {
		e = terminalQuery(a, q, r)
	}
	return r, e
}
func terminalActorJSON(a domain.PerformanceTerminalActor) ([]byte, error) {
	return operationJSON(map[string]any{"operationId": a.OperationID, "workerId": a.WorkerID, "assignmentId": a.AssignmentID, "writerId": a.WriterID, "serviceLogin": a.AssignedServiceLogin, "controlVersion": a.ControlVersion, "fence": a.Fence, "authorityGeneration": a.AuthorityGeneration, "authorityEvidenceHash": a.WriterEvidenceHash})
}
func operationNegativeValue(n *domain.PerformanceNegativeEvidence) any {
	if n == nil {
		return nil
	}
	return map[string]any{"operationId": n.OperationID, "admissionHash": n.AdmissionHash, "controlVersion": n.ControlVersion, "fence": n.Fence, "authorityGeneration": n.AuthorityGeneration, "evidenceHash": n.EvidenceHash, "closedFence": n.ClosedFence, "nextFence": n.NextFence, "reason": n.Reason, "exclusionHash": n.ExclusionHash}
}
func (s *PerformanceOperationStore) InspectPerformanceWorkerTerminal(ctx context.Context, a domain.PerformanceTerminalActor, q domain.PerformanceTerminalOriginalQuery) (domain.StoredPerformanceTerminalOriginal, error) {
	tx, e := operationWorkerExecutor(ctx, a)
	if e != nil {
		return domain.StoredPerformanceTerminalOriginal{}, e
	}
	raw, e := operationJSON(a)
	if e != nil {
		return domain.StoredPerformanceTerminalOriginal{}, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_terminal_read($1,$2,$3,$4::jsonb)`, a.TenantID, a.PrincipalID, a.Region, string(raw))
	if e != nil {
		return domain.StoredPerformanceTerminalOriginal{}, e
	}
	u := domain.PerformanceOperationActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}
	r, e := terminalRead(ctx, tx, u, q.OperationID)
	if e == nil {
		e = terminalQuery(u, q, r)
	}
	return r, e
}

func operationState(ctx context.Context, tx pg.Executor, a domain.PerformanceOperationActor, id string) (domain.StoredPerformanceOperationState, error) {
	var out domain.StoredPerformanceOperationState
	// Pin the mutable control before assembling funding/terminal under READ
	// COMMITTED. Metadata callers take no later Content/source locks.
	var pinned string
	e := tx.QueryRow(ctx, `SELECT operation_id FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4 FOR SHARE`, operationArgs(a, id)...).Scan(&pinned)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, ports.ErrNotFound
	}
	if e != nil {
		return out, e
	}
	ad, e := operationAdmission(ctx, tx, a, "", id)
	if e != nil {
		return out, e
	}
	if !ad.Located {
		return out, ports.ErrNotFound
	}
	out.Admission = *ad.Record
	out.Control, e = operationControl(ctx, tx, a, id)
	if e != nil {
		return out, e
	}
	out.Funding = ad.Record.Funding
	term, e := terminalRead(ctx, tx, a, id)
	if e != nil {
		return out, e
	}
	if term.Located {
		out.Terminal = term.Record
		out.Funding = term.Record.Funding
	}
	body := domain.PerformanceOperationStateBody{Admission: ad.Record.Write.Admission, ControlVersion: out.Control.ControlVersion, Fence: out.Control.Fence, AuthorityGeneration: out.Control.AuthorityGeneration, Status: out.Control.Status}
	body.Funding = ad.Record.Write.Admission.Body.Funding
	if term.Located {
		body.Terminal = &term.Record.Terminal
		var b struct {
			Funding domain.PerformanceFundingState `json:"funding"`
		}
		if json.Unmarshal(term.Record.Terminal.Body, &b) != nil {
			return out, domain.ErrPerformanceOperationUnavailable
		}
		body.Funding = b.Funding
	}
	out.CanonicalStateJSON, e = operationJSON(body)
	if e != nil {
		return out, e
	}
	h := performanceRawHash(out.CanonicalStateJSON)
	out.State = domain.PerformanceOperationState{Body: body, Metadata: domain.PerformanceOperationStateMetadata{ContentHash: h, Tag: `"de-perfstate-v1-` + h[7:] + `"`}}
	return out, nil
}
func (s *PerformanceOperationStore) ReadPerformanceOperationState(ctx context.Context, a domain.PerformanceOperationActor, id string) (domain.StoredPerformanceOperationState, error) {
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return domain.StoredPerformanceOperationState{}, e
	}
	if a.Intent == "cancellation_create" {
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash($1,$2,$3)||':'||$4,0))`, operationArgs(a, id)...); e != nil {
			return domain.StoredPerformanceOperationState{}, e
		}
		var pin string
		if e = tx.QueryRow(ctx, `SELECT operation_id FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4 FOR UPDATE`, operationArgs(a, id)...).Scan(&pin); e != nil {
			return domain.StoredPerformanceOperationState{}, e
		}
	}
	return operationState(ctx, tx, a, id)
}
func (s *PerformanceOperationStore) ReadPerformanceWorkerOperationState(ctx context.Context, a domain.PerformanceTerminalActor, id string) (domain.StoredPerformanceOperationState, error) {
	var out domain.StoredPerformanceOperationState
	if domain.ValidatePerformanceTerminalActor(a) != nil || a.OperationID != id {
		return out, domain.ErrPerformanceOperationInvalid
	}
	tx, e := operationWorkerExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	u := domain.PerformanceOperationActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}
	out, e = operationState(ctx, tx, u, id)
	if e != nil {
		return out, e
	}
	c := out.Control
	var login string
	if e = tx.QueryRow(ctx, `SELECT session_user::text`).Scan(&login); e != nil {
		return out, e
	}
	if a.AssignedServiceLogin != login || c.AssignedServiceLogin != login || a.WorkerID != c.WorkerID || a.AssignmentID != c.AssignmentID || a.WriterID != c.WriterID || a.WriterEvidenceHash != c.WriterEvidenceHash || a.AuthorityGeneration != c.AuthorityGeneration || a.ControlVersion > c.ControlVersion || a.Fence > c.Fence {
		return domain.StoredPerformanceOperationState{}, domain.ErrPerformanceOperationConflict
	}
	return out, nil
}

func (s *PerformanceOperationStore) InspectPerformanceCancellation(ctx context.Context, a domain.PerformanceOperationActor, q domain.PerformanceCancellationOriginalQuery) (domain.StoredPerformanceCancellationOriginal, error) {
	var out domain.StoredPerformanceCancellationOriginal
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	scope, e := operationScopeHash(a)
	if e != nil {
		return out, e
	}
	if scope != q.OwnerScopeHash || q.OperationType != "authoring_performance_operation.cancel" || !performanceOriginalKey.MatchString(q.IdempotencyKey) {
		return out, domain.ErrPerformanceOperationInvalid
	}
	var op, fp, decision, response, dh, rh string
	e = tx.QueryRow(ctx, `SELECT operation_id,request_fingerprint,decision_json,response_json,content_hash,response_hash FROM dreamecho_commerce.performance_cancellation_decisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND command_family='performance_cancellation' AND idempotency_key=$4`, operationArgs(a, q.IdempotencyKey)...).Scan(&op, &fp, &decision, &response, &dh, &rh)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if op != q.TargetID || fp != q.RequestFingerprint {
		return out, domain.ErrPerformanceOperationConflict
	}
	if operationBytes([]byte(decision), dh, 262144) != nil || operationBytes([]byte(response), rh, 262144) != nil {
		return out, domain.ErrPerformanceOperationUnavailable
	}
	w := new(domain.PerformanceCancellationWrite)
	if json.Unmarshal([]byte(response), w) != nil {
		return out, domain.ErrPerformanceOperationUnavailable
	}
	out.Located, out.Write = true, w
	out.CanonicalDecisionJSON, out.CanonicalResponseJSON = []byte(decision), []byte(response)
	out.DecisionHash, out.ResponseHash = dh, rh
	terminal, e := terminalRead(ctx, tx, a, op)
	if e != nil {
		return domain.StoredPerformanceCancellationOriginal{}, e
	}
	if !terminal.Located {
		return domain.StoredPerformanceCancellationOriginal{}, domain.ErrPerformanceOperationUnavailable
	}
	out.Terminal = *terminal.Record
	return out, nil
}
func (s *PerformanceOperationStore) AppendPerformanceCancellation(ctx context.Context, a domain.PerformanceOperationActor, p domain.PersistPerformanceCancellation) (domain.StoredPerformanceCancellationOriginal, error) {
	q := domain.PerformanceCancellationOriginalQuery{OperationType: "authoring_performance_operation.cancel", TargetID: p.Command.OperationID, OwnerScopeHash: p.Command.Request.OwnerScopeHash, IdempotencyKey: p.Command.IdempotencyKey, RequestFingerprint: p.Command.RequestFingerprint}
	old, e := s.InspectPerformanceCancellation(ctx, a, q)
	if e != nil || old.Located {
		return old, e
	}
	tx, e := operationExecutor(ctx, a)
	if e != nil {
		return old, e
	}
	if e = operationLock(ctx, tx, a, p.Command.OperationID); e != nil {
		return old, e
	}
	if old, e = s.InspectPerformanceCancellation(ctx, a, q); e != nil || old.Located {
		return old, e
	}
	for _, v := range []struct {
		raw []byte
		h   string
		max int
	}{{p.CanonicalDecisionJSON, p.DecisionHash, 262144}, {p.CanonicalResponseJSON, p.ResponseHash, 262144}, {p.Command.CanonicalRequestJSON, "", 4096}} {
		if e = operationBytes(v.raw, v.h, v.max); e != nil {
			return old, e
		}
	}
	actorRaw, e := operationJSON(a)
	if e != nil {
		return old, e
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.performance.operation_actor',$1,true)`, string(actorRaw)); e != nil {
		return old, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_cancellation_decisions(tenant_id,principal_id,region,operation_id,idempotency_key,request_fingerprint,request_json,decision_json,content_hash,tag,response_json,response_hash,decided_at_text)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, operationArgs(a, p.Command.OperationID, p.Command.IdempotencyKey, p.Command.RequestFingerprint, string(p.Command.CanonicalRequestJSON), string(p.CanonicalDecisionJSON), p.DecisionHash, p.Write.Decision.Metadata.Tag, string(p.CanonicalResponseJSON), p.ResponseHash, p.Write.Decision.Body.DecidedAt)...)
	if e != nil {
		return old, e
	}
	return s.InspectPerformanceCancellation(ctx, a, q)
}

func (s *PerformanceOperationStore) ApplyPerformanceTerminal(ctx context.Context, a domain.PerformanceTerminalActor, p domain.PersistPerformanceTerminal) (domain.StoredPerformanceTerminalOriginal, error) {
	var out domain.StoredPerformanceTerminalOriginal
	tx, e := operationWorkerExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	u := domain.PerformanceOperationActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}
	if old, e := terminalRead(ctx, tx, u, a.OperationID); e != nil || old.Located {
		if e != nil {
			return old, e
		}
		proof, e := operationJSON(a)
		if e != nil {
			return out, e
		}
		_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_terminal_read($1,$2,$3,$4::jsonb)`, operationArgs(u, string(proof))...)
		return old, e
	}
	worker, e := terminalActorJSON(a)
	if e != nil {
		return out, e
	}
	actorRaw, e := operationJSON(a)
	if e != nil {
		return out, e
	}
	if p.Approved.Kind == "committed" {
		if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_performance_terminal_prefix($1,$2,$3,$4::jsonb)`, operationArgs(u, string(actorRaw))...); e != nil {
			return out, e
		}
	}
	// The owning worker first retains Content governance and frozen DAG/body
	// proof. Terminal never re-enters user/session/S1/account source gates.
	if e = operationLock(ctx, tx, u, a.OperationID); e != nil {
		return out, e
	}
	if old, e := terminalRead(ctx, tx, u, a.OperationID); e != nil || old.Located {
		if e != nil {
			return old, e
		}
		proof, _ := operationJSON(a)
		_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_terminal_read($1,$2,$3,$4::jsonb)`, operationArgs(u, string(proof))...)
		return old, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_operation_worker($1,$2,$3,$4::jsonb,true)`, operationArgs(u, string(worker))...); e != nil {
		return out, e
	}
	r := p.Record
	if r.Actor != a || r.AdmissionHash != p.Approved.Admission.AdmissionHash || operationBytes(r.CanonicalTerminalJSON, r.TerminalHash, 262144) != nil || operationBytes(r.CanonicalPrivateJSON, r.PrivateHash, 1048576) != nil {
		return out, domain.ErrPerformanceOperationInvalid
	}
	if _, e = operationQuota(ctx, tx, u, p.PreviousFunding.Allocations, false); e != nil {
		return out, e
	}
	if e = lockAccountsExisting(ctx, tx, operationScope(u), "CREDIT"); e != nil {
		return out, e
	}
	var reserved, held, account string
	var acct *string
	e = tx.QueryRow(ctx, `SELECT reserved_units::text,held_units::text,account_id::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4 FOR UPDATE`, operationArgs(u, a.OperationID)...).Scan(&reserved, &held, &acct)
	if e != nil {
		return out, e
	}
	if acct != nil {
		account = *acct
	}
	var body struct {
		Kind, SettlementID, DecisionID, ReleaseOperationID, OccurredAt     string
		ControlVersion, Fence, ClosedFence, NextFence, AuthorityGeneration uint64
		Result                                                             *domain.PerformanceGeneratedResultReference
	}
	if json.Unmarshal(r.CanonicalTerminalJSON, &body) != nil {
		return out, domain.ErrPerformanceOperationInvalid
	}
	if body.Kind != "committed" && body.Kind != "aborted" {
		return out, domain.ErrPerformanceOperationInvalid
	}
	negativeProof := ""
	if n := p.Approved.Negative; n != nil {
		raw, e := operationJSON(map[string]any{"kind": "dreamecho.performance.negative_evidence.v1", "operationId": n.OperationID, "admissionHash": n.AdmissionHash, "controlVersion": n.ControlVersion, "fence": n.Fence, "authorityGeneration": n.AuthorityGeneration, "closedFence": n.ClosedFence, "nextFence": n.NextFence, "reason": n.Reason, "exclusionHash": n.ExclusionHash})
		if e != nil || performanceRawHash(raw) != n.EvidenceHash {
			return out, domain.ErrPerformanceOperationInvalid
		}
		negativeProof = string(raw)
	}
	evidence, e := operationJSON(map[string]any{"actor": a, "kind": body.Kind, "input": p.Approved.Input, "resultWitness": p.Approved.ResultWitness, "generationManifestHash": p.Approved.GenerationManifestHash, "negative": operationNegativeValue(p.Approved.Negative), "negativeProofJSON": negativeProof})
	if e != nil || len(evidence) > 65536 {
		return out, domain.ErrPerformanceOperationInvalid
	}
	var sid, did, rid, source, revision, hash, next any
	fence := body.Fence
	if body.Kind == "committed" {
		sid = body.SettlementID
		if body.Result == nil {
			return out, domain.ErrPerformanceOperationInvalid
		}
		source, revision, hash = body.Result.Source.SourceID, body.Result.Source.SourceRevision, body.Result.Source.ContentHash
	} else {
		did, rid, next = body.DecisionID, body.ReleaseOperationID, body.NextFence
		fence = body.ClosedFence
	}
	written, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,terminal_kind,admission_hash,request_fingerprint,settlement_id,decision_id,release_operation_id,control_version,fence,next_fence,authority_generation,evidence_json,evidence_hash,result_source_id,result_source_revision,result_source_hash,terminal_json,private_json,private_hash,content_hash,tag,allocation_hash,occurred_at_text)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26)`, operationArgs(u, a.OperationID, body.Kind, r.AdmissionHash, p.Approved.Admission.BindingHash, sid, did, rid, body.ControlVersion, fence, next, body.AuthorityGeneration, string(evidence), performanceRawHash(evidence), source, revision, hash, string(r.CanonicalTerminalJSON), string(r.CanonicalPrivateJSON), r.PrivateHash, r.TerminalHash, r.TerminalTag, r.AllocationHash, body.OccurredAt)...)
	if e != nil {
		return out, e
	}
	if written.RowsAffected() == 0 {
		return terminalRead(ctx, tx, u, a.OperationID)
	}
	state := "USED"
	status, outcome := "committed", "COMMITTED"
	if body.Kind == "aborted" {
		state, status, outcome = "RELEASED", "aborted", "ABORTED"
	}
	if _, e = tx.Exec(ctx, `UPDATE dreamecho_commerce.performance_quota_allocations SET allocation_state=$5 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4 AND allocation_state='RESERVED'`, operationArgs(u, a.OperationID, state)...); e != nil {
		return out, e
	}
	var transaction any
	if body.Kind == "committed" && r.Funding.Money.CapturedUnits > 0 {
		if account == "" {
			return out, domain.ErrPerformanceOperationInvalid
		}
		_, clearing := accountIDs(operationScope(u), "CREDIT")
		id := StableID("ledger", a.OperationID, "capture")
		ledger, e := transfer(operationScope(u), "CREDIT", id, account, clearing, r.Funding.Money.CapturedUnits)
		if e != nil {
			return out, e
		}
		if e = postLedger(ctx, tx, operationScope(u), ledger, "performance_capture:"+a.OperationID); e != nil {
			return out, e
		}
		transaction = id
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_commerce.account_money_reservations SET held_units=0,captured_units=$5::numeric,released_units=$6::numeric,capture_transaction_id=$7 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, operationArgs(u, a.OperationID, r.Funding.Money.CapturedUnits.String(), r.Funding.Money.ReleasedUnits.String(), transaction)...)
	if e != nil {
		return out, e
	}
	finalFence := fence
	if body.Kind == "aborted" {
		finalFence = body.NextFence
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_commerce.performance_operation_controls SET control_version=$5,fence=$6,status=$7,business_outcome=$8,terminal_hash=$9 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, operationArgs(u, a.OperationID, body.ControlVersion, finalFence, status, outcome, r.TerminalHash)...)
	if e != nil {
		return out, e
	}
	return terminalRead(ctx, tx, u, a.OperationID)
}

func samePrepared(c domain.PerformanceControlWitness, a domain.PerformanceTerminalActor, r domain.PerformanceGeneratedResultReference, h string) bool {
	if c.PreparedResult == nil || c.PreparedManifestHash == nil {
		return false
	}
	return *c.PreparedResult == r && *c.PreparedManifestHash == h && c.WorkerID == a.WorkerID && c.AssignmentID == a.AssignmentID && c.AssignedServiceLogin == a.AssignedServiceLogin && c.WriterID == a.WriterID && c.WriterEvidenceHash == a.WriterEvidenceHash && c.AuthorityGeneration == a.AuthorityGeneration && c.Fence == a.Fence
}
func (s *PerformanceOperationStore) PreparePerformanceOperationResult(ctx context.Context, a domain.PerformanceTerminalActor, r domain.PerformanceGeneratedResultReference, h string) (domain.PerformanceControlWitness, error) {
	var out domain.PerformanceControlWitness
	if domain.ValidatePerformanceTerminalActor(a) != nil || !performanceDigest.MatchString(h) || r.Source.ContentHash != r.ContentHash || r.CanonicalBytes < 1 || r.CanonicalBytes > 1048576 {
		return out, domain.ErrPerformanceOperationInvalid
	}
	tx, e := operationWorkerExecutor(ctx, a)
	if e != nil {
		return out, e
	}
	u := domain.PerformanceOperationActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}
	scope, e := operationScopeHash(u)
	if e != nil || r.Source.OwnerScopeHash != scope {
		return out, domain.ErrPerformanceOperationInvalid
	}
	// Exact known preparation recovers without a source-body read/regeneration.
	c, e := operationControl(ctx, tx, u, a.OperationID)
	if e != nil {
		return out, e
	}
	var login string
	if e = tx.QueryRow(ctx, `SELECT session_user::text`).Scan(&login); e != nil {
		return out, e
	}
	if login != a.AssignedServiceLogin {
		return out, domain.ErrPerformanceOperationConflict
	}
	if samePrepared(c, a, r, h) {
		return c, nil
	}
	if c.PreparedResult != nil {
		return out, domain.ErrPerformanceOperationStateConflict
	}
	w, e := terminalActorJSON(a)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_operation_worker($1,$2,$3,$4::jsonb,false)`, operationArgs(u, string(w))...); e != nil {
		return out, e
	}
	// Frozen Content owner/Gov precede the actual op-control. No new source
	// head CAS, user session, S1 or S2B eligibility is consulted after acceptance.
	if _, e = tx.Exec(ctx, `SELECT dreamecho_content.lock_private_draft_owner($1,$2,$3),pg_advisory_xact_lock_shared(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash($1,$2,$3),0))`, operationArgs(u)...); e != nil {
		return out, e
	}
	if e = operationLock(ctx, tx, u, a.OperationID); e != nil {
		return out, e
	}
	c, e = operationControl(ctx, tx, u, a.OperationID)
	if e != nil {
		return out, e
	}
	if samePrepared(c, a, r, h) {
		return c, nil
	}
	if c.PreparedResult != nil {
		return out, domain.ErrPerformanceOperationStateConflict
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_operation_worker($1,$2,$3,$4::jsonb,true)`, operationArgs(u, string(w))...); e != nil {
		return out, e
	}
	var available bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_content.generation_sources g JOIN dreamecho_commerce.performance_admissions a ON a.tenant_id=g.tenant_id AND a.principal_id=g.principal_id AND a.region=g.region AND a.operation_id=g.operation_id WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.operation_id=$4 AND g.source_id=$5 AND g.source_revision=$6 AND g.content_hash=$7 AND g.canonical_bytes=$8 AND g.source_kind='RESULT'AND g.body_state='AVAILABLE'AND dreamecho_content.generation_source_resolved_state(g.tenant_id,g.principal_id,g.region,g.source_id,g.source_revision)='AVAILABLE'AND(SELECT count(*)FROM dreamecho_content.generation_source_dependencies d WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.child_source_id=g.source_id AND d.child_revision=g.source_revision)=1 AND EXISTS(SELECT 1 FROM dreamecho_content.generation_source_dependencies d WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.child_source_id=g.source_id AND d.child_revision=g.source_revision AND d.parent_kind='generation_source'AND d.parent_source_id=a.input_source_id AND d.parent_source_revision=a.input_source_revision AND d.parent_content_hash=a.input_hash))`, operationArgs(u, a.OperationID, r.Source.SourceID, r.Source.SourceRevision, r.ContentHash, r.CanonicalBytes)...).Scan(&available)
	if e != nil {
		return out, e
	}
	if !available {
		return out, domain.ErrPerformanceGenerationErased
	}
	var dependencyHash string
	var input domain.PerformanceGenerationSourceReference
	input.OwnerScopeHash = scope
	e = tx.QueryRow(ctx, `SELECT g.dependency_manifest_hash,a.input_source_id,a.input_source_revision,a.input_hash FROM dreamecho_content.generation_sources g JOIN dreamecho_commerce.performance_admissions a ON a.tenant_id=g.tenant_id AND a.principal_id=g.principal_id AND a.region=g.region AND a.operation_id=g.operation_id WHERE g.tenant_id=$1 AND g.principal_id=$2 AND g.region=$3 AND g.source_id=$4 AND g.source_revision=$5`, operationArgs(u, r.Source.SourceID, r.Source.SourceRevision)...).Scan(&dependencyHash, &input.SourceID, &input.SourceRevision, &input.ContentHash)
	if e != nil {
		return out, e
	}
	manifest, e := operationJSON(map[string]any{"kind": "dreamecho.performance.generation.manifest.v1", "operationId": a.OperationID, "inputSource": input, "result": r, "dependencyManifestHash": dependencyHash})
	if e != nil || performanceRawHash(manifest) != h {
		return out, domain.ErrPerformanceOperationInvalid
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_commerce.performance_operation_controls SET control_version=control_version+1,status='prepared',prepared_result_id=$5,prepared_source_id=$6,prepared_source_revision=$7,prepared_source_hash=$8,prepared_fence=fence,prepared_manifest_hash=$9,prepared_manifest_json=$10,prepared_at_text=to_char(clock_timestamp()AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, operationArgs(u, a.OperationID, r.ResultID, r.Source.SourceID, r.Source.SourceRevision, r.ContentHash, h, string(manifest))...)
	if e != nil {
		return out, e
	}
	return operationControl(ctx, tx, u, a.OperationID)
}
