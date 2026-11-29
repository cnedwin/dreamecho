package facade

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

type AuthoringRights = domain.AuthoringRights
type AuthoringMetadata = domain.AuthoringMetadata
type AuthoringUpload = domain.AuthoringUpload
type AuthoringAsset = domain.AuthoringAsset
type AuthoringReceipt = domain.AuthoringReceipt
type AuthoringQuery = domain.AuthoringQuery
type AuthoringPage = domain.AuthoringPage
type AuthoringTarget = domain.AuthoringTarget
type AuthoringBinding = domain.AuthoringBinding
type AuthoringShare = domain.AuthoringShare
type AuthoringReviewTicket = domain.AuthoringReviewTicket
type AuthoringReview = domain.AuthoringReview
type AuthoringReviewRecord = domain.AuthoringReviewRecord
type AuthoringPreview = domain.AuthoringPreview

func (s *Service) authoringRepository() (ports.AuthoringRepository, error) {
	if e := s.ready(); e != nil {
		return nil, e
	}
	if !s.config.AuthoringEnabled || s.config.AuthoringTargets == nil {
		return nil, ErrUnavailable
	}
	r, ok := s.config.Repository.(ports.AuthoringRepository)
	if !ok {
		return nil, ErrUnavailable
	}
	return r, nil
}
func authoringAsset(v domain.AuthoringVersion) (AuthoringAsset, error) {
	var m AuthoringMetadata
	if len(v.MetadataJSON) == 0 || json.Unmarshal(v.MetadataJSON, &m) != nil {
		return AuthoringAsset{}, ErrRevoked
	}
	return AuthoringAsset{SchemaVersion: "2", Kind: "author_upload", AssetID: v.AssetID, AssetVersion: v.Version, OriginID: v.OriginID, OriginHash: v.OriginHash, ContentHash: v.Object.ContentHash, ContentType: v.ContentType, TotalBytes: v.Object.Bytes, LicenseVersion: v.LicenseVersion, ReviewState: v.ReviewState, Metadata: m, CreatedAt: v.CreatedAt}, nil
}
func AuthoringUploadFingerprint(c AuthoringUpload) (string, error) {
	if len(c.OriginalJSON) > 0 {
		return canonical(map[string]any{"kind": "dreamecho.asset.authoring.upload.v2", "request": c.OriginalJSON})
	}
	return canonical(map[string]any{"kind": "dreamecho.asset.authoring.upload.v2", "request": c})
}
func (s *Service) InspectAuthoringUpload(ctx context.Context, sub identity.Subject, id, key, fp string) (AuthoringReceipt, error) {
	r, e := s.authoringRepository()
	if e != nil {
		return AuthoringReceipt{}, e
	}
	if !typed(id, "operation") || !hashPattern.MatchString(fp) || len(key) < 16 || len(key) > 128 {
		return AuthoringReceipt{}, ErrInvalid
	}
	var out AuthoringReceipt
	e = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		var e error
		out, e = r.InspectAuthoringUpload(tx, owner(sub), id, key, fp)
		return e
	})
	return out, e
}

