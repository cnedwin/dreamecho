package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type PlayerMemorySourceQuery = domain.PlayerMemorySourceQuery
type PlayerMemorySourceResult = domain.PlayerMemorySourceResult
type PlayerMemoryControlRequest = domain.PlayerMemoryControlRequest
type PlayerMemoryControlCommand = domain.PlayerMemoryControlCommand
type PlayerMemoryControlReceipt = domain.PlayerMemoryControlReceipt
type PlayerMemoryControlOriginalQuery = domain.PlayerMemoryControlOriginalQuery

const PlayerMemoryControlOperation = domain.PlayerMemoryControlOperation

func PlayerMemoryControlFingerprint(scope Scope, memoryID string, raw []byte) (string, error) {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return "", ErrInvalid
	}
	b, e := json.Marshal(map[string]any{"kind": "dreamecho.player.memory_control.v1", "target": map[string]string{"instanceId": scope.InstanceID, "branchId": scope.BranchID, "memoryId": memoryID}, "request": value})
	if e != nil {
		return "", e
	}
	canonical, e := jsoncanonicalizer.Transform(b)
	if e != nil {
		return "", e
	}
	return bodyHash(string(canonical)), nil
}
func (s *Service) ReadPlayerMemorySource(ctx context.Context, v Scope, memoryID string, q PlayerMemorySourceQuery) (PlayerMemorySourceResult, error) {
	if !s.ready(v) || !typedID(memoryID, "memory") || q.SchemaVersion != "1" || !typedID(q.ObserverID, "character") || !typedID(q.Source.SourceID, "source") || q.Source.SourceRevision == 0 || !digest.MatchString(q.Source.ContentHash) {
		return PlayerMemorySourceResult{}, ErrInvalid
	}
	r, ok := s.repository.(ports.PlayerMemoryControlRepository)
	if !ok {
		return PlayerMemorySourceResult{}, ErrBlocked
	}
	return r.ReadPlayerMemorySource(ctx, v, memoryID, q)
}
func (s *Service) InspectPlayerMemoryControl(ctx context.Context, v Scope, memoryID string, q PlayerMemoryControlOriginalQuery) (PlayerMemoryControlReceipt, error) {
	if !s.ready(v) || !typedID(memoryID, "memory") || q.SchemaVersion != "1" || !typedID(q.ObserverID, "character") || !domain.ValidPreferenceKey(q.IdempotencyKey) || !digest.MatchString(q.RequestFingerprint) {
		return PlayerMemoryControlReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.PlayerMemoryControlRepository)
	if !ok {
		return PlayerMemoryControlReceipt{}, ErrBlocked
	}
	return r.InspectPlayerMemoryControl(ctx, v, memoryID, q)
}
func (s *Service) ApplyPlayerMemoryControl(ctx context.Context, v Scope, c PlayerMemoryControlCommand) (PlayerMemoryControlReceipt, error) {
	if !s.ready(v) || !typedID(c.OperationID, "operation") || !domain.ValidPreferenceKey(c.IdempotencyKey) || c.SessionEpoch == 0 || c.AuthorizationVersion == 0 || c.SubjectExpiresAt.IsZero() {
		return PlayerMemoryControlReceipt{}, ErrInvalid
	}
	d, e := domain.DecodePlayerMemoryControl(c.RequestJSON, c.MemoryID)
	if e != nil {
		return PlayerMemoryControlReceipt{}, e
	}
	fp, e := PlayerMemoryControlFingerprint(v, c.MemoryID, c.RequestJSON)
	if e != nil || fp != c.RequestFingerprint {
		return PlayerMemoryControlReceipt{}, ErrInvalid
	}
	r, ok := s.repository.(ports.PlayerMemoryControlRepository)
	if !ok {
		return PlayerMemoryControlReceipt{}, ErrBlocked
	}
	return r.ApplyPlayerMemoryControl(ctx, v, c, d)
}
