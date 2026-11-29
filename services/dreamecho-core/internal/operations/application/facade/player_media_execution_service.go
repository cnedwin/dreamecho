package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Financial transitions remain owned by the existing Commerce operation
// service, its same reservation leaf, quota allocations and CREDIT ledger.
type PlayerMediaFinancialReview struct {
	Quote                                 commerce.PerformanceQuoteRecord
	Approved                              commerce.ApprovedPerformanceQuote
	OperationActor                        commerce.PerformanceOperationActor
	CanonicalRouteJSON                    []byte
	LogicalModelKey                       string
	ModeKey, OfferKey, VoiceGrantID, MIME string
	MaxDurationMs                         uint64
}
type PlayerMediaFinancialAdmission struct {
	Write                                      commerce.PerformanceAdmissionWrite
	InputSourceJSON                            []byte
	AssignmentID, CommitKey                    string
	ControlVersion, Fence, AuthorityGeneration uint64
	DeadlineAt                                 time.Time
}
type PlayerMediaFinancialTerminal struct {
	Hash    string
	Funding json.RawMessage
}
type PlayerMediaFundingAuthority interface {
	Quote(context.Context, identity.Subject, PlayerMediaSource, PlayerMediaQuoteRequest, domain.PlayerMediaVoice, PlayerMediaRegistry, string) (json.RawMessage, error)
	Review(context.Context, identity.Subject, PlayerMediaSource, PlayerMediaCreateRequest) (PlayerMediaFinancialReview, error)
	Admit(context.Context, identity.Subject, PlayerMediaSource, PlayerMediaCreateRequest, string, string, string, domain.PlayerMediaVoice, PlayerMediaRegistry, PlayerMediaFinancialReview) (PlayerMediaFinancialAdmission, error)
	ReadWorkerCurrent(context.Context, PlayerMediaTask) error
	Commit(context.Context, PlayerMediaTask, PlayerMediaProducedAsset) (PlayerMediaFinancialTerminal, error)
	AbortUnconsumed(context.Context, PlayerMediaTask, string) (PlayerMediaFinancialTerminal, error)
}
type PlayerMediaSourceAuthority interface {
	LockGeneration(context.Context, Scope) error
	Locate(context.Context, identity.Subject, string) (Scope, error)
	Current(context.Context, Scope, PlayerMediaSelector) (PlayerMediaSource, error)
	CheckWriter(context.Context, Scope, bool) (uint64, string, error)
}
type PlayerMediaProducedAsset struct {
	Asset                 json.RawMessage
	SourceManifest        json.RawMessage
	LicenseProvenanceHash string
	ResultSourceJSON      []byte
	CanonicalPayloadJSON  []byte
}
type PlayerMediaStagedAsset interface {
	Release(context.Context) error
	Acknowledge(context.Context) error
}
type PlayerMediaAssetAuthority interface {
	DescribeStage(PlayerMediaTask, PlayerMediaRuntimeCandidate) (domain.PlayerMediaStageRecord, error)
	EraseStage(context.Context, PlayerMediaTask, domain.PlayerMediaStageRecord) error
	Stage(context.Context, PlayerMediaTask, PlayerMediaRuntimeCandidate) (PlayerMediaStagedAsset, error)
	Recover(context.Context, PlayerMediaTask) (PlayerMediaStagedAsset, PlayerMediaRuntimeCandidate, error)
	Commit(context.Context, PlayerMediaTask, PlayerMediaRuntimeCandidate, PlayerMediaStagedAsset) (PlayerMediaProducedAsset, error)
}
type PlayerMediaRuntimeInvoker interface {
	ExecuteMedia(context.Context, *PlayerMediaSendPermit) ([]byte, error)
}
type PlayerMediaPolicyAuthority interface {
	ResolveQuote(context.Context, identity.Subject, PlayerMediaSource, PlayerMediaQuoteRequest) (string, error)
}
type PlayerMediaExecutionConfig struct {
	Enabled             bool
	AdmissionUnitOfWork ports.UnitOfWork
	WorkerUnitOfWork    ports.UnitOfWork
	Store               ports.PlayerMediaExecutionStore
	Identity            *identity.Service
	Source              PlayerMediaSourceAuthority
	Policies            PlayerMediaPolicyAuthority
	Funding             PlayerMediaFundingAuthority
	Assets              PlayerMediaAssetAuthority
	Runtime             PlayerMediaRuntimeInvoker
	Validator           CanonicalValidator
	SigningKey          []byte
	WorkerID            string
	LeaseDuration       time.Duration
	Now                 func() time.Time
}
type PlayerMediaExecutionService struct{ config PlayerMediaExecutionConfig }