// UploadAuthoring owns an account-scoped Asset origin. No World source, fake
// run, empty manifest or operator impersonation is accepted as a rights proof.
func (s *Service) UploadAuthoring(ctx context.Context, sub identity.Subject, c AuthoringUpload, body io.Reader) (AuthoringReceipt, error) {
	r, e := s.authoringRepository()
	if e != nil {
		return AuthoringReceipt{}, e
	}
	if domain.ValidateAuthoringUpload(c, s.config.Now().UTC(), validSourceDeclarationURL) != nil || body == nil {
		return AuthoringReceipt{}, ErrInvalid
	}
	fp, e := AuthoringUploadFingerprint(c)
	if e != nil {
		return AuthoringReceipt{}, e
	}
	var receipt AuthoringReceipt
	replayed := false
	e = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		old, e := r.InspectAuthoringUpload(tx, owner(sub), c.CommandID, c.IdempotencyKey, fp)
		if e == nil {
			receipt = old
			replayed = true
			return nil
		}
		if !errors.Is(e, ErrUnavailable) {
			return e
		}
		return nil
	})
	if e != nil || replayed {
		return receipt, e
	}
	reader := io.LimitReader(body, domain.MaxAssetBytes+1)
	probe := 512
	if strings.HasPrefix(c.ContentType, "image/") {
		probe = domain.MaxImageProbeBytes
	}
	head := make([]byte, probe)
	n, e := io.ReadFull(reader, head)
	if e != nil && !errors.Is(e, io.EOF) && !errors.Is(e, io.ErrUnexpectedEOF) {
		return receipt, e
	}
	head = head[:n]
	if !domain.MatchesMediaType(c.ContentType, head) {
		return receipt, ErrInvalid
	}
	if e = domain.ValidateImageDecodeBudget(c.ContentType, head); e != nil {
		return receipt, e
	}
	object, e := s.config.Objects.Put(ctx, io.MultiReader(bytes.NewReader(head), reader), domain.MaxAssetBytes)
	if e != nil {
		return receipt, e
	}
	if object.ContentHash != c.ContentHash || object.Bytes != c.TotalBytes {
		_ = s.config.Objects.Erase(ctx, object.ObjectVersionID)
		return receipt, ErrInvalid
	}
	metadata, _ := json.Marshal(c.Metadata)
	licenseVersion, _ := canonical(map[string]any{"kind": "dreamecho.asset.authoring.rights.v2", "contentHash": object.ContentHash, "rights": c.Metadata.Rights})
	originID := "de_assetorigin_" + strings.TrimPrefix(c.CommandID, "de_operation_")
	originHash, _ := canonical(map[string]any{"kind": "dreamecho.asset.authoring.origin.v2", "owner": owner(sub), "originId": originID, "requestFingerprint": fp, "object": object, "licenseVersion": licenseVersion})
	v := domain.AuthoringVersion{Owner: owner(sub), AssetID: c.AssetID, OriginID: originID, OriginHash: originHash, LicenseID: "de_license_" + strings.TrimPrefix(c.CommandID, "de_operation_"), LicenseVersion: licenseVersion, ContentType: c.ContentType, MediaType: mediaType(c.ContentType), Object: object, MetadataJSON: metadata, CreatedAt: s.config.Now().UTC().Truncate(time.Microsecond), ValidUntil: c.Metadata.Rights.ValidUntil, Lifecycle: "ACTIVE", ReviewState: "unreviewed"}
	receipt = AuthoringReceipt{SchemaVersion: "2", CommandID: c.CommandID, IdempotencyKey: c.IdempotencyKey, Fingerprint: fp, CreatedAt: v.CreatedAt}
	replayed = false
	e = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		old, e := r.InspectAuthoringUpload(tx, owner(sub), c.CommandID, c.IdempotencyKey, fp)
		if e == nil {
			receipt = old
			replayed = true
			return nil
		}
		if !errors.Is(e, ErrUnavailable) {
			return e
		}
		receipt, e = r.RegisterAuthoringUpload(tx, c, v, receipt)
		return e
	})
	if !errors.Is(e, ErrUnknown) && (e != nil || replayed) {
		_ = s.config.Objects.Erase(ctx, object.ObjectVersionID)
	}
	return receipt, e
}
func (s *Service) ListAuthoringAssets(ctx context.Context, sub identity.Subject, q AuthoringQuery) (AuthoringPage, error) {
	r, e := s.authoringRepository()
	if e != nil {
		return AuthoringPage{}, e
	}
	if q.Limit < 1 || q.Limit > 32 || len(q.Search) > 128 || (q.AfterAssetID != "" && !typed(q.AfterAssetID, "asset")) {
		return AuthoringPage{}, ErrInvalid
	}
	var out AuthoringPage
	e = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		var e error
		out, e = r.ListAuthoringAssets(tx, owner(sub), q)
		return e
	})
	return out, e
}
func (s *Service) BindAuthoringAsset(ctx context.Context, sub identity.Subject, b AuthoringBinding) error {
	r, e := s.authoringRepository()
	if e != nil {
		return e
	}
	if b.SchemaVersion != "2" || !typed(b.BindingID, "assetbinding") || !typed(b.AssetID, "asset") || b.AssetVersion < 1 || b.AssetVersion > 9007199254740991 || !hashPattern.MatchString(b.OriginHash) || domain.ValidateAuthoringTarget(b.Target) != nil {
		return ErrInvalid
	}
	if b.Target.Kind == "character" {
		if b.Slot != "portrait" && b.Slot != "motion" && b.Slot != "voice_sample" {
			return ErrInvalid
		}
		if b.Cue != nil {
			return ErrInvalid
		}
	} else {
		if b.Slot != "background" && b.Slot != "music" && b.Slot != "effect" && b.Slot != "ambient" && b.Slot != "voice" {
			return ErrInvalid
		}
		if b.Cue != nil && (b.Cue.AssetID != b.AssetID || b.Cue.AssetVersion != b.AssetVersion || b.Cue.SceneID != b.Target.SceneID) {
			return ErrInvalid
		}
	}
	return s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		if e := s.config.AuthoringTargets(tx, sub, b.Target); e != nil {
			return e
		}
		return r.BindAuthoringAsset(tx, owner(sub), b)
	})
}
func (s *Service) ShareAuthoringAsset(ctx context.Context, sub identity.Subject, q AuthoringShare) error {
	r, e := s.authoringRepository()
	if e != nil {
		return e
	}
	if !typed(q.BindingID, "assetbinding") || !typed(q.GrantID, "playtestgrant") || !q.ExpiresAt.After(s.config.Now()) {
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		return r.ShareAuthoringAsset(tx, owner(sub), q)
	})
}
func (s *Service) SubmitAuthoringReview(ctx context.Context, sub identity.Subject, t AuthoringReviewTicket) error {
	r, e := s.authoringRepository()
	if e != nil {
		return e
	}
	if !s.config.AuthoringReviewEnabled {
		return ErrUnavailable
	}
	if t.SchemaVersion != "2" || !typed(t.TicketID, "reviewticket") || !typed(t.AssetID, "asset") || t.AssetVersion < 1 || !hashPattern.MatchString(t.OriginHash) || !hashPattern.MatchString(t.LicenseVersion) || !typed(t.ReviewerPrincipalID, "principal") || !t.Consent {
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		return r.SubmitAuthoringReview(tx, owner(sub), t, sub.SessionEpoch, sub.AuthorizationVersion)
	})
}
func (s *Service) ReadAuthoringReview(ctx context.Context, sub identity.Subject, id string) (AuthoringReviewRecord, error) {
	r, e := s.authoringRepository()
	if e != nil {
		return AuthoringReviewRecord{}, e
	}
	if !s.config.AuthoringReviewEnabled || !typed(id, "reviewticket") {
		return AuthoringReviewRecord{}, ErrUnavailable
	}
	var out AuthoringReviewRecord
	e = s.transactAs(ctx, scope(sub), sub, "OPERATOR", func(tx context.Context) error {
		until, e := s.authorize(tx, sub, "OPERATOR")
		if e != nil {
			return e
		}
		out, e = r.ReadAuthoringReview(tx, owner(sub), id)
		if e != nil {
			return e
		}
		out.Lease.ExpiresAt = earlier(out.Lease.ExpiresAt, until)
		out.Lease.MaxAgeMs = out.Lease.ExpiresAt.Sub(out.Lease.IssuedAt).Milliseconds()
		if out.Lease.MaxAgeMs < 1 || out.Lease.MaxAgeMs > 15000 {
			return ErrRevoked
		}
		return nil
	})
	return out, e
}
func (s *Service) DecideAuthoringReview(ctx context.Context, sub identity.Subject, d AuthoringReview) error {
	r, e := s.authoringRepository()
	if e != nil {
		return e
	}
	if !s.config.AuthoringReviewEnabled {
		return ErrUnavailable
	}
	if d.SchemaVersion != "2" || !typed(d.TicketID, "reviewticket") || !typed(d.TargetOwnerPrincipalID, "principal") || (d.Decision != "approve" && d.Decision != "reject" && d.Decision != "revoke") || !hashPattern.MatchString(d.EvidenceHash) || !d.ValidUntil.After(s.config.Now()) {
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "OPERATOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "OPERATOR"); e != nil {
			return e
		}
		return r.DecideAuthoringReview(tx, owner(sub), d, sub.SessionEpoch, sub.AuthorizationVersion)
	})
}

