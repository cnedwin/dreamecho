package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Controlled port fixtures verify application sequencing only. Real authority,
// login, RLS, money and COMMIT behavior require the separate PostgreSQL suite.
type authorAdmissionPorts struct {
	ports.AuthorExecutionStore
	service domain.AuthorExecutionServiceRegistration
	now     time.Time
	appends int
}

func (s *authorAdmissionPorts) ReadService(context.Context, string, string, uint64) (domain.AuthorExecutionServiceRegistration, error) {
	return domain.CloneAuthorExecutionService(s.service), nil
}
func (s *authorAdmissionPorts) ReadClock(context.Context) (time.Time, error) { return s.now, nil }
func (*authorAdmissionPorts) ReadInfrastructure(context.Context, domain.Scope) (domain.AuthorExecutionInfrastructure, error) {
	return domain.AuthorExecutionInfrastructure{ContentGovernance: true, OperationControl: true, NegativeRecovery: true, QuotaBackend: true, Funding: true, Execution: true}, nil
}

type authorAdmissionAuthority struct {
	ports.Store
	value domain.Authority
}

func (s *authorAdmissionAuthority) Authority(context.Context, domain.Scope, bool) (domain.Authority, error) {
	return s.value, nil
}

type authorAdmissionVerifier struct {
	calls int
	value domain.AuthorityEvidence
}

