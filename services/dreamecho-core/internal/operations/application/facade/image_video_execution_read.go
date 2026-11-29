package facade

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	asset "dreamecho.local/core/internal/asset/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

type ImageVideoReadQuery struct {
	SchemaVersion string `json:"schemaVersion"`
	AssetID       string `json:"assetId"`
}

type ImageVideoResultQuery struct {
	SchemaVersion string `json:"schemaVersion"`
	OperationID   string `json:"operationId"`
}
type ImageVideoResultView struct {
	SchemaVersion string          `json:"schemaVersion"`
	OperationID   string          `json:"operationId"`
	TerminalHash  string          `json:"terminalContentHash"`
	Payload       json.RawMessage `json:"payload"`
}

func (s *ImageVideoExecutionService) ReadProduced(ctx context.Context, sub identity.Subject, role string, q ImageVideoResultQuery) (ImageVideoResultView, error) {
	var out ImageVideoResultView
	var t domain.ImageVideoTask
	var a domain.ImageVideoProducedAsset
	if e := s.ready(); e != nil {
		return out, e
	}
	if q.SchemaVersion != "2" || !domain.ValidPerformancePolicyID(q.OperationID, "perfop") || (role != "AUTHOR" && role != "PLAYER") {
		return out, domain.ErrImageVideoInvalid
	}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now()); e != nil {
			return e
		}
		var e error
		t, a, e = s.config.Store.ReadProducedOperation(tx, ownerScope(sub), q.OperationID)
		return e
	})
	if e != nil {
		return out, e
	}
	if t.Plan.RequiredRole != role {
		return out, domain.ErrImageVideoConflict
	}
	if _, e = s.readProducedCurrent(ctx, sub, role, t, a); e != nil {
		return out, e
	}
	return ImageVideoResultView{SchemaVersion: "2", OperationID: q.OperationID, TerminalHash: a.TerminalHash, Payload: a.CanonicalPayloadJSON}, nil
}

type ImageVideoReadLease struct {
	SchemaVersion        string                          `json:"schemaVersion"`
	Asset                domain.ImageVideoAssetReference `json:"asset"`
	RequiredRole         string                          `json:"requiredRole"`
	SessionEpoch         uint64                          `json:"sessionEpoch"`
	AuthorizationVersion uint64                          `json:"authorizationVersion"`
	ResultHash           string                          `json:"resultHash"`
	ExpiresAt            time.Time                       `json:"expiresAt"`
	MIME                 string                          `json:"mimeType"`
	Bytes                uint64                          `json:"byteSize"`
	Token                string                          `json:"token"`
}

func (s *ImageVideoExecutionService) visualLeaseProof(v ImageVideoReadLease) string {
	v.Token = ""
	m := hmac.New(sha256.New, s.config.SigningKey)
	m.Write([]byte("dreamecho.generated_visual.read.v2\n"))
	m.Write(mustPolicyJSON(v))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *ImageVideoExecutionService) locateProduced(ctx context.Context, sub identity.Subject, role, assetID string) (domain.ImageVideoTask, domain.ImageVideoProducedAsset, error) {
	var t domain.ImageVideoTask
	var a domain.ImageVideoProducedAsset
	if e := s.ready(); e != nil {
		return t, a, e
	}
	if (role != "AUTHOR" && role != "PLAYER") || !domain.ValidPerformancePolicyID(assetID, "asset") {
		return t, a, domain.ErrImageVideoInvalid
	}
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, ownerScope(sub), func(tx context.Context) error {
		if _, e := s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now()); e != nil {
			return e
		}
		var e error
		t, a, e = s.config.Store.ReadProducedAsset(tx, ownerScope(sub), assetID)
		if e != nil {
			return e
		}
		if t.Plan.RequiredRole != role {
			return domain.ErrImageVideoConflict
		}
		return nil
	})
	return t, a, e
}

