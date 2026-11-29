//go:build integration

package postgres_test

import "testing"

// Independently owned real PostgreSQL and local synthetic senders only.
func TestForkScopeAcceptanceActualPostgres(t *testing.T) {
	t.Run("private_approved_concurrent_original", TestBranchForkScopeClosureActualPostgres)
	t.Run("approved_child_player_and_erasure", TestApprovedForkPlayerJourneyActualPostgres)
	t.Run("historical_prefix_and_unknown_commit", TestBranchForkActualEventTenPrefixPreservesMetricOriginalAndRejectsParentEleven)
}

func TestProfileCorrectionIsolationAcceptanceActualPostgres(t *testing.T) {
	t.Run("story_persona_correction_forget_revocation", TestMobileStoryProfileCommandAcceptanceActualPostgres)
	t.Run("explicit_account_correction", TestPreferenceHTTPExplicitAccountNameCorrectsWithOriginalMetadataOnlyReceipt)
	t.Run("account_story_character_isolation", TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress)
}
