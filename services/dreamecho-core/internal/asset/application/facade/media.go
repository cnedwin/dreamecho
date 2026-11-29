// Package facade is the cross-module authority for real governed media bytes.
package facade

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	identity "dreamecho.local/core/internal/identity/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type Scope = domain.Scope
type Reference = domain.Reference
type License = domain.License
type ImportCommand = domain.ImportCommand
type ImportReceipt = domain.ImportReceipt
type LifecycleReceipt = domain.LifecycleReceipt
type LeaseRequest = domain.LeaseRequest
type ReadLease = domain.ReadLease
type ReadResult = domain.ReadResult
type PlaytestShare = domain.PlaytestShare

var ErrInvalid = domain.ErrInvalid
var ErrUnavailable = domain.ErrUnavailable
var ErrConflict = domain.ErrConflict
var ErrRevoked = domain.ErrRevoked
var ErrRange = domain.ErrRange
var ErrUnknown = domain.ErrUnknown
var ErrDecodeBudget = domain.ErrDecodeBudget
var ErrProbeRequired = domain.ErrProbeRequired

type AuthorizedPlan struct {
	JSON      []byte
	ExpiresAt time.Time
}
type PresentationAuthority interface {
	// Re-read the same original committed run and its live content entry. This
	// operation must never purchase, regenerate or accept a new story turn.
	AuthorizePresentation(context.Context, identity.Subject, LeaseRequest) (AuthorizedPlan, error)
}
type Validator interface{ Validate(string, []byte) error }
type Config struct {
	PortraitEnabled bool
	// Original committed text authority, before optional C03 voice projections.
	PortraitPresentation PresentationAuthority
	// Authoring uploads have an independent default-off capability.
	AuthoringEnabled       bool
	AuthoringReviewEnabled bool
	AuthoringTargets       func(context.Context, identity.Subject, AuthoringTarget) error
	Enabled                bool
	UnitOfWork             ports.UnitOfWork
	Repository             ports.Repository
	Objects                ports.ObjectStore
	Identity               *identity.Service
	Memory                 *memory.Service
	Presentation           PresentationAuthority
	Validator              Validator
	// Independent current writer/history proof; database rows cannot certify a
	// restored or stale attachment's own authority to import, revoke or erase.
	Authority func(context.Context, Scope) error
	// A dedicated random >=32-byte server secret; never a provider credential.
	LeaseKey []byte
	Now      func() time.Time
}
type Service struct{ config Config }

func NewService(c Config) (*Service, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Enabled && (c.UnitOfWork == nil || c.Repository == nil || c.Objects == nil || c.Identity == nil || c.Memory == nil || c.Presentation == nil || c.Validator == nil || c.Authority == nil || len(c.LeaseKey) < 32) {
		return nil, ErrInvalid
	}
	if c.AuthoringEnabled && (!c.Enabled || c.AuthoringTargets == nil) {
		return nil, ErrInvalid
	}
	if c.AuthoringReviewEnabled && !c.AuthoringEnabled {
		return nil, ErrInvalid
	}
	if c.PortraitEnabled && (!c.AuthoringEnabled || c.PortraitPresentation==nil) {return nil,ErrInvalid}
	c.LeaseKey = bytes.Clone(c.LeaseKey)
	return &Service{config: c}, nil
}
func (s *Service) ready() error {
	if s == nil || !s.config.Enabled {
		return ErrUnavailable
	}
	return nil
}

var idSuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var hashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func typed(v, k string) bool {
	p := "de_" + k + "_"
	return strings.HasPrefix(v, p) && len(v) == len(p)+26 && idSuffix.MatchString(v[len(p):])
}
func owner(v identity.Subject) domain.Owner {
	return domain.Owner{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region}
}
func scope(v identity.Subject) domain.Scope {
	return domain.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region}
}
func memoryScope(v domain.Scope) memory.Scope {
	return memory.Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}
}
func digest(raw []byte) string { h := sha256.Sum256(raw); return "sha256:" + hex.EncodeToString(h[:]) }
func canonical(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	b, e = jsoncanonicalizer.Transform(b)
	if e != nil {
		return "", e
	}
	return digest(b), nil
}
func equal(a, b any) bool {
	x, e := canonical(a)
	y, f := canonical(b)
	return e == nil && f == nil && x == y
}
func earlier(a, b time.Time) time.Time {
	if b.IsZero() || (!a.IsZero() && a.Before(b)) {
		return a
	}
	return b
}
func (s *Service) transact(ctx context.Context, v domain.Scope, fn func(context.Context) error) error {
	if s.config.Authority == nil {
		return ErrUnavailable
	}
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if e := s.config.Authority(tx, v); e != nil {
			return e
		}
		if e := fn(tx); e != nil {
			return e
		}
		return s.config.Authority(tx, v)
	})
	if k == domain.Unknown {
		return errors.Join(ErrUnknown, e)
	}
	if e != nil {
		return e
	}
	if k != domain.Committed {
		return ErrUnavailable
	}
	return nil
}
func (s *Service) authorize(ctx context.Context, sub identity.Subject, role string) (time.Time, error) {
	return s.config.Identity.AuthorizedUntilInTransaction(ctx, sub, role, s.config.Now().UTC())
}

// ApproveLicense records an operator's real attestation and its exact evidence.
// No network lookup, character locator or client assertion can install a license.
func (s *Service) ApproveLicense(ctx context.Context, sub identity.Subject, l License) error {
	if e := s.ready(); e != nil {
		return e
	}
	if !typed(l.LicenseID, "license") || !hashPattern.MatchString(l.Version) || l.EvidenceHash != digest([]byte(l.Evidence)) || len(l.Evidence) < 1 || len(l.Evidence) > 32768 || !utf8.ValidString(l.Evidence) || strings.TrimSpace(l.Issuer) == "" || len(l.Issuer) > 256 || l.Revoked || !l.ValidUntil.After(s.config.Now()) || l.ValidUntil.Nanosecond()%1000 != 0 || len(l.Purposes) == 0 || len(l.Purposes) > 5 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, p := range l.Purposes {
		if seen[p] || !allowedPurpose(p) {
			return ErrInvalid
		}
		seen[p] = true
	}
	if !seen["playback"] {
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "OPERATOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "OPERATOR"); e != nil {
			return e
		}
		return s.config.Repository.InstallLicense(tx, owner(sub), l)
	})
}
func allowedPurpose(p string) bool {
	return p == "playback" || p == "derive_tts" || p == "derive_image" || p == "derive_video" || p == "voice_clone"
}
func (s *Service) RevokeLicense(ctx context.Context, sub identity.Subject, id, version string) error {
	if e := s.ready(); e != nil {
		return e
	}
	if !typed(id, "license") || !hashPattern.MatchString(version) {
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "OPERATOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "OPERATOR"); e != nil {
			return e
		}
		return s.config.Repository.RevokeLicense(tx, owner(sub), id, version)
	})
}
func mediaType(m string) string {
	switch m {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return "IMAGE"
	case "audio/mpeg", "audio/wav", "audio/ogg", "audio/flac", "audio/mp4":
		return "AUDIO"
	case "video/mp4", "video/webm", "video/ogg":
		return "VIDEO"
	}
	return ""
}
func sniffOK(m string, b []byte) bool {
	return domain.MatchesMediaType(m, b)
}
func (s *Service) checkManifest(ctx context.Context, v domain.Scope, raw json.RawMessage) error {
	if s.config.Validator.Validate("#/$defs/SourceManifest", raw) != nil {
		return ErrInvalid
	}
	var m memory.SourceManifest
	if json.Unmarshal(raw, &m) != nil || len(m.Sources) < 1 || len(m.Sources) > 256 {
		return ErrInvalid
	}
	if _, e := s.config.Memory.LockGovernanceMetadata(ctx, memoryScope(v)); e != nil {
		return ErrRevoked
	}
	for _, ref := range m.Sources {
		current, e := s.config.Memory.ReadSource(ctx, memoryScope(v), ref.SourceID)
		if e != nil || current != ref {
			return ErrRevoked
		}
	}
	return nil
}
func (s *Service) importAuthority(ctx context.Context, sub identity.Subject, c ImportCommand) (memory.ManifestRecord, License, error) {
	if _, e := s.authorize(ctx, sub, "AUTHOR"); e != nil {
		return memory.ManifestRecord{}, License{}, e
	}
	// Import is a new derived artifact: share Memory's lineage/branch mutex so
	// an ancestor insertion cannot cross final certificate admission.
	if _, e := s.config.Memory.LockGovernance(ctx, memoryScope(c.Scope)); e != nil {
		return memory.ManifestRecord{}, License{}, ErrRevoked
	}
	if e := s.checkManifest(ctx, c.Scope, c.SourceManifest); e != nil {
		return memory.ManifestRecord{}, License{}, e
	}
	m, e := s.config.Memory.ReadManifest(ctx, memoryScope(c.Scope), c.ManifestID)
	if e != nil || !equal(m.Manifest, json.RawMessage(c.SourceManifest)) {
		return m, License{}, ErrRevoked
	}
	found := false
	for _, r := range m.Manifest.Sources {
		if r.SourceID == c.SourceID {
			found = true
		}
	}
	if !found {
		return m, License{}, ErrInvalid
	}
	l, e := s.config.Repository.License(ctx, owner(sub), c.LicenseID, c.LicenseVersion, c.Purpose)
	return m, l, e
}

