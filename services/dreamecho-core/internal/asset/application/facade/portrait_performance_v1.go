package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

type PortraitQuery = domain.PortraitQuery
type PortraitLeaseRequest = domain.PortraitLeaseRequest
type PortraitRead = domain.PortraitRead

type portraitPlan struct {
	domain.Plan
	WorldRevision  uint64 `json:"worldRevision"`
	ContentVersion string `json:"contentVersion"`
}
type portraitAudience struct {
	Kind    string                                          `json:"kind"`
	Scope   struct{ TenantID, InstanceID, BranchID string } `json:"scope"`
	SceneID string                                          `json:"sceneId"`
	Actors  []string                                        `json:"participantCharacterIds"`
}

func (s *Service) portraitRepository() (ports.PortraitRepository, error) {
	if e := s.ready(); e != nil {
		return nil, e
	}
	if !s.config.PortraitEnabled || !s.config.AuthoringEnabled || s.config.PortraitPresentation == nil {
		return nil, ErrUnavailable
	}
	r, ok := s.config.Repository.(ports.PortraitRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r, nil
}
func portraitVersion(p domain.PortraitPresentation) (string, error) {
	var body map[string]any
	if json.Unmarshal(mustAuthoringJSON(p), &body) != nil {
		return "", ErrInvalid
	}
	delete(body, "presentationVersion")
	return canonical(body)
}
func portraitRoster(raw json.RawMessage) (portraitAudience, error) {
	var a portraitAudience
	if json.Unmarshal(raw, &a) != nil || a.Kind != "public_scene" || !typed(a.Scope.TenantID, "tenant") || !typed(a.Scope.InstanceID, "instance") || !typed(a.Scope.BranchID, "branch") || !typed(a.SceneID, "scene") || len(a.Actors) < 1 || len(a.Actors) > 32 {
		return a, ErrInvalid
	}
	seen := map[string]bool{}
	for _, actor := range a.Actors {
		if !typed(actor, "character") || seen[actor] {
			return a, ErrInvalid
		}
		seen[actor] = true
	}
	return a, nil
}

// This is the only capture entry: Core's existing actual TxB invokes it after
// approving text. It never returns a replacement text plan or invents a turn.
func (s *Service) AttachPortraitPerformance(ctx context.Context, v Scope, original []byte) ([]byte, error) {
	r, e := s.portraitRepository()
	if errors.Is(e, ErrUnavailable) {
		return bytes.Clone(original), nil
	}
	if e != nil {
		return nil, e
	}
	if s.config.Validator.Validate("#/$defs/PresentationPlan", original) != nil {
		return nil, ErrInvalid
	}
	var p portraitPlan
	if json.Unmarshal(original, &p) != nil {
		return nil, ErrInvalid
	}
	a, e := portraitRoster(p.Audience)
	if e != nil || a.Scope.TenantID != v.TenantID || a.Scope.InstanceID != v.InstanceID || a.Scope.BranchID != v.BranchID {
		return nil, ErrInvalid
	}
	e = r.WithinPortraitCapture(ctx, func(tx context.Context) error {
		selections, e := r.PortraitSelections(tx, v, a.Actors)
		if e != nil {
			return e
		}
		if len(selections) == 0 {
			return nil
		}
		if len(selections) > 8 {
			return ErrInvalid
		}
		var parentManifest struct {
			Sources []json.RawMessage `json:"sources"`
		}
		if json.Unmarshal(p.SourceManifest, &parentManifest) != nil {
			return ErrInvalid
		}
		uniqueBindings := map[string]bool{}
		for _, selection := range selections {
			uniqueBindings[selection.BindingID] = true
		}
		if e = r.PortraitCaptureCapacity(tx, v, len(uniqueBindings), len(parentManifest.Sources)); e != nil {
			return e
		}
		body := domain.PortraitPresentation{SchemaVersion: "1", Kind: "portrait_performance", RunID: p.RunID, TurnID: p.TurnID, PlanID: p.PlanID, WorldRevision: p.WorldRevision, ContentVersion: p.ContentVersion, Audience: bytes.Clone(p.Audience), SourceManifest: bytes.Clone(p.SourceManifest), Actors: []domain.PortraitActor{}}
		allowed := map[string]bool{}
		for _, id := range a.Actors {
			allowed[id] = true
		}
		actors := map[string]int{}
		bindings := map[string]Reference{}
		for _, selected := range selections {
			if !allowed[selected.CharacterID] || !typed(selected.BindingID, "assetbinding") {
				return ErrInvalid
			}
			index, ok := actors[selected.CharacterID]
			if !ok {
				if len(body.Actors) >= 4 {
					return ErrInvalid
				}
				index = len(body.Actors)
				actors[selected.CharacterID] = index
				body.Actors = append(body.Actors, domain.PortraitActor{CharacterID: selected.CharacterID, Outfits: []domain.PortraitOutfit{}})
			}
			if len(body.Actors[index].Outfits) >= 2 {
				return ErrInvalid
			}
			ref, known := bindings[selected.BindingID]
			if !known {
				var authored bool
				ref, authored, e = s.bindAuthoringPresentationUse(tx, v, p.Plan, CueBinding{BindingID: selected.BindingID, Kind: "portrait"}, selected.Reference)
				if e != nil {
					return e
				}
				if !authored {
					return ErrInvalid
				}
				bindings[selected.BindingID] = ref
			}
			for _, prior := range body.Actors[index].Outfits {
				if prior.OutfitID == selected.BindingID {
					return ErrInvalid
				}
			}
			body.Actors[index].Outfits = append(body.Actors[index].Outfits, domain.PortraitOutfit{OutfitID: selected.BindingID, Resources: []Reference{ref}})
		}
		body.PresentationVersion, e = portraitVersion(body)
		if e != nil {
			return e
		}
		if s.config.Validator.Validate("#/$defs/PortraitPresentationV1", mustAuthoringJSON(body)) != nil {
			return ErrInvalid
		}
		return r.RegisterPortraitPresentation(tx, v, body)
	})
	if errors.Is(e, ErrRevoked) || errors.Is(e, ErrUnavailable) {
		return bytes.Clone(original), nil
	}
	if e != nil {
		return nil, e
	}
	return bytes.Clone(original), nil
}

func (s *Service) originalPortraitPlan(ctx context.Context, sub identity.Subject, q PortraitQuery) (portraitPlan, Scope, time.Time, error) {
	var p portraitPlan
	if _, e := s.portraitRepository(); e != nil {
		return p, Scope{}, time.Time{}, e
	}
	if s.config.Validator.Validate("#/$defs/PortraitReadQueryV1", mustAuthoringJSON(q)) != nil {
		return p, Scope{}, time.Time{}, ErrInvalid
	}
	original, e := s.config.PortraitPresentation.AuthorizePresentation(ctx, sub, LeaseRequest{RunID: q.RunID, PlanID: q.PlanID, ClientCapabilities: q.ClientCapabilities})
	if e != nil {
		return p, Scope{}, time.Time{}, ErrRevoked
	}
	if s.config.Validator.Validate("#/$defs/PresentationPlan", original.JSON) != nil || json.Unmarshal(original.JSON, &p) != nil || p.RunID != q.RunID || p.PlanID != q.PlanID || !original.ExpiresAt.After(s.config.Now()) {
		return p, Scope{}, time.Time{}, ErrRevoked
	}
	a, e := portraitRoster(p.Audience)
	if e != nil || a.Scope.TenantID != sub.TenantID {
		return p, Scope{}, time.Time{}, ErrRevoked
	}
	v := scope(sub)
	v.InstanceID, v.BranchID = a.Scope.InstanceID, a.Scope.BranchID
	return p, v, original.ExpiresAt, nil
}
func (s *Service) loadPortrait(ctx context.Context, sub identity.Subject, q PortraitQuery) (portraitPlan, Scope, domain.PortraitPresentation, time.Time, error) {
	p, v, until, e := s.originalPortraitPlan(ctx, sub, q)
	if e != nil {
		return p, v, domain.PortraitPresentation{}, until, e
	}
	r, _ := s.portraitRepository()
	var b domain.PortraitPresentation
	e = s.transactAs(ctx, v, sub, "PLAYER", func(tx context.Context) error {
		roleUntil, e := s.authorize(tx, sub, "PLAYER")
		if e != nil {
			return e
		}
		until = earlier(until, roleUntil)
		if e = s.checkManifest(tx, v, p.SourceManifest); e != nil {
			return e
		}
		b, e = r.ReadPortraitPresentation(tx, v, p.RunID, p.PlanID)
		return e
	})
	if e != nil {
		return p, v, b, until, e
	}
	fp, e := portraitVersion(b)
	if e != nil || fp != b.PresentationVersion || b.RunID != p.RunID || b.TurnID != p.TurnID || b.PlanID != p.PlanID || b.WorldRevision != p.WorldRevision || b.ContentVersion != p.ContentVersion || !equal(b.Audience, p.Audience) || !equal(b.SourceManifest, p.SourceManifest) || s.config.Validator.Validate("#/$defs/PortraitPresentationV1", mustAuthoringJSON(b)) != nil {
		return p, v, b, until, ErrRevoked
	}
	a, _ := portraitRoster(p.Audience)
	roster := map[string]bool{}
	for _, id := range a.Actors {
		roster[id] = true
	}
	seen := map[string]bool{}
	for _, actor := range b.Actors {
		if !roster[actor.CharacterID] || seen[actor.CharacterID] {
			return p, v, b, until, ErrRevoked
		}
		seen[actor.CharacterID] = true
	}
	return p, v, b, until, nil
}

// A complete actor outfit set is one atomic currentness admission; unavailable
// actors do not clear another actor, the background, voice or independent text.
func (s *Service) currentPortraitActor(ctx context.Context, sub identity.Subject, v Scope, p portraitPlan, actor domain.PortraitActor, caps domain.PortraitCapabilities) (time.Time, map[string]domain.ReadAuthorization, error) {
	runtime, ok := s.config.Repository.(ports.AuthoringRuntimeRepository)
	if !ok {
		return time.Time{}, nil, ErrUnavailable
	}
	r, _ := s.portraitRepository()
	a, _ := portraitRoster(p.Audience)
	until := s.config.Now().UTC().Add(domain.MaxLease)
	grants := map[string]domain.ReadAuthorization{}
	outfits := append([]domain.PortraitOutfit(nil), actor.Outfits...)
	sort.Slice(outfits, func(i, j int) bool { return outfits[i].OutfitID < outfits[j].OutfitID })
	e := s.transactAs(ctx, v, sub, "PLAYER", func(tx context.Context) error {
		roleUntil, e := s.authorize(tx, sub, "PLAYER")
		if e != nil {
			return e
		}
		until = earlier(until, roleUntil)
		for _, outfit := range outfits {
			if len(outfit.Resources) != 1 {
				return ErrRevoked
			}
			ref := outfit.Resources[0]
			if e = s.config.Repository.LockReadAuthority(tx, v, ref); e != nil {
				return e
			}
			if e = s.checkManifest(tx, v, p.SourceManifest); e != nil {
				return e
			}
			if e = s.checkManifest(tx, v, ref.SourceManifest); e != nil {
				return e
			}
			exact, e := runtime.AuthoringPlanManifest(tx, v, p.Plan, ref)
			if e != nil {
				return e
			}
			if !exact {
				return ErrRevoked
			}
			grant, e := s.config.Repository.Authorize(tx, v, ref)
			if e != nil {
				return e
			}
			if (grant.Version.MIME != "image/png" && grant.Version.MIME != "image/jpeg") || grant.Version.MediaType != "IMAGE" || grant.Version.Bytes < 1 || grant.Version.Bytes > domain.PortraitMaxSourceBytes || grant.Version.Bytes > caps.MaxAssetBytes {
				return ErrRevoked
			}
			deadline, e := r.PortraitSourceDeadline(tx, v, ref.SourceManifest, a.Actors)
			if e != nil {
				return e
			}
			until = earlier(earlier(until, grant.ValidUntil), deadline)
			grants[outfit.OutfitID] = grant
		}
		if !until.After(s.config.Now()) {
			return ErrRevoked
		}
		return nil
	})
	return until, grants, e
}
func (s *Service) ReadPortraitPerformance(ctx context.Context, sub identity.Subject, q PortraitQuery) (PortraitRead, error) {
	p, v, body, until, e := s.loadPortrait(ctx, sub, q)
	if errors.Is(e, ErrUnavailable) {
		return PortraitRead{SchemaVersion: "1", Kind: "unavailable"}, nil
	}
	if e != nil {
		return PortraitRead{}, e
	}
	now := s.config.Now().UTC()
	until = earlier(until, now.Add(domain.MaxLease))
	views := []domain.PortraitActorView{}
	for i, actor := range body.Actors {
		view := domain.PortraitActorView{CharacterID: actor.CharacterID, Availability: "unavailable"}
		if uint64(i) < q.PortraitCapabilities.MaxActorCount {
			deadline, _, e := s.currentPortraitActor(ctx, sub, v, p, actor, q.PortraitCapabilities)
			if e == nil {
				view.Availability = "ready"
				view.Outfits = actor.Outfits
				until = earlier(until, deadline)
			} else if !errors.Is(e, ErrRevoked) && !errors.Is(e, ErrUnavailable) {
				return PortraitRead{}, e
			}
		}
		views = append(views, view)
	}
	renderer := "static_portrait_v1"
	wantsUnavailableCubism := false
	for _, requested := range q.PortraitCapabilities.Renderers {
		if requested == "live2d_cubism_v1" {
			wantsUnavailableCubism = true
		}
	}
	if !q.PortraitCapabilities.ReducedMotion && !wantsUnavailableCubism {
		for _, r := range q.PortraitCapabilities.Renderers {
			if r == "bounded_2d_v1" {
				renderer = r
			}
		}
	}
	if !until.After(s.config.Now()) || until.Sub(now).Milliseconds() < 1 {
		return PortraitRead{}, ErrRevoked
	}
	return PortraitRead{SchemaVersion: "1", Kind: "ready", RunID: p.RunID, PlanID: p.PlanID, OriginalPresentationVersion: body.PresentationVersion, Actors: views, Renderer: renderer, IssuedAt: &now, ExpiresAt: &until, MaxAgeMs: until.Sub(now).Milliseconds()}, nil
}
