package postgres

import (
	"context"
	"encoding/json"
	"errors"

	worldPublicationHash "dreamecho.local/core/internal/world/adapters/publicationhash"
	"dreamecho.local/core/internal/world/application/facade"
	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

var _ ports.ForkRepository = (*Repository)(nil)

func (r *Repository) InspectBranchFork(ctx context.Context, s ports.OwnerScope, key, fingerprint string) (ports.BranchForkReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.BranchForkReceipt{}, e
	}
	var out ports.BranchForkReceipt
	e = tx.QueryRow(ctx, `SELECT instance_id,branch_id,parent_branch_id,idempotency_key,request_fingerprint,fork_sequence,fork_sequence,created_at FROM dreamecho_world.branch_fork_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, s.TenantID, s.PrincipalID, s.Region, key).Scan(&out.InstanceID, &out.BranchID, &out.ParentBranchID, &out.IdempotencyKey, &out.RequestFingerprint, &out.ForkEventSequence, &out.WorldRevision, &out.CreatedAt)
	if e != nil {
		return out, storageError(e)
	}
	if out.RequestFingerprint != fingerprint {
		return ports.BranchForkReceipt{}, ports.ErrConflict
	}
	out.Replayed = true
	return out, nil
}
func (r *Repository) PrepareBranchFork(ctx context.Context, s ports.Scope, expected, cutoff uint64) (ports.BranchForkBasis, error) {
	b, e := r.LockBranch(ctx, s)
	if e != nil {
		return ports.BranchForkBasis{}, e
	}
	if b.Revision != expected || b.ActiveTurnID != "" || cutoff > expected {
		return ports.BranchForkBasis{}, ports.ErrConflict
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.BranchForkBasis{}, e
	}
	// Establish an explicit CURRENT baseline for an older installation. Historical
	// cutoffs are never reconstructed from this row or silently approximated.
	if cutoff == expected {
		if _, e = tx.Exec(ctx, `SELECT dreamecho_world.capture_branch_fork_snapshot($1,$2,$3,$4,$5)`, scopeArgs(s)...); e != nil {
			return ports.BranchForkBasis{}, e
		}
	}
	var out ports.BranchForkBasis
	e = tx.QueryRow(ctx, `SELECT s.event_sequence,s.state_hash,s.captured_at FROM dreamecho_world.branch_fork_snapshots s JOIN dreamecho_world.branch_snapshot_provenance p USING(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash) WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence)=($1,$2,$3,$4,$5,$6) AND p.snapshot_captured_at=s.captured_at`, args(s, cutoff)...).Scan(&out.Sequence, &out.SnapshotHash, &out.CapturedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, ports.ErrForkSnapshotUnavailable
	}
	return out, storageError(e)
}
func (r *Repository) CreateBranchFork(ctx context.Context, s ports.Scope, c ports.BranchForkCommand) (ports.BranchForkReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.BranchForkReceipt{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_world.create_branch_fork($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, args(s, c.BranchID, c.ExpectedRevision, c.Basis.Sequence, c.Basis.SnapshotHash, c.IdempotencyKey, c.RequestFingerprint)...).Scan(&raw)
	if e != nil {
		return ports.BranchForkReceipt{}, storageError(e)
	}
	var out ports.BranchForkReceipt
	if json.Unmarshal(raw, &out) != nil {
		return out, domain.ErrInvalid
	}
	return out, nil
}
func (r *Repository) ReadBranchForkOrigin(ctx context.Context, s ports.Scope) (ports.BranchForkOrigin, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return ports.BranchForkOrigin{}, e
	}
	var out ports.BranchForkOrigin
	e = tx.QueryRow(ctx, `SELECT parent_branch_id,fork_sequence,snapshot_hash,snapshot_captured_at FROM dreamecho_world.branch_fork_commands WHERE `+scopeWhere, scopeArgs(s)...).Scan(&out.FromBranchID, &out.CutoffSequence, &out.SnapshotHash, &out.CapturedAt)
	return out, storageError(e)
}

// ReadForkEntryBinding returns the real ancestral admission, with no second
// Content adoption and no grant copy. Core still validates its live Content gate.
func (r *Repository) ReadForkEntryBinding(ctx context.Context, s ports.Scope) (domain.EntryBinding, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.EntryBinding{}, e
	}
	var out domain.EntryBinding
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_world.branch_fork_entry_binding($1,$2,$3,$4,$5)`, scopeArgs(s)...).Scan(&raw)
	if e != nil {
		return out, storageError(e)
	}
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return out, ports.ErrNotFound
	}
	if out.Kind == "private_playtest" || out.Kind == "approved_experiment" {
		// This is a derived CHILD entry binding backed by branch_fork_commands,
		// never a cloned root creation/adoption receipt. The original grant and
		// public ingress identity stay unchanged; the current entry scope is exact.
		var binding map[string]any
		if json.Unmarshal(out.JSON, &binding) != nil {
			return out, domain.ErrInvalid
		}
		binding["scope"] = map[string]any{"tenantId": s.TenantID, "instanceId": s.InstanceID, "branchId": s.BranchID}
		delete(binding, "bindingHash")
		body, e := json.Marshal(binding)
		if e != nil {
			return out, e
		}
		if out.Kind == "approved_experiment" {
			out.BindingHash, e = facade.ApprovedExperimentBindingHash(body, worldPublicationHash.Hasher{})
		} else {
			out.BindingHash, e = facade.PlaytestEntryBindingHash(body)
		}
		if e != nil {
			return out, e
		}
		binding["bindingHash"] = out.BindingHash
		out.JSON, e = json.Marshal(binding)
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
