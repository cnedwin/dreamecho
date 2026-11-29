package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type PlaytestCharacterBootstrap = domain.PlaytestCharacterBootstrap

// Capture precedes World/Memory governance locks. Reusing this read with another
// scope/UOW, or after grant expiry/revocation, cannot install a bootstrap.
func (s *Service) CapturePrivatePlaytestCharacterBootstraps(ctx context.Context, scope Scope, a PlaytestAdmission) ([]PlaytestCharacterBootstrap, error) {
	st, _, _, e := s.playtest()
	if e != nil {
		return nil, e
	}
	p := a.proof
	if p == nil || p.service != s || p.scope != scope {
		return nil, ErrInvalid
	}
	tx, e := st.PlaytestTransactionIdentity(ctx)
	if e != nil || tx != p.transaction {
		return nil, ErrInvalid
	}
	if _, e = st.ReadPrivatePlaytestMetadata(ctx, scope, p.grantID, p.binding); e != nil {
		return nil, e
	}
	reader, ok := s.store.(ports.PlaytestCharacterBootstrapStore)
	if !ok {
		return nil, ErrInvalid
	}
	out, e := reader.ReadPrivatePlaytestCharacterBootstraps(ctx, scope, p.grantID, p.binding)
	if e != nil {
		return nil, e
	}
	if len(out) < 2 || len(out) > 10 {
		return nil, ErrInvalid
	}
	seen := map[string]bool{}
	for i := range out {
		if !domain.TypedID(out[i].CharacterID, "character") || seen[out[i].CharacterID] || len(out[i].BehaviorJSON) > 122880 || s.playtestBootstrapSchema(out[i].BehaviorJSON) != nil {
			return nil, ErrInvalid
		}
		seen[out[i].CharacterID] = true
		out[i].BehaviorJSON = bytes.Clone(out[i].BehaviorJSON)
	}
	if _, e = st.ReadPrivatePlaytestMetadata(ctx, scope, p.grantID, p.binding); e != nil {
		return nil, e
	}
	return out, nil
}
func (s *Service) playtestBootstrapSchema(raw []byte) error {
	v, ok := s.decoder.(interface{ ValidatePrivateCharacterBootstrap([]byte) error })
	if !ok {
		return ErrInvalid
	}
	return v.ValidatePrivateCharacterBootstrap(raw)
}
