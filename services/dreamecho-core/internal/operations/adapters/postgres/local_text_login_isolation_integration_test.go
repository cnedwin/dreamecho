//go:build integration

package postgres_test

import (
	"regexp"
	"testing"
)

type localTextPrepareDocument struct {
	AuthorizationID         string `json:"authorizationId"`
	PhysicalBindingHash     string `json:"physicalBindingHash"`
	ProviderIdentity        string `json:"providerIdentity"`
	ProviderProfileKey      string `json:"providerProfileKey"`
	ProviderModelKey        string `json:"providerModelKey"`
	ExecutionLogin          string `json:"executionLogin"`
	WorkerID                string `json:"workerId"`
	WriterID                string `json:"writerId"`
	AuthorityIdentityHash   string `json:"authorityIdentityHash"`
	MaxOutputTokens         uint64 `json:"maxOutputTokens"`
	SupplierCurrency        string `json:"supplierCurrency"`
	SupplierUpperBoundMinor uint64 `json:"supplierUpperBoundMinor"`
}

func localTextCoreLoginValid(login, audit, execution string) bool {
	return regexp.MustCompile(`^de_[a-z0-9_]{1,60}$`).MatchString(login) && login != audit && login != execution
}

func TestLocalTextCoreLoginIsolation(t *testing.T) {
	for _, tc := range []struct {
		login, audit, execution string
		want                    bool
	}{
		{"de_fixture_core", "audit", "de_execution", true},
		{"de_fixture_core", "de_fixture_core", "de_execution", false},
		{"de_fixture_core", "audit", "de_fixture_core", false},
		{"postgres", "audit", "de_execution", false},
	} {
		if got := localTextCoreLoginValid(tc.login, tc.audit, tc.execution); got != tc.want {
			t.Fatalf("unexpected login isolation result: %v", got)
		}
	}
}
