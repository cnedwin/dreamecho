//go:build integration

package postgres_test

import "testing"

// Each subtest creates its own actual owned fixture database. This bounded suite
// does not substitute mocks or manufactured receipts for existing real flows.
func TestStoryDeliveryMemoryBoundariesActualPostgres(t *testing.T) {
	t.Run("committed_correction_forget", TestStoryDeliveryCommittedMemoryCorrectionForgetActualPostgres)
	t.Run("original_manifest_and_revocation", TestRecentV5FirstAcquisitionPreservesOriginalManifestAndDoesNotResurrect)
	t.Run("incomplete_permissions_roll_back", TestRecentV5IncompleteFourPermissionsRollsBackActualCoreCommit)
	t.Run("concurrent_retry_once_only", TestRecentV5ConcurrentRetriesDoNotInsertPermissionsAgain)
}
