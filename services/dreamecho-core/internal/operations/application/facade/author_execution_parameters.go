package facade

import (
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
)

// This checks declared output support against the exact frozen route. It does
// not pretend to tokenize model input or account supplier usage.
func authorExecutionParametersSupported(configurationJSON []byte, offerKey, capability string, parameters []byte) bool {
	if _, e := authorCanonical(configurationJSON, 262144); e != nil {
		return false
	}
	var config struct {
		SchemaVersion string `json:"schemaVersion"`
		Kind          string `json:"kind"`
		Handler       struct {
			HandlerKey     string `json:"handlerKey"`
			HandlerVersion string `json:"handlerVersion"`
			RecipeVersion  string `json:"recipeVersion"`
		} `json:"handler"`
		Offers []struct {
			Offer  domain.PerformanceOfferV1   `json:"offer"`
			Route  domain.PerformanceRouteV1   `json:"route"`
			Models []domain.PerformanceModelV1 `json:"models"`
		} `json:"offers"`
	}
	var params struct {
		Kind            string `json:"kind"`
		MaxOutputTokens uint64 `json:"maxOutputTokens"`
	}
	if json.Unmarshal(configurationJSON, &config) != nil || config.SchemaVersion != "1" || json.Unmarshal(parameters, &params) != nil || params.MaxOutputTokens == 0 || (capability != "ugc_text" && capability != "ugc_tags") || params.Kind != map[string]string{"ugc_text": "text", "ugc_tags": "tags"}[capability] {
		return false
	}
	switch config.Kind {
	case "dreamecho.author.execution.local_configuration.v1":
		// Legacy local fixtures retain their existing route checks.
	case "dreamecho.author.capability.projection_configuration.v2":
		desc := AuthorCapabilityProjectionDescription()
		if config.Handler.HandlerKey != desc.HandlerKey || config.Handler.HandlerVersion != desc.HandlerVersion || config.Handler.RecipeVersion != desc.RecipeVersion {
			return false
		}
	default:
		return false
	}
	for _, entry := range config.Offers {
		if entry.Offer.Key != offerKey || string(entry.Offer.Capability) != capability {
			continue
		}
		if !entry.Offer.Enabled || !entry.Offer.UserSelectable || entry.Offer.RouteKey != entry.Route.Key || string(entry.Route.Capability) != capability {
			return false
		}
		keys := append([]string{entry.Route.PrimaryModelKey}, entry.Route.BackupModelKeys...)
		if len(keys) != len(entry.Models) || len(keys) == 0 {
			return false
		}
		for i, model := range entry.Models {
			if model.Key != keys[i] || !model.Enabled || string(model.Capability) != capability || model.MaxOutputTokens == 0 || params.MaxOutputTokens > model.MaxOutputTokens {
				return false
			}
		}
		return true
	}
	return false
}
