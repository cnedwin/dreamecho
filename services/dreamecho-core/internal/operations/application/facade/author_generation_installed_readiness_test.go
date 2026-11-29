package facade

import (
	"context"
	"errors"
	"testing"
)

type installedAuthorReadinessFacts struct {
	err        error
	calls      int
	scope      Scope
	catalogTag string
	offers     []AuthorGenerationOfferInspection
}

func (i *installedAuthorReadinessFacts) InspectAuthorGenerationOffers(_ context.Context, scope Scope, catalog CustomerPerformanceCatalog) ([]AuthorGenerationOfferInspection, error) {
	i.scope = scope
	i.catalogTag = catalog.ETag
	i.calls++
	return i.offers, i.err
}

func TestAuthorGenerationReadinessRequiresInstalledCurrentOfferFacts(t *testing.T) {
	catalog, account := generationReadinessFixture(t)
	scope := Scope{TenantID: "owner-tenant", PrincipalID: "owner-principal", Region: "local"}
	kind := "synthetic_fixture"
	inspector := &installedAuthorReadinessFacts{offers: []AuthorGenerationOfferInspection{{Capability: "ugc_text", OfferKey: "generation_text_free", Availability: AuthorGenerationOfferAvailability{Available: true, ExecutionKind: &kind}}, {Capability: "ugc_tags", OfferKey: "generation_tags_free", Availability: AuthorGenerationOfferAvailability{Available: true, ExecutionKind: &kind}}}}
	p := NewPublicCore(PublicCoreConfig{AuthorGenerationReadinessInspector: inspector})
	value, e := p.projectAuthorGenerationReadiness(context.Background(), scope, catalog, account)
	if e != nil || !value.Body.Capabilities[0].Available || !value.Body.Capabilities[1].Available {
		t.Fatal("installed actual facts were ignored", e)
	}
	if inspector.scope != scope || inspector.catalogTag != catalog.ETag || inspector.calls != 1 {
		t.Fatal("wrong scope/catalog or repeated infrastructure inspection", inspector.calls)
	}
	if *value.Body.Capabilities[0].EligibleOffers[0].Availability.ExecutionKind != "synthetic_fixture" {
		t.Fatal("synthetic facts became production")
	}
	inspector.err = errors.New("registered service revoked")
	value, e = p.projectAuthorGenerationReadiness(context.Background(), scope, catalog, account)
	if e == nil || value.Body.PrincipalID != "" {
		t.Fatal("failed infrastructure inspection leaked a ready snapshot")
	}
	without := NewPublicCore(PublicCoreConfig{})
	value, e = without.projectAuthorGenerationReadiness(context.Background(), scope, catalog, account)
	if e != nil || value.Body.Capabilities[0].Available || *value.Body.Capabilities[0].Reason != "content_governance_unavailable" {
		t.Fatal("default composition claimed installed executor", e)
	}
}

func TestAuthorGenerationInstalledReadinessRejectsForeignDuplicateOrOversizedFacts(t *testing.T) {
	catalog, account := generationReadinessFixture(t)
	kind := "synthetic_fixture"
	good := AuthorGenerationOfferInspection{Capability: "ugc_text", OfferKey: "generation_text_free", Availability: AuthorGenerationOfferAvailability{Available: true, ExecutionKind: &kind}}
	for _, facts := range [][]AuthorGenerationOfferInspection{{good, good}, {{Capability: "ugc_text", OfferKey: "foreign_offer", Availability: good.Availability}}, make([]AuthorGenerationOfferInspection, 129)} {
		p := NewPublicCore(PublicCoreConfig{AuthorGenerationReadinessInspector: &installedAuthorReadinessFacts{offers: facts}})
		if _, e := p.projectAuthorGenerationReadiness(context.Background(), Scope{}, catalog, account); e == nil {
			t.Fatal("invalid infrastructure facts projected")
		}
	}
	p := NewPublicCore(PublicCoreConfig{AuthorGenerationReadinessInspector: &installedAuthorReadinessFacts{offers: []AuthorGenerationOfferInspection{good}}})
	value, e := p.projectAuthorGenerationReadiness(context.Background(), Scope{}, catalog, account)
	if e != nil || value.Body.Capabilities[1].Available || *value.Body.Capabilities[1].Reason != "execution_not_configured" {
		t.Fatal("omitted offer became installed", e)
	}
}
