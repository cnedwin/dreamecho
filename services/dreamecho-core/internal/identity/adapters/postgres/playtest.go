package postgres

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
)

var _ ports.PlaytestRepository = (*MembershipReader)(nil)

func checkPlaytestScope(ctx context.Context, s domain.PlaytestScope) (platform.Executor, error) {
	if s.Validate() != nil {
		return nil, domain.ErrUnauthorized
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var matched bool
	if e = tx.QueryRow(ctx, `SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3),false)`, s.TenantID, s.PrincipalID, s.Region).Scan(&matched); e != nil {
		return nil, e
	}
	if !matched {
		return nil, domain.ErrUnauthorized
	}
	return tx, nil
}
func (r *MembershipReader) LockPlaytestReadBarrier(ctx context.Context, s domain.PlaytestScope) error {
	tx, e := checkPlaytestScope(ctx, s)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_read_scope($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region)
	return e
}
func readPlaytestAssignment(ctx context.Context, s domain.PlaytestScope) (domain.PlaytestPairAssignment, error) {
	tx, e := checkPlaytestScope(ctx, s)
	if e != nil {
		return domain.PlaytestPairAssignment{}, e
	}
	var a domain.PlaytestPairAssignment
	e = tx.QueryRow(ctx, `SELECT tenant_id,region,author_principal_id,viewer_principal_id,author_membership_id,viewer_membership_id,core_login::text,configuration_hash FROM dreamecho_identity.playtest_pair_assignments WHERE tenant_id=$1 AND region=$3 AND (author_principal_id=$2 OR viewer_principal_id=$2) AND core_login=session_user`, s.TenantID, s.PrincipalID, s.Region).Scan(&a.TenantID, &a.Region, &a.AuthorPrincipalID, &a.ViewerPrincipalID, &a.AuthorMembershipID, &a.ViewerMembershipID, &a.CoreLogin, &a.ConfigurationHash)
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.ErrPlaytestUnavailable
	}
	return a, e
}
func (r *MembershipReader) LockPlaytestInitialization(ctx context.Context, s domain.PlaytestScope) (domain.PlaytestPairAssignment, time.Time, error) {
	tx, e := checkPlaytestScope(ctx, s)
	if e != nil {
		return domain.PlaytestPairAssignment{}, time.Time{}, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_witness_scope($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region); e != nil {
		return domain.PlaytestPairAssignment{}, time.Time{}, e
	}
	a, e := readPlaytestAssignment(ctx, s)
	if e != nil {
		return a, time.Time{}, e
	}
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return a, now, e
}

const playtestWitnessColumns = `w.tenant_id,w.principal_id,w.region,w.participant_role,w.author_principal_id,w.viewer_principal_id,p.configuration_hash,p.core_login::text,w.control_revision,w.session_present,w.session_active,w.session_epoch,w.authorization_version,w.membership_present,w.membership_id,w.membership_authorization_version,w.membership_valid_until,w.authority_present,w.authority_generation,w.authority_ready,w.continuity_class,w.proof_hash,w.history_scope_hash,w.dispatch_budget_scope_hash,w.proof_expires_at,w.cluster_identity,w.database_identity,w.writer_identity,w.old_writer_fenced,w.observed_at`

func scanPlaytestWitness(row pgx.Row) (domain.PlaytestParticipantWitness, error) {
	var w domain.PlaytestParticipantWitness
	e := row.Scan(&w.Scope.TenantID, &w.Scope.PrincipalID, &w.Scope.Region, &w.Role, &w.AuthorPrincipalID, &w.ViewerPrincipalID, &w.ConfigurationHash, &w.CoreLogin, &w.ControlRevision, &w.SessionPresent, &w.SessionActive, &w.SessionEpoch, &w.AuthorizationVersion, &w.MembershipPresent, &w.MembershipID, &w.MembershipAuthorizationVersion, &w.MembershipValidUntil, &w.AuthorityPresent, &w.AuthorityGeneration, &w.AuthorityReady, &w.ContinuityClass, &w.ProofHash, &w.HistoryScopeHash, &w.DispatchBudgetScopeHash, &w.ProofExpiresAt, &w.ClusterIdentity, &w.DatabaseIdentity, &w.WriterIdentity, &w.OldWriterFenced, &w.ObservedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.ErrPlaytestUnavailable
	}
	return w, e
}
func readPlaytestWitnessFor(ctx context.Context, current domain.PlaytestScope, id string) (domain.PlaytestParticipantWitness, error) {
	tx, e := checkPlaytestScope(ctx, current)
	if e != nil {
		return domain.PlaytestParticipantWitness{}, e
	}
	return scanPlaytestWitness(tx.QueryRow(ctx, `SELECT `+playtestWitnessColumns+` FROM dreamecho_identity.playtest_participant_witnesses w JOIN dreamecho_identity.playtest_pair_assignments p USING(tenant_id,region,author_principal_id,viewer_principal_id) WHERE w.tenant_id=$1 AND w.principal_id=$2 AND w.region=$3 AND p.core_login=session_user FOR SHARE OF w`, current.TenantID, id, current.Region))
}
func (r *MembershipReader) ReadPlaytestWitness(ctx context.Context, s domain.PlaytestScope) (domain.PlaytestParticipantWitness, time.Time, error) {
	if e := r.LockPlaytestReadBarrier(ctx, s); e != nil {
		return domain.PlaytestParticipantWitness{}, time.Time{}, e
	}
	w, e := readPlaytestWitnessFor(ctx, s, s.PrincipalID)
	if e != nil {
		return w, time.Time{}, e
	}
	tx, _ := platform.Session(ctx)
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return w, now, e
}
func (r *MembershipReader) InitializePlaytestWitness(ctx context.Context, s domain.PlaytestScope, role domain.Role) (domain.PlaytestParticipantWitness, time.Time, error) {
	a, e := readPlaytestAssignment(ctx, s)
	if e != nil {
		return domain.PlaytestParticipantWitness{}, time.Time{}, e
	}
	tx, _ := platform.Session(ctx)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_identity.playtest_participant_witnesses(tenant_id,principal_id,region,author_principal_id,viewer_principal_id,participant_role)VALUES($1,$2,$3,$4,$5,$6)`, s.TenantID, s.PrincipalID, s.Region, a.AuthorPrincipalID, a.ViewerPrincipalID, string(role))
	if e != nil {
		var p *pgconn.PgError
		if errors.As(e, &p) && p.Code == "23505" {
			e = domain.ErrPlaytestConflict
		}
		return domain.PlaytestParticipantWitness{}, time.Time{}, e
	}
	return r.ReadPlaytestWitness(ctx, s)
}
func (r *MembershipReader) ReadPlaytestPair(ctx context.Context, s domain.PlaytestScope) (domain.PlaytestPairWitness, error) {
	if e := r.LockPlaytestReadBarrier(ctx, s); e != nil {
		return domain.PlaytestPairWitness{}, e
	}
	a, e := readPlaytestAssignment(ctx, s)
	if e != nil {
		return domain.PlaytestPairWitness{}, e
	}
	ids := []string{a.AuthorPrincipalID, a.ViewerPrincipalID}
	if ids[1] < ids[0] {
		ids[0], ids[1] = ids[1], ids[0]
	}
	var out domain.PlaytestPairWitness
	out.Assignment = a
	for _, id := range ids {
		w, e := readPlaytestWitnessFor(ctx, s, id)
		if e != nil {
			return domain.PlaytestPairWitness{}, e
		}
		if w.Role == domain.Author {
			out.Author = w
		} else if w.Role == domain.Player {
			out.Viewer = w
		} else {
			return domain.PlaytestPairWitness{}, domain.ErrPlaytestUnavailable
		}
	}
	tx, _ := platform.Session(ctx)
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.DatabaseNow)
	if e != nil {
		return domain.PlaytestPairWitness{}, e
	}
	return out, nil
}