func NewPlayerMediaExecutionService(c PlayerMediaExecutionConfig) (*PlayerMediaExecutionService, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Enabled && (c.AdmissionUnitOfWork == nil || c.WorkerUnitOfWork == nil || c.Store == nil || c.Identity == nil || c.Source == nil || c.Policies == nil || c.Funding == nil || c.Assets == nil || c.Runtime == nil || c.Validator == nil || len(c.SigningKey) < 32 || !domain.ValidPerformancePolicyID(c.WorkerID, "worker") || c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second) {
		return nil, ErrPlayerMediaUnavailable
	}
	c.SigningKey = bytes.Clone(c.SigningKey)
	return &PlayerMediaExecutionService{config: c}, nil
}
func (s *PlayerMediaExecutionService) ready() error {
	if s == nil || !s.config.Enabled {
		return ErrPlayerMediaUnavailable
	}
	return nil
}
func (s *PlayerMediaExecutionService) transaction(ctx context.Context, u ports.UnitOfWork, scope Scope, fn func(context.Context) error) (Knowledge, error) {
	k, e := u.Within(ctx, scope, func(tx context.Context) error {
		if _, _, err := s.config.Source.CheckWriter(tx, scope, false); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		_, _, err := s.config.Source.CheckWriter(tx, scope, false)
		return err
	})
	if k == Reconciling {
		return k, errors.Join(ErrPlayerMediaUnknown, e)
	}
	if e != nil {
		return k, e
	}
	if k != Committed {
		return k, ErrPlayerMediaUnavailable
	}
	return k, nil
}
func mediaSelectionValid(q PlayerMediaSelector) bool {
	return domain.ValidPerformancePolicyID(q.SourceRunID, "run") && domain.ValidPerformancePolicyID(q.PlanID, "plan") && domain.ValidPerformancePolicyID(q.DialogueCueID, "cue") && domain.ValidPerformancePolicyID(q.SpeakerCharacterID, "character") && engineHash(q.DeliveryHash)
}
func (s *PlayerMediaExecutionService) actor(ctx context.Context, sub identity.Subject) (time.Time, error) {
	return s.config.Identity.AuthorizedUntilInTransaction(ctx, sub, "PLAYER", s.config.Now().UTC())
}
func (s *PlayerMediaExecutionService) Quote(ctx context.Context, sub identity.Subject, q PlayerMediaQuoteRequest, key string) (json.RawMessage, error) {
	if e := s.ready(); e != nil {
		return nil, e
	}
	if !mediaSelectionValid(q.Source) || q.ModeKey == "" || q.OfferKey == "" || !domain.ValidPerformancePolicyID(q.VoiceGrantID, "voicegrant") || q.MaxDurationMs < 1 || q.MaxDurationMs > 120000 || (q.MIME != "audio/wav" && q.MIME != "audio/mpeg") {
		return nil, ErrPlayerMediaInvalid
	}
	v, e := s.config.Source.Locate(ctx, sub, q.Source.SourceRunID)
	if e != nil {
		return nil, e
	}
	var out json.RawMessage
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, v, func(tx context.Context) error {
		until, e := s.actor(tx, sub)
		if e != nil {
			return e
		}
		if e := s.config.Source.LockGeneration(tx, v); e != nil {
			return e
		}
		source, e := s.config.Source.Current(tx, v, q.Source)
		if e != nil {
			return e
		}
		source.ValidUntil = mediaLeaseLimit(s.config.Now(), source.ValidUntil, until)
		model, e := s.config.Policies.ResolveQuote(tx, sub, source, q)
		if e != nil {
			return e
		}
		voice, e := s.config.Store.ReadVoice(tx, v, q.VoiceGrantID, q.Source.SpeakerCharacterID)
		if e != nil {
			return e
		}
		registry, e := s.config.Store.ReadRegistry(tx, v, model)
		if e != nil {
			return e
		}
		if e := requirePlayerMediaVoiceRegistry(tx, s.config.Store, v, voice, registry); e != nil {
			return e
		}
		if voice.ProviderProfileKey != registry.ProviderProfileKey || q.MIME != registry.MIME || q.MaxDurationMs > registry.MaxDurationMs || uint64(len(source.InputJSON)) > registry.MaxInputBytes {
			return ErrPlayerMediaUnavailable
		}
		out, e = s.config.Funding.Quote(tx, sub, source, q, voice, registry, key)
		return e
	})
	return out, e
}
func playerMediaFingerprint(q PlayerMediaCreateRequest) (string, error) {
	b, e := canonical(mustPolicyJSON(map[string]any{"kind": "dreamecho.player_media.operation.create.v1", "request": q}))
	if e != nil {
		return "", e
	}
	return domain.PerformancePolicyRawHash(b), nil
}
func (s *PlayerMediaExecutionService) Create(ctx context.Context, sub identity.Subject, q PlayerMediaCreateRequest, key string) (PlayerMediaOriginal, error) {
	if e := s.ready(); e != nil {
		return PlayerMediaOriginal{}, e
	}
	if !mediaSelectionValid(q.Source) || !domain.ValidPerformancePolicyID(q.ClientMessageID, "clientmsg") || q.Acceptance.Kind != "performance_quote" {
		return PlayerMediaOriginal{}, ErrPlayerMediaInvalid
	}
	fp, e := playerMediaFingerprint(q)
	if e != nil {
		return PlayerMediaOriginal{}, e
	}
	v, e := s.config.Source.Locate(ctx, sub, q.Source.SourceRunID)
	if e != nil {
		return PlayerMediaOriginal{}, e
	}
	var out PlayerMediaOriginal
	_, e = s.transaction(ctx, s.config.AdmissionUnitOfWork, v, func(tx context.Context) error {
		until, e := s.actor(tx, sub)
		if e != nil {
			return e
		}
		original, e := s.config.Store.InspectOriginal(tx, v, PlayerMediaOriginalQuery{IdempotencyKey: key, RequestFingerprint: fp})
		if e != nil {
			return e
		}
		if original.Kind == "located" {
			out = original
			return nil
		}
		if e := s.config.Source.LockGeneration(tx, v); e != nil {
			return e
		}
		source, e := s.config.Source.Current(tx, v, q.Source)
		if e != nil {
			return e
		}
		source.ValidUntil = mediaLeaseLimit(s.config.Now(), source.ValidUntil, until)
		review, e := s.config.Funding.Review(tx, sub, source, q)
		if e != nil {
			return e
		}
		voice, e := s.config.Store.ReadVoice(tx, v, review.VoiceGrantID, q.Source.SpeakerCharacterID)
		if e != nil {
			return e
		}
		registry, e := s.config.Store.ReadRegistry(tx, v, review.LogicalModelKey)
		if e != nil {
			return e
		}
		if e := requirePlayerMediaVoiceRegistry(tx, s.config.Store, v, voice, registry); e != nil {
			return e
		}
		if review.MIME != registry.MIME || review.MaxDurationMs > registry.MaxDurationMs || voice.ProviderProfileKey != registry.ProviderProfileKey || registry.WorkerID != s.config.WorkerID || uint64(len(source.InputJSON)) > registry.MaxInputBytes {
			return ErrPlayerMediaUnavailable
		}
		op, e := newPublicID("perfop")
		if e != nil {
			return e
		}
		taskID, e := newPublicID("job")
		if e != nil {
			return e
		}
		reservation, e := newPublicID("reservation")
		if e != nil {
			return e
		}
		admitted, e := s.config.Funding.Admit(tx, sub, source, q, key, op, reservation, voice, registry, review)
		if e != nil {
			return e
		}
		receipt := PlayerMediaReceipt{OperationID: op, TaskID: taskID, IdempotencyKey: key, RequestFingerprint: fp, AdmissionHash: admitted.Write.Admission.Metadata.ContentHash, Source: q.Source, State: "accepted", Funding: mustPolicyJSON(admitted.Write.Admission.Body.Funding), AcceptedAt: s.config.Now().UTC()}
		canonicalTask, e := canonical(mustPolicyJSON(review.Quote.Result.Quote.Terms.Task))
		if e != nil {
			return e
		}
		task := PlayerMediaTask{Scope: v, Receipt: receipt, Source: source, Voice: voice, Registry: registry, CanonicalTaskJSON: canonicalTask, CanonicalRouteJSON: bytes.Clone(review.CanonicalRouteJSON), InputSourceJSON: bytes.Clone(admitted.InputSourceJSON), AdmissionJSON: mustPolicyJSON(admitted.Write), AuthorityGeneration: admitted.AuthorityGeneration, ControlVersion: admitted.ControlVersion, Fence: admitted.Fence, AssignmentID: admitted.AssignmentID, CommitKey: admitted.CommitKey, State: "PENDING", TaskVersion: 1, DeadlineAt: admitted.DeadlineAt}
		task, e = s.config.Store.AppendTask(tx, task)
		if e != nil {
			return e
		}
		out = PlayerMediaOriginal{Kind: "located", Receipt: &task.Receipt}
		return nil
	})
	return out, e
}
func (s *PlayerMediaExecutionService) Inspect(ctx context.Context, sub identity.Subject, scope Scope, q PlayerMediaOriginalQuery) (PlayerMediaOriginal, error) {
	if e := s.ready(); e != nil {
		return PlayerMediaOriginal{}, e
	}
	if scope.TenantID != sub.TenantID || scope.PrincipalID != sub.PrincipalID || scope.Region != sub.Region {
		return PlayerMediaOriginal{}, ErrPlayerMediaInvalid
	}
	var out PlayerMediaOriginal
	_, e := s.transaction(ctx, s.config.AdmissionUnitOfWork, scope, func(tx context.Context) error {
		if _, e := s.actor(tx, sub); e != nil {
			return e
		}
		var e error
		out, e = s.config.Store.InspectOriginal(tx, scope, q)
		if e != nil {
			return e
		}
		if out.Sidecar != nil {
			if _, e = s.config.Source.Current(tx, scope, out.Sidecar.Source); e != nil {
				out.Sidecar = nil
			} else if _, e = s.config.Store.ReadVoice(tx, scope, out.Sidecar.VoiceGrantID, out.Sidecar.Source.SpeakerCharacterID); e != nil {
				out.Sidecar = nil
			}
		}
		return nil
	})
	return out, e
}

