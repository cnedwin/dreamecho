package facade

import (
	"bytes"
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

// A private same-request factory is built from an opaque actual Content
// admission before World/Memory locks. No public JSON supplies this authority.
type savedPlaytestBootstrapAuthority struct {
	scope   memory.Scope
	entries map[string][]byte
}

var _ memory.CharacterBootstrapAuthority = (*savedPlaytestBootstrapAuthority)(nil)

func (a *savedPlaytestBootstrapAuthority) ReadCharacterBootstrapConfiguration(_ context.Context, s memory.Scope, id string) (memory.ApprovedCharacterBootstrap, error) {
	if a == nil || s != a.scope {
		return memory.ApprovedCharacterBootstrap{}, ErrAuthority
	}
	raw, ok := a.entries[id]
	if !ok {
		return memory.ApprovedCharacterBootstrap{}, ErrAuthority
	}
	return memory.ApprovedCharacterBootstrap{CharacterID: id, BehaviorJSON: bytes.Clone(raw), InitialKnowledgeSources: []memory.SourceRef{}}, nil
}
func captureSavedPlaytestBootstraps(scope memory.Scope, entries []content.PlaytestCharacterBootstrap) *savedPlaytestBootstrapAuthority {
	a := &savedPlaytestBootstrapAuthority{scope: scope, entries: map[string][]byte{}}
	for _, e := range entries {
		a.entries[e.CharacterID] = bytes.Clone(e.BehaviorJSON)
	}
	return a
}
