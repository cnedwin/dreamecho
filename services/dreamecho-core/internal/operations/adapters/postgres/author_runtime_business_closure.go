package postgres

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
)

// Metadata only; no sender, pool, local handler or supplier verifier.
type AuthorRuntimeBusinessClosureStore struct{ validator RoutingCanonicalValidator }

var _ ports.AuthorRuntimeBusinessClosureStore = (*AuthorRuntimeBusinessClosureStore)(nil)

func NewAuthorRuntimeBusinessClosureStore(v RoutingCanonicalValidator) (*AuthorRuntimeBusinessClosureStore, error) {
	if v == nil || routingNil(v) {
		return nil, domain.ErrRoutingNotConfigured
	}
	return &AuthorRuntimeBusinessClosureStore{v}, nil
}
func (s *AuthorRuntimeBusinessClosureStore) ReadAuthorRuntimeBusinessClosure(ctx context.Context, l domain.AuthorExecutionLocator) (domain.AuthorRuntimeBusinessClosureOriginal, error) {
	var out domain.AuthorRuntimeBusinessClosureOriginal
	if s == nil || domain.ValidateAuthorExecutionLocator(l) != nil {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var actor, proof string
	e = tx.QueryRow(ctx, `SELECT tr.private_json::jsonb->'actor',ad.content_hash,ad.request_fingerprint,tr.content_hash,CASE WHEN x.operation_id IS NULL THEN '' ELSE dreamecho_operations.routing_jcs_value(jsonb_build_object('body',x.body_json::jsonb,'contentHash',x.content_hash))END
 FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_operations.author_runtime_dispatches d USING(tenant_id,principal_id,region,operation_id,task_id)
 JOIN dreamecho_commerce.performance_admissions ad USING(tenant_id,principal_id,region,operation_id)
 JOIN dreamecho_commerce.performance_terminal_receipts tr USING(tenant_id,principal_id,region,operation_id)
 LEFT JOIN dreamecho_operations.author_runtime_business_exclusions x USING(tenant_id,principal_id,region,operation_id)
 WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.task_id=$4 AND j.operation_id=$5 AND j.assigned_service_login::text=session_user::text`, authorExecutionArgs(l)...).Scan(&actor, &out.AdmissionHash, &out.AdmissionFingerprint, &out.TerminalHash, &proof)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return domain.AuthorRuntimeBusinessClosureOriginal{}, routingDBError(e)
	}
	if proof != "" && s.validator.Validate("#/$defs/AuthorRuntimeBusinessExclusionV1", []byte(proof)) != nil {
		return domain.AuthorRuntimeBusinessClosureOriginal{}, domain.ErrRoutingInvalid
	}
	out.Located = true
	out.CanonicalActorJSON = []byte(actor)
	out.CanonicalExclusionJSON = []byte(proof)
	return out, nil
}
func (s *AuthorRuntimeBusinessClosureStore) StageAuthorRuntimeBusinessClosure(ctx context.Context, c domain.AuthorRuntimeBusinessClosureStage) (domain.LockedAuthorRuntimeBusinessClosure, error) {
	var out domain.LockedAuthorRuntimeBusinessClosure
	if s == nil || domain.ValidateAuthorExecutionLocator(c.Locator) != nil || !domain.ValidPerformancePolicyID(c.ExclusionID, "decision") || len(c.CanonicalCauseJSON) < 2 || len(c.CanonicalCauseJSON) > 4096 {
		return out, domain.ErrRoutingInvalid
	}
	snapshot := bytes.Clone(c.CanonicalCauseJSON)
	canonical, e := jsoncanonicalizer.Transform(snapshot)
	if e != nil || !bytes.Equal(canonical, snapshot) {
		return out, domain.ErrRoutingInvalid
	}
	var req map[string]json.RawMessage
	var kind string
	if json.Unmarshal(snapshot, &req) != nil || json.Unmarshal(req["kind"], &kind) != nil {
		return out, domain.ErrRoutingInvalid
	}
	if kind == "user_cancelled" {
		if s.validator.Validate("#/$defs/AuthorRuntimeBusinessUserCauseV1", snapshot) != nil {
			return out, domain.ErrRoutingInvalid
		}
	} else if (kind != "source_erased" && kind != "execution_deadline_reached") || len(req) != 1 {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw *string
	l := c.Locator
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.stage_author_runtime_business_exclusion($1,$2,$3,$5,$4,$6,$7)`, authorExecutionArgs(l, c.ExclusionID, string(snapshot))...).Scan(&raw)
	if e != nil {
		return out, routingDBError(e)
	}
	if raw == nil {
		out.TerminalLocated = true
		return out, nil
	}
	out.CanonicalExclusionJSON = []byte(*raw)
	if len(out.CanonicalExclusionJSON) > 16384 || s.validator.Validate("#/$defs/AuthorRuntimeBusinessExclusionV1", out.CanonicalExclusionJSON) != nil {
		return domain.LockedAuthorRuntimeBusinessClosure{}, domain.ErrRoutingInvalid
	}
	return out, nil
}
func (s *AuthorRuntimeBusinessClosureStore) FinishAuthorRuntimeBusinessClosure(ctx context.Context, c domain.AuthorRuntimeBusinessClosureFinish) (domain.AuthorExecutionTask, error) {
	var out domain.AuthorExecutionTask
	if s == nil || domain.ValidateAuthorExecutionLocator(c.Locator) != nil || !s.hashValid(c.ExclusionHash) || !s.hashValid(c.TerminalHash) {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_runtime_business_exclusions SET terminal_hash=$6 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND task_id=$4 AND operation_id=$5 AND content_hash=$7 AND creation_xid=pg_current_xact_id()AND terminal_hash IS NULL`, authorExecutionArgs(c.Locator, c.TerminalHash, c.ExclusionHash)...)
	if e != nil {
		return out, routingDBError(e)
	}
	if tag.RowsAffected() != 1 {
		return out, domain.ErrRoutingOriginalConflict
	}
	if e = bindAuthorExecutionWrite(ctx, c.Locator); e != nil {
		return out, e
	}
	tag, e = tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_tasks j SET state='DONE',task_version=j.task_version+1,terminal_hash=$6 WHERE `+authorTaskWhere+` AND j.state<>'DONE'AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_business_exclusions x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.principal_id AND x.region=j.region AND x.operation_id=j.operation_id AND x.task_id=j.task_id AND x.content_hash=$7 AND x.terminal_hash=$6 AND x.creation_xid=pg_current_xact_id()AND j.task_version=(x.body_json::jsonb->>'beforeTaskVersion')::bigint)`, authorExecutionArgs(c.Locator, c.TerminalHash, c.ExclusionHash)...)
	if e != nil {
		return out, routingDBError(e)
	}
	if tag.RowsAffected() != 1 {
		return out, domain.ErrRoutingOriginalConflict
	}
	return NewAuthorExecutionStore().ReadTask(ctx, c.Locator)
}

func (s *AuthorRuntimeBusinessClosureStore) hashValid(v string) bool {
	raw, e := json.Marshal(v)
	return e == nil && s.validator.Validate("#/$defs/Hash", raw) == nil
}
