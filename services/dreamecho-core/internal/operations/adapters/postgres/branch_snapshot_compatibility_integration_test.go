//go:build integration

package postgres_test

import "testing"

// Actual independently owned PostgreSQL fixtures and loopback synthetic
// suppliers; no remote provider call is part of this migration regression.
func TestBranchSnapshotCompatibilityActualPostgres(t *testing.T) {
	t.Run("snapshot_provenance", TestBranchSnapshotProvenanceActualPostgres)
	t.Run("content_v2_player", TestModelContentV2PlayerActualPostgres)
	t.Run("privacy_boundaries", TestArchitecture59PrivacyBoundaryActualPostgres)
}
