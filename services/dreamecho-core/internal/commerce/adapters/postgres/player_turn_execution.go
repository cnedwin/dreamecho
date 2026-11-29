package postgres

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// Read the accepted original without the fresh PLAYER browser/quote checks in
// playerTurnSession. Actual current worker/source/send checks belong to Core and
// the new physical binding guard; this method returns no consumption authority.
func (*PlayerTurnStore) ReadPlayerTurnExecutionSnapshot(ctx context.Context, scope domain.PlayerTurnScope, id domain.PlayerTurnIdentity) (domain.PlayerTurnAdmission, error) {
	var out domain.PlayerTurnAdmission
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var matches bool
	e = tx.QueryRow(ctx, `SELECT current_role='dreamecho_core'AND dreamecho_operations.context_matches($1,$2,$3)AND dreamecho_operations.object_matches($4,$5)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID).Scan(&matches)
	if e != nil {
		return out, playerTurnError(e)
	}
	if !matches {
		return out, domain.ErrPerformanceQuoteInvalid
	}
	c := &out.Command
	c.Actor.Scope = scope
	var units, route, alloc string
	var reservation, policy, approvedPolicy *string
	e = tx.QueryRow(ctx, `SELECT x.turn_id,x.run_id,x.operation_id,x.commit_key,x.request_fingerprint,x.quote_id,x.quote_tag,x.price_version,x.task_hash,x.input_source_id,x.input_hash,x.input_canonical_bytes,x.private_compiler_policy,x.approved_experiment_policy,x.authority_generation,x.route_json,x.route_hash,x.allocations_json,x.allocation_hash,x.reservation_id,x.charge_units::text,x.accepted_session_epoch,x.accepted_authorization_version,x.subject_expires_at,x.accepted_at,q.terms_json::jsonb->'price'->>'chargeKind'FROM dreamecho_commerce.player_turn_admissions x JOIN dreamecho_commerce.performance_retail_quotes q ON q.tenant_id=x.tenant_id AND q.principal_id=x.principal_id AND q.region=x.region AND q.quote_id=x.quote_id WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.turn_id=$6 AND x.run_id=$7`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, id.TurnID, id.RunID).Scan(&c.Identity.TurnID, &c.Identity.RunID, &c.Identity.OperationID, &c.Identity.CommitKey, &c.Identity.RequestFingerprint, &c.Acceptance.QuoteID, &c.Acceptance.QuoteTag, &c.Acceptance.PriceVersion, &c.Acceptance.TaskHash, &c.InputSourceID, &c.InputHash, &c.InputCanonicalBytes, &policy, &approvedPolicy, &c.AuthorityGeneration, &route, &out.RouteHash, &alloc, &out.AllocationHash, &reservation, &units, &c.Actor.SessionEpoch, &c.Actor.AuthorizationVersion, &c.Actor.SubjectExpiresAt, &out.CreatedAt, &out.ChargeKind)
	if e != nil {
		return domain.PlayerTurnAdmission{}, playerTurnError(e)
	}
	if c.Identity != id {
		return domain.PlayerTurnAdmission{}, domain.ErrPerformanceQuoteConflict
	}
	out.ChargeUnits, e = domain.ParseCreditUnits(units)
	if e != nil {
		return domain.PlayerTurnAdmission{}, domain.ErrPerformanceQuoteUnavailable
	}
	c.CanonicalRouteJSON = []byte(route)
	out.CanonicalAllocationsJSON = []byte(alloc)
	c.PrivateCompilerPolicy = policy
	c.ApprovedExperimentCompilerPolicy = approvedPolicy
	if reservation != nil {
		out.ReservationID = *reservation
	}
	return out, nil
}
