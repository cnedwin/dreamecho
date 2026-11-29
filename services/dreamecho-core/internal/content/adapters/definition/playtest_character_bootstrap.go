package definition

import (
	"dreamecho.local/core/internal/content/domain"
)

func (d *Decoder) ValidatePrivateCharacterBootstrap(raw []byte) error {
	if d == nil || d.validator == nil || len(raw) < 2 || len(raw) > 122880 || d.validator.Validate("#/$defs/CharacterBehaviorConfigurationV1", raw) != nil {
		return domain.ErrInvalid
	}
	return nil
}
