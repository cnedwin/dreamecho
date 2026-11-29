package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
)

type WorldSourceArchiveInput = domain.WorldSourceArchiveInput
type WorldSourceArchiveMetadata = domain.WorldSourceArchiveMetadata
type WorldSourceArchiveQuery = domain.WorldSourceArchiveQuery
type WorldSourceArchiveSnapshot = domain.WorldSourceArchiveSnapshot
type WorldSourceArchiveErasureCommand = domain.WorldSourceArchiveErasureCommand
type WorldSourceArchiveErasure = domain.WorldSourceArchiveErasure
type WorldSourceArchiveService struct {
	store     ports.WorldSourceArchiveStore
	validator ports.WorldSourceArchiveValidator
}

func worldArchiveDependency(value any) bool {
	if value == nil {
		return false
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Map, reflect.Func, reflect.Slice, reflect.Chan:
		return !v.IsNil()
	}
	return true
}
func NewWorldSourceArchiveService(store ports.WorldSourceArchiveStore, v ports.WorldSourceArchiveValidator) *WorldSourceArchiveService {
	return &WorldSourceArchiveService{store, v}
}
func (s *WorldSourceArchiveService) Read(ctx context.Context, scope Scope, q WorldSourceArchiveQuery) (WorldSourceArchiveSnapshot, error) {
	if s == nil || !worldArchiveDependency(s.store) || !worldArchiveDependency(s.validator) || scope.Validate() != nil || q.Validate() != nil {
		return WorldSourceArchiveSnapshot{}, ErrInvalid
	}
	result, e := s.store.ReadWorldSourceArchive(ctx, scope, q)
	if e != nil {
		return WorldSourceArchiveSnapshot{}, e
	}
	var wire any
	switch result.Availability {
	case "none":
		if result.Metadata != nil || result.PayloadJSON != "" || result.Reason != "" {
			return WorldSourceArchiveSnapshot{}, ErrInvalid
		}
		wire = map[string]any{"availability": "none"}
	case "available":
		if result.Metadata == nil || result.PayloadJSON == "" || result.Reason != "" || !result.UnavailableAt.IsZero() || domain.WorldSourceRawHash(result.PayloadJSON) != result.Metadata.PayloadSHA256 || uint64(len(result.PayloadJSON)) != result.Metadata.PayloadUTF8Bytes {
			return WorldSourceArchiveSnapshot{}, ErrInvalid
		}
		wire = map[string]any{"availability": "available", "metadata": result.Metadata, "payloadJson": result.PayloadJSON}
	case "unavailable":
		if result.Metadata == nil || result.PayloadJSON != "" || result.UnavailableAt.IsZero() {
			return WorldSourceArchiveSnapshot{}, ErrInvalid
		}
		wire = map[string]any{"availability": "unavailable", "metadata": result.Metadata, "reason": result.Reason, "unavailableAt": result.UnavailableAt}
	default:
		return WorldSourceArchiveSnapshot{}, ErrInvalid
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	e = encoder.Encode(wire)
	raw := bytes.TrimSuffix(buffer.Bytes(), []byte{10})
	if e != nil || len(raw) > domain.MaxWorldSourceRequestBytes || s.validator.Validate("#/$defs/WorldSourceArchiveSnapshotV1", raw) != nil {
		return WorldSourceArchiveSnapshot{}, ErrInvalid
	}
	return result, nil
}
func (s *WorldSourceArchiveService) Erase(ctx context.Context, scope Scope, c WorldSourceArchiveErasureCommand) (WorldSourceArchiveErasure, error) {
	if s == nil || !worldArchiveDependency(s.store) || !worldArchiveDependency(s.validator) || scope.Validate() != nil || !domain.TypedID(c.ArchiveID, "worldsource") || !domain.TypedID(c.ErasureID, "erasure") || !domain.ValidHash(c.PayloadSHA256) {
		return WorldSourceArchiveErasure{}, ErrInvalid
	}
	result, e := s.store.EraseWorldSourceArchive(ctx, scope, c)
	if e != nil {
		return WorldSourceArchiveErasure{}, e
	}
	raw, e := json.Marshal(result)
	if e != nil || result.ArchiveID != c.ArchiveID || result.PayloadSHA256 != c.PayloadSHA256 || s.validator.Validate("#/$defs/WorldSourceArchiveErasureV1", raw) != nil {
		return WorldSourceArchiveErasure{}, ErrInvalid
	}
	return result, nil
}

func WithinWorldSourceRequestBudget(raw []byte) bool {
	return domain.WithinWorldSourceRequestBudget(raw)
}
