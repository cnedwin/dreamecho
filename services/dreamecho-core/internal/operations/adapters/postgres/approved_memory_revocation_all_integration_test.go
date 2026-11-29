//go:build integration

package postgres_test

import "testing"

func TestApprovedMemoryRevocationBoundariesActualPostgres(t *testing.T) {
	t.Run("completed_derived_memories", TestApprovedDerivedMemoryRevocationActualPostgres)
	t.Run("pending_learning_job", TestApprovedPendingLearningRevocationActualPostgres)
}
