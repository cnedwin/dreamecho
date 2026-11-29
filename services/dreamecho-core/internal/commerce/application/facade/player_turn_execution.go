package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/ports"
)

type PlayerTurnExecutionReader struct {
	store ports.PlayerTurnExecutionStore
}

func NewPlayerTurnExecutionReader(store ports.PlayerTurnExecutionStore) *PlayerTurnExecutionReader {
	return &PlayerTurnExecutionReader{store: store}
}

func (s *PlayerTurnExecutionReader) Read(ctx context.Context, scope PlayerTurnScope, id PlayerTurnIdentity) (PlayerTurnAdmission, error) {
	if s == nil || !playerTurnDependencyAvailable(s.store) {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteUnavailable
	}
	if !validScope(Scope(scope)) || !accountValidID(id.TurnID, "turn") || !accountValidID(id.RunID, "run") || !accountValidID(id.OperationID, "operation") || !accountValidID(id.CommitKey, "commit") || !performanceQuoteHash(id.RequestFingerprint) {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteInvalid
	}
	out, e := s.store.ReadPlayerTurnExecutionSnapshot(ctx, scope, id)
	if e != nil {
		return PlayerTurnAdmission{}, e
	}
	if out.Command.Actor.Scope != scope || out.Command.Identity != id {
		return PlayerTurnAdmission{}, ErrPerformanceQuoteConflict
	}
	for _, item := range []struct {
		raw  []byte
		hash string
		max  int
	}{{out.Command.CanonicalRouteJSON, out.RouteHash, 65536}, {out.CanonicalAllocationsJSON, out.AllocationHash, 262144}} {
		if len(item.raw) < 2 || len(item.raw) > item.max {
			return PlayerTurnAdmission{}, ErrPerformanceQuoteUnavailable
		}
		canonical, e := accountCanonicalRaw(item.raw)
		if e != nil || !bytes.Equal(canonical, item.raw) || accountHashBytes(item.raw) != item.hash {
			return PlayerTurnAdmission{}, ErrPerformanceQuoteUnavailable
		}
	}
	out.Command.CanonicalRouteJSON = bytes.Clone(out.Command.CanonicalRouteJSON)
	out.CanonicalAllocationsJSON = bytes.Clone(out.CanonicalAllocationsJSON)
	if out.Command.PrivateCompilerPolicy != nil {
		p := *out.Command.PrivateCompilerPolicy
		out.Command.PrivateCompilerPolicy = &p
	}
	if out.Command.ApprovedExperimentCompilerPolicy != nil {
		p := *out.Command.ApprovedExperimentCompilerPolicy
		out.Command.ApprovedExperimentCompilerPolicy = &p
	}
	return out, nil
}
