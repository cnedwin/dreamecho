package ports

import "dreamecho.local/core/internal/content/domain"

// PlaytestProjectionCompiler does no storage, identity or publication work.
type PlaytestProjectionCompiler interface {
	CompilePrivatePlaytest([]byte) (domain.PlaytestProjection, error)
}
