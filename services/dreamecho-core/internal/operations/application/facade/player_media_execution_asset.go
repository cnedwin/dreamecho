package facade

import (
	"context"
	"encoding/json"

	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type PlayerMediaAssetBridge struct{ Service *asset.GeneratedService }

func (a *PlayerMediaAssetBridge) DescribeStage(t PlayerMediaTask, c PlayerMediaRuntimeCandidate) (domain.PlayerMediaStageRecord, error) {
	g, e := mediaStageIdentity(t)
	if e != nil || c.ProviderCallID != t.ProviderCallID || c.RequestHash != t.RequestHash || !engineHash(c.ContentHash) || len(c.Bytes) < 1 {
		return domain.PlayerMediaStageRecord{}, ErrPlayerMediaInvalid
	}
	return domain.PlayerMediaStageRecord{IdentityHash: g.IdentityHash, ObjectVersionID: "media_" + g.IdentityHash[7:], ContentHash: c.ContentHash, Bytes: uint64(len(c.Bytes)), MIME: c.MIME, DurationMs: c.DurationMs}, nil
}
func (a *PlayerMediaAssetBridge) EraseStage(ctx context.Context, t PlayerMediaTask, r domain.PlayerMediaStageRecord) error {
	g, e := mediaStageIdentity(t)
	if e != nil || g.IdentityHash != r.IdentityHash || r.ObjectVersionID != "media_"+g.IdentityHash[7:] {
		return ErrPlayerMediaInvalid
	}
	g.Object.ObjectVersionID = r.ObjectVersionID
	return a.Service.Release(ctx, g)
}

type playerMediaStaged struct {
	owner *asset.GeneratedService
	stage asset.GeneratedStage
}

func (p *playerMediaStaged) Release(ctx context.Context) error { return p.owner.Release(ctx, p.stage) }
func (p *playerMediaStaged) Acknowledge(ctx context.Context) error {
	return p.owner.Acknowledge(ctx, p.stage)
}
func mediaStageIdentity(t PlayerMediaTask) (asset.GeneratedStage, error) {
	b, e := canonical(mustPolicyJSON(map[string]any{"kind": "dreamecho.player_media.stage.v1", "scope": t.Scope, "operationId": t.Receipt.OperationID, "providerCallId": t.ProviderCallID, "requestHash": t.RequestHash, "configurationHash": t.Registry.ConfigurationHash, "inputHash": t.Source.InputHash, "voiceProvenanceHash": t.Voice.ProvenanceHash}))
	if e != nil || !domain.ValidPerformancePolicyID(t.ProviderCallID, "providercall") || !engineHash(t.RequestHash) {
		return asset.GeneratedStage{}, ErrPlayerMediaInvalid
	}
	return asset.GeneratedStage{IdentityHash: domain.PerformancePolicyRawHash(b), OperationID: t.Receipt.OperationID, ProviderCallID: t.ProviderCallID, RequestHash: t.RequestHash, ConfigurationHash: t.Registry.ConfigurationHash, InputHash: t.Source.InputHash, VoiceProvenanceHash: t.Voice.ProvenanceHash}, nil
}
func (a *PlayerMediaAssetBridge) Stage(ctx context.Context, t PlayerMediaTask, c PlayerMediaRuntimeCandidate) (PlayerMediaStagedAsset, error) {
	if a == nil || a.Service == nil || c.Status != "proposed" || c.OperationID != t.Receipt.OperationID || c.ProviderCallID != t.ProviderCallID || c.RequestHash != t.RequestHash || c.ConfigurationHash != t.Registry.ConfigurationHash {
		return nil, ErrPlayerMediaInvalid
	}
	g, e := mediaStageIdentity(t)
	if e != nil {
		return nil, e
	}
	g.MIME, g.DurationMs, g.Object.ContentHash = c.MIME, c.DurationMs, c.ContentHash
	g, e = a.Service.Stage(ctx, g, c.Bytes)
	if e != nil {
		return nil, e
	}
	return &playerMediaStaged{owner: a.Service, stage: g}, nil
}
func (a *PlayerMediaAssetBridge) Recover(ctx context.Context, t PlayerMediaTask) (PlayerMediaStagedAsset, PlayerMediaRuntimeCandidate, error) {
	var c PlayerMediaRuntimeCandidate
	if a == nil || a.Service == nil {
		return nil, c, ErrPlayerMediaUnavailable
	}
	g, e := mediaStageIdentity(t)
	if e != nil {
		return nil, c, e
	}
	g, e = a.Service.Recover(ctx, g)
	if e != nil {
		return nil, c, e
	}
	c = PlayerMediaRuntimeCandidate{SchemaVersion: "1", Status: "proposed", OperationID: g.OperationID, ProviderCallID: g.ProviderCallID, RequestHash: g.RequestHash, ConfigurationHash: g.ConfigurationHash, MIME: g.MIME, ContentHash: g.Object.ContentHash, DurationMs: g.DurationMs, Transport: domain.PlayerMediaObservation{OperationID: g.OperationID, ProviderCallID: g.ProviderCallID, RequestHash: g.RequestHash, State: "complete", ResponseHash: g.Object.ContentHash, ResponseBytes: uint64(g.Object.Bytes), MIME: g.MIME, Reason: "complete"}}
	return &playerMediaStaged{owner: a.Service, stage: g}, c, nil
}
func (a *PlayerMediaAssetBridge) Commit(ctx context.Context, t PlayerMediaTask, c PlayerMediaRuntimeCandidate, staged PlayerMediaStagedAsset) (PlayerMediaProducedAsset, error) {
	var out PlayerMediaProducedAsset
	p, ok := staged.(*playerMediaStaged)
	if a == nil || a.Service == nil || !ok || p.owner != a.Service || p.stage.OperationID != t.Receipt.OperationID || p.stage.ProviderCallID != t.ProviderCallID || p.stage.RequestHash != t.RequestHash || p.stage.Object.ContentHash != c.ContentHash || p.stage.DurationMs != c.DurationMs || p.stage.MIME != c.MIME {
		return out, ErrPlayerMediaInvalid
	}
	cmd := asset.GeneratedCommit{Scope: asset.Scope{TenantID: t.Scope.TenantID, PrincipalID: t.Scope.PrincipalID, Region: t.Scope.Region, InstanceID: t.Scope.InstanceID, BranchID: t.Scope.BranchID}, OperationID: t.Receipt.OperationID, TaskID: t.Receipt.TaskID, ClaimID: t.ClaimID, LeaseEpoch: t.LeaseEpoch, Stage: p.stage, VoiceGrantID: t.Voice.GrantID, LicensorPrincipalID: t.Voice.OwnerPrincipalID, OriginalLicenseID: t.Voice.LicenseID, OriginalLicenseVersion: t.Voice.LicenseVersion, AuthorizationID: t.Registry.AuthorizationID, AuthorizationRevision: t.Registry.Revision, ManifestID: t.Source.ManifestID, SourceID: t.Source.DeliverySourceID, SourceRevision: t.Source.DeliverySourceRevision, SourceManifest: t.Source.SourceManifest, Audience: t.Source.Audience, TextHash: t.Source.TextHash}
	receipt, provenance, e := a.Service.Commit(ctx, cmd)
	if e != nil {
		return out, e
	}
	body, e := asset.GeneratedPayload(receipt.Reference, t.Source.SourceManifest, provenance, c.MIME, c.DurationMs, uint64(p.stage.Object.Bytes), c.ProviderCallID, c.RequestHash, t.Voice.GrantID, t.Source.TextHash)
	if e != nil {
		return out, e
	}
	out = PlayerMediaProducedAsset{Asset: mustPolicyJSON(receipt.Reference), SourceManifest: json.RawMessage(t.Source.SourceManifest), LicenseProvenanceHash: provenance, CanonicalPayloadJSON: body}
	return out, nil
}
