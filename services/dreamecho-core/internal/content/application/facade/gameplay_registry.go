package facade

import (
	"bytes"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type GameplayComponentCatalog = domain.GameplayComponentCatalog
type GameplayComponentAssembly = domain.GameplayComponentAssembly

func (s *Service) ReadGameplayComponentCatalog() ([]byte, error) {
	if s == nil || s.decoder == nil {
		return nil, ErrInvalid
	}
	r, ok := s.decoder.(ports.GameplayRegistryReader)
	if !ok {
		return nil, ErrUnsupportedDraft
	}
	raw, err := r.ReadGameplayComponentCatalog()
	return bytes.Clone(raw), err
}
