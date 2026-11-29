package domain

import "time"

type DirectorSourceCommand struct {
	SceneID       string
	WorldRevision uint64
	CharacterIDs  []string
}
type DirectorPublicSource struct {
	Ingress    PlaytestIngress
	ValidUntil time.Time
}
