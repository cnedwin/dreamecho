package facade

import (
	"bytes"
	"encoding/json"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
)

func TestAuthorExecutionConfigurationSeparatesProductionAndSynthetic(t *testing.T) {
	s, store, _, _, request := authorAdmissionFixture(t)
	for _, tc := range []struct {
		name    string
		handler AuthorSyntheticHandlerDescription
		kind    string
	}{
		{"synthetic", s.config.Handler.Describe(), "dreamecho.author.execution.local_configuration.v1"},
		{"production", AuthorCapabilityProjectionDescription(), "dreamecho.author.capability.projection_configuration.v2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, hash, err := AuthorExecutionConfiguration(request.SourcePolicy, tc.handler, store.service.Capabilities, store.service.OfferKeys)
			if err != nil {
				t.Fatal(err)
			}
			var config struct {
				Kind string `json:"kind"`
			}
			if json.Unmarshal(raw, &config) != nil || config.Kind != tc.kind || hash != domain.PerformancePolicyRawHash(raw) {
				t.Fatal("configuration kind/hash mismatch", config.Kind)
			}
			if tc.name == "synthetic" && (!bytes.Equal(raw, store.service.CanonicalConfigurationJSON) || hash != store.service.ConfigurationHash) {
				t.Fatal("synthetic configuration identity changed")
			}
		})
	}
}
