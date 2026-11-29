package presentation

import (
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire/generated"
)

var _ core.InitialOpeningCompiler = (*Compiler)(nil)

// An opening is its own versioned initial-entry score. It shares the admitted
// static-stage vocabulary and manifests with turn plans without inventing a run.
func (c *Compiler) CompileInitialOpening(command core.InitialOpeningCommand) (core.InitialOpeningArtifact, error) {
	if c == nil || c.validator == nil || c.config.FallbackSemanticIdentity != generated.Static2DSemanticIdentity {
		return core.InitialOpeningArtifact{}, core.ErrInvalid
	}
	command.FallbackSemanticIdentity = generated.Static2DSemanticIdentity
	artifact, err := core.BuildInitialOpeningPlan(command)
	if err != nil {
		return core.InitialOpeningArtifact{}, err
	}
	if c.validator.Validate("#/$defs/InitialOpeningPlan", artifact.JSON) != nil {
		return core.InitialOpeningArtifact{}, core.ErrInconsistent
	}
	return artifact, nil
}
