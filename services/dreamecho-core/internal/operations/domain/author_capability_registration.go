package domain

// A new explicit descriptor cannot silently reinterpret a legacy synthetic
// registration as a production service. Full identity/shape checks remain in
// ValidateAuthorExecutionService; current database registration is also required.
func authorCapabilityServiceKind(v AuthorExecutionServiceRegistration) bool {
	if v.ExecutionKind == "synthetic_fixture" {
		return true
	}
	return v.ExecutionKind == "production" && v.HandlerKey == "author_capability_projection_v2" && v.HandlerVersion == PerformancePolicyRawHash([]byte("dreamecho.author.capability.projection-only.v2")) && v.RecipeVersion == PerformancePolicyRawHash([]byte("dreamecho.author.capability.complete-authorized-context.v2"))
}