// Execute claims one durable independent task. A process crash or unknown
// consumption COMMIT can only inspect the original; it cannot mint a new permit.
func (s *PlayerMediaExecutionService) Execute(ctx context.Context, claim domain.PlayerMediaClaim) (Knowledge, error) {
	if e := s.ready(); e != nil {
		return KnownNotCommitted, e
	}
	if claim.WorkerID != s.config.WorkerID {
		return KnownNotCommitted, ErrPlayerMediaInvalid
	}
	claim.LeaseDuration = s.config.LeaseDuration
	var task PlayerMediaTask
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, claim.Scope, func(tx context.Context) error { var e error; task, e = s.config.Store.Claim(tx, claim); return e })
	if e != nil {
		return k, e
	}
	if task.HasConsumed || task.HasUnknown {
		staged, candidate, e := s.config.Assets.Recover(ctx, task)
		if e != nil {
			return s.reconcile(ctx, task)
		}
		return s.publish(ctx, task, candidate, staged)
	}
	var permit *PlayerMediaSendPermit
	k, e = s.transaction(ctx, s.config.WorkerUnitOfWork, task.Scope, func(tx context.Context) error {
		if e := s.config.Source.LockGeneration(tx, task.Scope); e != nil {
			return e
		}
		if e := s.config.Funding.ReadWorkerCurrent(tx, task); e != nil {
			return e
		}
		source, e := s.config.Source.Current(tx, task.Scope, task.Source.Selector)
		if e != nil {
			return e
		}
		if source.InputHash != task.Source.InputHash || source.TextHash != task.Source.TextHash {
			return ErrPlayerMediaConflict
		}
		task.Source = source
		voice, e := s.config.Store.ReadVoice(tx, task.Scope, task.Voice.GrantID, task.Source.Selector.SpeakerCharacterID)
		if e != nil {
			return e
		}
		if voice.ProvenanceHash != task.Voice.ProvenanceHash {
			return ErrPlayerMediaConflict
		}
		registry, e := s.config.Store.ReadRegistry(tx, task.Scope, task.Registry.LogicalModelKey)
		if e != nil {
			return e
		}
		if e := requirePlayerMediaVoiceRegistry(tx, s.config.Store, task.Scope, voice, registry); e != nil {
			return e
		}
		if registry.ConfigurationHash != task.Registry.ConfigurationHash || registry.PhysicalBindingHash != task.Registry.PhysicalBindingHash {
			return ErrPlayerMediaUnavailable
		}
		generation, writer, e := s.config.Source.CheckWriter(tx, task.Scope, false)
		if e != nil || generation != task.AuthorityGeneration || writer != task.Registry.AuthorityIdentityHash {
			return ErrAuthority
		}
		now, e := s.config.Store.ReadClock(tx)
		if e != nil {
			return e
		}
		until := mediaLeaseLimit(now, task.LeaseUntil, task.DeadlineAt, source.ValidUntil, voice.ValidUntil, registry.ValidUntil)
		if !until.After(now) {
			return ErrPlayerMediaUnavailable
		}
		attempt, e := newPublicID("routeattempt")
		if e != nil {
			return e
		}
		dispatch, e := newPublicID("dispatch")
		if e != nil {
			return e
		}
		call, e := newPublicID("providercall")
		if e != nil {
			return e
		}
		ownerHash, e := performanceScopeHash(task.Scope.TenantID, task.Scope.PrincipalID, task.Scope.Region)
		if e != nil {
			return e
		}
		var parameters struct {
			MaxDurationMs uint64 `json:"maxDurationMs"`
			MIME          string `json:"mimeType"`
		}
		var quoteTask struct {
			Parameters json.RawMessage `json:"parameters"`
		}
		if json.Unmarshal(task.CanonicalTaskJSON, &quoteTask) != nil || json.Unmarshal(quoteTask.Parameters, &parameters) != nil {
			return ErrPlayerMediaInvalid
		}
		request := PlayerMediaRuntimeRequest{SchemaVersion: "1", Input: PlayerMediaRuntimeInput{Kind: "approved_dialogue", Text: source.Text, Locale: source.Locale, Source: source.Selector, SourceManifest: source.SourceManifest, Task: task.CanonicalTaskJSON, VoiceKey: voice.ProviderVoiceKey, VoiceGrantID: voice.GrantID, LicenseProvenanceHash: voice.ProvenanceHash, MIME: parameters.MIME, MaxDurationMs: parameters.MaxDurationMs}, Authorization: PlayerMediaRuntimeAuthorization{SchemaVersion: "1", Kind: "dreamecho.player_media.tts_consumption.v1", Audience: "dreamecho-media-runtime", Permission: "player.tts.generate", OwnerScopeHash: ownerHash, OperationID: task.Receipt.OperationID, AdmissionHash: task.Receipt.AdmissionHash, TaskID: task.Receipt.TaskID, TaskHash: domain.PerformancePolicyRawHash(task.CanonicalTaskJSON), InputHash: source.InputHash, SourceManifestHash: domain.PerformancePolicyRawHash(source.SourceManifest), ConfigurationHash: registry.ConfigurationHash, PhysicalBindingHash: registry.PhysicalBindingHash, AuthorizationID: registry.AuthorizationID, AuthorizationRevision: registry.Revision, AttemptID: attempt, DispatchID: dispatch, ProviderCallID: call, ProviderIdempotencyKey: "media-once-" + stringsWithoutPrefix(call, "de_providercall_"), ProviderIdentity: registry.ProviderIdentity, ProviderModelKey: registry.ProviderModelKey, ProviderProfileKey: registry.ProviderProfileKey, WorkerID: registry.WorkerID, AssignmentID: task.AssignmentID, WriterID: registry.WriterID, ControlVersion: task.ControlVersion, ExecutionFence: task.Fence, AuthorityGeneration: task.AuthorityGeneration, ClaimID: task.ClaimID, LeaseEpoch: task.LeaseEpoch, IssuedAt: now.UTC().Format(time.RFC3339Nano), ExpiresAt: until.UTC().Format(time.RFC3339Nano), AdapterKey: domain.PlayerMediaAdapterKey}}
		request, e = sealPlayerMediaRequest(s.config.Validator, s.config.SigningKey, request)
		if e != nil {
			return e
		}
		task.DispatchID, task.ProviderCallID, task.RequestHash = dispatch, call, request.Authorization.RequestHash
		inserted, e := s.config.Store.Consume(tx, domain.PlayerMediaConsumption{Task: task, AttemptID: attempt, DispatchID: dispatch, ProviderCallID: call, ProviderIdempotencyKey: request.Authorization.ProviderIdempotencyKey, RequestHash: request.Authorization.RequestHash, CanonicalAuthorizationJSON: mustPolicyJSON(request.Authorization), CanonicalRequestJSON: request.CanonicalJSON, ExpiresAt: until})
		if e != nil {
			return e
		}
		if inserted {
			permit = &PlayerMediaSendPermit{owner: s, task: task, request: request}
		}
		return nil
	})
	if e != nil {
		if k == KnownNotCommitted {
			return s.closeUnconsumed(ctx, task, "failed_before_dispatch")
		}
		return s.reconcile(ctx, task)
	}
	if permit == nil {
		return s.reconcile(ctx, task)
	}
	raw, invokeErr := s.config.Runtime.ExecuteMedia(ctx, permit)
	if invokeErr != nil || !permit.consumed.Load() {
		return s.reconcile(ctx, task)
	}
	candidate, e := DecodePlayerMediaCandidate(s.config.Validator, raw, permit.request)
	for i := range raw {
		raw[i] = 0
	}
	if e != nil {
		return s.reconcile(ctx, task)
	}
	k, e = s.transaction(ctx, s.config.WorkerUnitOfWork, task.Scope, func(tx context.Context) error { return s.config.Store.Observe(tx, task, candidate.Transport) })
	if e != nil {
		return k, e
	}
	// Runtime observations are candidate evidence, not supplier finality or a
	// business-negative certificate. Unknown/not-sent never trigger repayment,
	// a new purchase, another route or a replacement provider call here.
	if candidate.Status != "proposed" {
		return s.reconcile(ctx, task)
	}
	defer func() {
		for i := range candidate.Bytes {
			candidate.Bytes[i] = 0
		}
	}()
	metadata, e := s.config.Assets.DescribeStage(task, candidate)
	if e != nil {
		return s.reconcile(ctx, task)
	}
	k, e = s.transaction(ctx, s.config.WorkerUnitOfWork, task.Scope, func(tx context.Context) error { return s.config.Store.RecordStage(tx, task, metadata) })
	if e != nil {
		return k, e
	}
	staged, e := s.config.Assets.Stage(ctx, task, candidate)
	if e != nil {
		return s.reconcile(ctx, task)
	}
	return s.publish(ctx, task, candidate, staged)
}
func (s *PlayerMediaExecutionService) publish(ctx context.Context, task PlayerMediaTask, candidate PlayerMediaRuntimeCandidate, staged PlayerMediaStagedAsset) (Knowledge, error) {
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, task.Scope, func(tx context.Context) error {
		if e := s.config.Source.LockGeneration(tx, task.Scope); e != nil {
			return e
		}
		if e := s.config.Funding.ReadWorkerCurrent(tx, task); e != nil {
			return e
		}
		current, e := s.config.Source.Current(tx, task.Scope, task.Source.Selector)
		if e != nil {
			return e
		}
		if current.InputHash != task.Source.InputHash {
			return ErrPlayerMediaConflict
		}
		voice, e := s.config.Store.ReadVoice(tx, task.Scope, task.Voice.GrantID, task.Source.Selector.SpeakerCharacterID)
		if e != nil || voice.ProvenanceHash != task.Voice.ProvenanceHash {
			return ErrPlayerMediaUnavailable
		}
		asset, e := s.config.Assets.Commit(tx, task, candidate, staged)
		if e != nil {
			return e
		}
		terminal, e := s.config.Funding.Commit(tx, task, asset)
		if e != nil {
			return e
		}
		sidecar := PlayerMediaSidecar{SchemaVersion: "1", OperationID: task.Receipt.OperationID, Version: 1, Source: task.Source.Selector, TextHash: task.Source.TextHash, VoiceGrantID: task.Voice.GrantID, Asset: asset.Asset, SourceManifest: asset.SourceManifest, LicenseProvenanceHash: asset.LicenseProvenanceHash, TerminalHash: terminal.Hash, CreatedAt: s.config.Now().UTC(), DurationMs: candidate.DurationMs}
		return s.config.Store.Publish(tx, task, sidecar)
	})
	// Keep a verified stage on unknown/rollback so the original can finish
	// without replaying the supplier. Only known successful publication drops
	// its metadata journal; the governed audio object remains for Range reads.
	if k == Committed && e == nil {
		_ = staged.Acknowledge(ctx)
	}
	return k, e
}
func stringsWithoutPrefix(v, p string) string {
	if len(v) >= len(p) && v[:len(p)] == p {
		return v[len(p):]
	}
	return v
}
func (s *PlayerMediaExecutionService) reconcile(ctx context.Context, t PlayerMediaTask) (Knowledge, error) {
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error { return s.config.Store.MarkReconciling(tx, t) })
	if e != nil {
		return k, e
	}
	return k, ErrPlayerMediaUnknown
}
