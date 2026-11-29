package domain

import "testing"

func TestAuthorCapabilityProductionRegistrationRequiresExactDescriptor(t *testing.T) {
	v := authorExecutionTestRegistration()
	v.ExecutionKind = "production"
	v.HandlerKey = "author_capability_projection_v2"
	v.HandlerVersion = PerformancePolicyRawHash([]byte("dreamecho.author.capability.projection-only.v2"))
	v.RecipeVersion = PerformancePolicyRawHash([]byte("dreamecho.author.capability.complete-authorized-context.v2"))
	if err := ValidateAuthorExecutionService(v); err != nil {
		t.Fatal("exact production descriptor rejected", err)
	}
	for _, mutate := range []func(*AuthorExecutionServiceRegistration){
		func(v *AuthorExecutionServiceRegistration) { v.ExecutionKind = "production_v3" },
		func(v *AuthorExecutionServiceRegistration) { v.HandlerKey = "local_author_v1" },
		func(v *AuthorExecutionServiceRegistration) {
			v.HandlerVersion = PerformancePolicyRawHash([]byte("different handler"))
		},
		func(v *AuthorExecutionServiceRegistration) {
			v.RecipeVersion = PerformancePolicyRawHash([]byte("different recipe"))
		},
		func(v *AuthorExecutionServiceRegistration) { v.DiscoveryLogin = v.ExecutionLogin },
	} {
		bad := CloneAuthorExecutionService(v)
		mutate(&bad)
		if ValidateAuthorExecutionService(bad) == nil {
			t.Fatal("changed production identity accepted")
		}
	}
}
