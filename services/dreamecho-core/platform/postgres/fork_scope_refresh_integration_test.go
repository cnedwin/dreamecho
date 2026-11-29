//go:build integration

package postgres

import "testing"

func TestForkScopePlatformRefreshActualPostgres(t *testing.T) {
	t.Run("scope_predicates", TestScopePredicatesActualPostgres)
	t.Run("terminal_scope_barrier", TestDeferredScopeBarrierActualPostgres)
	t.Run("lineage_algorithm", TestLineageTopologicalEquivalenceActualPostgres)
}
