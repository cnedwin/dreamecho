//go:build integration

package postgres_test

import "testing"

func TestForkMemoryMountComponentsActualPostgres(t *testing.T) {
	t.Run("actor_binding_metadata", TestForkV5ActorBindingsActualPostgres)
	t.Run("bulk_lineage_caps", TestForkBulkGuardsActualPostgres)
	t.Run("lazy_whole_group_authority", TestForkLazyGroupsActualPostgres)
	t.Run("new_child_experience", TestForkV5NewExperienceActualPostgres)
}