func (s *authorAdmissionVerifier) Verify(context.Context, domain.Scope, domain.Authority) (domain.AuthorityEvidence, error) {
	s.calls++
	return s.value, nil
}
func authorAdmissionFixture(t *testing.T) (*AuthorExecutionService, *authorAdmissionPorts, *authorAdmissionAuthority, *authorAdmissionVerifier, AuthorExecutionPreflightRequest) {
	t.Helper()
	r := authorContextTestRequest(t)
	_, snapshot, _ := policyUnitFixture(t)
	source := snapshot.result.Snapshot
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		t.Fatal("fixture definition")
	}
	keys := []string{}
	for i := range definition.Models {
		if definition.Models[i].Capability == domain.PerformanceUGCText || definition.Models[i].Capability == domain.PerformanceUGCTags {
			definition.Models[i].ProviderProfileKey = "dreamecho_local_synthetic"
			definition.Models[i].ProviderModelKey = "dreamecho_local_author_echo_v1"
			definition.Models[i].ProviderCostUpperBound = "0"
			definition.Models[i].ProviderCostCurrency = "USD"
		}
	}
	for i := range definition.Offers {
		o := &definition.Offers[i]
		if o.Capability == domain.PerformanceUGCText || o.Capability == domain.PerformanceUGCTags {
			o.UserSelectable = true
		}
		if o.Enabled && o.UserSelectable && (o.Capability == domain.PerformanceUGCText || o.Capability == domain.PerformanceUGCTags) {
			keys = append(keys, o.Key)
			if o.Capability == domain.PerformanceUGCText {
				r.OfferKey = o.Key
			}
		}
	}
	source.DefinitionJSON, _ = canonical(mustPolicyJSON(definition))
	source.Metadata.ContentHash = domain.PerformancePolicyRawHash(source.DefinitionJSON)
	source.Metadata.ETag = domain.PerformancePolicyETag(source.Metadata)
	r.SourcePolicy = source
	handler := NewLocalSyntheticAuthorHandler()
	desc := handler.Describe()
	config, h, e := AuthorExecutionConfiguration(source, desc, []string{"ugc_text", "ugc_tags"}, keys)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	proof := "sha256:" + strings.Repeat("e", 64)
	store := &authorAdmissionPorts{now: now, service: domain.AuthorExecutionServiceRegistration{ServiceKey: "local_author", Region: r.Scope.Region, ExecutionLogin: "dreamecho_author_exec", DiscoveryLogin: "dreamecho_author_discovery", WorkerID: "de_worker_" + strings.Repeat("0", 26), WriterID: "de_writer_" + strings.Repeat("0", 26), AuthorityIdentityHash: proof, Version: 1, AuthorizationVersion: 1, IsCurrent: true, Active: true, ExecutionKind: "synthetic_fixture", HandlerKey: desc.HandlerKey, HandlerVersion: desc.HandlerVersion, RecipeVersion: desc.RecipeVersion, ConfigurationHash: h, CanonicalConfigurationJSON: config, Capabilities: []string{"ugc_text", "ugc_tags"}, OfferKeys: keys}}
	authority := &authorAdmissionAuthority{value: domain.Authority{Generation: 1, ProofHash: proof, HistoryScopeHash: proof, DispatchBudgetScopeHash: proof, Ready: true, OldWriterFenced: true, ProofExpiresAt: now.Add(time.Hour)}}
	verifier := &authorAdmissionVerifier{value: domain.AuthorityEvidence{Generation: 1, HistoryVerified: true, EvidenceHash: proof}}
	coordinator := &Service{config: Config{Store: authority, Authority: verifier, Now: time.Now}}
	s := &AuthorExecutionService{config: AuthorExecutionServiceConfig{Coordinator: coordinator, Store: store, Validator: authorContextTestValidator(t), Handler: handler, ServiceKey: store.service.ServiceKey, Region: r.Scope.Region}}
	return s, store, authority, verifier, r
}
func TestAuthorExecutionPreflightChecksActualVerifierBeforeAnyFunding(t *testing.T) {
	s, store, authority, verifier, r := authorAdmissionFixture(t)
	pre, e := s.PreflightInTransaction(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	if verifier.calls == 0 || pre.ContextCanonicalBytes == 0 || pre.ContextHash != domain.PerformancePolicyRawHash(pre.CanonicalContextJSON) || store.appends != 0 {
		t.Fatal("preflight failed its read-only binding")
	}
	authority.value.Ready = false
	if _, e = s.PreflightInTransaction(context.Background(), r); !errors.Is(e, domain.ErrAuthority) {
		t.Fatal("unready actual writer admitted", e)
	}
}
func TestAuthorExecutionReadinessRejectsRegistryConfigAndCrossCapabilityOffer(t *testing.T) {
	s, store, _, _, r := authorAdmissionFixture(t)
	store.service.ConfigurationHash = "sha256:" + strings.Repeat("a", 64)
	if _, e := s.PreflightInTransaction(context.Background(), r); !errors.Is(e, domain.ErrAuthorExecutionUnavailable) {
		t.Fatal("different registered physical config admitted", e)
	}
	s, _, _, _, r = authorAdmissionFixture(t)
	r.Capability = "ugc_tags"
	if _, e := s.PreflightInTransaction(context.Background(), r); !errors.Is(e, domain.ErrAuthorExecutionUnavailable) {
		t.Fatal("capability×offer cross product admitted", e)
	}
}
func TestAuthorExecutionPreflightRequiresCurrentServiceAndSameAuthority(t *testing.T) {
	for _, reason := range []string{"inactive", "historical", "different_authority", "expired_writer", "verifier_mismatch"} {
		t.Run(reason, func(t *testing.T) {
			s, store, authority, verifier, r := authorAdmissionFixture(t)
			switch reason {
			case "inactive":
				store.service.Active = false
			case "historical":
				store.service.IsCurrent = false
			case "different_authority":
				store.service.AuthorityIdentityHash = "sha256:" + strings.Repeat("a", 64)
			case "expired_writer":
				authority.value.ProofExpiresAt = store.now
			case "verifier_mismatch":
				verifier.value.EvidenceHash = "sha256:" + strings.Repeat("b", 64)
			}
			if _, e := s.PreflightInTransaction(context.Background(), r); e == nil {
				t.Fatal("execution admitted without current service/writer", reason)
			}
		})
	}
}

func TestAuthorExecutionPreflightRejectsCompleteOverBudgetContextBeforeAnyWrite(t *testing.T) {
	s, store, _, _, r := authorAdmissionFixture(t)
	owner, _ := content.GenerationSourceScopeHash(content.Scope{TenantID: r.Scope.TenantID, PrincipalID: r.Scope.PrincipalID, Region: r.Scope.Region})
	// Each source is valid at 55,000 Unicode scalars; five complete UTF-8
	// payloads exceed the context byte cap without violating a source schema.
	payload, _ := canonical(mustPolicyJSON(map[string]any{"kind": "text", "text": strings.Repeat("🌌", 55000)}))
	refs := []commerce.PerformanceGenerationSourceReference{}
	r.DirectReferences = []AuthorDirectReference{}
	for i := 0; i < 5; i++ {
		ref := commerce.PerformanceGenerationSourceReference{OwnerScopeHash: owner, SourceID: fmt.Sprintf("de_gensource_%026d", i), SourceRevision: 1, ContentHash: domain.PerformancePolicyRawHash(payload)}
		refs = append(refs, ref)
		r.DirectReferences = append(r.DirectReferences, AuthorDirectReference{Source: ref, Kind: "RESULT", CanonicalPayloadJSON: append([]byte{}, payload...)})
	}
	r.CanonicalInputJSON, _ = canonical(mustPolicyJSON(map[string]any{"kind": "author_instruction", "instruction": "Retain all selected references.", "referenceSources": refs}))
	if _, e := s.PreflightInTransaction(context.Background(), r); !errors.Is(e, domain.ErrAuthorExecutionContextLimit) || store.appends != 0 {
		t.Fatal("oversized complete context was truncated or admitted", e)
	}
}
