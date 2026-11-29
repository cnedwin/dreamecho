package domain

import "time"

type ApprovedExperimentIngressCommand struct {
	SourceID, OperationID      string
	OriginJSON, ProjectionJSON []byte
	ExpiresAt                  time.Time
}
type ApprovedExperimentIngress struct {
	Source                     SourceRef
	OriginJSON, ProjectionJSON []byte
	Manifest                   SourceManifest
	Watermark                  Watermark
	SceneID                    string
	CharacterIDs               []string
}