func (s *Service) readAuthoringPreview(ctx context.Context, sub identity.Subject, id string, n uint64) (domain.AuthoringVersion, time.Time, error) {
	r, e := s.authoringRepository()
	if e != nil {
		return domain.AuthoringVersion{}, time.Time{}, e
	}
	if !typed(id, "asset") || n < 1 || n > 9007199254740991 {
		return domain.AuthoringVersion{}, time.Time{}, ErrInvalid
	}
	var v domain.AuthoringVersion
	var expiry time.Time
	e = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		var e error
		expiry, e = s.authorize(tx, sub, "AUTHOR")
		if e != nil {
			return e
		}
		v, e = r.ReadAuthoringAsset(tx, owner(sub), id, n)
		return e
	})
	return v, earlier(expiry, v.ValidUntil), e
}
func (s *Service) IssueAuthoringPreview(ctx context.Context, sub identity.Subject, id string, n uint64) (AuthoringPreview, error) {
	v, until, e := s.readAuthoringPreview(ctx, sub, id, n)
	if e != nil {
		return AuthoringPreview{}, e
	}
	now := s.config.Now().UTC()
	until = earlier(until, now.Add(domain.MaxLease))
	if !until.After(now) {
		return AuthoringPreview{}, ErrRevoked
	}
	b := domain.AuthoringPreviewBinding{Version: 2, Kind: "authoring_preview", OwnerHash: ownerHash(sub), AssetID: id, AssetVersion: n, OriginHash: v.OriginHash, Epoch: v.Epoch, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, IssuedAt: now, ExpiresAt: until}
	raw, _ := json.Marshal(b)
	mac := hmac.New(sha256.New, s.config.LeaseKey)
	_, _ = mac.Write(raw)
	token := base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return AuthoringPreview{SchemaVersion: "2", Kind: "ready", AssetID: id, AssetVersion: n, ContentHash: v.Object.ContentHash, ContentType: v.ContentType, TotalBytes: v.Object.Bytes, Lease: token, ExpiresAt: until, MaxAgeMs: until.Sub(now).Milliseconds(), MaxRangeBytes: domain.MaxRangeBytes}, nil
}
func (s *Service) ReadAuthoringPreview(ctx context.Context, sub identity.Subject, id string, n uint64, token, byteRange string, head bool) (ReadResult, error) {
	if _, e := s.authoringRepository(); e != nil {
		return ReadResult{}, e
	}
	var b domain.AuthoringPreviewBinding
	if len(token) > 32768 {
		return ReadResult{}, ErrRevoked
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return ReadResult{}, ErrRevoked
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if e != nil {
		return ReadResult{}, ErrRevoked
	}
	sig, e := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if e != nil {
		return ReadResult{}, ErrRevoked
	}
	mac := hmac.New(sha256.New, s.config.LeaseKey)
	_, _ = mac.Write(raw)
	now := s.config.Now().UTC()
	if !hmac.Equal(sig, mac.Sum(nil)) || json.Unmarshal(raw, &b) != nil || b.Version != 2 || b.Kind != "authoring_preview" || b.OwnerHash != ownerHash(sub) || b.AssetID != id || b.AssetVersion != n || b.SessionEpoch != sub.SessionEpoch || b.AuthorizationVersion != sub.AuthorizationVersion || !b.ExpiresAt.After(now) || b.IssuedAt.After(now) || b.ExpiresAt.Sub(b.IssuedAt) > domain.MaxLease {
		return ReadResult{}, ErrRevoked
	}
	v, until, e := s.readAuthoringPreview(ctx, sub, id, n)
	if e != nil || v.Epoch != b.Epoch || v.OriginHash != b.OriginHash {
		return ReadResult{}, ErrRevoked
	}
	start, end, e := ByteRange(byteRange, v.Object.Bytes)
	if e != nil {
		return ReadResult{Total: v.Object.Bytes}, e
	}
	out := ReadResult{MIME: v.ContentType, ContentHash: v.Object.ContentHash, Start: start, End: end, Total: v.Object.Bytes, ExpiresAt: earlier(until, b.ExpiresAt)}
	if !head {
		first, last := start/domain.ChunkBytes, end/domain.ChunkBytes
		lo, hi := first*domain.ChunkBytes, (last+1)*domain.ChunkBytes
		if hi > v.Object.Bytes {
			hi = v.Object.Bytes
		}
		bytesRead, e := s.config.Objects.ReadRange(ctx, v.Object.ObjectVersionID, lo, hi-lo)
		if e != nil || int64(len(bytesRead)) != hi-lo {
			return ReadResult{}, ErrUnavailable
		}
		for k := first; k <= last; k++ {
			a, z := (k-first)*domain.ChunkBytes, (k-first+1)*domain.ChunkBytes
			if z > int64(len(bytesRead)) {
				z = int64(len(bytesRead))
			}
			if k >= int64(len(v.Object.ChunkHashes)) || digest(bytesRead[a:z]) != v.Object.ChunkHashes[k] {
				return ReadResult{}, ErrUnavailable
			}
		}
		out.Bytes = bytes.Clone(bytesRead[start-lo : end-lo+1])
	}
	after, deadline, e := s.readAuthoringPreview(ctx, sub, id, n)
	if e != nil || after.Epoch != b.Epoch || after.OriginHash != b.OriginHash {
		return ReadResult{}, ErrRevoked
	}
	out.ExpiresAt = earlier(out.ExpiresAt, deadline)
	if !out.ExpiresAt.After(s.config.Now()) {
		return ReadResult{}, ErrRevoked
	}
	return out, nil
}

func validSourceDeclarationURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= 2048 && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil
}
