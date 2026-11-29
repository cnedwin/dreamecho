//go:build integration

package postgres_test

import "testing"

func TestApprovedPublicAndDefaultMemoryActualPostgres(t *testing.T) {
	t.Run("public_review_release_boundaries", TestApprovedPublicWorldReviewPublishActualPostgres)
	t.Run("default_async_memory", TestApprovedDefaultMemoryWorkerActualPostgres)
}
