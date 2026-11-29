//go:build integration

package postgres_test

import "testing"

// Selected actual database regressions; this is not the complete 59-scenario matrix.
func TestForkProfileCurrentAcceptanceActualPostgres(t *testing.T) {
	t.Run("fork_scope_and_historical_prefix", TestForkScopeAcceptanceActualPostgres)
	t.Run("production_default_first_mount", TestBranchForkDefaultBudgetMountActualPostgres)
	t.Run("mount_and_new_experience_components", TestForkMemoryMountComponentsActualPostgres)
	t.Run("serialized_group_set_parity", TestForkExportGroupDedupActualPostgres)
	t.Run("certificate_set_and_suppression_parity", TestForkCertificateSetActualPostgres)
	t.Run("early_first_grant_closure", TestRecentFirstJournalImmediateClosureActualPostgres)
	t.Run("asset_authority_composition", TestAssetAuthorityGuardCompositionActualPostgres)
	t.Run("profile_correction_and_isolation", TestProfileCorrectionIsolationAcceptanceActualPostgres)
	t.Run("twenty_original_http_requests", TestArchitecture59OriginalHTTPActualPostgres)
	t.Run("privacy_and_derived_erasure", TestArchitecture59PrivacyBoundaryActualPostgres)
	t.Run("cleanup_claim_truth", TestCleanupClaimTruthActualPostgres)
	t.Run("cleanup_actual_body_erasure", TestCleanupActualLeasedDAGDeletesBodyWithoutReadingAndKeepsInput)
	t.Run("cleanup_bad_or_expired_lease", TestCleanupForgedForeignAndExpiredLeaseCannotDelete)
}
