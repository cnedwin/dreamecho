package domain

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func actorStageTestID(kind string, n int) string { return fmt.Sprintf("de_%s_%026d", kind, n) }
func actorCastTestPlan(now time.Time) ActorPrivateCastPlan {
	h := "sha256:" + strings.Repeat("a", 64)
	p := ActorPrivateCastPlan{SchemaVersion: "1", QuoteID: actorStageTestID("perfquote", 1), QuoteHash: h, ScopeHash: h, InputHash: h, ReleaseHash: h, UserChargeUnits: "10", SupplierCurrency: "USD", SupplierPoolMinor: 60, NormalCallLimit: 6, ExpiresAt: now.Add(time.Minute)}
	for n := 1; n <= 3; n++ {
		a := ActorPrivateCastMember{ActorCharacterID: actorStageTestID("character", n), Mode: "private_then_public", PrivateReadConsentHash: h, PrivatePlanningConsentHash: h}
		for j, stage := range []string{"private_planner", "public_realizer"} {
			id := n*2 + j
			a.Stages = append(a.Stages, ActorPrivateStagePlan{Stage: stage, DispatchID: actorStageTestID("dispatch", id), ProviderCallID: actorStageTestID("providercall", id), ModelKey: "model_one", RouteHash: h, AuthorizationID: actorStageTestID("actorstageauth", id), OutputRightsHash: h, SupplierUpperBoundMinor: 10, MaxOutputTokens: 256})
		}
		p.Actors = append(p.Actors, a)
	}
	return p
}
func TestActorPrivateWholeCastRequiresSixActualBudgetedCalls(t *testing.T) {
	now := time.Now()
	p := actorCastTestPlan(now)
	if e := p.Validate(now); e != nil {
		t.Fatal(e)
	}
	p.NormalCallLimit = 4
	p.ExtraCallLimit = 1
	p.ExtraSupplierPoolMinor = 10
	if e := p.Validate(now); e == nil {
		t.Fatal("legacy normal4-extra1 silently accepted six actor stages")
	}
}
func TestActorPrivateNoSilentDowngradeOrRepeatedAuthority(t *testing.T) {
	now := time.Now()
	p := actorCastTestPlan(now)
	p.Actors[1].Stages[0].AuthorizationID = p.Actors[0].Stages[0].AuthorizationID
	if e := p.Validate(now); e == nil {
		t.Fatal("shared one-use authorization accepted")
	}
	p = actorCastTestPlan(now)
	p.Actors[0].Mode = "public_only"
	p.Actors[0].Stages = p.Actors[0].Stages[1:]
	p.Actors[0].PrivateReadConsentHash = ""
	p.Actors[0].PrivatePlanningConsentHash = ""
	p.NormalCallLimit = 5
	if e := p.Validate(now); e == nil {
		t.Fatal("unconsented public-only downgrade accepted")
	}
	p.ExplicitPublicOnlyConsent = true
	if e := p.Validate(now); e != nil {
		t.Fatal(e)
	}
}
func TestActorPrivateBudgetAndExpiryDoNotExpand(t *testing.T) {
	now := time.Now()
	for _, mutate := range []func(*ActorPrivateCastPlan){func(p *ActorPrivateCastPlan) { p.SupplierPoolMinor = 59 }, func(p *ActorPrivateCastPlan) { p.ExpiresAt = now }, func(p *ActorPrivateCastPlan) { p.Actors = p.Actors[:2] }, func(p *ActorPrivateCastPlan) { p.Actors[1].ActorCharacterID = p.Actors[0].ActorCharacterID }} {
		p := actorCastTestPlan(now)
		mutate(&p)
		if e := p.Validate(now); e == nil {
			t.Fatal("incomplete/stale/over-budget plan accepted")
		}
	}
}

// A 16-actor cast requires 32 actual normal calls. This protects the concrete
// larger-cast boundary from the legacy 4+1 path and a shared authorization token.
func TestActorPrivateMaximumCastKeepsEveryIndependentCall(t *testing.T) {
	now := time.Now()
	p := actorCastTestPlan(now)
	prototype := p.Actors[0]
	p.Actors = nil
	for actor := 1; actor <= 16; actor++ {
		member := prototype
		member.ActorCharacterID = actorStageTestID("character", actor)
		member.Stages = append([]ActorPrivateStagePlan(nil), prototype.Stages...)
		for stage := range member.Stages {
			n := 2*actor + stage
			member.Stages[stage].DispatchID = actorStageTestID("dispatch", n)
			member.Stages[stage].ProviderCallID = actorStageTestID("providercall", n)
			member.Stages[stage].AuthorizationID = actorStageTestID("actorstageauth", n)
		}
		p.Actors = append(p.Actors, member)
	}
	p.NormalCallLimit, p.SupplierPoolMinor = 32, 320
	if e := p.Validate(now); e != nil {
		t.Fatal(e)
	}
	p.Actors[15].Stages[1].ProviderCallID = p.Actors[0].Stages[0].ProviderCallID
	if e := p.Validate(now); e == nil {
		t.Fatal("last actor reused another actor's provider call")
	}
}
