package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type PlayerMediaNegativeAuthority interface {
	ExcludeUnconsumed(context.Context, PlayerMediaTask, string) (commerce.PerformanceNegativeEvidence, error)
}
type PlayerMediaExistingFunding struct {
	Customer        *CustomerPerformanceService
	Quotes          *commerce.PerformanceQuoteService
	Operations      *commerce.PerformanceOperationService
	Sources         *content.GenerationSourceService
	Coordinator     *Service
	Validator       CanonicalValidator
	Negative        PlayerMediaNegativeAuthority
	FixtureBenefits bool
}

var _ PlayerMediaFundingAuthority = (*PlayerMediaExistingFunding)(nil)
var _ PlayerMediaPolicyAuthority = (*PlayerMediaExistingFunding)(nil)

func mediaCharge(sub identity.Subject, source PlayerMediaSource, intent string) commerce.ChargeActor {
	return commerce.ChargeActor{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region, InstanceID: source.Scope.InstanceID, BranchID: source.Scope.BranchID, RequiredRole: "PLAYER", SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, Intent: intent, PurposeKind: "world_derivative"}
}
func mediaOperationActor(sub identity.Subject, source PlayerMediaSource) (commerce.PerformanceOperationActor, error) {
	// Explicit PLAYER fields survive the shared value-type extension; a legacy
	// AUTHOR-only build must fail closed rather than silently drop world scope.
	var a commerce.PerformanceOperationActor
	b := mustPolicyJSON(map[string]any{"tenantId": sub.TenantID, "principalId": sub.PrincipalID, "region": sub.Region, "instanceId": source.Scope.InstanceID, "branchId": source.Scope.BranchID, "requiredRole": "PLAYER", "sessionEpoch": sub.SessionEpoch, "authorizationVersion": sub.AuthorizationVersion, "subjectExpiresAt": sub.ExpiresAt.UTC().Format(time.RFC3339Nano), "intent": "operation_create"})
	if json.Unmarshal(b, &a) != nil {
		return a, ErrPlayerMediaInvalid
	}
	var check map[string]any
	if json.Unmarshal(mustPolicyJSON(a), &check) != nil || check["instanceId"] != source.Scope.InstanceID || check["branchId"] != source.Scope.BranchID {
		return a, ErrPlayerMediaUnavailable
	}
	return a, nil
}
func (s *PlayerMediaExistingFunding) current(ctx context.Context, sub identity.Subject, source PlayerMediaSource, request commerce.PerformanceQuoteRequest) (commerce.ApprovedPerformanceQuote, domain.PerformancePolicyDefinitionV1, error) {
	var definition domain.PerformancePolicyDefinitionV1
	if s == nil || s.Customer == nil || s.Quotes == nil || s.Coordinator == nil {
		return commerce.ApprovedPerformanceQuote{}, definition, ErrPlayerMediaUnavailable
	}
	owner := Scope{TenantID: source.Scope.TenantID, PrincipalID: source.Scope.PrincipalID, Region: source.Scope.Region}
	if e := s.Customer.LockPublishedPolicyRead(ctx, owner); e != nil {
		return commerce.ApprovedPerformanceQuote{}, definition, e
	}
	funding, e := s.Quotes.ReadFundingInputs(ctx, mediaCharge(sub, source, "quote_create"))
	if e != nil {
		return commerce.ApprovedPerformanceQuote{}, definition, e
	}
	catalog, policy, e := s.Customer.Current(ctx, owner)
	if e != nil {
		return commerce.ApprovedPerformanceQuote{}, definition, e
	}
	approved, e := approvedPerformanceRetailQuote(catalog, policy, funding, request)
	if e != nil {
		return approved, definition, e
	}
	if policy == nil || json.Unmarshal(policy.DefinitionJSON, &definition) != nil {
		return approved, definition, ErrPlayerMediaUnavailable
	}
	actual, e := s.Coordinator.authority(ctx, source.Scope, false)
	if e != nil {
		return approved, definition, e
	}
	approved.AuthorityGeneration, approved.AuthorityEvidenceHash = actual.Generation, actual.EvidenceHash
	approved.AllowDevelopmentFixtureBenefits = s.FixtureBenefits
	until := mediaLeaseLimit(s.Coordinator.config.Now(), source.ValidUntil, sub.ExpiresAt)
	if approved.AdmissionValidUntil == nil || until.Before(*approved.AdmissionValidUntil) {
		approved.AdmissionValidUntil = &until
	}
	return approved, definition, nil
}
func mediaQuoteRequest(source PlayerMediaSource, q PlayerMediaQuoteRequest, owner string) commerce.PerformanceQuoteRequest {
	mode := q.ModeKey
	return commerce.PerformanceQuoteRequest{OwnerScopeHash: owner, CatalogTag: q.CatalogTag, PreferenceTag: q.PreferenceTag, EntitlementRevision: q.EntitlementRevision, Task: commerce.PerformanceQuoteTask{Purpose: mustPolicyJSON(map[string]any{"kind": "world_derivative", "branchId": source.Scope.BranchID, "sourceRunId": source.Selector.SourceRunID, "source": json.RawMessage(source.DeliverySource), "approvedCueId": source.Selector.DialogueCueID, "locale": source.Locale}), Selection: commerce.PerformanceOfferSelection{Capability: "chat_tts", ModeKey: &mode, OfferKey: q.OfferKey}, Quantity: 1, InputHash: source.InputHash, InputCanonicalBytes: uint64(len(source.InputJSON)), Parameters: mustPolicyJSON(map[string]any{"kind": "speech", "voiceGrantId": q.VoiceGrantID, "maxDurationMs": q.MaxDurationMs, "mimeType": q.MIME})}}
}
func selectPlayerMediaPrimary(definition domain.PerformancePolicyDefinitionV1, task commerce.PerformanceQuoteTask) (domain.PerformanceModelV1, domain.PerformanceRouteV1, error) {
	var model domain.PerformanceModelV1
	var route domain.PerformanceRouteV1
	if task.Selection.Capability != "chat_tts" || task.Selection.ModeKey == nil {
		return model, route, ErrPlayerMediaInvalid
	}
	if _, e := domain.NewPerformancePolicy(definition); e != nil {
		return model, route, e
	}
	key := ""
	for _, offer := range definition.Offers {
		if offer.Key == task.Selection.OfferKey && offer.Capability == domain.PerformanceChatTTS && offer.Enabled && offer.UserSelectable {
			key = offer.RouteKey
		}
	}
	for _, r := range definition.Routes {
		if r.Key == key && r.Capability == domain.PerformanceChatTTS {
			route = r
		}
	}
	for _, m := range definition.Models {
		if m.Key == route.PrimaryModelKey && m.Capability == domain.PerformanceChatTTS && m.Enabled {
			model = m
		}
	}
	if model.Key == "" || route.Key == "" {
		return model, route, ErrPlayerMediaUnavailable
	}
	return model, route, nil
}
func (s *PlayerMediaExistingFunding) ResolveQuote(ctx context.Context, sub identity.Subject, source PlayerMediaSource, q PlayerMediaQuoteRequest) (string, error) {
	owner, e := performanceScopeHash(sub.TenantID, sub.PrincipalID, sub.Region)
	if e != nil {
		return "", e
	}
	request := mediaQuoteRequest(source, q, owner)
	_, definition, e := s.current(ctx, sub, source, request)
	if e != nil {
		return "", e
	}
	model, _, e := selectPlayerMediaPrimary(definition, request.Task)
	return model.Key, e
}
func (s *PlayerMediaExistingFunding) Quote(ctx context.Context, sub identity.Subject, source PlayerMediaSource, q PlayerMediaQuoteRequest, voice domain.PlayerMediaVoice, registry PlayerMediaRegistry, key string) (json.RawMessage, error) {
	owner, e := performanceScopeHash(sub.TenantID, sub.PrincipalID, sub.Region)
	if e != nil {
		return nil, e
	}
	request := mediaQuoteRequest(source, q, owner)
	approved, definition, e := s.current(ctx, sub, source, request)
	if e != nil {
		return nil, e
	}
	model, _, e := selectPlayerMediaPrimary(definition, request.Task)
	if e != nil {
		return nil, e
	}
	if model.Key != registry.LogicalModelKey || model.ProviderProfileKey != registry.ProviderProfileKey || model.ProviderModelKey != registry.ProviderModelKey || voice.ProviderProfileKey != registry.ProviderProfileKey {
		return nil, ErrPlayerMediaUnavailable
	}
	until := mediaLeaseLimit(s.Coordinator.config.Now(), voice.ValidUntil, registry.ValidUntil, source.ValidUntil, sub.ExpiresAt)
	if approved.AdmissionValidUntil == nil || until.Before(*approved.AdmissionValidUntil) {
		approved.AdmissionValidUntil = &until
	}
	command, e := s.Quotes.DecodeCreate(mustPolicyJSON(request), key, "performance_quote.create")
	if e != nil {
		return nil, e
	}
	result, e := s.Quotes.IssueQuote(ctx, mediaCharge(sub, source, "quote_create"), command, approved)
	if e != nil {
		return nil, e
	}
	return bytes.Clone(result.CanonicalResponseJSON), nil
}
func (s *PlayerMediaExistingFunding) Review(ctx context.Context, sub identity.Subject, source PlayerMediaSource, q PlayerMediaCreateRequest) (PlayerMediaFinancialReview, error) {
	var out PlayerMediaFinancialReview
	if s == nil || s.Operations == nil {
		return out, ErrPlayerMediaUnavailable
	}
	actor, e := mediaOperationActor(sub, source)
	if e != nil {
		return out, e
	}
	quote, e := s.Operations.ReadQuoteForAcceptance(ctx, actor, q.Acceptance.QuoteID)
	if e != nil {
		return out, e
	}
	task := quote.Result.Quote.Terms.Task
	var p struct {
		Kind, BranchID, SourceRunID, ApprovedCueID, Locale string
		Source                                             json.RawMessage
	}
	var parameters struct {
		Kind, VoiceGrantID, MimeType string
		MaxDurationMs                uint64
	}
	if json.Unmarshal(task.Purpose, &p) != nil || json.Unmarshal(task.Parameters, &parameters) != nil || p.Kind != "world_derivative" || p.BranchID != source.Scope.BranchID || p.SourceRunID != source.Selector.SourceRunID || p.ApprovedCueID != source.Selector.DialogueCueID || p.Locale != source.Locale || jsonHash(p.Source) != jsonHash(source.DeliverySource) || task.InputHash != source.InputHash || task.InputCanonicalBytes != uint64(len(source.InputJSON)) || task.Selection.Capability != "chat_tts" || task.Selection.ModeKey == nil || parameters.Kind != "speech" {
		return out, ErrPlayerMediaConflict
	}
	approved, definition, e := s.current(ctx, sub, source, quote.Command.Request)
	if e != nil {
		return out, e
	}
	model, route, e := selectPlayerMediaPrimary(definition, task)
	if e != nil {
		return out, e
	}
	frozen, e := canonical(mustPolicyJSON(map[string]any{"schemaVersion": "1", "sourcePolicy": approved.SourcePolicy, "selection": task.Selection, "route": route, "model": model}))
	if e != nil {
		return out, e
	}
	if quote.Result.Quote.Metadata.ETag != q.Acceptance.QuoteTag || quote.Result.Quote.Terms.Price.PriceVersion != q.Acceptance.PriceVersion || domain.PerformancePolicyRawHash(mustCanonicalPolicyJSON(task)) != q.Acceptance.TaskHash {
		return out, ErrPlayerMediaConflict
	}
	return PlayerMediaFinancialReview{Quote: quote, Approved: approved, OperationActor: actor, CanonicalRouteJSON: frozen, LogicalModelKey: model.Key, ModeKey: *task.Selection.ModeKey, OfferKey: task.Selection.OfferKey, VoiceGrantID: parameters.VoiceGrantID, MIME: parameters.MimeType, MaxDurationMs: parameters.MaxDurationMs}, nil
}
func mustCanonicalPolicyJSON(v any) []byte { b, _ := canonical(mustPolicyJSON(v)); return b }
func playerMediaGenerationActor(sub identity.Subject, source PlayerMediaSource) (content.GenerationSourceActor, error) {
	a := content.GenerationSourceActor{Scope: content.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, Region: sub.Region}, Purpose: "input_intake", SessionEpoch: sub.SessionEpoch, AuthorizationVersion: sub.AuthorizationVersion, SubjectExpiresAt: sub.ExpiresAt.UTC().Format(time.RFC3339Nano)}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(mustPolicyJSON(a), &fields)
	fields["RequiredRole"] = mustPolicyJSON("PLAYER")
	fields["InstanceID"] = mustPolicyJSON(source.Scope.InstanceID)
	fields["BranchID"] = mustPolicyJSON(source.Scope.BranchID)
	if json.Unmarshal(mustPolicyJSON(fields), &a) != nil {
		return a, ErrPlayerMediaInvalid
	}
	var checked map[string]any
	_ = json.Unmarshal(mustPolicyJSON(a), &checked)
	if checked["RequiredRole"] != "PLAYER" || checked["InstanceID"] != source.Scope.InstanceID || checked["BranchID"] != source.Scope.BranchID {
		return a, ErrPlayerMediaUnavailable
	}
	return a, nil
}
func playerMediaWorldDependency(source PlayerMediaSource) (content.GenerationDependencyReference, error) {
	var d content.GenerationDependencyReference
	world := map[string]any{"instanceId": source.Scope.InstanceID, "branchId": source.Scope.BranchID, "source": json.RawMessage(source.DeliverySource), "sourceManifest": json.RawMessage(source.SourceManifest), "sourceRunId": source.Selector.SourceRunID, "turnId": source.TurnID, "planId": source.Selector.PlanID, "deliveryHash": source.Selector.DeliveryHash, "approvedCueId": source.Selector.DialogueCueID, "speakerCharacterId": source.Selector.SpeakerCharacterID, "textHash": source.TextHash}
	if json.Unmarshal(mustPolicyJSON(map[string]any{"kind": "world_delivery", "worldSource": world}), &d) != nil {
		return d, ErrPlayerMediaInvalid
	}
	var checked map[string]any
	_ = json.Unmarshal(mustPolicyJSON(d), &checked)
	if checked["worldSource"] == nil {
		return d, ErrPlayerMediaUnavailable
	}
	return d, nil
}
func (s *PlayerMediaExistingFunding) Admit(ctx context.Context, sub identity.Subject, source PlayerMediaSource, q PlayerMediaCreateRequest, key, operation, reservation string, voice domain.PlayerMediaVoice, registry PlayerMediaRegistry, review PlayerMediaFinancialReview) (PlayerMediaFinancialAdmission, error) {
	var out PlayerMediaFinancialAdmission
	if s.Sources == nil || s.Operations == nil {
		return out, ErrPlayerMediaUnavailable
	}
	a, e := playerMediaGenerationActor(sub, source)
	if e != nil {
		return out, e
	}
	g, e := s.Sources.LockGovernance(ctx, a, content.GenerationWriteLock)
	if e != nil {
		return out, e
	}
	dependency, e := playerMediaWorldDependency(source)
	if e != nil {
		return out, e
	}
	sourceID, e := newPublicID("gensource")
	if e != nil {
		return out, e
	}
	write, e := s.Sources.PrepareSource(a, sourceID, operation, content.GenerationInput, source.InputJSON, []content.GenerationDependencyReference{dependency}, g.Revision)
	if e != nil {
		return out, e
	}
	record, e := s.Sources.Write(ctx, a, write)
	if e != nil {
		return out, e
	}
	witness, e := authorGenerationContentWitness(record)
	if e != nil {
		return out, e
	}
	owner, e := performanceScopeHash(sub.TenantID, sub.PrincipalID, sub.Region)
	if e != nil {
		return out, e
	}
	command, e := s.Operations.DecodeAccept(mustPolicyJSON(map[string]any{"ownerScopeHash": owner, "acceptance": q.Acceptance, "input": json.RawMessage(source.InputJSON)}), key)
	if e != nil {
		return out, e
	}
	assignment, e := newPublicID("assignment")
	if e != nil {
		return out, e
	}
	commit, e := newPublicID("commit")
	if e != nil {
		return out, e
	}
	authority, e := s.Coordinator.authority(ctx, source.Scope, false)
	if e != nil {
		return out, e
	}
	now := s.Coordinator.config.Now().UTC()
	deadline := mediaLeaseLimit(now, source.ValidUntil, voice.ValidUntil, registry.ValidUntil, sub.ExpiresAt)
	control := commerce.PerformanceControlWitness{OperationID: operation, CommitKey: commit, ExecutionDeadlineAt: deadline.Format(time.RFC3339Nano), Status: "accepted", ControlVersion: 1, Fence: 1, AuthorityGeneration: authority.Generation, WriterID: registry.WriterID, WorkerID: registry.WorkerID, AssignmentID: assignment, AssignedServiceLogin: registry.ExecutionLogin, WriterEvidenceHash: authority.EvidenceHash}
	approved := commerce.ApprovedPerformanceAdmission{OperationID: operation, ReservationID: reservation, QuotePrivateHash: review.Quote.PrivateHash, Source: review.Approved, Input: witness, Readiness: commerce.PerformanceExecutionReadinessWitness{OwnerScopeHash: owner, Capability: "chat_tts", OfferKey: review.OfferKey, ExecutionKind: "production", ConfigurationHash: registry.ConfigurationHash, EvidenceHash: domain.PerformancePolicyRawHash(mustCanonicalPolicyJSON(registry)), ValidUntil: deadline.Format(time.RFC3339Nano)}, Control: control, AdmissionValidUntil: deadline.Format(time.RFC3339Nano)}
	accepted, e := s.Operations.Accept(ctx, review.OperationActor, command, approved)
	if e != nil {
		return out, e
	}
	return PlayerMediaFinancialAdmission{Write: accepted, InputSourceJSON: mustPolicyJSON(record.Metadata.Reference), AssignmentID: assignment, CommitKey: commit, ControlVersion: 1, Fence: 1, AuthorityGeneration: authority.Generation, DeadlineAt: deadline}, nil
}
func mediaFinancialWorker(task PlayerMediaTask) commerce.PerformanceTerminalActor {
	return commerce.PerformanceTerminalActor{TenantID: task.Scope.TenantID, PrincipalID: task.Scope.PrincipalID, Region: task.Scope.Region, OperationID: task.Receipt.OperationID, WorkerID: task.Registry.WorkerID, AssignmentID: task.AssignmentID, AssignedServiceLogin: task.Registry.ExecutionLogin, WriterID: task.Registry.WriterID, ControlVersion: task.ControlVersion, Fence: task.Fence, AuthorityGeneration: task.AuthorityGeneration, WriterEvidenceHash: task.Registry.AuthorityIdentityHash}
}
func (s *PlayerMediaExistingFunding) ReadWorkerCurrent(ctx context.Context, t PlayerMediaTask) error {
	if s == nil || s.Operations == nil {
		return ErrPlayerMediaUnavailable
	}
	current, e := s.Operations.ReadWorkerCurrent(ctx, mediaFinancialWorker(t), t.Receipt.OperationID)
	if e != nil {
		return e
	}
	if current.Admission.AdmissionHash != t.Receipt.AdmissionHash || current.Control.Fence != t.Fence || current.Control.AuthorityGeneration != t.AuthorityGeneration {
		return ErrPlayerMediaConflict
	}
	return nil
}
func mediaGenerationWorker(t PlayerMediaTask, purpose string) content.GenerationSourceActor {
	return content.GenerationSourceActor{Scope: content.Scope{TenantID: t.Scope.TenantID, PrincipalID: t.Scope.PrincipalID, Region: t.Scope.Region}, Purpose: purpose, Worker: &content.GenerationWorkerWitness{OperationID: t.Receipt.OperationID, ServiceLogin: t.Registry.ExecutionLogin, WorkerID: t.Registry.WorkerID, AssignmentID: t.AssignmentID, WriterID: t.Registry.WriterID, Fence: t.Fence, ControlVersion: t.ControlVersion, AuthorityGeneration: t.AuthorityGeneration, AuthorityEvidenceHash: t.Registry.AuthorityIdentityHash}}
}
func (s *PlayerMediaExistingFunding) Commit(ctx context.Context, t PlayerMediaTask, asset PlayerMediaProducedAsset) (PlayerMediaFinancialTerminal, error) {
	var out PlayerMediaFinancialTerminal
	if s == nil || s.Sources == nil || s.Operations == nil {
		return out, ErrPlayerMediaUnavailable
	}
	a := mediaGenerationWorker(t, "result_prepare")
	g, e := s.Sources.LockGovernance(ctx, a, content.GenerationWriteLock)
	if e != nil {
		return out, e
	}
	var inputRef content.GenerationSourceReference
	if json.Unmarshal(t.InputSourceJSON, &inputRef) != nil {
		return out, ErrPlayerMediaInvalid
	}
	resultID, e := newPublicID("perfresult")
	if e != nil {
		return out, e
	}
	sourceID, e := newPublicID("gensource")
	if e != nil {
		return out, e
	}
	prepared, e := s.Sources.PrepareSource(a, sourceID, t.Receipt.OperationID, content.GenerationResult, asset.CanonicalPayloadJSON, []content.GenerationDependencyReference{{Kind: "generation_source", Source: &inputRef}}, g.Revision)
	if e != nil {
		return out, e
	}
	result, e := s.Sources.Write(ctx, a, prepared)
	if e != nil {
		return out, e
	}
	inputActor := mediaGenerationWorker(t, "worker_input")
	input, e := s.Sources.Read(ctx, inputActor, inputRef)
	if e != nil {
		return out, e
	}
	inputWitness, e := authorGenerationContentWitness(input)
	if e != nil {
		return out, e
	}
	resultWitness, e := authorGenerationContentWitness(result)
	if e != nil {
		return out, e
	}
	ref := commerce.PerformanceGeneratedResultReference{ResultID: resultID, Kind: "media", Source: resultWitness.Source, ContentHash: resultWitness.Source.ContentHash, CanonicalBytes: resultWitness.CanonicalBytes}
	manifest, e := commerce.PerformanceGenerationManifestHash(t.Receipt.OperationID, inputWitness.Source, ref, resultWitness.DependencyManifestHash)
	if e != nil {
		return out, e
	}
	worker := mediaFinancialWorker(t)
	control, e := s.Operations.PrepareResult(ctx, worker, ref, manifest)
	if e != nil {
		return out, e
	}
	worker.ControlVersion = control.ControlVersion
	t.ControlVersion = control.ControlVersion
	input, e = s.Sources.Read(ctx, mediaGenerationWorker(t, "worker_input"), inputRef)
	if e != nil {
		return out, e
	}
	result, e = s.Sources.Read(ctx, mediaGenerationWorker(t, "worker_result"), result.Metadata.Reference)
	if e != nil {
		return out, e
	}
	inputWitness, e = authorGenerationContentWitness(input)
	if e != nil {
		return out, e
	}
	resultWitness, e = authorGenerationContentWitness(result)
	if e != nil {
		return out, e
	}
	p, e := s.Operations.PrepareTerminal(ctx, worker, commerce.ApprovedPerformanceTerminal{Kind: "committed", Input: inputWitness, Result: &ref, ResultWitness: &resultWitness, GenerationManifestHash: manifest, CanonicalResultJSON: asset.CanonicalPayloadJSON})
	if e != nil {
		return out, e
	}
	terminal, e := s.Operations.CommitPrepared(ctx, worker, p)
	if e != nil {
		return out, e
	}
	var body struct{ Funding json.RawMessage }
	if json.Unmarshal(terminal.Body, &body) != nil {
		return out, ErrInconsistent
	}
	return PlayerMediaFinancialTerminal{Hash: terminal.Metadata.ContentHash, Funding: body.Funding}, nil
}
func (s *PlayerMediaExistingFunding) AbortUnconsumed(ctx context.Context, t PlayerMediaTask, reason string) (PlayerMediaFinancialTerminal, error) {
	var out PlayerMediaFinancialTerminal
	if s == nil || s.Negative == nil || s.Operations == nil {
		return out, ErrPlayerMediaUnavailable
	}
	negative, e := s.Negative.ExcludeUnconsumed(ctx, t, reason)
	if e != nil {
		return out, e
	}
	worker := mediaFinancialWorker(t)
	p, e := s.Operations.PrepareTerminal(ctx, worker, commerce.ApprovedPerformanceTerminal{Kind: "aborted", Negative: &negative})
	if e != nil {
		return out, e
	}
	terminal, e := s.Operations.CommitPrepared(ctx, worker, p)
	if e != nil {
		return out, e
	}
	var body struct{ Funding json.RawMessage }
	if json.Unmarshal(terminal.Body, &body) != nil {
		return out, ErrInconsistent
	}
	return PlayerMediaFinancialTerminal{Hash: terminal.Metadata.ContentHash, Funding: body.Funding}, nil
}
