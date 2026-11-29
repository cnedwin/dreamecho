package domain

import "time"

const StoryProfilesProtocol = "dreamecho.story_profiles.v1"

// This is a read selector. It has no turn/run, learning or mutation identity.
type StoryProfilesQuery struct {
	ObserverID, SceneID string
	WorldRevision       uint64
}

type StoryProfilesSnapshot struct {
	JSON                []byte
	SourceManifest      SourceManifest
	Watermark           Watermark
	IssuedAt, ExpiresAt time.Time
}
