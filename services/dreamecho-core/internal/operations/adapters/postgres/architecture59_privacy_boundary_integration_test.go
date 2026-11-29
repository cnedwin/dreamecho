//go:build integration

package postgres_test

import "testing"

// This groups existing actual-PostgreSQL component tests for a bounded privacy
// refresh; their individual subtest events remain visible. It does not certify
// any complete architecture acceptance scenario.
func TestArchitecture59PrivacyBoundaryActualPostgres(t *testing.T) {
	t.Run("TestReceiptDoesNotBypassCurrentSourceErasure", TestReceiptDoesNotBypassCurrentSourceErasure)
	t.Run("TestApprovedDerivedMemoryRevocationActualPostgres", TestApprovedDerivedMemoryRevocationActualPostgres)
	t.Run("TestApprovedPendingLearningRevocationActualPostgres", TestApprovedPendingLearningRevocationActualPostgres)
	t.Run("TestImageVideoGeneratedPNGSourceErasureRealHTTPRuntime", TestImageVideoGeneratedPNGSourceErasureRealHTTPRuntime)
}
