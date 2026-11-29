package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
)

var _ ports.AuthorRuntimeCompletionStore = (*PerformanceRoutingStore)(nil)

func (s *PerformanceRoutingStore) ReadAuthorRuntimeCompletion(ctx context.Context, l domain.AuthorExecutionLocator) (domain.AuthorRuntimeCompletionOriginal, error) {
	out := domain.AuthorRuntimeCompletionOriginal{}
	if s == nil || s.fixture.AdapterKey != authorAdapterKey || domain.ValidateAuthorExecutionLocator(l) != nil {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	// Assigned actual LOGIN, owner scope and immutable task/operation identity;
	// no claim/active/source/expiry gate on historical metadata recovery.
	e = tx.QueryRow(ctx, `SELECT z.operation_id,z.request_hash,z.candidate_hash,z.result_source_id,z.terminal_hash FROM dreamecho_operations.author_runtime_completions z JOIN dreamecho_operations.author_execution_tasks j USING(tenant_id,principal_id,region,operation_id) WHERE z.tenant_id=$1 AND z.principal_id=$2 AND z.region=$3 AND j.task_id=$4 AND z.operation_id=$5 AND j.assigned_service_login::text=session_user::text`, authorExecutionArgs(l)...).Scan(&out.OperationID, &out.RequestHash, &out.CandidateHash, &out.ResultSourceID, &out.TerminalHash)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return domain.AuthorRuntimeCompletionOriginal{}, routingDBError(e)
	}
	out.Located = true
	return out, nil
}
func (s *PerformanceRoutingStore) StageAuthorRuntimeCompletion(ctx context.Context, c domain.AuthorRuntimeCompletionStage) error {
	if s == nil || s.fixture.AdapterKey != authorAdapterKey || c.Validate() != nil {
		return domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.stage_author_runtime_completion($1,$2,$3,$4,$5,$6)`, c.Lease.Scope.TenantID, c.Lease.Scope.PrincipalID, c.Lease.Scope.Region, c.Lease.OperationID, c.RequestHash, c.CandidateHash)
	return routingDBError(e)
}
func (s *PerformanceRoutingStore) FinishAuthorRuntimeCompletion(ctx context.Context, c domain.AuthorRuntimeCompletionWrite) (domain.AuthorExecutionTask, error) {
	var out domain.AuthorExecutionTask
	if e := s.StageAuthorRuntimeCompletion(ctx, c.Stage); e != nil {
		return out, e
	}
	if c.Validate() != nil {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	l := c.Stage.Lease
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.author_runtime_completions(tenant_id,principal_id,region,operation_id,request_hash,candidate_hash,result_source_id,terminal_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, l.Scope.TenantID, l.Scope.PrincipalID, l.Scope.Region, l.OperationID, c.Stage.RequestHash, c.Stage.CandidateHash, c.ResultSourceID, c.TerminalHash)
	if e != nil {
		return out, routingDBError(e)
	}
	if e = bindAuthorExecutionWrite(ctx, l.AuthorExecutionLocator); e != nil {
		return out, e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_tasks j SET state='DONE',task_version=task_version+1,terminal_hash=$6 WHERE `+authorTaskWhere+` AND task_version=$7 AND state='LEASED'`, authorExecutionArgs(l.AuthorExecutionLocator, c.TerminalHash, l.TaskVersion)...)
	if e != nil {
		return out, routingDBError(e)
	}
	if tag.RowsAffected() != 1 {
		return out, domain.ErrRoutingOriginalConflict
	}
	return NewAuthorExecutionStore().ReadTask(ctx, l.AuthorExecutionLocator)
}
