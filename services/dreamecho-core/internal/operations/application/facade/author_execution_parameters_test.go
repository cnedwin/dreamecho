package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"errors"
	"testing"
)

func TestAuthorExecutionParametersRespectEveryFrozenPrimaryAndBackup(t *testing.T) {
	s, _, _, _, r := authorAdmissionFixture(t)
	pre, e := s.PreflightInTransaction(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	if !authorExecutionParametersSupported(pre.CanonicalConfigurationJSON, r.OfferKey, r.Capability, r.CanonicalParametersJSON) {
		t.Fatal("registered parameter support rejected")
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(pre.CanonicalConfigurationJSON, &object) != nil {
		t.Fatal("config fixture")
	}
	type routeEntry struct {
		Offer  domain.PerformanceOfferV1   `json:"offer"`
		Route  domain.PerformanceRouteV1   `json:"route"`
		Models []domain.PerformanceModelV1 `json:"models"`
	}
	var offers []routeEntry
	json.Unmarshal(object["offers"], &offers)
	for i := range offers {
		entry := &offers[i]
		if entry.Offer.Key != r.OfferKey {
			continue
		}
		backup := entry.Models[0]
		backup.Key += "_backup"
		entry.Models = []domain.PerformanceModelV1{entry.Models[0], backup}
		entry.Route.BackupModelKeys = []string{backup.Key}
	}
	object["offers"], _ = json.Marshal(offers)
	withBackup, _ := canonical(mustPolicyJSON(object))
	if !authorExecutionParametersSupported(withBackup, r.OfferKey, r.Capability, r.CanonicalParametersJSON) {
		t.Fatal("valid explicit backup rejected")
	}
	for slot, label := range []string{"primary", "backup"} {
		t.Run(label, func(t *testing.T) {
			var testObject map[string]json.RawMessage
			json.Unmarshal(withBackup, &testObject)
			var testOffers []routeEntry
			json.Unmarshal(testObject["offers"], &testOffers)
			for i := range testOffers {
				if testOffers[i].Offer.Key == r.OfferKey {
					testOffers[i].Models[slot].MaxOutputTokens = 1
				}
			}
			testObject["offers"], _ = json.Marshal(testOffers)
			restricted, _ := canonical(mustPolicyJSON(testObject))
			if authorExecutionParametersSupported(restricted, r.OfferKey, r.Capability, r.CanonicalParametersJSON) {
				t.Fatal("output request exceeded", label, "model support")
			}
		})
	}
	if authorExecutionParametersSupported(pre.CanonicalConfigurationJSON, r.OfferKey, "ugc_tags", r.CanonicalParametersJSON) {
		t.Fatal("cross capability output budget accepted")
	}
}

func TestAuthorExecutionPreflightRejectsUnsupportedOutputBeforeAnyWrite(t *testing.T) {
	s, store, _, _, r := authorAdmissionFixture(t)
	var definition domain.PerformancePolicyDefinitionV1
	json.Unmarshal(r.SourcePolicy.DefinitionJSON, &definition)
	for i := range definition.Models {
		if definition.Models[i].Capability == domain.PerformanceUGCText {
			definition.Models[i].MaxOutputTokens = 1
		}
	}
	r.SourcePolicy.DefinitionJSON, _ = canonical(mustPolicyJSON(definition))
	r.SourcePolicy.Metadata.ContentHash = domain.PerformancePolicyRawHash(r.SourcePolicy.DefinitionJSON)
	r.SourcePolicy.Metadata.ETag = domain.PerformancePolicyETag(r.SourcePolicy.Metadata)
	config, h, e := AuthorExecutionConfiguration(r.SourcePolicy, s.config.Handler.Describe(), store.service.Capabilities, store.service.OfferKeys)
	if e != nil {
		t.Fatal(e)
	}
	store.service.CanonicalConfigurationJSON = config
	store.service.ConfigurationHash = h
	if _, e = s.PreflightInTransaction(context.Background(), r); !errors.Is(e, domain.ErrAuthorExecutionUnsupportedParameters) || store.appends != 0 {
		t.Fatal("unsupported output accepted before funding", e)
	}
}

func TestAuthorExecutionParametersRequireExactProductionDescriptor(t *testing.T) {
	s, _, _, _, request := authorAdmissionFixture(t)
	pre, err := s.PreflightInTransaction(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(pre.CanonicalConfigurationJSON, &object) != nil {
		t.Fatal("configuration fixture")
	}
	desc := AuthorCapabilityProjectionDescription()
	object["kind"], _ = json.Marshal("dreamecho.author.capability.projection_configuration.v2")
	valid := map[string]string{"handlerKey": desc.HandlerKey, "handlerVersion": desc.HandlerVersion, "recipeVersion": desc.RecipeVersion}
	encode := func(handler map[string]string, kind string) []byte {
		object["kind"], _ = json.Marshal(kind)
		object["handler"], _ = json.Marshal(handler)
		raw, err := canonical(mustPolicyJSON(object))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	kind := "dreamecho.author.capability.projection_configuration.v2"
	if !authorExecutionParametersSupported(encode(valid, kind), request.OfferKey, request.Capability, request.CanonicalParametersJSON) {
		t.Fatal("valid production projection rejected")
	}
	for _, key := range []string{"handlerKey", "handlerVersion", "recipeVersion"} {
		bad := map[string]string{}
		for k, v := range valid {
			bad[k] = v
		}
		bad[key] = "invalid"
		if authorExecutionParametersSupported(encode(bad, kind), request.OfferKey, request.Capability, request.CanonicalParametersJSON) {
			t.Fatalf("mismatched %s accepted", key)
		}
	}
	if authorExecutionParametersSupported(encode(valid, "unknown"), request.OfferKey, request.Capability, request.CanonicalParametersJSON) {
		t.Fatal("unknown configuration kind accepted")
	}
	if !authorExecutionParametersSupported(pre.CanonicalConfigurationJSON, request.OfferKey, request.Capability, request.CanonicalParametersJSON) {
		t.Fatal("legacy synthetic route rejected")
	}
}
