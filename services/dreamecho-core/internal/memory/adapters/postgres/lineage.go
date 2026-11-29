package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ ports.LineageRepository = (*Repository)(nil)

func lineageError(err error) error {
	var postgres *pgconn.PgError
	if errors.As(err, &postgres) && postgres.Code == "23514" {
		if postgres.ConstraintName == "dreamecho_lineage_capacity" {
			return domain.ErrLineageCapacity
		}
		return domain.ErrConflict
	}
	return storageError(err)
}

func lockLineage(ctx context.Context, scope domain.Scope) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `SELECT dreamecho_memory.lock_lineage_scope($1,$2,$3,$4,$5)`, args(scope)...)
	return err
}

func lineageHash(scope domain.Scope, plan domain.LineagePlan) (string, error) {
	i := plan.Identity
	raw, err := json.Marshal(map[string]any{
		"scope":             map[string]string{"tenantId": scope.TenantID, "principalId": scope.PrincipalID, "region": scope.Region, "instanceId": scope.InstanceID, "branchId": scope.BranchID},
		"identity":          map[string]any{"turnId": i.TurnID, "runId": i.RunID, "commitKey": i.CommitKey, "fence": i.Fence, "authorityGeneration": i.AuthorityGeneration, "planRevision": i.PlanRevision},
		"candidateSourceId": plan.CandidateSourceID, "deliverySourceId": plan.DeliverySourceID,
		"contextBindingHash": plan.ContextBindingHash, "sources": plan.Sources,
	})
	if err != nil {
		return "", err
	}
	return wire.CanonicalHash(raw)
}

func (r *Repository) InspectLineage(ctx context.Context, scope domain.Scope, identity domain.LineagePlanIdentity) (domain.LineageReservation, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LineageReservation{}, err
	}
	var result domain.LineageReservation
	var sources []byte
	err = tx.QueryRow(ctx, `SELECT turn_id,run_id,commit_key,fence,authority_generation,plan_revision,plan_hash,state,candidate_source_id,delivery_source_id,context_binding_hash,sources FROM dreamecho_memory.lineage_plans WHERE `+whereScope+` AND turn_id=$6 AND run_id=$7`, args(scope, identity.TurnID, identity.RunID)...).Scan(&result.Identity.TurnID, &result.Identity.RunID, &result.Identity.CommitKey, &result.Identity.Fence, &result.Identity.AuthorityGeneration, &result.Identity.PlanRevision, &result.PlanHash, &result.State, &result.CandidateSourceID, &result.DeliverySourceID, &result.ContextBindingHash, &sources)
	if err != nil {
		return domain.LineageReservation{}, lineageError(err)
	}
	if result.Identity != identity || json.Unmarshal(sources, &result.Sources) != nil {
		return domain.LineageReservation{}, domain.ErrConflict
	}
	return result, nil
}

func (r *Repository) ReserveLineage(ctx context.Context, scope domain.Scope, plan domain.LineagePlan) (domain.LineageReservation, error) {
	// Acquire the same branch mutex before any source row, including on a replay.
	if _, err := r.LockGovernance(ctx, scope); err != nil {
		return domain.LineageReservation{}, err
	}
	if err := lockLineage(ctx, scope); err != nil {
		return domain.LineageReservation{}, err
	}
	plan.Sources = append([]domain.SourceRef(nil), plan.Sources...)
	sort.Slice(plan.Sources, func(i, j int) bool { return plan.Sources[i].SourceID < plan.Sources[j].SourceID })
	digest, err := lineageHash(scope, plan)
	if err != nil {
		return domain.LineageReservation{}, err
	}
	existing, err := r.InspectLineage(ctx, scope, plan.Identity)
	if err == nil {
		if existing.PlanHash != digest {
			return domain.LineageReservation{}, domain.ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.LineageReservation{}, err
	}
	if err = r.lockSources(ctx, scope, sourceIDs(plan.Sources), false); err != nil {
		return domain.LineageReservation{}, err
	}
	g, err := r.LockGovernance(ctx, scope)
	if err != nil {
		return domain.LineageReservation{}, err
	}
	refs, err := r.currentRefs(ctx, scope, plan.Sources, g.Revision)
	if err != nil {
		return domain.LineageReservation{}, err
	}
	for n := range refs {
		if refs[n] != plan.Sources[n] {
			return domain.LineageReservation{}, domain.ErrConflict
		}
	}
	tx, _ := platform.Session(ctx)
	sources, err := json.Marshal(plan.Sources)
	if err != nil {
		return domain.LineageReservation{}, err
	}
	i := plan.Identity
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.lineage_plans(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,fence,authority_generation,plan_revision,candidate_source_id,delivery_source_id,context_binding_hash,plan_hash,sources) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, args(scope, i.TurnID, i.RunID, i.CommitKey, i.Fence, i.AuthorityGeneration, i.PlanRevision, plan.CandidateSourceID, plan.DeliverySourceID, plan.ContextBindingHash, digest, sources)...)
	if err != nil {
		return domain.LineageReservation{}, lineageError(err)
	}
	return r.InspectLineage(ctx, scope, i)
}

func (r *Repository) CloseLineage(ctx context.Context, scope domain.Scope, command domain.LineageCloseCommand) error {
	// No source reads or read_ready requirement: revocation must not prevent an
	// original known abort from closing its unused reservation and releasing funds.
	if err := lockLineage(ctx, scope); err != nil {
		return err
	}
	reservation, err := r.InspectLineage(ctx, scope, command.Identity)
	if err != nil {
		return err
	}
	if reservation.State == command.Outcome {
		return nil
	}
	if reservation.State != "ACTIVE" {
		return domain.ErrConflict
	}
	tx, _ := platform.Session(ctx)
	_, err = tx.Exec(ctx, `UPDATE dreamecho_memory.lineage_plans SET state=$8 WHERE `+whereScope+` AND turn_id=$6 AND run_id=$7`, args(scope, command.Identity.TurnID, command.Identity.RunID, command.Outcome)...)
	return lineageError(err)
}
