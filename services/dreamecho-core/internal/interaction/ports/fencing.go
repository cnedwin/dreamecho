package ports

import (
	"context"
	"dreamecho.local/core/internal/interaction/domain"
)

type UndispatchedFenceProof struct {
	Identity                                                              Identity
	ExpectedFence, NextFence, AuthorityGeneration, ExpectedControlVersion uint64
	OriginalWriterExcluded, CurrentAuthorityHistoryVerified               bool
	NoConsumedDispatch, NoPrepared, NoActiveLineage                       bool
}
type UndispatchedFenceRepository interface {
	BumpUndispatchedFence(context.Context, Scope, uint64, domain.StateSnapshot, UndispatchedFenceProof) error
}