func (s *ImageVideoExecutionService) readProducedCurrent(ctx context.Context, sub identity.Subject, role string, t domain.ImageVideoTask, a domain.ImageVideoProducedAsset) (time.Time, error) {
	var until time.Time
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, t.Scope, func(tx context.Context) error {
		var e error
		until, e = s.config.Identity.AuthorizedUntilInTransaction(tx, sub, role, s.config.Now())
		if e != nil {
			return e
		}
		current, actual, e := s.config.Store.ReadProducedAsset(tx, t.Scope, a.Reference.AssetID)
		if e != nil {
			return e
		}
		if current.Plan.RequiredRole != role || actual.TerminalHash != a.TerminalHash || !jsonEqual(actual.CanonicalPayloadJSON, a.CanonicalPayloadJSON) || !jsonEqual(actual.ResultSourceJSON, a.ResultSourceJSON) {
			return domain.ErrImageVideoConflict
		}
		actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region}, Purpose: "author_result_read", RequiredRole: role, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, SubjectExpiresAt: sub.ExpiresAt.UTC().Format(time.RFC3339Nano)}
		if role == "PLAYER" {
			actor.InstanceID = t.Scope.InstanceID
			actor.BranchID = t.Scope.BranchID
			source, e := (&PlayerMediaCommittedSource{Coordinator: s.config.Source.Coordinator, Validator: s.config.Validator}).Current(tx, t.Scope, *t.Source.Selector.World)
			if e != nil {
				if errors.Is(e, content.ErrPlaytestUnavailable) {
					return domain.ErrImageVideoNotFound
				}
				return e
			}
			sameManifest, e := imageVideoJSONEqual(source.SourceManifest, t.Source.SourceManifest)
			if e != nil {
				return e
			}
			if source.InputHash != t.Source.InputHash || !sameManifest {
				return domain.ErrImageVideoConflict
			}
			if source.ValidUntil.Before(until) {
				until = source.ValidUntil
			}
		} else {
			var creator ImageVideoCreatorSelector
			if json.Unmarshal(t.Source.Selector.Creator, &creator) != nil || s.config.Source.CreatorTargets == nil {
				return domain.ErrImageVideoUnavailable
			}
			if e = s.config.Source.CreatorTargets(tx, sub, creator.Target); e != nil {
				return e
			}
		}
		g, e := s.config.Source.Sources.LockGovernance(tx, actor, content.GenerationReadLock)
		if e != nil {
			return e
		}
		var ref content.GenerationSourceReference
		if json.Unmarshal(a.ResultSourceJSON, &ref) != nil || ref.Validate() != nil {
			return domain.ErrImageVideoConflict
		}
		record, e := s.config.Source.Sources.Read(tx, actor, ref)
		if e != nil {
			return e
		}
		if record.ResolvedState != content.GenerationAvailable || record.Metadata.OperationID != t.Receipt.OperationID || record.Metadata.Kind != content.GenerationResult || record.CurrentGovernanceEpoch != g.Revision || !jsonEqual(record.CanonicalBody, a.CanonicalPayloadJSON) {
			return domain.ErrImageVideoUnavailable
		}
		return nil
	})
	return until, e
}
func (s *ImageVideoExecutionService) LeaseProduced(ctx context.Context, sub identity.Subject, role string, q ImageVideoReadQuery) (ImageVideoReadLease, error) {
	var out ImageVideoReadLease
	if q.SchemaVersion != "2" {
		return out, domain.ErrImageVideoInvalid
	}
	t, a, e := s.locateProduced(ctx, sub, role, q.AssetID)
	if e != nil {
		return out, e
	}
	until, e := s.readProducedCurrent(ctx, sub, role, t, a)
	if e != nil {
		return out, e
	}
	now := s.config.Now().UTC()
	if limit := now.Add(15 * time.Second); limit.Before(until) {
		until = limit
	}
	if !now.Before(until) {
		return out, domain.ErrImageVideoUnavailable
	}
	var proof asset.ImageVideoByteEvidence
	if json.Unmarshal(a.ProbeJSON, &proof) != nil {
		return out, domain.ErrImageVideoConflict
	}
	resultHash, e := imageVideoJSONHash(a.CanonicalPayloadJSON)
	if e != nil {
		return out, e
	}
	out = ImageVideoReadLease{SchemaVersion: "2", Asset: a.Reference, RequiredRole: role, SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, ResultHash: resultHash, ExpiresAt: until, MIME: proof.MIME, Bytes: proof.ByteSize}
	out.Token = s.visualLeaseProof(out)
	return out, nil
}
func (s *ImageVideoExecutionService) ReadProducedRange(ctx context.Context, sub identity.Subject, role, assetID string, lease ImageVideoReadLease, start, length int64) ([]byte, error) {
	if e := s.ready(); e != nil {
		return nil, e
	}
	now := s.config.Now().UTC()
	if lease.SchemaVersion != "2" || lease.Asset.AssetID != assetID || lease.RequiredRole != role || lease.SessionEpoch != sub.SessionEpoch || lease.AuthorizationVersion != sub.AuthorizationVersion || !now.Before(lease.ExpiresAt) || lease.ExpiresAt.After(now.Add(15*time.Second)) || !hmac.Equal([]byte(lease.Token), []byte(s.visualLeaseProof(lease))) {
		return nil, identity.ErrForbidden
	}
	t, a, e := s.locateProduced(ctx, sub, role, assetID)
	if e != nil {
		return nil, e
	}
	resultHash, e := imageVideoJSONHash(a.CanonicalPayloadJSON)
	if e != nil {
		return nil, e
	}
	if a.Reference != lease.Asset || resultHash != lease.ResultHash {
		return nil, domain.ErrImageVideoConflict
	}
	if _, e = s.readProducedCurrent(ctx, sub, role, t, a); e != nil {
		return nil, e
	}
	var stage asset.ImageVideoQuarantineStage
	if json.Unmarshal(a.StageJSON, &stage) != nil || uint64(stage.Object.Bytes) != lease.Bytes {
		return nil, domain.ErrImageVideoConflict
	}
	body, e := s.config.Stages.ReadVerifiedRange(ctx, stage, start, length)
	if e != nil {
		return nil, e
	}
	if _, e = s.readProducedCurrent(ctx, sub, role, t, a); e != nil || !s.config.Now().Before(lease.ExpiresAt) {
		for i := range body {
			body[i] = 0
		}
		if e == nil {
			e = domain.ErrImageVideoUnavailable
		}
		return nil, e
	}
	return body, nil
}
