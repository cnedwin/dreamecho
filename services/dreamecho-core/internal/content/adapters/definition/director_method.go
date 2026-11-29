package definition

import (
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

func (d *Decoder) ValidateDirectorDefinition(raw []byte) error {
	var value struct {
		DirectorConfiguration *domain.DirectorConfiguration
		WorldAuthoring        *domain.WorldAuthoring
		Scenes                []struct{ SceneID string }
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return domain.ErrInvalid
	}
	configuration, exists := fields["directorConfiguration"]
	if !exists {
		return nil
	}
	if d == nil || d.validator == nil || d.validator.Validate("#/$defs/DirectorConfigurationV1", configuration) != nil || json.Unmarshal(raw, &value) != nil || value.DirectorConfiguration == nil || value.WorldAuthoring == nil {
		return domain.ErrInvalid
	}
	scenes := []string{}
	for _, scene := range value.Scenes {
		scenes = append(scenes, scene.SceneID)
	}
	return value.DirectorConfiguration.Validate(scenes)
}