// Import consumes actual licensed bytes. Its two database phases surround object
// I/O, so no object-store call occurs under a Core transaction or source lock.
func (s *Service) Import(ctx context.Context, sub identity.Subject, c ImportCommand, body io.Reader) (ImportReceipt, error) {
	if e := s.ready(); e != nil {
		return ImportReceipt{}, e
	}
	if c.Scope.TenantID != sub.TenantID || c.Scope.PrincipalID != sub.PrincipalID || c.Scope.Region != sub.Region || !typed(c.Scope.InstanceID, "instance") || !typed(c.Scope.BranchID, "branch") || !typed(c.AssetID, "asset") || !typed(c.CommandID, "operation") || !typed(c.ManifestID, "manifest") || !typed(c.SourceID, "source") || !typed(c.LicenseID, "license") || !hashPattern.MatchString(c.LicenseVersion) || mediaType(c.MIME) == "" || !allowedPurpose(c.Purpose) || len(c.SourceManifest) > 262144 || s.config.Validator.Validate("#/$defs/OutputAudience", c.Audience) != nil || body == nil {
		return ImportReceipt{}, ErrInvalid
	}
	// Fingerprint includes the actual uploaded bytes below; this initial key lock
	// protects admission only. Existing exact receipts are inspected after hash.
	var original memory.ManifestRecord
	var license License
	e := s.transactAs(ctx, c.Scope, sub, "AUTHOR", func(tx context.Context) error {
		var e error
		original, license, e = s.importAuthority(tx, sub, c)
		return e
	})
	if e != nil {
		return ImportReceipt{}, e
	}
	reader := io.LimitReader(body, domain.MaxAssetBytes+1)
	probeBytes := 512
	if strings.HasPrefix(c.MIME, "image/") {
		probeBytes = domain.MaxImageProbeBytes
	}
	head := make([]byte, probeBytes)
	n, e := io.ReadFull(reader, head)
	if e != nil && !errors.Is(e, io.EOF) && !errors.Is(e, io.ErrUnexpectedEOF) {
		return ImportReceipt{}, e
	}
	head = head[:n]
	if !sniffOK(c.MIME, head) {
		return ImportReceipt{}, ErrInvalid
	}
	if e = domain.ValidateImageDecodeBudget(c.MIME, head); e != nil {
		return ImportReceipt{}, e
	}
	object, e := s.config.Objects.Put(ctx, io.MultiReader(bytes.NewReader(head), reader), domain.MaxAssetBytes)
	if e != nil {
		return ImportReceipt{}, e
	}
	fp, e := canonical(map[string]any{"kind": "dreamecho.media.import.v1", "command": c, "contentHash": object.ContentHash, "totalBytes": object.Bytes})
	if e != nil {
		_ = s.config.Objects.Erase(ctx, object.ObjectVersionID)
		return ImportReceipt{}, e
	}
	gov, _ := json.Marshal(original.Manifest.GovernanceRevision)
	ref := Reference{AssetID: c.AssetID, AssetVersion: 1, ObjectVersionID: object.ObjectVersionID, ContentHash: object.ContentHash, GovernanceRevision: gov, LicenseVersion: license.Version, Audience: bytes.Clone(c.Audience), SourceManifest: bytes.Clone(c.SourceManifest)}
	receipt := ImportReceipt{CommandID: c.CommandID, Fingerprint: fp, Reference: ref, MIME: c.MIME, Bytes: object.Bytes, CreatedAt: s.config.Now().UTC()}
	version := domain.Version{Scope: c.Scope, Reference: ref, LicenseID: c.LicenseID, MIME: c.MIME, MediaType: mediaType(c.MIME), ManifestID: c.ManifestID, SourceID: c.SourceID, Bytes: object.Bytes, ChunkHashes: object.ChunkHashes, CreatedAt: receipt.CreatedAt, Lifecycle: "ACTIVE", SourceValidUntil: license.ValidUntil}
	for _, r := range original.Manifest.Sources {
		if r.SourceID == c.SourceID {
			version.SourceRevision = r.SourceRevision
		}
	}
	replayed := false
	e = s.transactAs(ctx, c.Scope, sub, "AUTHOR", func(tx context.Context) error {
		if _, _, e := s.importAuthority(tx, sub, c); e != nil {
			return e
		}
		r, e := s.config.Repository.InspectImport(tx, owner(sub), c.CommandID, fp)
		if e == nil {
			receipt = r
			replayed = true
			return nil
		}
		if !errors.Is(e, ErrUnavailable) {
			return e
		}
		receipt, e = s.config.Repository.Register(tx, c, version, receipt)
		return e
	})
	// An unknown COMMIT may already own this object. Retain it for original
	// inspection; never report failure as permission to make another purchase.
	if !errors.Is(e, ErrUnknown) && (e != nil || replayed) {
		_ = s.config.Objects.Erase(ctx, object.ObjectVersionID)
	}
	return receipt, e
}
func (s *Service) InspectImport(ctx context.Context, sub identity.Subject, id, fp string) (ImportReceipt, error) {
	if e := s.ready(); e != nil {
		return ImportReceipt{}, e
	}
	if !typed(id, "operation") || !hashPattern.MatchString(fp) {
		return ImportReceipt{}, ErrInvalid
	}
	var out ImportReceipt
	e := s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		var e error
		out, e = s.config.Repository.InspectImport(tx, owner(sub), id, fp)
		return e
	})
	return out, e
}
func (s *Service) ShareForPlaytest(ctx context.Context, sub identity.Subject, share PlaytestShare) error {
	if e := s.ready(); e != nil {
		return e
	}
	if !typed(share.GrantID, "playtestgrant") || !typed(share.AssetID, "asset") || share.AssetVersion < 1 || share.AssetVersion > 9007199254740991 || !share.ExpiresAt.After(s.config.Now()) || share.ExpiresAt.Nanosecond()%1000 != 0 {
		return ErrInvalid
	}
	return s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		return s.config.Repository.ShareForPlaytest(tx, owner(sub), share)
	})
}
func (s *Service) ChangeLifecycle(ctx context.Context, sub identity.Subject, id, command, action string) (LifecycleReceipt, error) {
	if e := s.ready(); e != nil {
		return LifecycleReceipt{}, e
	}
	if !typed(id, "asset") || !typed(command, "operation") || (action != "revoke" && action != "erase") {
		return LifecycleReceipt{}, ErrInvalid
	}
	var out LifecycleReceipt
	e := s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		var e error
		out, e = s.config.Repository.ChangeLifecycle(tx, owner(sub), id, command, action)
		return e
	})
	return out, e
}

