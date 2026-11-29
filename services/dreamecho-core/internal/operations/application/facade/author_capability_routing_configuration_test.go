package facade

import (
	"context"
	"encoding/json"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
)

// These controlled ports prove application validation only. Real admitted
// configuration/authorization and dispatch are exercised in the PG suite.
func TestAuthorCapabilityRoutingAcceptedProductionConfiguration(t *testing.T) {
	for _, invalid := range []string{"", "kind", "handler", "version", "recipe"} {
		t.Run("production_"+invalid, func(t *testing.T) {
			f := routingServiceFresh(t, domain.Committed)
			d := AuthorCapabilityProjectionDescription()
			var object map[string]any
			if json.Unmarshal(f.tasks.value.CanonicalConfigurationJSON, &object) != nil {
				t.Fatal("fixture")
			}
			object["kind"] = "dreamecho.author.capability.projection_configuration.v2"
			h := map[string]any{"handlerKey": d.HandlerKey, "handlerVersion": d.HandlerVersion, "recipeVersion": d.RecipeVersion}
			object["handler"] = h
			switch invalid {
			case "kind":
				object["kind"] = "dreamecho.author.capability.unknown.v2"
			case "handler":
				h["handlerKey"] = "local_author_echo_v1"
			case "version":
				h["handlerVersion"] = domain.PerformancePolicyRawHash([]byte("other"))
			case "recipe":
				h["recipeVersion"] = domain.PerformancePolicyRawHash([]byte("other"))
			}
			raw, err := canonical(mustPolicyJSON(object))
			if err != nil {
				t.Fatal(err)
			}
			hash := domain.PerformancePolicyRawHash(raw)
			f.tasks.value.CanonicalConfigurationJSON = raw
			f.tasks.value.ConfigurationHash = hash
			f.tasks.value.HandlerVersion = h["handlerVersion"].(string)
			f.tasks.value.RecipeVersion = h["recipeVersion"].(string)
			f.request.FrozenSelection.ConfigurationHash = hash
			f.commerce.value.Admission.Approved.Readiness.ConfigurationHash = hash
			got, err := f.s.routingAccepted(context.Background(), f.actual, f.request)
			if invalid == "" {
				if err != nil || got != hash {
					t.Fatal("exact production configuration rejected", err)
				}
			} else if err == nil {
				t.Fatal("unrecognized production descriptor accepted")
			}
		})
	}
}
