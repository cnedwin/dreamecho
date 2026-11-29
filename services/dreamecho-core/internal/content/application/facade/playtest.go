package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"errors"
	"fmt"
	"time"
)

type PlaytestContentOwner = domain.PlaytestContentOwner
type PlaytestViewerBinding = domain.PlaytestViewerBinding
type PlaytestPairingBinding = domain.PlaytestPairingBinding
type PlaytestParticipantWitness = domain.PlaytestParticipantWitness
type PlaytestGrantMetadata = domain.PlaytestGrantMetadata
type PlaytestVersionMetadata = domain.PlaytestVersionMetadata
type PlaytestGrantCreateCommand = domain.PlaytestGrantCreateCommand
type PlaytestGrantRevokeCommand = domain.PlaytestGrantRevokeCommand
type PlaytestGrantReceipt = domain.PlaytestGrantReceipt
type PlaytestGrantWrite = domain.PlaytestGrantWrite
type PlaytestGrantView = domain.PlaytestGrantView
type PlaytestAdmittedProjection = domain.PlaytestAdmittedProjection
type PlaytestCharacterAncestor = domain.PlaytestCharacterAncestor
type DecodedPlaytestGrant = domain.DecodedPlaytestGrant
type PlaytestBudgetError = domain.PlaytestBudgetError
type PlaytestUnsupportedError = domain.PlaytestUnsupportedError
type AuthoredChoiceTemplate = domain.AuthoredChoiceTemplate
type AuthoredChoiceOption = domain.AuthoredChoiceOption
type AuthoredChoiceConsequences = domain.AuthoredChoiceConsequences

var ValidateAuthoredChoiceConsequences = domain.ValidateAuthoredChoiceConsequences

const PlaytestGrantCreate = domain.PlaytestGrantCreate
const PlaytestGrantRevoke = domain.PlaytestGrantRevoke
const PlaytestProjectionPolicy = domain.PlaytestProjectionPolicy
const PlaytestProjectionPolicyV2 = domain.PlaytestProjectionPolicyV2
const PlaytestProjectionPolicyV3 = domain.PlaytestProjectionPolicyV3

var ErrPlaytestUnavailable = domain.ErrPlaytestUnavailable
var ErrPlaytestBudget = domain.ErrPlaytestBudget

type PlaytestAdmission struct{ proof *playtestAdmissionProof }
type playtestAdmissionProof struct {
	service     *Service
	transaction any
	scope       Scope
	grantID     string
	binding     PlaytestViewerBinding
}

