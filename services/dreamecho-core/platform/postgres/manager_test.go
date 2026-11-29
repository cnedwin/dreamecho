package postgres

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestScopeRequiresTrustedTypedIdentityAndPairedObjectScope(t *testing.T) {
	valid := Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "local-test"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := valid
	bad.PrincipalID = "de_tenant_00000000000000000000000000"
	if bad.Validate() == nil {
		t.Fatal("wrong identity type accepted")
	}
	bad = valid
	bad.InstanceID = "de_instance_00000000000000000000000000"
	if bad.Validate() == nil {
		t.Fatal("partial object scope accepted")
	}
	bad = valid
	bad.ObserverID = "de_character_00000000000000000000000000"
	if bad.Validate() == nil {
		t.Fatal("observer without story scope accepted")
	}
}

func TestCommitErrorsSeparateKnownRollbackFromUnknown(t *testing.T) {
	for _, err := range []error{pgx.ErrTxCommitRollback, &pgconn.PgError{Code: "23514"}, &pgconn.PgError{Code: "40001"}} {
		if ClassifyCommitError(err) != KnownNotCommitted {
			t.Fatalf("rollback not classified: %v", err)
		}
	}
	if ClassifyCommitError(nil) != Committed {
		t.Fatal("acknowledged commit missing")
	}
	if ClassifyCommitError(errors.New("connection dropped")) != UnknownCommit {
		t.Fatal("transport failure pretended rollback")
	}
}
