package facade

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

func (s *Service) openPortraitAsset(ctx context.Context, sub identity.Subject, q PortraitLeaseRequest) (domain.Reference, domain.ReadAuthorization, time.Time, error) {
	if !typed(q.CharacterID, "character") || !typed(q.OutfitID, "assetbinding") || !hashPattern.MatchString(q.PresentationVersion) {
		return Reference{}, domain.ReadAuthorization{}, time.Time{}, ErrInvalid
	}
	p, v, body, until, e := s.loadPortrait(ctx, sub, q.PortraitQuery)
	if e != nil {
		return Reference{}, domain.ReadAuthorization{}, until, e
	}
	if body.PresentationVersion != q.PresentationVersion {
		return Reference{}, domain.ReadAuthorization{}, until, ErrRevoked
	}
	for i, actor := range body.Actors {
		if actor.CharacterID != q.CharacterID {
			continue
		}
		if uint64(i) >= q.PortraitCapabilities.MaxActorCount {
			return Reference{}, domain.ReadAuthorization{}, until, ErrRevoked
		}
		deadline, grants, e := s.currentPortraitActor(ctx, sub, v, p, actor, q.PortraitCapabilities)
		if e != nil {
			return Reference{}, domain.ReadAuthorization{}, until, e
		}
		for _, outfit := range actor.Outfits {
			if outfit.OutfitID == q.OutfitID && len(outfit.Resources) == 1 {
				grant, ok := grants[q.OutfitID]
				if !ok {
					return Reference{}, domain.ReadAuthorization{}, until, ErrRevoked
				}
				return outfit.Resources[0], grant, earlier(until, deadline), nil
			}
		}
	}
	return Reference{}, domain.ReadAuthorization{}, until, ErrUnavailable
}
func (s *Service) IssuePortraitLease(ctx context.Context, sub identity.Subject, q PortraitLeaseRequest) (domain.PortraitReadLease, error) {
	if _, e := s.portraitRepository(); e != nil {
		return domain.PortraitReadLease{}, e
	}
	if s.config.Validator.Validate("#/$defs/PortraitLeaseRequestV1", mustAuthoringJSON(q)) != nil {
		return domain.PortraitReadLease{}, ErrInvalid
	}
	ref, a, until, e := s.openPortraitAsset(ctx, sub, q)
	if e != nil {
		return domain.PortraitReadLease{}, e
	}
	now := s.config.Now().UTC()
	until = earlier(earlier(until, a.ValidUntil), now.Add(domain.MaxLease))
	if !until.After(now) || until.Sub(now).Milliseconds() < 1 {
		return domain.PortraitReadLease{}, ErrRevoked
	}
	fp, e := canonical(ref)
	if e != nil {
		return domain.PortraitReadLease{}, e
	}
	b := domain.PortraitLeaseBinding{Version: 3, Kind: "portrait_performance_v1", OwnerHash: ownerHash(sub), Scope: a.Version.Scope, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, Request: q, ReferenceHash: fp, Epoch: a.Version.GovernanceEpoch, IssuedAt: now, ExpiresAt: until}
	raw, e := json.Marshal(b)
	if e != nil {
		return domain.PortraitReadLease{}, e
	}
	mac := hmac.New(sha256.New, s.config.LeaseKey)
	_, _ = mac.Write(raw)
	token := base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return domain.PortraitReadLease{ReadLease: ReadLease{Kind: "ready", RunID: q.RunID, PlanID: q.PlanID, AssetID: ref.AssetID, AssetVersion: ref.AssetVersion, ContentHash: ref.ContentHash, MIME: a.Version.MIME, Bytes: a.Version.Bytes, MaxRangeBytes: domain.MaxRangeBytes, Lease: token, ExpiresAt: until, MaxAgeMs: until.Sub(now).Milliseconds()}, CharacterID: q.CharacterID, OutfitID: q.OutfitID, OriginalPresentationVersion: q.PresentationVersion}, nil
}
func (s *Service) unsealPortrait(token string) (domain.PortraitLeaseBinding, error) {
	var b domain.PortraitLeaseBinding
	if len(token) < 64 || len(token) > 32768 {
		return b, ErrRevoked
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return b, ErrRevoked
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if e != nil {
		return b, ErrRevoked
	}
	sig, e := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if e != nil {
		return b, ErrRevoked
	}
	mac := hmac.New(sha256.New, s.config.LeaseKey)
	_, _ = mac.Write(raw)
	if !hmac.Equal(sig, mac.Sum(nil)) || json.Unmarshal(raw, &b) != nil {
		return b, ErrRevoked
	}
	now := s.config.Now().UTC()
	if b.Version != 3 || b.Kind != "portrait_performance_v1" || b.IssuedAt.After(now) || !b.ExpiresAt.After(now) || b.ExpiresAt.Sub(b.IssuedAt) > domain.MaxLease || !b.ExpiresAt.After(b.IssuedAt) {
		return b, ErrRevoked
	}
	return b, nil
}

// Bytes always come from the same original sidecar outfit. Storage I/O occurs
// between independent complete currentness checks, outside every database UOW.
func (s *Service) ReadPortraitBytes(ctx context.Context, sub identity.Subject, id string, version uint64, token, rang string, head bool) (ReadResult, error) {
	if _, e := s.portraitRepository(); e != nil {
		return ReadResult{}, e
	}
	b, e := s.unsealPortrait(token)
	if e != nil {
		return ReadResult{}, e
	}
	if b.OwnerHash != ownerHash(sub) || b.SessionEpoch != sub.SessionEpoch || b.AuthorizationVersion != sub.AuthorizationVersion {
		return ReadResult{}, ErrRevoked
	}
	ref, a, until, e := s.openPortraitAsset(ctx, sub, b.Request)
	if e != nil {
		return ReadResult{}, e
	}
	fp, _ := canonical(ref)
	if ref.AssetID != id || ref.AssetVersion != version || fp != b.ReferenceHash || a.Version.Scope != b.Scope || a.Version.GovernanceEpoch != b.Epoch {
		return ReadResult{}, ErrRevoked
	}
	start, end, e := ByteRange(rang, a.Version.Bytes)
	if e != nil {
		return ReadResult{Total: a.Version.Bytes}, e
	}
	out := ReadResult{MIME: a.Version.MIME, ContentHash: ref.ContentHash, Start: start, End: end, Total: a.Version.Bytes, ExpiresAt: earlier(until, b.ExpiresAt)}
	if !head {
		first, last := start/domain.ChunkBytes, end/domain.ChunkBytes
		aligned, limit := first*domain.ChunkBytes, (last+1)*domain.ChunkBytes
		if limit > a.Version.Bytes {
			limit = a.Version.Bytes
		}
		raw, e := s.config.Objects.ReadRange(ctx, ref.ObjectVersionID, aligned, limit-aligned)
		if e != nil {
			return ReadResult{}, ErrUnavailable
		}
		defer func() {
			for i := range raw {
				raw[i] = 0
			}
		}()
		if int64(len(raw)) != limit-aligned {
			return ReadResult{}, ErrUnavailable
		}
		for i := first; i <= last; i++ {
			lo, hi := (i-first)*domain.ChunkBytes, (i-first+1)*domain.ChunkBytes
			if hi > int64(len(raw)) {
				hi = int64(len(raw))
			}
			if i >= int64(len(a.Version.ChunkHashes)) || digest(raw[lo:hi]) != a.Version.ChunkHashes[i] {
				return ReadResult{}, ErrUnavailable
			}
		}
		out.Bytes = bytes.Clone(raw[start-aligned : end-aligned+1])
	}
	afterRef, after, deadline, e := s.openPortraitAsset(ctx, sub, b.Request)
	afterHash, _ := canonical(afterRef)
	if e != nil || afterHash != b.ReferenceHash || after.Version.GovernanceEpoch != b.Epoch {
		for i := range out.Bytes {
			out.Bytes[i] = 0
		}
		return ReadResult{}, ErrRevoked
	}
	out.ExpiresAt = earlier(earlier(out.ExpiresAt, deadline), after.ValidUntil)
	if !out.ExpiresAt.After(s.config.Now()) {
		for i := range out.Bytes {
			out.Bytes[i] = 0
		}
		return ReadResult{}, ErrRevoked
	}
	return out, nil
}
