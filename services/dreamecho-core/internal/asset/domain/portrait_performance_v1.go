package domain

import (
	"encoding/json"
	"time"
)

const PortraitMaxSourceBytes int64 = 4 * 1024 * 1024
const PortraitMaxPixels uint64 = 2 * 1024 * 1024

// The original source group is deliberately one safe image in V1. A future
// model package requires its own complete resource/permission validator.
type PortraitOutfit struct {
	OutfitID  string      `json:"outfitId"`
	Resources []Reference `json:"resources"`
}
type PortraitActor struct {
	CharacterID string           `json:"characterId"`
	Outfits     []PortraitOutfit `json:"outfits"`
}
type PortraitPresentation struct {
	SchemaVersion       string          `json:"schemaVersion"`
	Kind                string          `json:"kind"`
	RunID               string          `json:"runId"`
	TurnID              string          `json:"turnId"`
	PlanID              string          `json:"planId"`
	WorldRevision       uint64          `json:"worldRevision"`
	ContentVersion      string          `json:"contentVersion"`
	Audience            json.RawMessage `json:"audience"`
	SourceManifest      json.RawMessage `json:"sourceManifest"`
	Actors              []PortraitActor `json:"actors"`
	PresentationVersion string          `json:"presentationVersion"`
}
type PortraitCapabilities struct {
	SchemaVersion    string   `json:"schemaVersion"`
	Renderers        []string `json:"renderers"`
	MaxActorCount    uint64   `json:"maxActorCount"`
	MaxAssetBytes    int64    `json:"maxAssetBytes"`
	MaxDecodedPixels uint64   `json:"maxDecodedPixels"`
	ReducedMotion    bool     `json:"reducedMotion"`
}
type PortraitQuery struct {
	RunID                string               `json:"runId"`
	PlanID               string               `json:"planId"`
	ClientCapabilities   json.RawMessage      `json:"clientCapabilities"`
	PortraitCapabilities PortraitCapabilities `json:"portraitCapabilities"`
}
type PortraitLeaseRequest struct {
	PortraitQuery
	CharacterID         string `json:"characterId"`
	OutfitID            string `json:"outfitId"`
	PresentationVersion string `json:"presentationVersion"`
}
type PortraitRead struct {
	SchemaVersion               string              `json:"schemaVersion"`
	Kind                        string              `json:"kind"`
	RunID                       string              `json:"runId,omitempty"`
	PlanID                      string              `json:"planId,omitempty"`
	OriginalPresentationVersion string              `json:"originalPresentationVersion,omitempty"`
	Actors                      []PortraitActorView `json:"actors,omitempty"`
	Renderer                    string              `json:"renderer,omitempty"`
	IssuedAt                    *time.Time          `json:"issuedAt,omitempty"`
	ExpiresAt                   *time.Time          `json:"expiresAt,omitempty"`
	MaxAgeMs                    int64               `json:"maxAgeMs,omitempty"`
}
type PortraitActorView struct {
	CharacterID  string           `json:"characterId"`
	Availability string           `json:"availability"`
	Outfits      []PortraitOutfit `json:"outfits,omitempty"`
}
type PortraitSelection struct {
	CharacterID string    `json:"characterId"`
	BindingID   string    `json:"bindingId"`
	Reference   Reference `json:"reference"`
}
type PortraitLeaseBinding struct {
	Version              uint64               `json:"version"`
	Kind                 string               `json:"kind"`
	OwnerHash            string               `json:"ownerHash"`
	Scope                Scope                `json:"scope"`
	SessionEpoch         uint64               `json:"sessionEpoch"`
	AuthorizationVersion uint64               `json:"authorizationVersion"`
	Request              PortraitLeaseRequest `json:"request"`
	ReferenceHash        string               `json:"referenceHash"`
	Epoch                uint64               `json:"epoch"`
	IssuedAt             time.Time            `json:"issuedAt"`
	ExpiresAt            time.Time            `json:"expiresAt"`
}
type PortraitReadLease struct {
	ReadLease
	CharacterID                 string `json:"characterId"`
	OutfitID                    string `json:"outfitId"`
	OriginalPresentationVersion string `json:"originalPresentationVersion"`
}
