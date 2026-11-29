//go:build integration

package postgres_test

import "testing"

func TestApprovedMemoryLearningAcceptanceActualPostgres(t *testing.T) {
	t.Run("derived_memory_revocation", TestApprovedMemoryRevocationBoundariesActualPostgres)
	t.Run("progressive_relationship_and_revocation", TestApprovedRelationshipLearningActualPostgres)
	t.Run("public_private_memory_regression", TestApprovedPlayerMemoryDeliveryActualPostgres)
}
