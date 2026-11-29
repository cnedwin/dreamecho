package facade

import (
	"context"
	"crypto/rand"
	"dreamecho.local/core/internal/community/domain"
	"dreamecho.local/core/internal/community/ports"
	"encoding/hex"
	"errors"
)

type Authority func(context.Context, domain.Actor, string) error
type Config struct {
	Enabled    bool
	UnitOfWork ports.UnitOfWork
	Store      ports.Store
	Cursors    ports.CursorCodec
	Authority  Authority
}
type Service struct{ config Config }

func NewService(c Config) (*Service, error) {
	if c.Enabled && (c.UnitOfWork == nil || c.Store == nil || c.Cursors == nil || c.Authority == nil) {
		return nil, domain.ErrUnavailable
	}
	return &Service{c}, nil
}
func (s *Service) transaction(ctx context.Context, a domain.Actor, purpose string, fn func(context.Context) error) error {
	if s == nil || !s.config.Enabled || !a.Valid() {
		return domain.ErrUnavailable
	}
	k, e := s.config.UnitOfWork.WithinCommunity(ctx, a, func(tx context.Context) error {
		if e := s.config.Authority(tx, a, purpose); e != nil {
			return e
		}
		if e := fn(tx); e != nil {
			return e
		}
		return s.config.Authority(tx, a, purpose)
	})
	if k == ports.Reconciling {
		return errors.Join(domain.ErrUnknown, e)
	}
	if e != nil {
		return e
	}
	if k != ports.Committed {
		return domain.ErrUnavailable
	}
	return nil
}
func (s *Service) Execute(ctx context.Context, a domain.Actor, key string, c domain.Command) (domain.Result, error) {
	var out domain.Result
	if !c.Valid(a.Role) || !domain.ValidKey(key) {
		return out, domain.ErrInvalid
	}
	body, e := Canonical(c)
	if e != nil {
		return out, domain.ErrInvalid
	}
	fingerprintRaw, e := Canonical(struct {
		TenantID    string         `json:"tenantId"`
		PrincipalID string         `json:"principalId"`
		Region      string         `json:"region"`
		Role        string         `json:"role"`
		Command     domain.Command `json:"command"`
	}{a.TenantID, a.PrincipalID, a.Region, a.Role, c})
	if e != nil {
		return out, domain.ErrInvalid
	}
	fp := domain.Hash(fingerprintRaw)
	_ = body
	var random [16]byte
	if _, e = rand.Read(random[:]); e != nil {
		return out, domain.ErrUnavailable
	}
	operation := "de_communityop_" + hex.EncodeToString(random[:])[:26]
	purpose := "player"
	if a.Role == "OPERATOR" {
		purpose = "community_text_review"
		if c.Action == "resolve_report" {
			purpose = "community_safety_reports"
		}
	}
	e = s.transaction(ctx, a, purpose, func(tx context.Context) error {
		var e error
		out, e = s.config.Store.Execute(tx, a, key, fp, operation, c)
		return e
	})
	return out, e
}
func (s *Service) Read(ctx context.Context, a domain.Actor, q domain.Query) (domain.Result, error) {
	var out domain.Result
	if !q.Valid(a.Role) {
		return out, domain.ErrInvalid
	}
	var position *domain.Position
	if q.Cursor != nil {
		p, e := s.config.Cursors.Decode(a, q, *q.Cursor)
		if e != nil {
			return out, domain.ErrConflict
		}
		position = &p
	}
	purpose := "player"
	if a.Role == "OPERATOR" {
		purpose = "community_text_review"
		if q.View == "moderation_reports" {
			purpose = "community_safety_reports"
		}
	}
	e := s.transaction(ctx, a, purpose, func(tx context.Context) error {
		page, e := s.config.Store.Read(tx, a, q, position)
		if e != nil {
			return e
		}
		out = page.Result
		if page.Next != nil {
			cursor, e := s.config.Cursors.Encode(a, q, *page.Next)
			if e != nil {
				return e
			}
			out.NextCursor = &cursor
		}
		if q.Cursor != nil {
			if _, e = s.config.Cursors.Decode(a, q, *q.Cursor); e != nil {
				return domain.ErrConflict
			}
		}
		return nil
	})
	return out, e
}
func (s *Service) Original(ctx context.Context, a domain.Actor, key string) (domain.Result, error) {
	var out domain.Result
	if !domain.ValidKey(key) {
		return out, domain.ErrInvalid
	}
	purpose := "player"
	if a.Role == "OPERATOR" {
		purpose = "community_original:" + key
	}
	e := s.transaction(ctx, a, purpose, func(tx context.Context) error { var e error; out, e = s.config.Store.Original(tx, a, key); return e })
	return out, e
}
