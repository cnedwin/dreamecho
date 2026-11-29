package composition

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUnsafeApplicationConnection = errors.New("Core requires a nonowner NOBYPASSRLS login with only its application group")

// ValidateApplicationConnection is mandatory composition admission, not a
// replacement for SET LOCAL ROLE and RLS in every transaction.
func ValidateApplicationConnection(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return ErrUnsafeApplicationConnection
	}
	var unsafe, coreMember, ownerMember, databaseOwner bool
	err := pool.QueryRow(ctx, `SELECT session_user<>current_user OR r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR NOT r.rolcanlogin
 OR EXISTS(SELECT 1 FROM pg_roles other WHERE other.oid<>r.oid AND other.rolname<>'dreamecho_core' AND pg_has_role(r.oid,other.oid,'MEMBER')),
 pg_has_role(current_user,'dreamecho_core','MEMBER'),pg_has_role(current_user,'dreamecho_migration_owner','MEMBER'),
 d.datdba=r.oid FROM pg_roles r CROSS JOIN pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`).Scan(&unsafe, &coreMember, &ownerMember, &databaseOwner)
	if err != nil || unsafe || !coreMember || ownerMember || databaseOwner {
		return ErrUnsafeApplicationConnection
	}
	return nil
}
