package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	"encoding/json"
)

type PlaytestIngressCommand = domain.PlaytestIngressCommand
type PlaytestIngress = domain.PlaytestIngress

func (s *Service) playtest(v Scope) (ports.PlaytestRepository, error) {
	if !s.ready(v) {
		return nil, ErrInvalid
	}
	r, ok := s.repository.(ports.PlaytestRepository)
	if !ok {
		return nil, ErrNotFound
	}
	return r, nil
}
func (s *Service) CreatePlaytestIngress(ctx context.Context, v Scope, c PlaytestIngressCommand) (PlaytestIngress, error) {
	r, e := s.playtest(v)
	if e != nil {
		return PlaytestIngress{}, e
	}
	if !typedID(c.SourceID, "source") || !typedID(c.OperationID, "operation") || len(c.OriginJSON) == 0 || len(c.OriginJSON) > 16384 || len(c.ProjectionJSON) == 0 || len(c.ProjectionJSON) > 262144 || !json.Valid(c.OriginJSON) || !json.Valid(c.ProjectionJSON) || c.ExpiresAt.IsZero() {
		return PlaytestIngress{}, ErrInvalid
	}
	if len(c.ProjectionJSON) > 65536 {
		var header struct{ SchemaVersion, CompilerPolicy string }
		if json.Unmarshal(c.ProjectionJSON, &header) != nil || header.SchemaVersion != "5" || header.CompilerPolicy != "dreamecho.private_playtest.public_projection.v5" {
			return PlaytestIngress{}, ErrInvalid
		}
	}
	c.OriginJSON = bytes.Clone(c.OriginJSON)
	c.ProjectionJSON = bytes.Clone(c.ProjectionJSON)
	return r.CreatePlaytestIngress(ctx, v, c)
}
func (s *Service) ReadPlaytestIngress(ctx context.Context, v Scope) (PlaytestIngress, error) {
	r, e := s.playtest(v)
	if e != nil {
		return PlaytestIngress{}, e
	}
	return r.ReadPlaytestIngress(ctx, v)
}
func (s *Service) ReadEntryManifest(ctx context.Context, v Scope) (SourceManifest, error) {
	p, e := s.ReadPlaytestIngress(ctx, v)
	return p.Manifest, e
}
