//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func TestCharacterAssetRevisionMetadataTimesMatchTheirExactDatabaseCommands(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "time")
	var first, updated, archived content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, c); return e })
	f.tx(func(ctx context.Context) error {
		var e error
		updated, e = svc.Update(ctx, f.scope, characterEdit(f, c, "time", first.Receipt.Metadata.ETag, "Later actual revision"))
		return e
	})
	f.tx(func(ctx context.Context) error {
		var e error
		archived, e = svc.Archive(ctx, f.scope, characterArchive(f, c, "time", updated.Receipt.Metadata.ETag))
		return e
	})
	if first.Receipt.Metadata.CreatedAt.Equal(updated.Receipt.Metadata.CreatedAt) || updated.Receipt.Metadata.CreatedAt.Equal(archived.Receipt.Metadata.CreatedAt) {
		t.Fatal("fixture did not create distinct real revision times")
	}
	for _, write := range []content.CharacterWrite{first, updated, archived} {
		f.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var revisionTime, commandTime, birthTime time.Time
			e := tx.QueryRow(ctx, `SELECT r.created_at,c.created_at,h.created_at FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_commands c USING(tenant_id,principal_id,region,character_asset_id,revision,operation_id) JOIN dreamecho_content.character_heads h USING(tenant_id,principal_id,region,character_asset_id) WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.character_asset_id=$4 AND r.revision=$5`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.CharacterAssetID, write.Receipt.Metadata.Revision).Scan(&revisionTime, &commandTime, &birthTime)
			if e == nil && (!revisionTime.Equal(write.Receipt.Metadata.CreatedAt) || !commandTime.Equal(write.Receipt.CreatedAt) || !birthTime.Equal(first.Receipt.Metadata.CreatedAt)) {
				t.Fatal("immutable revision timestamp substituted asset birth or current head")
			}
			return e
		})
	}
}