func (s *Service) playtest() (ports.PlaytestStore, ports.PlaytestGrantCodec, ports.PlaytestProjectionCompiler, error) {
	if s == nil {
		return nil, nil, nil, ErrInvalid
	}
	st, ok := s.store.(ports.PlaytestStore)
	if !ok {
		return nil, nil, nil, ErrInvalid
	}
	codec, ok := s.decoder.(ports.PlaytestGrantCodec)
	if !ok {
		return nil, nil, nil, ErrInvalid
	}
	compiler, ok := s.decoder.(ports.PlaytestProjectionCompiler)
	if !ok {
		return nil, nil, nil, ErrInvalid
	}
	return st, codec, compiler, nil
}
func (s *Service) DecodePlaytestGrantCreate(id string, raw []byte) (DecodedPlaytestGrant, error) {
	_, c, _, e := s.playtest()
	if e != nil {
		return DecodedPlaytestGrant{}, e
	}
	return c.DecodePlaytestGrantCreate(id, raw)
}
func (s *Service) DecodePlaytestGrantRevoke(id, tag string, raw []byte) (DecodedPlaytestGrant, error) {
	_, c, _, e := s.playtest()
	if e != nil {
		return DecodedPlaytestGrant{}, e
	}
	return c.DecodePlaytestGrantRevoke(id, tag, raw)
}
func (s *Service) LockPlaytestGrantKey(ctx context.Context, scope Scope, key string) error {
	st, _, _, e := s.playtest()
	if e != nil {
		return e
	}
	if scope.Validate() != nil || !domain.ValidKey(key) {
		return ErrInvalid
	}
	return st.LockPlaytestGrantKey(ctx, scope, key)
}
func (s *Service) InspectPlaytestGrantOperation(ctx context.Context, scope Scope, kind, target, key, fp string) (PlaytestGrantReceipt, error) {
	st, _, _, e := s.playtest()
	if e != nil {
		return PlaytestGrantReceipt{}, e
	}
	return st.InspectPlaytestGrantOperation(ctx, scope, kind, target, key, fp)
}
func (s *Service) CreatePlaytestGrant(ctx context.Context, scope Scope, c PlaytestGrantCreateCommand) (PlaytestGrantWrite, error) {
	st, codec, compiler, e := s.playtest()
	if e != nil {
		return PlaytestGrantWrite{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(c.OperationID, "operation") || !domain.TypedID(c.GrantID, "playtestgrant") || !domain.TypedID(c.WorldVersionID, "worldversion") || !domain.ValidKey(c.IdempotencyKey) || c.Binding.Validate() != nil {
		return PlaytestGrantWrite{}, ErrInvalid
	}
	d, e := codec.DecodePlaytestGrantCreate(c.PackageID, c.RequestJSON)
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("decode playtest create: %w", e)
	}
	if e = st.LockPlaytestGrantKey(ctx, scope, c.IdempotencyKey); e != nil {
		return PlaytestGrantWrite{}, e
	}
	original, e := st.InspectPlaytestGrantOperation(ctx, scope, d.OperationType, d.TargetID, c.IdempotencyKey, d.RequestFingerprint)
	if e == nil {
		return PlaytestGrantWrite{Receipt: original, Replayed: true}, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return PlaytestGrantWrite{}, e
	}
	r, e := s.ReadRevision(ctx, scope, c.PackageID, d.RequestedRevision)
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("read playtest revision: %w", e)
	}
	if r.Availability != domain.Available {
		return PlaytestGrantWrite{}, ErrSuppressed
	}
	if r.Metadata.ContentHash != d.ContentHash {
		return PlaytestGrantWrite{}, ErrConflict
	}
	projection, e := compiler.CompilePrivatePlaytest(r.DefinitionJSON)
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("compile playtest projection: %w", e)
	}
	owner := domain.PlaytestContentOwner{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}
	version, e := codec.SealPlaytestVersion(owner, c.WorldVersionID, r.Metadata, projection)
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("seal playtest version: %w", e)
	}
	viewerHash, e := codec.HashPlaytestViewerBinding(c.Binding)
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("seal playtest binding: %w", e)
	}
	now, e := st.PlaytestDatabaseNow(ctx)
	if e != nil {
		return PlaytestGrantWrite{}, e
	}
	m := domain.PlaytestGrantMetadata{GrantID: c.GrantID, ViewerBindingHash: viewerHash, Version: version, CreatedAt: now, ExpiresAt: now.Add(domain.PlaytestGrantSeconds * time.Second), Limits: domain.PlaytestLimitsForPolicy(version.CompilerPolicy)}
	tag, e := codec.PlaytestGrantETag(owner, c.Binding, m, 1)
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("seal playtest grant: %w", e)
	}
	result, e := st.CreatePlaytestGrant(ctx, scope, domain.PersistPlaytestGrant{Command: c, Decoded: d, Metadata: m, ETag: tag, Projection: projection})
	if e != nil {
		return PlaytestGrantWrite{}, fmt.Errorf("persist playtest grant: %w", e)
	}
	return result, nil
}
func (s *Service) RevokePlaytestGrant(ctx context.Context, scope Scope, c PlaytestGrantRevokeCommand) (PlaytestGrantWrite, error) {
	st, codec, _, e := s.playtest()
	if e != nil {
		return PlaytestGrantWrite{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(c.OperationID, "operation") || !domain.ValidKey(c.IdempotencyKey) {
		return PlaytestGrantWrite{}, ErrInvalid
	}
	d, e := codec.DecodePlaytestGrantRevoke(c.GrantID, c.IfMatch, c.RequestJSON)
	if e != nil {
		return PlaytestGrantWrite{}, e
	}
	return st.RevokePlaytestGrant(ctx, scope, domain.PersistPlaytestRevoke{Command: c, Decoded: d}, codec)
}
func (s *Service) ReadPrivatePlaytestMetadata(ctx context.Context, scope Scope, id string, binding PlaytestViewerBinding) (PlaytestGrantView, error) {
	st, _, _, e := s.playtest()
	if e != nil {
		return PlaytestGrantView{}, e
	}
	return st.ReadPrivatePlaytestMetadata(ctx, scope, id, binding)
}
func (s *Service) AdmitPrivatePlaytest(ctx context.Context, scope Scope, id string, binding PlaytestViewerBinding) (PlaytestAdmission, error) {
	if scope.PrincipalID != binding.Pairing.ViewerPrincipalID {
		return PlaytestAdmission{}, ErrInvalid
	}
	st, _, _, e := s.playtest()
	if e != nil {
		return PlaytestAdmission{}, e
	}
	if _, e = st.ReadPrivatePlaytestMetadata(ctx, scope, id, binding); e != nil {
		return PlaytestAdmission{}, e
	}
	tx, e := st.PlaytestTransactionIdentity(ctx)
	if e != nil {
		return PlaytestAdmission{}, e
	}
	return PlaytestAdmission{proof: &playtestAdmissionProof{service: s, transaction: tx, scope: scope, grantID: id, binding: binding}}, nil
}
func (s *Service) ReadPrivatePlaytestProjection(ctx context.Context, scope Scope, a PlaytestAdmission) (PlaytestAdmittedProjection, error) {
	st, codec, _, e := s.playtest()
	if e != nil {
		return PlaytestAdmittedProjection{}, e
	}
	p := a.proof
	if p == nil || p.service != s || p.scope != scope {
		return PlaytestAdmittedProjection{}, ErrInvalid
	}
	tx, e := st.PlaytestTransactionIdentity(ctx)
	if e != nil || p.transaction != tx {
		return PlaytestAdmittedProjection{}, ErrInvalid
	}
	result, e := st.ReadPrivatePlaytestProjection(ctx, scope, p.grantID, p.binding)
	if e != nil {
		return PlaytestAdmittedProjection{}, e
	}
	version, e := codec.SealPlaytestVersion(result.Owner, result.Grant.Metadata.Version.WorldVersionID, result.Grant.Metadata.Version.ContentRevision, result.Projection)
	if e != nil || version != result.Grant.Metadata.Version {
		return PlaytestAdmittedProjection{}, ErrInvalid
	}
	viewerHash, e := codec.HashPlaytestViewerBinding(result.Binding)
	if e != nil || viewerHash != result.Grant.Metadata.ViewerBindingHash {
		return PlaytestAdmittedProjection{}, ErrInvalid
	}
	if _, e = st.ReadPrivatePlaytestMetadata(ctx, scope, p.grantID, p.binding); e != nil {
		return PlaytestAdmittedProjection{}, e
	}
	return result, nil
}
func (s *Service) CheckPrivatePlaytestAdmission(ctx context.Context, scope Scope, a PlaytestAdmission) error {
	st, _, _, e := s.playtest()
	if e != nil {
		return e
	}
	p := a.proof
	if p == nil || p.service != s || p.scope != scope {
		return ErrInvalid
	}
	tx, e := st.PlaytestTransactionIdentity(ctx)
	if e != nil || p.transaction != tx {
		return ErrInvalid
	}
	_, e = st.ReadPrivatePlaytestMetadata(ctx, scope, p.grantID, p.binding)
	return e
}

const PlaytestProjectionPolicyV4 = domain.PlaytestProjectionPolicyV4

type AuthoredSceneOptionTarget = domain.AuthoredSceneOptionTarget
type AuthoredSceneTransitions = domain.AuthoredSceneTransitions
type AuthoredPublicScene = domain.AuthoredPublicScene

func ValidateAuthoredSceneGraph(entry string, scenes []AuthoredPublicScene, actors []string) error {
	return domain.ValidateAuthoredSceneGraph(entry, scenes, actors)
}
