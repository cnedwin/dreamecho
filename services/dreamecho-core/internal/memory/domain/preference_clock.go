package domain

// AdvancePreferenceClock counts real effects, independently of the event count.
func AdvancePreferenceClock(profile, sequence uint64, g GovernanceRevision, createsSource, retiresSource bool) (uint64, uint64, GovernanceRevision, error) {
	if !createsSource && !retiresSource {
		return 0, 0, GovernanceRevision{}, ErrInvalid
	}
	for _, counter := range []struct {
		name    string
		value   uint64
		advance bool
	}{
		{"profileRevision", profile, true}, {"sourceSequence", sequence, createsSource},
		{"scopeRevision", g.ScopeRevision, true}, {"sourceEpoch", g.SourceEpoch, true},
		{"deletionEpoch", g.DeletionEpoch, retiresSource}, {"suppressionEpoch", g.SuppressionEpoch, retiresSource},
		{"purposeControlRevision", g.PurposeControlRevision, false}, {"permissionRevision", g.PermissionRevision, false},
	} {
		if counter.value > PreferenceMaxCounter || counter.advance && counter.value == PreferenceMaxCounter {
			return 0, 0, GovernanceRevision{}, PreferenceCounterError{Counter: counter.name}
		}
	}
	profile++
	g.ScopeRevision++
	g.SourceEpoch++
	if createsSource {
		sequence++
	}
	if retiresSource {
		g.DeletionEpoch++
		g.SuppressionEpoch++
	}
	return profile, sequence, g, nil
}
