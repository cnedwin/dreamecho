// Package facade is the sole cross-module authority for governed memory.
package facade

import (
	"context"
	"crypto/sha256"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Value-only projections carry no SQL, transactions, repositories or privileges.
type Scope = domain.Scope
type Governance = domain.Governance
type GovernanceRevision = domain.GovernanceRevision
type SourceRef = domain.SourceRef
type SourceManifest = domain.SourceManifest
type InputSource = domain.InputSource
type SourceContent = domain.SourceContent
type ManifestCommand = domain.ManifestCommand
type ManifestRecord = domain.ManifestRecord
type Acquisition = domain.Acquisition
type SourceGrant = domain.SourceGrant
type DisclosureGrant = domain.DisclosureGrant
type EvidenceComponent = domain.EvidenceComponent
type EvidenceComponents = domain.EvidenceComponents
type EvidenceGroup = domain.EvidenceGroup
type WorldPerception = domain.WorldPerception
type Watermark = domain.Watermark
type CompileCommand = domain.CompileCommand
type CompiledContext = domain.CompiledContext
type MemoryRecord = domain.MemoryRecord
type StoryProfileFact = domain.StoryProfileFact
type AccountScope = domain.AccountScope
type AccountPreference = domain.AccountPreference
type AccountFact = domain.AccountFact
type AccountSuppression = domain.AccountSuppression
type AccountCorrection = domain.AccountCorrection

var ErrInvalid = domain.ErrInvalid
var ErrBlocked = domain.ErrBlocked
var ErrNotFound = domain.ErrNotFound
var ErrConflict = domain.ErrConflict
var ErrBudget = domain.ErrBudget

type Service struct{ repository ports.Repository }

func NewService(r ports.Repository) *Service { return &Service{repository: r} }

var suffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func typedID(v, k string) bool {
	p := "de_" + k + "_"
	return strings.HasPrefix(v, p) && len(v) == len(p)+26 && suffix.MatchString(v[len(p):])
}
func validScope(s Scope) bool {
	return typedID(s.TenantID, "tenant") && typedID(s.PrincipalID, "principal") && len(s.Region) > 0 && len(s.Region) <= 64 && typedID(s.InstanceID, "instance") && typedID(s.BranchID, "branch")
}
func (s *Service) ready(v Scope) bool { return s != nil && s.repository != nil && validScope(v) }
func bodyHash(body string) string {
	h := sha256.Sum256([]byte(body))
	return "sha256:" + hex.EncodeToString(h[:])
}
func (s *Service) LockGovernance(ctx context.Context, v Scope) (Governance, error) {
	if !s.ready(v) {
		return Governance{}, ErrInvalid
	}
	return s.repository.LockGovernance(ctx, v)
}

// LockGovernanceMetadata takes the same shared gate lock without authorizing a
// body read or generation. It supports original terminal-status inspection.
func (s *Service) LockGovernanceMetadata(ctx context.Context, v Scope) (Governance, error) {
	if !s.ready(v) {
		return Governance{}, ErrInvalid
	}
	return s.repository.LockGovernanceMetadata(ctx, v)
}

// InitializeGovernance creates a fresh gate only. Existing blocked gates remain blocked.
func (s *Service) InitializeGovernance(ctx context.Context, v Scope) error {
	if !s.ready(v) {
		return ErrInvalid
	}
	return s.repository.InitializeGovernance(ctx, v)
}
func (s *Service) CreateInputSource(ctx context.Context, v Scope, c InputSource) (SourceRef, error) {
	if !s.ready(v) || !typedID(c.SourceID, "source") || len(c.Text) == 0 || len(c.Text) > 262144 || !utf8.ValidString(c.Text) || c.BodyHash != bodyHash(c.Text) || (c.ObserverID != "" && !typedID(c.ObserverID, "character")) {
		return SourceRef{}, ErrInvalid
	}
	if (c.OriginTurnID == "") != (c.OriginRunID == "") || (c.OriginTurnID != "" && (!typedID(c.OriginTurnID, "turn") || !typedID(c.OriginRunID, "run"))) {
		return SourceRef{}, ErrInvalid
	}
	switch c.Kind {
	case "message", "event", "memory", "delivery", "context", "profile":
	default:
		return SourceRef{}, ErrInvalid
	}
	return s.repository.CreateInputSource(ctx, v, c)
}
func (s *Service) ReadSource(ctx context.Context, v Scope, id string) (SourceRef, error) {
	if !s.ready(v) || !typedID(id, "source") {
		return SourceRef{}, ErrInvalid
	}
	return s.repository.ReadSource(ctx, v, id)
}
func (s *Service) ReadSourceBody(ctx context.Context, v Scope, id string) (SourceContent, error) {
	if !s.ready(v) || !typedID(id, "source") {
		return SourceContent{}, ErrInvalid
	}
	return s.repository.ReadSourceBody(ctx, v, id)
}
func (s *Service) SealManifest(ctx context.Context, v Scope, c ManifestCommand) (SourceManifest, error) {
	if !s.ready(v) || !typedID(c.ManifestID, "manifest") || !typedID(c.TurnID, "turn") || !typedID(c.RunID, "run") || !digest.MatchString(c.ContextHash) || len(c.Sources) > 256 {
		return SourceManifest{}, ErrInvalid
	}
	return s.repository.SealManifest(ctx, v, c)
}
func (s *Service) ReadManifest(ctx context.Context, v Scope, id string) (ManifestRecord, error) {
	if !s.ready(v) || !typedID(id, "manifest") {
		return ManifestRecord{}, ErrInvalid
	}
	return s.repository.ReadManifest(ctx, v, id)
}
func (s *Service) RecordAcquisition(ctx context.Context, v Scope, c Acquisition) error {
	if !s.ready(v) || !typedID(c.AcquisitionID, "acquisition") || !typedID(c.SourceID, "source") || !typedID(c.ObserverID, "character") || !typedID(c.ObservationID, "observation") || c.SourceRevision == 0 || c.EventSequence > 9007199254740991 || c.AcquiredAt.IsZero() || !validPurpose(c.Purpose) {
		return ErrInvalid
	}
	switch c.Kind {
	case "initial_knowledge", "witnessed", "explicitly_told", "approved_disclosure":
	default:
		return ErrInvalid
	}
	return s.repository.RecordAcquisition(ctx, v, c)
}
func (s *Service) GrantSource(ctx context.Context, v Scope, c SourceGrant) error {
	if !s.ready(v) || !typedID(c.GrantID, "record") || !typedID(c.SourceID, "source") || !typedID(c.ObserverID, "character") || c.SourceRevision == 0 || !validPurpose(c.Purpose) || c.ValidUntil.IsZero() {
		return ErrInvalid
	}
	switch c.Permission {
	case "metadata.read", "private_body.read", "generation.use":
	default:
		return ErrInvalid
	}
	return s.repository.GrantSource(ctx, v, c)
}
func (s *Service) GrantDisclosure(ctx context.Context, v Scope, c DisclosureGrant) error {
	if !s.ready(v) || !typedID(c.GrantID, "record") || !typedID(c.SourceID, "source") || !typedID(c.ObserverID, "character") || c.SourceRevision == 0 || !validPurpose(c.Purpose) || c.ValidUntil.IsZero() {
		return ErrInvalid
	}
	if c.AudienceKind != "PUBLIC" || c.AudienceID != "" {
		return ErrInvalid
	}
	return s.repository.GrantDisclosure(ctx, v, c)
}
func validPurpose(v string) bool { return v == "story_generation" || v == "character_response" }
func (s *Service) PutEvidenceGroup(ctx context.Context, v Scope, c EvidenceGroup) error {
	if !s.ready(v) || !typedID(c.GroupID, "evidencegroup") || !typedID(c.SceneID, "scene") || !validPurpose(c.Purpose) || c.ValidFrom.IsZero() || (!c.Public && !typedID(c.ObserverID, "character")) || (c.Public && c.ObserverID != "") {
		return ErrInvalid
	}
	return s.repository.PutEvidenceGroup(ctx, v, c)
}

// AppendEvidence preserves the claim, subject binding and every earlier qualifier.
func (s *Service) AppendEvidence(ctx context.Context, v Scope, groupID string, c EvidenceComponent) error {
	if !s.ready(v) || !typedID(groupID, "evidencegroup") || !typedID(c.Source.SourceID, "source") || c.Source.SourceRevision == 0 || len(c.Text) < 1 || len(c.Text) > 16384 {
		return ErrInvalid
	}
	switch c.Role {
	case "correction", "negation", "condition", "counterexample", "temporal_limit":
	default:
		return ErrInvalid
	}
	return s.repository.AppendEvidence(ctx, v, groupID, c)
}
func (s *Service) PutMemoryRecord(ctx context.Context, v Scope, c MemoryRecord) error {
	if !s.ready(v) || !typedID(c.MemoryID, "memory") || !typedID(c.SourceID, "source") || !typedID(c.ObserverID, "character") || c.SourceRevision == 0 || c.SubjectKind == "ACCOUNT" || len(c.Projection) == 0 || c.ValidFrom.IsZero() || c.EventTime.IsZero() {
		return ErrInvalid
	}
	switch c.Layer {
	case "L1", "L2", "L3", "L4", "L5":
	default:
		return ErrInvalid
	}
	if c.Layer != "L1" && (!typedID(c.CommitTurnID, "turn") || !typedID(c.CommitRunID, "run")) {
		return ErrInvalid
	}
	return s.repository.PutMemoryRecord(ctx, v, c)
}
func (s *Service) PutStoryProfileFact(ctx context.Context, v Scope, c StoryProfileFact) error {
	if !s.ready(v) || !typedID(c.FactID, "fact") || !typedID(c.MemoryID, "memory") || !typedID(c.ObserverID, "character") || !typedID(c.SourceID, "source") || c.SourceRevision == 0 || !validPurpose(c.Purpose) || (c.ViewKind != "STORY_PERSONA" && c.ViewKind != "CHARACTER_PERSPECTIVE") || len(c.Facet) < 1 || len(c.Facet) > 128 || (c.CounterEvidenceMemoryID != "" && !typedID(c.CounterEvidenceMemoryID, "memory")) {
		return ErrInvalid
	}
	return s.repository.PutStoryProfileFact(ctx, v, c)
}
func (s *Service) AddDependency(ctx context.Context, v Scope, parent, child string) error {
	if !s.ready(v) || !typedID(parent, "source") || !typedID(child, "source") || parent == child {
		return ErrInvalid
	}
	return s.repository.AddDependency(ctx, v, parent, child)
}
func (s *Service) EraseSource(ctx context.Context, v Scope, id string) error {
	if !s.ready(v) || !typedID(id, "source") {
		return ErrInvalid
	}
	return s.repository.EraseSource(ctx, v, id)
}
func (s *Service) Compile(ctx context.Context, v Scope, c CompileCommand) (CompiledContext, error) {
	if !s.ready(v) || !typedID(c.ContextID, "context") || !typedID(c.RunID, "run") || !typedID(c.TurnID, "turn") || !typedID(c.SceneID, "scene") || c.World.SceneID != c.SceneID || !digest.MatchString(c.PolicyVersion) || !digest.MatchString(c.BudgetVersion) || !validPurpose(c.Purpose) || c.MaxBytes < 1024 || c.MaxBytes > 262144 || len(c.ParticipantCharacterIDs) < 1 {
		return CompiledContext{}, ErrInvalid
	}
	if c.Role == "director" {
		if c.Projection != "public" || c.ObserverID != "" {
			return CompiledContext{}, ErrInvalid
		}
	} else if c.Role == "actor" {
		if !typedID(c.ObserverID, "character") || (c.Projection != "public" && c.Projection != "private") {
			return CompiledContext{}, ErrInvalid
		}
	} else {
		return CompiledContext{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range c.ParticipantCharacterIDs {
		if !typedID(id, "character") || seen[id] {
			return CompiledContext{}, ErrInvalid
		}
		seen[id] = true
	}
	if c.Role == "actor" && !seen[c.ObserverID] {
		return CompiledContext{}, ErrInvalid
	}
	return s.repository.Compile(ctx, v, c)
}
func validAccount(v AccountScope) bool {
	return typedID(v.TenantID, "tenant") && typedID(v.PrincipalID, "principal") && len(v.Region) > 0 && len(v.Region) <= 64
}
func (s *Service) SetAccountPreference(ctx context.Context, v AccountScope, c AccountPreference) error {
	if s == nil || s.repository == nil || !validAccount(v) || !typedID(c.FactID, "fact") || !typedID(c.SourceID, "source") || c.BodyHash != bodyHash(c.Text) || len(c.Text) > 262144 || !utf8.ValidString(c.Text) || len(c.Facet) < 1 || len(c.Facet) > 128 || len(c.Purpose) < 1 || len(c.Purpose) > 64 {
		return ErrInvalid
	}
	if (c.SourceKind != "ACCOUNT_INPUT" && c.SourceKind != "EXPLICIT_SETTING") || (c.EvidenceStatus != "EXPLICIT_SETTING" && c.EvidenceStatus != "USER_CLAIMED") {
		return ErrInvalid
	}
	switch c.ValueKind {
	case "TEXT":
		if c.BooleanValue != nil || c.IntegerValue != nil || len(c.TextValue) > 4096 {
			return ErrInvalid
		}
	case "BOOLEAN":
		if c.BooleanValue == nil || c.IntegerValue != nil || c.TextValue != "" {
			return ErrInvalid
		}
	case "INTEGER":
		if c.IntegerValue == nil || c.BooleanValue != nil || c.TextValue != "" || *c.IntegerValue > 9007199254740991 || *c.IntegerValue < -9007199254740991 {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return s.repository.SetAccountPreference(ctx, v, c)
}
func (s *Service) ReadAccountPreferences(ctx context.Context, v AccountScope, purpose string) ([]AccountFact, error) {
	if s == nil || s.repository == nil || !validAccount(v) || len(purpose) < 1 || len(purpose) > 64 {
		return nil, ErrInvalid
	}
	return s.repository.ReadAccountPreferences(ctx, v, purpose)
}
func (s *Service) SuppressAccountPreference(ctx context.Context, v AccountScope, c AccountSuppression) error {
	if s == nil || s.repository == nil || !validAccount(v) || !typedID(c.SuppressionID, "operation") || len(c.Facet) < 1 || len(c.Facet) > 128 || len(c.Purpose) < 1 || len(c.Purpose) > 64 || (c.SourceID != "" && !typedID(c.SourceID, "source")) {
		return ErrInvalid
	}
	return s.repository.SuppressAccountPreference(ctx, v, c)
}
func (s *Service) CorrectAccountPreference(ctx context.Context, v AccountScope, c AccountCorrection) error {
	if !typedID(c.OldSourceID, "source") || c.OldSourceID == c.Replacement.SourceID {
		return ErrInvalid
	}
	if err := s.SuppressAccountPreference(ctx, v, AccountSuppression{SuppressionID: c.SuppressionID, Facet: "__source_correction__", Purpose: c.Replacement.Purpose, SourceID: c.OldSourceID}); err != nil {
		return err
	}
	return s.SetAccountPreference(ctx, v, c.Replacement)
}

// LockReadLineage is a pre-source barrier for multi-source reads. It retains
// metadata-only readiness semantics and refreshes after the branch lock.
func (s *Service) LockReadLineage(ctx context.Context, v Scope) (Governance, error) {
	if !s.ready(v) {
		return Governance{}, ErrInvalid
	}
	r, ok := s.repository.(ports.ReadLineageRepository)
	if !ok {
		return Governance{}, ErrBlocked
	}
	return r.LockReadLineage(ctx, v)
}
