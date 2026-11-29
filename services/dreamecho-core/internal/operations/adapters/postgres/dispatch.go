package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
)

var _ ports.DispatchStore = (*Store)(nil)

func (s *Store) DispatchBudget(ctx context.Context, v domain.Scope, i domain.Identity) (domain.DispatchBudget, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.DispatchBudget{}, e
	}
	var b domain.DispatchBudget
	var pending bool
	e = tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE consumed_at IS NOT NULL AND budget_kind='NORMAL'),count(*) FILTER(WHERE consumed_at IS NOT NULL AND budget_kind='EXTRA'),coalesce(bool_or(status IN ('AUTHORIZED','SENT','UNKNOWN')),false) FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere, args(v, i.TurnID, i.RunID)...).Scan(&b.NormalUsed, &b.ExtraUsed, &pending)
	if e == nil && pending {
		return b, domain.ErrDispatchPending
	}
	return b, e
}
func (s *Store) ConsumeDispatch(ctx context.Context, v domain.Scope, c domain.DispatchSpec) (domain.DispatchConsumption, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.DispatchConsumption{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.dispatch_authorizations(`+columns+`,dispatch_id,provider_call_id,request_hash,route_hash,step_id,call_attempt,budget_kind,expected_fence,expected_authority_generation) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, args(v, c.Identity.TurnID, c.Identity.RunID, c.DispatchID, c.ProviderCallID, c.RequestHash, c.RouteHash, c.StepID, c.CallAttempt, c.BudgetKind, c.Fence, c.AuthorityGeneration)...)
	if e != nil {
		return domain.DispatchConsumption{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.dispatch_bindings(`+columns+`,dispatch_id,plan_revision,step_id,call_attempt,consumption_operation_id,manifest_hash,context_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args(v, c.Identity.TurnID, c.Identity.RunID, c.DispatchID, c.PlanRevision, c.StepID, c.CallAttempt, c.ConsumptionOperationID, c.ManifestHash, c.ContextHash)...)
	if e != nil {
		return domain.DispatchConsumption{}, e
	}
	var callID string
	if e = tx.QueryRow(ctx, `SELECT dreamecho_operations.consume_dispatch($1)`, c.DispatchID).Scan(&callID); e != nil {
		return domain.DispatchConsumption{}, e
	}
	if callID != c.ProviderCallID {
		return domain.DispatchConsumption{}, domain.ErrInconsistent
	}
	var result domain.DispatchConsumption
	e = tx.QueryRow(ctx, `SELECT consumed_at,(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND consumed_at IS NOT NULL AND budget_kind='NORMAL'),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND consumed_at IS NOT NULL AND budget_kind='EXTRA') FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND dispatch_id=$8`, args(v, c.Identity.TurnID, c.Identity.RunID, c.DispatchID)...).Scan(&result.ConsumedAt, &result.Budget.NormalUsed, &result.Budget.ExtraUsed)
	return result, e
}
func (s *Store) FinalizeDispatch(ctx context.Context, v domain.Scope, o domain.DispatchOutcome) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var status, requestHash string
	e = tx.QueryRow(ctx, `SELECT status,request_hash FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND dispatch_id=$8 FOR UPDATE`, args(v, o.Identity.TurnID, o.Identity.RunID, o.DispatchID)...).Scan(&status, &requestHash)
	if e != nil {
		return missing(e)
	}
	if requestHash != o.RequestHash {
		return domain.ErrConflict
	}
	var oldOutcome, oldHash string
	e = tx.QueryRow(ctx, `SELECT outcome,coalesce(response_hash,'') FROM dreamecho_operations.dispatch_outcomes WHERE `+identityWhere+` AND dispatch_id=$8`, args(v, o.Identity.TurnID, o.Identity.RunID, o.DispatchID)...).Scan(&oldOutcome, &oldHash)
	if e == nil {
		if oldOutcome != o.Outcome || oldHash != o.ResponseHash || status != o.Outcome {
			return domain.ErrConflict
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if status != "SENT" {
		return domain.ErrConflict
	}
	if _, e = tx.Exec(ctx, `UPDATE dreamecho_operations.dispatch_authorizations SET status=$9 WHERE `+identityWhere+` AND dispatch_id=$8 AND status='SENT'`, args(v, o.Identity.TurnID, o.Identity.RunID, o.DispatchID, o.Outcome)...); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.dispatch_outcomes(`+columns+`,dispatch_id,outcome,response_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,''))`, args(v, o.Identity.TurnID, o.Identity.RunID, o.DispatchID, o.Outcome, o.ResponseHash)...)
	return e
}
