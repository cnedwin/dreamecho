//go:build integration

package postgres_test

import "testing"

// Each subtest uses a separate actual scoped fixture/database in the owned
// PostgreSQL cluster. No outcome or learning evidence is shared or seeded.
func TestApprovedPlayerMemoryDeliveryActualPostgres(t *testing.T) {
	t.Run("published_text_once_only", TestApprovedPublishedPlayerTextActualPostgres)
	t.Run("published_async_memory_boundaries", TestApprovedPublishedPlayerMemoryActualPostgres)
	t.Run("private_default_async_regression", TestApprovedDefaultMemoryWorkerActualPostgres)
	t.Run("story_memory_governance_regression", TestStoryDeliveryMemoryBoundariesActualPostgres)
}
