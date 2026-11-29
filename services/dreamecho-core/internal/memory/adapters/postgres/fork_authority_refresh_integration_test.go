//go:build integration

package postgres_test

import "testing"

func TestForkMemoryAuthorityRefreshActualPostgres(t *testing.T) {
	t.Run("twenty_source_clock_writes", TestProjectionClockConcurrentSourcesActualPostgres)
	t.Run("legacy_permission_invalidation", TestRecentClassificationKeepsLegacyPermissionInvalidation)
	t.Run("active_plan_ancestry", TestReadableClosurePlanActualPostgres)
	t.Run("locked_read_lineage", TestPresentationReadLineageAcceptanceActualPostgres)
	t.Run("all_capacity_dimensions", TestLineageReservationBoundaryGuardsRealPostgres)
	t.Run("reserved_capacity", TestLineageReservationProtectsCapacityFromDirectSQLAndMaterializesIdempotently)
	t.Run("concurrent_original_plan", TestLineageReservationConcurrentSamePlanUsesOneDurableGraph)
	t.Run("dependency_lock_order", TestLineageDependencyWriterLocksBranchBeforeAnySourceRow)
	t.Run("source_clock_lock_order", TestLineageSourceCreationLocksBranchBeforeProjectionClock)
	t.Run("permission_lock_order", TestLineagePermissionWriterLocksBranchBeforeSourceRows)
	t.Run("metadata_read_lock_order", TestLineageMetadataAndSourceReadsAvoidBranchWriteLock)
}
