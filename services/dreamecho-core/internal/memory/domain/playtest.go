package domain

import "time"

type PlaytestIngressCommand struct {
	SourceID, OperationID      string
	OriginJSON, ProjectionJSON []byte
	ExpiresAt                  time.Time
}
type PlaytestIngress struct {
	Source                     SourceRef
	OriginJSON, ProjectionJSON []byte
	Manifest                   SourceManifest
	Watermark                  Watermark
	SceneID                    string
	CharacterIDs               []string
}
