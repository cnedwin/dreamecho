package composition

import (
	"context"
	"encoding/json"

	asset "dreamecho.local/core/internal/asset/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

// This adapter uses Content's actual saved revision authority; a browser label
// or an unsaved editor body cannot establish a binding or invented scene ID.
func AuthoringAssetTargetAuthority(worlds *content.Service, characters *content.CharacterService) func(context.Context, identity.Subject, asset.AuthoringTarget) error {
	return func(ctx context.Context, sub identity.Subject, t asset.AuthoringTarget) error {
		s := content.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region}
		if t.Kind == "character" {
			if characters == nil {
				return asset.ErrUnavailable
			}
			v, e := characters.GetVersion(ctx, s, t.ID, t.Revision)
			if e != nil || v.Availability != "available" || v.Metadata.ContentHash != t.ContentHash || v.Metadata.Status != "active" {
				return asset.ErrRevoked
			}
			return nil
		}
		if worlds == nil {
			return asset.ErrUnavailable
		}
		v, e := worlds.ReadRevision(ctx, s, t.ID, t.Revision)
		if e != nil || v.Availability != "available" || v.Metadata.ContentHash != t.ContentHash {
			return asset.ErrRevoked
		}
		var definition struct {
			Scenes []struct {
				SceneID string `json:"sceneId"`
			} `json:"scenes"`
		}
		if json.Unmarshal(v.DefinitionJSON, &definition) != nil {
			return asset.ErrInvalid
		}
		for _, scene := range definition.Scenes {
			if scene.SceneID == t.SceneID {
				return nil
			}
		}
		return asset.ErrInvalid
	}
}
