//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	composition "dreamecho.local/core/internal/operations/adapters/composition"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire/generated"
)

func TestStaticStageHTTPRejectsIncapableReaderBeforeWorldOrPurchase(t *testing.T) {
	f := newFixture(t, true)
	validator := loadHTTPValidator(t)
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	storyJSON, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/D1DevelopmentStory.json"))
	if err != nil {
		t.Fatal(err)
	}
	story, err := composition.NewDevelopmentStory(true, storyJSON, validator, presentation.NewAdmitter(validator, time.Now))
	if err != nil {
		t.Fatal(err)
	}
	h := realHTTPConfigured(t, f, func(c *core.PublicCoreConfig) { c.WorldEntries = story })
	capabilitiesJSON, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/ClientCapabilities.json"))
	if err != nil {
		t.Fatal(err)
	}

	// Read this synthetic owner's actual committed rows. No database is mocked;
	// the request itself uses the non-owner, non-BYPASSRLS application login.
	snapshot := func() [8]int64 {
		var counts [8]int64
		err := f.pool.QueryRow(context.Background(), `SELECT
		 (SELECT count(*) FROM dreamecho_world.instances WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT count(*) FROM dreamecho_world.events WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT count(*) FROM dreamecho_interaction.turn_controls WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT count(*) FROM dreamecho_commerce.reservations WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT coalesce(sum(held_units),0)::bigint FROM dreamecho_commerce.reservations WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
		 (SELECT coalesce(sum(units),0)::bigint FROM dreamecho_commerce.ledger_entries WHERE (tenant_id,principal_id,region)=($1,$2,$3))`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6], &counts[7])
		if err != nil {
			t.Fatal(err)
		}
		return counts
	}
	before := snapshot()
	for _, missing := range []string{"expression", "gesture", "current-semantic-identity"} {
		t.Run(missing, func(t *testing.T) {
			var caps map[string]any
			if json.Unmarshal(capabilitiesJSON, &caps) != nil {
				t.Fatal("capabilities fixture")
			}
			kinds := []string{"scene", "dialogue"}
			if missing != "expression" {
				kinds = append(kinds, "expression")
			}
			if missing != "gesture" {
				kinds = append(kinds, "gesture")
			}
			caps["renderers"] = []string{"static_2d"}
			caps["supportedCueKinds"] = kinds
			identity := generated.Static2DSemanticIdentity
			if missing == "current-semantic-identity" {
				identity = digest("obsolete-stage-policy")
			}
			caps["supportedFallbackSemanticIdentities"] = []string{identity}
			raw, _ := json.Marshal(map[string]any{"publishedContentVersion": story.ContentHash(), "locale": "en-US", "clientCapabilities": caps})
			if validator.Validate("#/$defs/CreateWorldInstanceRequest", raw) != nil {
				t.Fatal("malformed reader test does not exercise capability admission")
			}
			response := h.call(http.MethodPost, "/api/dreamecho/v1/world-instances", string(raw), "stage-reader-"+missing)
			var failure struct {
				ErrorCode string `json:"errorCode"`
			}
			if response.Code != 422 || json.Unmarshal(response.Body.Bytes(), &failure) != nil || failure.ErrorCode != "DREAMECHO_PRESENTATION_INCOMPATIBLE" {
				t.Fatalf("reader was not rejected before setup: HTTP %d %s", response.Code, response.Body.String())
			}
			if after := snapshot(); before != after {
				t.Fatalf("reader refusal created a world, purchase, reservation or ledger effect: before=%v after=%v", before, after)
			}
		})
	}
	t.Run("current-reader-can-enter-without-purchase", func(t *testing.T) {
		var caps map[string]any
		if json.Unmarshal(capabilitiesJSON, &caps) != nil {
			t.Fatal("capabilities fixture")
		}
		caps["renderers"] = []string{"static_2d"}
		caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture"}
		caps["supportedFallbackSemanticIdentities"] = []string{generated.Static2DSemanticIdentity}
		raw, _ := json.Marshal(map[string]any{"publishedContentVersion": story.ContentHash(), "locale": "en-US", "clientCapabilities": caps})
		response := h.call(http.MethodPost, "/api/dreamecho/v1/world-instances", string(raw), "stage-reader-current")
		if response.Code != 201 || validator.Validate("#/$defs/CreateWorldInstanceResponse", response.Body.Bytes()) != nil {
			t.Fatalf("current stage reader cannot enter: HTTP %d %s", response.Code, response.Body.String())
		}
		want := before
		want[0]++
		if after := snapshot(); after != want {
			t.Fatalf("entering before a turn purchased or changed the story: want=%v after=%v", want, after)
		}
	})
}
