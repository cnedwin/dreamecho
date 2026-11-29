package domain_test

import (
	"dreamecho.local/core/internal/memory/domain"
	"errors"
	"testing"
)

func TestPreferenceEventAndSourceClocksAdvanceOnlyTheirRealEffects(t *testing.T) {
	var event, source uint64
	var gov domain.GovernanceRevision
	for i, effect := range []struct {
		create, retire bool
		wantS, wantD   uint64
	}{{true, false, 1, 0}, {true, true, 2, 1}, {false, true, 2, 2}, {true, false, 3, 2}} {
		var e error
		event, source, gov, e = domain.AdvancePreferenceClock(event, source, gov, effect.create, effect.retire)
		if e != nil || event != uint64(i+1) || source != effect.wantS || gov.ScopeRevision != event || gov.SourceEpoch != event || gov.DeletionEpoch != effect.wantD || gov.SuppressionEpoch != effect.wantD || gov.PermissionRevision != 0 || gov.PurposeControlRevision != 0 {
			t.Fatal("clock fabricated an event effect", event, source, gov, e)
		}
	}
}
func TestPreferenceEffectCountersNeverWrapOrIncrementAnUnaffectedCounter(t *testing.T) {
	for _, c := range []struct {
		name          string
		event, source uint64
		gov           domain.GovernanceRevision
	}{
		{"profileRevision", domain.PreferenceMaxCounter, 0, domain.GovernanceRevision{}},
		{"sourceSequence", 0, domain.PreferenceMaxCounter, domain.GovernanceRevision{}},
		{"scopeRevision", 0, 0, domain.GovernanceRevision{ScopeRevision: domain.PreferenceMaxCounter}},
		{"sourceEpoch", 0, 0, domain.GovernanceRevision{SourceEpoch: domain.PreferenceMaxCounter}},
		{"deletionEpoch", 0, 0, domain.GovernanceRevision{DeletionEpoch: domain.PreferenceMaxCounter}},
		{"suppressionEpoch", 0, 0, domain.GovernanceRevision{SuppressionEpoch: domain.PreferenceMaxCounter}},
	} {
		_, _, _, e := domain.AdvancePreferenceClock(c.event, c.source, c.gov, true, true)
		var counter domain.PreferenceCounterError
		if !errors.As(e, &counter) || counter.Counter != c.name {
			t.Fatal("counter did not fail closed", c.name, e)
		}
	}
	_, seq, g, e := domain.AdvancePreferenceClock(0, domain.PreferenceMaxCounter, domain.GovernanceRevision{}, false, true)
	if e != nil || seq != domain.PreferenceMaxCounter || g.SuppressionEpoch != 1 {
		t.Fatal("forget incremented source generation counter", seq, g, e)
	}
}
