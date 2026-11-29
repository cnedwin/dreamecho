package postgres

import (
	"context"
	"errors"
	"sort"

	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type PlayerTurnStore struct{}

func NewPlayerTurnStore() *PlayerTurnStore { return &PlayerTurnStore{} }

var _ ports.PlayerTurnStore = (*PlayerTurnStore)(nil)

type playerTurnFailure struct{ kind, cause error }

func (e playerTurnFailure) Error() string        { return e.kind.Error() }
func (e playerTurnFailure) Unwrap() error        { return e.cause }
func (e playerTurnFailure) Is(target error) bool { return target == e.kind }
func playerTurnError(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(e, &pe) {
		kind := domain.ErrPerformanceQuoteUnavailable
		switch pe.Code {
		case "23505":
			kind = domain.ErrPerformanceQuoteConflict
		case "23514":
			kind = domain.ErrPerformanceQuoteReviewRequired
		case "42501":
			kind = domain.ErrPerformanceQuoteInvalid
		}
		return playerTurnFailure{kind, e}
	}
	return e
}
func playerTurnScope(a domain.PlayerTurnActor) ports.Scope {
	return ports.Scope{TenantID: a.Scope.TenantID, PrincipalID: a.Scope.PrincipalID, Region: a.Scope.Region, InstanceID: a.Scope.InstanceID, BranchID: a.Scope.BranchID}
}
func playerTurnChargeActor(a domain.PlayerTurnActor) domain.PerformanceChargeActor {
	return domain.PerformanceChargeActor{TenantID: a.Scope.TenantID, PrincipalID: a.Scope.PrincipalID, Region: a.Scope.Region, InstanceID: a.Scope.InstanceID, BranchID: a.Scope.BranchID, RequiredRole: "PLAYER", SessionEpoch: a.SessionEpoch, AuthorizationVersion: a.AuthorizationVersion, Intent: "quote_create", PurposeKind: "world_turn"}
}
func playerTurnSession(ctx context.Context, a domain.PlayerTurnActor) (platform.Executor, error) {
	actor := playerTurnChargeActor(a)
	if domain.ValidatePerformanceChargeActor(actor) != nil {
		return nil, domain.ErrPerformanceQuoteInvalid
	}
	expiry, e := domain.ParsePerformanceTimestamp(a.SubjectExpiresAt)
	if e != nil {
		return nil, domain.ErrPerformanceQuoteInvalid
	}
	tx, e := quoteExecutor(ctx, actor)
	if e != nil {
		return nil, playerTurnError(e)
	}
	var active bool
	if e = tx.QueryRow(ctx, `SELECT $1::timestamptz>clock_timestamp()`, expiry).Scan(&active); e != nil {
		return nil, playerTurnError(e)
	}
	if !active {
		return nil, domain.ErrPerformanceQuoteInvalid
	}
	return tx, nil
}

func (st *PlayerTurnStore) ReadPlayerTurnQuote(ctx context.Context, a domain.PlayerTurnActor, id string) (domain.PersistPerformanceQuote, error) {
	tx, e := playerTurnSession(ctx, a)
	if e != nil {
		return domain.PersistPerformanceQuote{}, e
	}
	var q domain.PerformanceQuoteOriginalQuery
	e = tx.QueryRow(ctx, `SELECT c.operation_type,c.target_id,c.idempotency_key,c.request_fingerprint,q.owner_scope_hash FROM dreamecho_commerce.performance_retail_quotes q JOIN dreamecho_commerce.performance_retail_quote_commands c USING(tenant_id,principal_id,region,quote_id,operation_id)WHERE q.tenant_id=$1 AND q.principal_id=$2 AND q.region=$3 AND q.quote_id=$4 AND q.required_role='PLAYER'AND q.instance_id=$5 AND q.branch_id=$6`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, id, a.Scope.InstanceID, a.Scope.BranchID).Scan(&q.OperationType, &q.TargetID, &q.IdempotencyKey, &q.RequestFingerprint, &q.OwnerScopeHash)
	if e != nil {
		return domain.PersistPerformanceQuote{}, playerTurnError(e)
	}
	actor := playerTurnChargeActor(a)
	actor.Intent = "quote_original"
	actor.PurposeKind = ""
	result, e := quoteOriginal(ctx, tx, actor, q)
	if e != nil {
		return domain.PersistPerformanceQuote{}, playerTurnError(e)
	}
	if !result.Located || q.OperationType != "performance_quote.create" || q.TargetID != "performance-quotes" {
		return domain.PersistPerformanceQuote{}, domain.ErrPerformanceQuoteInvalid
	}
	return result.Record, nil
}
func (st *PlayerTurnStore) InspectPlayerTurnAdmission(ctx context.Context, a domain.PlayerTurnActor, i domain.PlayerTurnIdentity) (domain.PlayerTurnAdmission, error) {
	var out domain.PlayerTurnAdmission
	tx, e := playerTurnSession(ctx, a)
	if e != nil {
		return out, e
	}
	c := &out.Command
	c.Actor = a
	var units string
	var route, alloc string
	var reservation, policy, approvedPolicy *string
	e = tx.QueryRow(ctx, `SELECT x.turn_id,x.run_id,x.operation_id,x.commit_key,x.request_fingerprint,x.quote_id,x.quote_tag,x.price_version,x.task_hash,x.input_source_id,x.input_hash,x.input_canonical_bytes,x.private_compiler_policy,x.approved_experiment_policy,x.authority_generation,x.route_json,x.route_hash,x.allocations_json,x.allocation_hash,x.reservation_id,x.charge_units::text,x.accepted_session_epoch,x.accepted_authorization_version,x.subject_expires_at,x.accepted_at,q.terms_json::jsonb->'price'->>'chargeKind'FROM dreamecho_commerce.player_turn_admissions x JOIN dreamecho_commerce.performance_retail_quotes q ON q.tenant_id=x.tenant_id AND q.principal_id=x.principal_id AND q.region=x.region AND q.quote_id=x.quote_id WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.turn_id=$6 AND x.run_id=$7`, append(scopeArgs(playerTurnScope(a)), i.TurnID, i.RunID)...).Scan(&c.Identity.TurnID, &c.Identity.RunID, &c.Identity.OperationID, &c.Identity.CommitKey, &c.Identity.RequestFingerprint, &c.Acceptance.QuoteID, &c.Acceptance.QuoteTag, &c.Acceptance.PriceVersion, &c.Acceptance.TaskHash, &c.InputSourceID, &c.InputHash, &c.InputCanonicalBytes, &policy, &approvedPolicy, &c.AuthorityGeneration, &route, &out.RouteHash, &alloc, &out.AllocationHash, &reservation, &units, &c.Actor.SessionEpoch, &c.Actor.AuthorizationVersion, &c.Actor.SubjectExpiresAt, &out.CreatedAt, &out.ChargeKind)
	if e != nil {
		return out, playerTurnError(e)
	}
	if c.Identity != i {
		return domain.PlayerTurnAdmission{}, domain.ErrPerformanceQuoteConflict
	}
	out.ChargeUnits, e = domain.ParseCreditUnits(units)
	if e != nil {
		return domain.PlayerTurnAdmission{}, domain.ErrPerformanceQuoteUnavailable
	}
	c.CanonicalRouteJSON = []byte(route)
	c.PrivateCompilerPolicy = policy
	c.ApprovedExperimentCompilerPolicy = approvedPolicy
	out.CanonicalAllocationsJSON = []byte(alloc)
	if reservation != nil {
		out.ReservationID = *reservation
	}
	if performanceRawHash([]byte(route)) != out.RouteHash || performanceRawHash([]byte(alloc)) != out.AllocationHash {
		return domain.PlayerTurnAdmission{}, domain.ErrPerformanceQuoteUnavailable
	}
	return out, nil
}
func (st *PlayerTurnStore) LockPlayerTurnFunding(ctx context.Context, a domain.PlayerTurnActor, id string) (domain.PlayerTurnFundingLock, error) {
	var out domain.PlayerTurnFundingLock
	tx, e := playerTurnSession(ctx, a)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('dreamecho.performance.funding.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash($1,$2,$3),0))`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region); e != nil {
		return out, playerTurnError(e)
	}
	if _, e = tx.Exec(ctx, `SELECT quote_id FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND quote_id=$4 FOR UPDATE`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, id); e != nil {
		return out, playerTurnError(e)
	}
	out.Quote, e = st.ReadPlayerTurnQuote(ctx, a, id)
	if e != nil {
		return out, e
	}
	windows := append([]domain.PerformanceQuotaWindowKey{}, out.Quote.Plan.Windows...)
	sort.Slice(windows, func(i, j int) bool {
		if windows[i].LogicalKey != windows[j].LogicalKey {
			return windows[i].LogicalKey < windows[j].LogicalKey
		}
		return windows[i].Kind < windows[j].Kind
	})
	for _, w := range windows {
		if _, e = tx.Exec(ctx, `SELECT logical_quota_key FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND logical_quota_key=$4 AND calendar_kind=$5 AND window_start=$6::date FOR UPDATE`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, w.LogicalKey, w.Kind, w.StartsAt.UTC().Format("2006-01-02")); e != nil {
			return out, playerTurnError(e)
		}
	}
	reader := NewPerformanceQuoteStore()
	out.Usage, e = reader.ReadPerformanceQuotaUsage(ctx, playerTurnChargeActor(a), windows)
	if e != nil {
		return out, playerTurnError(e)
	}
	out.Now, e = reader.ReadPerformanceQuoteClock(ctx)
	return out, playerTurnError(e)
}
func (st *PlayerTurnStore) AppendPlayerTurnAdmission(ctx context.Context, c domain.PlayerTurnCommand, locked domain.PlayerTurnFundingLock) (domain.PlayerTurnAdmission, error) {
	tx, e := playerTurnSession(ctx, c.Actor)
	if e != nil {
		return domain.PlayerTurnAdmission{}, e
	}
	actual, e := st.ReadPlayerTurnQuote(ctx, c.Actor, c.Acceptance.QuoteID)
	if e != nil {
		return domain.PlayerTurnAdmission{}, e
	}
	if actual.TermsHash != locked.Quote.TermsHash || actual.PrivateHash != locked.Quote.PrivateHash {
		return domain.PlayerTurnAdmission{}, domain.ErrPerformanceQuoteConflict
	}
	amount := actual.Result.Quote.Terms.Price.ChargeUnits
	scope := playerTurnScope(c.Actor)
	var reservationID any
	if amount > 0 {
		reservationID = originalID("reservation", scope, c.Identity.TurnID, c.Identity.RunID)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.player_turn_admissions(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,operation_id,commit_key,request_fingerprint,quote_id,quote_hash,quote_tag,price_version,task_hash,input_source_id,input_hash,input_canonical_bytes,private_compiler_policy,approved_experiment_policy,currency,charge_units,reservation_id,route_json,route_hash,allocations_json,allocation_hash,accepted_session_epoch,accepted_authorization_version,subject_expires_at,authority_generation)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$29,'CREDIT',$20::numeric,$21,$22,$23,'[]',$24,$25,$26,$27,$28)`, append(scopeArgs(scope), c.Identity.TurnID, c.Identity.RunID, c.Identity.OperationID, c.Identity.CommitKey, c.Identity.RequestFingerprint, c.Acceptance.QuoteID, actual.TermsHash, c.Acceptance.QuoteTag, c.Acceptance.PriceVersion, c.Acceptance.TaskHash, c.InputSourceID, c.InputHash, c.InputCanonicalBytes, c.PrivateCompilerPolicy, amount.String(), reservationID, string(c.CanonicalRouteJSON), performanceRawHash(c.CanonicalRouteJSON), performanceRawHash([]byte(`[]`)), c.Actor.SessionEpoch, c.Actor.AuthorizationVersion, c.Actor.SubjectExpiresAt, c.AuthorityGeneration, c.ApprovedExperimentCompilerPolicy)...)
	if e != nil {
		return domain.PlayerTurnAdmission{}, playerTurnError(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.player_turn_quota_allocations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,logical_quota_key,calendar_kind,window_start,window_end,hard_quantity,free_quantity,allocation_state)SELECT x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,v->'window'->>'logicalKey',v->'window'->>'kind',(v->'window'->>'startsAt')::timestamptz AT TIME ZONE'UTC',(v->'window'->>'endsAt')::timestamptz AT TIME ZONE'UTC',(v->>'hardQuantity')::integer,(v->>'freeQuantity')::integer,'RESERVED'FROM dreamecho_commerce.player_turn_admissions x CROSS JOIN LATERAL jsonb_array_elements(x.allocations_json::jsonb)v WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.turn_id=$6 AND x.run_id=$7 ORDER BY v->'window'->>'logicalKey',v->'window'->>'kind'`, append(scopeArgs(scope), c.Identity.TurnID, c.Identity.RunID)...)
	if e != nil {
		return domain.PlayerTurnAdmission{}, playerTurnError(e)
	}
	if amount > 0 {
		if e = ensureAccounts(ctx, tx, scope, "CREDIT"); e != nil {
			return domain.PlayerTurnAdmission{}, playerTurnError(e)
		}
		w, e := wallet(ctx, tx, scope, "CREDIT")
		if e != nil {
			return domain.PlayerTurnAdmission{}, playerTurnError(e)
		}
		account, e := domain.NewAccount(w.AccountID, w.Currency, int64(w.Balance), w.Held, false)
		if e != nil {
			return domain.PlayerTurnAdmission{}, e
		}
		if _, e = account.Reserve(amount); e != nil {
			return domain.PlayerTurnAdmission{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id,retail_quote_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'CREDIT',$10::numeric,$10::numeric,NULL,$11)`, append(scopeArgs(scope), c.Identity.TurnID, c.Identity.RunID, reservationID, w.AccountID, amount.String(), c.Acceptance.QuoteID)...)
		if e != nil {
			return domain.PlayerTurnAdmission{}, playerTurnError(e)
		}
	}
	return st.InspectPlayerTurnAdmission(ctx, c.Actor, c.Identity)
}