// ProcessErasures performs only already-durable logical erasures. External
// deletion remains pending until actual object deletion is acknowledged.
func (s *Service) ProcessErasures(ctx context.Context, sub identity.Subject, id string) error {
	if e := s.ready(); e != nil {
		return e
	}
	if !typed(id, "asset") {
		return ErrInvalid
	}
	var jobs []domain.ErasureJob
	e := s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
			return e
		}
		var e error
		jobs, e = s.config.Repository.PendingErasures(tx, owner(sub), id)
		return e
	})
	if e != nil {
		return e
	}
	for _, job := range jobs {
		if e = s.config.Objects.Erase(ctx, job.ObjectVersionID); e != nil {
			return e
		}
		if e = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
			if _, e := s.authorize(tx, sub, "AUTHOR"); e != nil {
				return e
			}
			return s.config.Repository.AcknowledgeErasure(tx, job)
		}); e != nil {
			return e
		}
	}
	return nil
}

func (s *Service) plan(ctx context.Context, sub identity.Subject, q LeaseRequest) (domain.Plan, domain.Scope, Reference, time.Time, error) {
	if !typed(q.RunID, "run") || !typed(q.PlanID, "plan") || !typed(q.AssetID, "asset") || q.AssetVersion < 1 || q.AssetVersion > 9007199254740991 || len(q.ClientCapabilities) > 16384 {
		return domain.Plan{}, Scope{}, Reference{}, time.Time{}, ErrInvalid
	}
	admitted, e := s.config.Presentation.AuthorizePresentation(ctx, sub, q)
	if e != nil {
		return domain.Plan{}, Scope{}, Reference{}, time.Time{}, ErrRevoked
	}
	var p domain.Plan
	if s.config.Validator.Validate("#/$defs/PresentationPlan", admitted.JSON) != nil || json.Unmarshal(admitted.JSON, &p) != nil || p.PlanID != q.PlanID || p.RunID != q.RunID || !admitted.ExpiresAt.After(s.config.Now()) {
		return p, Scope{}, Reference{}, time.Time{}, ErrRevoked
	}
	var audience struct {
		Kind  string                                          `json:"kind"`
		Scope struct{ TenantID, InstanceID, BranchID string } `json:"scope"`
	}
	if json.Unmarshal(p.Audience, &audience) != nil || audience.Kind != "public_scene" || audience.Scope.TenantID != sub.TenantID || !typed(audience.Scope.InstanceID, "instance") || !typed(audience.Scope.BranchID, "branch") {
		return p, Scope{}, Reference{}, time.Time{}, ErrRevoked
	}
	v := scope(sub)
	v.InstanceID = audience.Scope.InstanceID
	v.BranchID = audience.Scope.BranchID
	var ref Reference
	found := 0
	for _, a := range p.AssetManifest.Assets {
		if a.AssetID == q.AssetID && a.AssetVersion == q.AssetVersion {
			ref = a
			found++
		}
	}
	if found != 1 || !equal(p.Audience, ref.Audience) {
		return p, v, ref, time.Time{}, ErrRevoked
	}
	used := false
	for _, cue := range p.OrderedCues {
		if cue.Asset != nil && equal(*cue.Asset, ref) && (cue.Type == "background" || cue.Type == "voice" || cue.Type == "sound") {
			used = true
		}
	}
	var pm, am memory.SourceManifest
	if !used || json.Unmarshal(p.SourceManifest, &pm) != nil || json.Unmarshal(ref.SourceManifest, &am) != nil || len(am.Sources) == 0 {
		return p, v, ref, time.Time{}, ErrRevoked
	}
	separateAuthoringManifest := false
	for _, a := range am.Sources {
		ok := false
		for _, b := range pm.Sources {
			if a == b {
				ok = true
			}
		}
		if !ok {
			separateAuthoringManifest = true
		}
	}
	if separateAuthoringManifest {
		exact, e := s.authoringPlanManifest(ctx, sub, v, p, ref)
		if e != nil {
			return p, v, ref, time.Time{}, e
		}
		if !exact {
			return p, v, ref, time.Time{}, ErrRevoked
		}
	}
	return p, v, ref, admitted.ExpiresAt, nil
}
func (s *Service) current(ctx context.Context, sub identity.Subject, v Scope, ref Reference, planSources json.RawMessage) (domain.ReadAuthorization, error) {
	var out domain.ReadAuthorization
	e := s.transactAs(ctx, v, sub, "PLAYER", func(tx context.Context) error {
		until, e := s.authorize(tx, sub, "PLAYER")
		if e != nil {
			return e
		}
		if e = s.config.Repository.LockReadAuthority(tx, v, ref); e != nil {
			return e
		}
		if e = s.checkManifest(tx, v, planSources); e != nil {
			return e
		}
		if e = s.checkManifest(tx, v, ref.SourceManifest); e != nil {
			return e
		}
		out, e = s.config.Repository.Authorize(tx, v, ref)
		if e != nil {
			return e
		}
		out.ValidUntil = earlier(out.ValidUntil, until)
		return nil
	})
	return out, e
}
func ownerHash(sub identity.Subject) string {
	v, _ := canonical(map[string]any{"tenantId": sub.TenantID, "principalId": sub.PrincipalID, "region": sub.Region})
	return v
}
func (s *Service) seal(b domain.LeaseBinding) (string, error) {
	raw, e := json.Marshal(b)
	if e != nil {
		return "", e
	}
	mac := hmac.New(sha256.New, s.config.LeaseKey)
	_, _ = mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
func (s *Service) unseal(token string) (domain.LeaseBinding, error) {
	var b domain.LeaseBinding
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
	if b.Version != 1 || !b.ExpiresAt.After(now) || b.IssuedAt.After(now) || b.ExpiresAt.Sub(b.IssuedAt) > domain.MaxLease {
		return b, ErrRevoked
	}
	return b, nil
}
func (s *Service) IssueLease(ctx context.Context, sub identity.Subject, q LeaseRequest) (ReadLease, error) {
	if e := s.ready(); e != nil {
		return ReadLease{}, e
	}
	p, v, ref, expires, e := s.plan(ctx, sub, q)
	if e != nil {
		return ReadLease{}, e
	}
	a, e := s.current(ctx, sub, v, ref, p.SourceManifest)
	if e != nil {
		return ReadLease{}, e
	}
	now := s.config.Now().UTC()
	expires = earlier(earlier(expires, a.ValidUntil), now.Add(domain.MaxLease))
	if !expires.After(now) || expires.Sub(now).Milliseconds() < 1 {
		return ReadLease{}, ErrRevoked
	}
	fp, e := canonical(ref)
	if e != nil {
		return ReadLease{}, e
	}
	token, e := s.seal(domain.LeaseBinding{Version: 1, OwnerHash: ownerHash(sub), Scope: v, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, RunID: q.RunID, PlanID: q.PlanID, ReferenceHash: fp, AssetID: ref.AssetID, AssetVersion: ref.AssetVersion, Epoch: a.Version.GovernanceEpoch, Capabilities: bytes.Clone(q.ClientCapabilities), IssuedAt: now, ExpiresAt: expires})
	if e != nil {
		return ReadLease{}, e
	}
	return ReadLease{Kind: "ready", RunID: q.RunID, PlanID: q.PlanID, AssetID: ref.AssetID, AssetVersion: ref.AssetVersion, ContentHash: ref.ContentHash, MIME: a.Version.MIME, Bytes: a.Version.Bytes, MaxRangeBytes: domain.MaxRangeBytes, Lease: token, ExpiresAt: expires, MaxAgeMs: expires.Sub(now).Milliseconds()}, nil
}

// ByteRange implements one RFC 9110 bytes range. Multipart and oversized ranges
// are refused before storage I/O; HEAD uses exactly the same authorization.
func ByteRange(value string, total int64) (int64, int64, error) {
	if total < 1 || total > domain.MaxAssetBytes {
		return 0, 0, ErrRange
	}
	if value == "" {
		if total > domain.MaxRangeBytes {
			return 0, 0, ErrRange
		}
		return 0, total - 1, nil
	}
	if !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") || len(value) > 96 {
		return 0, 0, ErrRange
	}
	p := strings.Split(strings.TrimPrefix(value, "bytes="), "-")
	if len(p) != 2 {
		return 0, 0, ErrRange
	}
	parse := func(v string) (int64, error) {
		n, e := strconv.ParseInt(v, 10, 64)
		if e != nil || n < 0 || strconv.FormatInt(n, 10) != v {
			return 0, ErrRange
		}
		return n, nil
	}
	var start, end int64
	var e error
	if p[0] == "" {
		n, x := parse(p[1])
		if x != nil || n == 0 {
			return 0, 0, ErrRange
		}
		if n > total {
			n = total
		}
		start = total - n
		end = total - 1
	} else {
		start, e = parse(p[0])
		if e != nil || start >= total {
			return 0, 0, ErrRange
		}
		end = total - 1
		if p[1] != "" {
			end, e = parse(p[1])
			if e != nil || end < start {
				return 0, 0, ErrRange
			}
			if end >= total {
				end = total - 1
			}
		}
	}
	if end-start+1 > domain.MaxRangeBytes {
		return 0, 0, ErrRange
	}
	return start, end, nil
}
func (s *Service) Read(ctx context.Context, sub identity.Subject, assetID string, version uint64, token, byteRange string, head bool) (ReadResult, error) {
	if e := s.ready(); e != nil {
		return ReadResult{}, e
	}
	b, e := s.unseal(token)
	if e != nil {
		return ReadResult{}, e
	}
	if b.OwnerHash != ownerHash(sub) || b.SessionEpoch != sub.SessionEpoch || b.AuthorizationVersion != sub.AuthorizationVersion || b.AssetID != assetID || b.AssetVersion != version {
		return ReadResult{}, ErrRevoked
	}
	q := LeaseRequest{RunID: b.RunID, PlanID: b.PlanID, AssetID: assetID, AssetVersion: version, ClientCapabilities: b.Capabilities}
	p, v, ref, expires, e := s.plan(ctx, sub, q)
	if e != nil {
		return ReadResult{}, e
	}
	fp, _ := canonical(ref)
	if fp != b.ReferenceHash || v != b.Scope {
		return ReadResult{}, ErrRevoked
	}
	a, e := s.current(ctx, sub, v, ref, p.SourceManifest)
	if e != nil || a.Version.GovernanceEpoch != b.Epoch {
		return ReadResult{}, ErrRevoked
	}
	start, end, e := ByteRange(byteRange, a.Version.Bytes)
	if e != nil {
		return ReadResult{Total: a.Version.Bytes}, e
	}
	out := ReadResult{MIME: a.Version.MIME, ContentHash: ref.ContentHash, Start: start, End: end, Total: a.Version.Bytes, ExpiresAt: earlier(earlier(expires, a.ValidUntil), b.ExpiresAt)}
	if !head {
		first := start / domain.ChunkBytes
		last := end / domain.ChunkBytes
		aligned := first * domain.ChunkBytes
		limit := (last + 1) * domain.ChunkBytes
		if limit > a.Version.Bytes {
			limit = a.Version.Bytes
		}
		raw, e := s.config.Objects.ReadRange(ctx, ref.ObjectVersionID, aligned, limit-aligned)
		if e != nil {
			return ReadResult{}, ErrUnavailable
		}
		if int64(len(raw)) != limit-aligned {
			return ReadResult{}, ErrUnavailable
		}
		for index := first; index <= last; index++ {
			lo := (index - first) * domain.ChunkBytes
			hi := lo + domain.ChunkBytes
			if hi > int64(len(raw)) {
				hi = int64(len(raw))
			}
			if index >= int64(len(a.Version.ChunkHashes)) || digest(raw[lo:hi]) != a.Version.ChunkHashes[index] {
				return ReadResult{}, ErrUnavailable
			}
		}
		out.Bytes = bytes.Clone(raw[start-aligned : end-aligned+1])
	}
	// Storage I/O and concurrent author deletion/revocation are separated by a
	// fresh currentness check. The final display window is still <=15 seconds.
	after, e := s.current(ctx, sub, v, ref, p.SourceManifest)
	if e != nil || after.Version.GovernanceEpoch != b.Epoch {
		return ReadResult{}, ErrRevoked
	}
	out.ExpiresAt = earlier(out.ExpiresAt, after.ValidUntil)
	if !out.ExpiresAt.After(s.config.Now()) {
		return ReadResult{}, ErrRevoked
	}
	return out, nil
}

func (s *Service) String() string {
	return fmt.Sprintf("media(enabled=%t)", s != nil && s.config.Enabled)
}
