package facade

import (
	"context"
	"crypto/rand"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/base32"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// WorldEntryResolver supplies a Content-authorized immutable setup and a real
// compatibility decision. Missing production Content authority fails closed.
type WorldEntry struct {
	Setup             world.SetupCommand
	CompatibilityJSON []byte
}
type WorldEntryResolver interface {
	ResolveWorld(context.Context, identity.Subject, []byte) (WorldEntry, error)
}
type PublicQuoteIssuer interface {
	InspectQuote(context.Context, Scope, string, []byte) ([]byte, error)
	IssueQuote(context.Context, Scope, string, []byte) ([]byte, error)
}
type CanonicalValidator interface{ Validate(string, []byte) error }
type PublicPresentationAdmitter interface {
	Admit([]byte, []byte) ([]byte, error)
}
type PublicCoreConfig struct {
	RetailPurchaseAuthority ports.RetailPurchaseAuthorityStore
	BIAsyncStore            ports.BIAsyncStore
	CommunityAuthority      ports.CommunityAuthorityStore
	PublicationUGC          *content.PublicationUGCService
	UsageAnalytics          ports.UsageAnalyticsStore
	// Explicit private TxA foundation; nil leaves retail turn acceptance closed.
	PlayerRetailTurns *PlayerRetailTurnService
	UnitOfWork        ports.UnitOfWork
	// The two AUTHOR writes may use an independently registered execution login.
	// This is still a current-AUTHOR guarded public transaction, never a worker
	// permit. Read-only routes retain UnitOfWork; nil preserves default wiring.
	AuthorGenerationWriteUnitOfWork    ports.UnitOfWork
	PerformancePolicies                *PerformancePolicyCatalogService
	CustomerPerformance                *CustomerPerformanceService
	PerformanceAccounts                *commerce.PerformanceAccountService
	PerformanceQuotes                  *commerce.PerformanceQuoteService
	PerformanceOperations              *commerce.PerformanceOperationService
	GenerationSources                  *content.GenerationSourceService
	GenerationAdoptions                *content.GenerationAdoptionService
	AuthorGenerationAdmitter           PublicAuthorGenerationAdmitter
	AuthorGenerationCanceller          PublicAuthorGenerationCanceller
	AuthorGenerationReadinessInspector PublicAuthorGenerationReadinessInspector
	PerformanceQuoteFixtureBenefits    bool
	Content                            *content.Service
	WorldSourceArchives                *content.WorldSourceArchiveService
	Characters                         *content.CharacterService
	DraftCatalog                       *content.DraftCatalogService
	Identity                           *identity.Service
	World                              *world.Service
	Memory                             *memory.Service
	Preferences                        *memory.PreferenceService
	Coordinator                        *Service
	Commerce                           *commerce.Service
	WalletCurrency                     string
	PresentationAdmitter               PublicPresentationAdmitter
	WorldEntries                       WorldEntryResolver
	Quotes                             PublicQuoteIssuer
	Validator                          CanonicalValidator
	StreamCursors                      StreamCursorCodec
	PrivatePlaytestEnabled             bool
	EntryGate                          *PrivatePlaytestGate
	// OnAccepted may schedule an already-durable job. A notification failure never
	// changes a committed TxA to failed and never releases its reservation.
	OnAccepted           func(context.Context, Scope, interaction.Accepted)
	AdditionalOperations PublicApplication
}
type PublicCore struct{ config PublicCoreConfig }

func NewPublicCore(c PublicCoreConfig) *PublicCore { return &PublicCore{c} }
func unavailable() error {
	return PublicFailure{Status: 503, Code: "DREAMECHO_SERVICE_UNAVAILABLE", Retryable: false}
}
func newPublicID(kind string) (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return "de_" + kind + "_" + base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(b[:]), nil
}
func jsonResponse(status int, value any) (PublicResponse, error) {
	raw, e := json.Marshal(value)
	if e != nil {
		return PublicResponse{}, e
	}
	return PublicResponse{Status: status, Body: raw}, nil
}
func publicError(err error) error {
	if err == nil {
		return nil
	}
	var detailed DetailedPublicFailure
	if errors.As(err, &detailed) {
		return detailed
	}
	var typed PublicFailure
	if errors.As(err, &typed) {
		return typed
	}
	switch {
	case errors.Is(err, interaction.ErrPlaytestTurnLimit):
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PRIVATE_PLAYTEST_LIMIT", false}, Details: map[string]any{"reason": "private_playtest_limit", "limit": "accepted_turns", "maximum": 16}}
	case errors.Is(err, interaction.ErrPlaytestUnavailable), errors.Is(err, content.ErrPlaytestUnavailable):
		return privatePlaytestUnavailable()
	case errors.Is(err, identity.ErrForbidden):
		return PublicFailure{403, "DREAMECHO_IDENTITY_FORBIDDEN", false}
	case errors.Is(err, identity.ErrUnauthorized):
		return PublicFailure{401, "DREAMECHO_IDENTITY_UNAUTHENTICATED", false}
	case errors.Is(err, world.ErrNotFound) || errors.Is(err, ErrNotFound) || errors.Is(err, commerce.ErrNotFound):
		return PublicFailure{404, "DREAMECHO_RESOURCE_NOT_FOUND", false}
	case errors.Is(err, commerce.ErrPerformanceQuoteInvalid), errors.Is(err, commerce.ErrPerformanceQuoteConflict), errors.Is(err, commerce.ErrPerformanceQuoteReviewRequired), errors.Is(err, commerce.ErrPerformanceQuotaExhausted), errors.Is(err, commerce.ErrPerformanceQuotaUnsupported), errors.Is(err, commerce.ErrPerformanceQuoteUnavailable), errors.Is(err, commerce.ErrPerformanceSelectionUnavailable):
		return performanceQuotePublicError(err)
	case errors.Is(err, commerce.ErrConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, commerce.ErrQuoteInvalid):
		return PublicFailure{422, "DREAMECHO_COMMERCE_QUOTE_INVALID", false}
	case errors.Is(err, commerce.ErrInsufficientCredits):
		return PublicFailure{422, "DREAMECHO_COMMERCE_INSUFFICIENT_CREDITS", false}
	case errors.Is(err, world.ErrConflict) || errors.Is(err, ErrConflict):
		return PublicFailure{409, "DREAMECHO_WORLD_REVISION_CONFLICT", false}
	case errors.Is(err, interaction.ErrOriginConflict):
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	case errors.Is(err, ErrAuthority):
		return PublicFailure{503, "DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN", false}
	case errors.Is(err, ErrPricePolicy):
		return PublicFailure{422, "DREAMECHO_COMMERCE_QUOTE_INVALID", false}
	case errors.Is(err, ErrInvalid) || errors.Is(err, world.ErrInvalid):
		return PublicFailure{400, "DREAMECHO_REQUEST_INVALID", false}
	default:
		return unavailable()
	}
}
func ownerScope(s identity.Subject) Scope {
	return Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func owner(s identity.Subject) world.OwnerScope {
	return world.OwnerScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func worldInstanceJSON(v world.WorldInstance) map[string]any {
	return map[string]any{"instanceId": v.InstanceID, "contentVersion": v.ContentVersion, "rootBranchId": v.RootBranchID, "revision": v.Revision, "createdAt": v.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z")}
}
func (p *PublicCore) Execute(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if r.OperationID == "readPlayerMemorySource" || r.OperationID == "controlPlayerMemory" || r.OperationID == "readPlayerMemoryControlOriginal" {
		return p.executePlayerMemoryControl(ctx, r)
	}
	switch r.OperationID {
	case "recordUsageEvent":
		return p.recordUsageEvent(ctx, r)
	case "adoptGeneratedContent":
		return p.generationAdoption(ctx, r, false)
	case "readOriginalGeneratedContentAdoption":
		return p.generationAdoption(ctx, r, true)
	case "requestAuthoringPerformanceCancellation", "readOriginalAuthoringPerformanceCancellation":
		return p.authorGenerationCancellation(ctx, r)
	case "readAuthoringPerformanceResultBody":
		return p.authorGenerationResult(ctx, r)
	case "createAuthoringPerformanceOperation", "readOriginalAuthoringPerformanceOperation":
		return p.authorGenerationAdmission(ctx, r)
	case "getAuthoringPerformanceWallet", "getAuthoringPerformanceOperationState", "readOriginalAuthoringPerformanceTerminal":
		return p.authorGenerationRead(ctx, r)
	case "getAuthoringPerformanceGenerationReadiness":
		return p.authorGenerationReadiness(ctx, r)
	case "createPerformanceRetailQuote", "readOriginalPerformanceRetailQuote", "createAuthoringPerformanceRetailQuote", "readOriginalAuthoringPerformanceRetailQuote", "getAuthoringPerformanceAccountState":
		return p.performanceQuote(ctx, r)
	case "getCustomerPerformanceCatalog", "getCustomerPerformanceAccountState", "replacePerformancePreferences", "readOriginalPerformancePreferenceOperation", "grantAccountEntitlement", "revokeAccountEntitlement", "readOriginalAccountEntitlementOperation", "getPerformanceAccountIssuerContext":
		return p.performanceAccount(ctx, r)
	case "createPerformancePolicy":
		return p.writePerformancePolicy(ctx, r, "performance_policy.create")
	case "updatePerformancePolicy":
		return p.writePerformancePolicy(ctx, r, "performance_policy.update")
	case "getCurrentPerformancePolicy":
		return p.readPerformancePolicy(ctx, r, false)
	case "readOriginalPerformancePolicyOperation":
		return p.readPerformancePolicy(ctx, r, true)
	case "changeApprovedWorldReleaseV2", "readApprovedWorldReleaseOriginalV2", "getApprovedWorldReleaseStateV2":
		return p.approvedWorldReleaseV2(ctx, r)
	case "createApprovedExperimentWorld":
		return p.createApprovedExperimentWorld(ctx, r)
	case "readApprovedExperimentWorldOriginal":
		return p.readApprovedExperimentWorldOriginal(ctx, r)
	case "getApprovedExperimentEntryView":
		return p.getApprovedExperimentEntryView(ctx, r)
	case "runPublicationRehearsalProbe", "readPublicationRehearsalProbeOriginal":
		return p.executePublicationRehearsalProbe(ctx, r)
	case "createPrivatePlaytestGrant":
		return p.writePrivatePlaytestGrant(ctx, r, false)
	case "revokePrivatePlaytestGrant":
		return p.writePrivatePlaytestGrant(ctx, r, true)
	case "readPrivatePlaytestGrantOriginal":
		return p.readPrivatePlaytestGrantOriginal(ctx, r)
	case "getPrivatePlaytest":
		return p.getPrivatePlaytest(ctx, r)
	case "createPrivatePlaytestWorld":
		return p.createPrivatePlaytestWorld(ctx, r)
	case "readPrivatePlaytestWorldOriginal":
		return p.readPrivatePlaytestWorldOriginal(ctx, r)
	case "getWorldEntryView":
		return p.getWorldEntryView(ctx, r)
	case "readDirectorGuidance":
		return p.readDirectorGuidance(ctx, r)
	case "getGameplayComponentCatalog":
		return p.getGameplayComponentCatalog(ctx, r)
	case "readWorldOpening":
		return p.readWorldOpening(ctx, r)
	case "getAuthorCreatorWorkspaceAccess", "getReviewerCreatorWorkspaceAccess", "readPublicationUGCReviewSubmission", "readPublicationUGCReviewOriginal":
		return p.executePublicationUGC(ctx, r)
	case "getCreatorWorkspaceAccess", "readPublicationUGCReadiness", "submitPublicationUGCReview", "readPublicationUGCSubmission", "reviewPublicationUGCSubmission", "publishPublicationUGC", "withdrawPublicationUGC", "readPublicationUGCOriginal", "readPublicationUGC":
		return p.executePublicationUGC(ctx, r)
	case "createCharacterAsset":
		return p.writeCharacterAsset(ctx, r, "character.create")
	case "updateCharacterAsset":
		return p.writeCharacterAsset(ctx, r, "character.update")
	case "archiveCharacterAsset":
		return p.writeCharacterAsset(ctx, r, "character.archive")
	case "getCharacterAssetHead":
		return p.getCharacterAssetHead(ctx, r)
	case "readCharacterAssetRevision":
		return p.readCharacterAssetRevision(ctx, r)
	case "readCharacterAssetOriginal":
		return p.readCharacterAssetOriginal(ctx, r)
	case "listCharacterAssets":
		return p.listCharacterAssets(ctx, r)
	case "listContentPackages":
		return p.listContentPackages(ctx, r)
	case "forgetExplicitPreference":
		return p.forgetExplicitPreference(ctx, r)
	case "getCurrentProfiles":
		return p.getCurrentProfiles(ctx, r)
	case "readStoryProfileCommandTarget", "submitStoryProfileCommand", "readStoryProfileCommandOriginal":
		return p.executeStoryProfileCommand(ctx, r)
	case "readStoryProfiles":
		return p.readStoryProfiles(ctx, r)
	case "listMemoryRecords":
		return p.listMemoryRecords(ctx, r)
	case "getMemoryLearningSettings", "setMemoryLearningSettings", "readOriginalMemoryLearningSettings":
		return p.memoryLearningSettings(ctx, r)
	case "setExplicitPreference":
		return p.writeExplicitPreference(ctx, r, false)
	case "correctProfile":
		return p.writeExplicitPreference(ctx, r, true)
	case "readExplicitPreferenceCommand":
		return p.readExplicitPreferenceCommand(ctx, r)
	case "readExplicitPreferenceSource":
		return p.readExplicitPreferenceSource(ctx, r)
	case "readWorldSourceArchive":
		return p.readWorldSourceArchive(ctx, r)
	case "eraseWorldSourceArchive":
		return p.eraseWorldSourceArchive(ctx, r)
	case "createContentPackage":
		return p.createContentPackage(ctx, r)
	case "getContentPackage":
		return p.getContentPackage(ctx, r)
	case "readContentPackageCreation":
		return p.readContentPackageCreation(ctx, r)
	case "getContentDraftHead":
		return p.getContentDraftHead(ctx, r)
	case "updateContentDraft":
		return p.updateContentDraft(ctx, r)
	case "readContentDraftRevision":
		return p.readContentDraftRevision(ctx, r)
	case "readContentDraftUpdate":
		return p.readContentDraftUpdate(ctx, r)
	case "createTimelineBranch":
		return p.createTimelineBranch(ctx, r)
	case "createWorldInstance":
		return p.createWorld(ctx, r)
	case "getPlayerGameplayState":
		return p.getPlayerGameplayState(ctx, r)
	case "getWorldInstance":
		return p.getWorld(ctx, r)
	case "readWorldCreation":
		return p.readWorldCreation(ctx, r)
	case "readActionQuote":
		return p.readActionQuote(ctx, r)
	case "createTurn":
		return p.createTurn(ctx, r)
	case "createActionQuote":
		return p.quote(ctx, r)
	case "getCurrentWallet":
		return p.wallet(ctx, r)
	case "getRun":
		return p.getRun(ctx, r)
	case "queryOperationRecovery":
		return p.recoverOperation(ctx, r)
	case "cancelRun":
		return p.cancel(ctx, r)
	case "dreamechoReadPresentation":
		return p.presentation(ctx, r)
	}
	if p.config.AdditionalOperations != nil {
		return p.config.AdditionalOperations.Execute(ctx, r)
	}
	return PublicResponse{}, unavailable()
}
func (p *PublicCore) createWorld(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.UnitOfWork == nil || c.World == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/CreateWorldInstanceRequest", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var body struct {
		ContentVersion string `json:"publishedContentVersion"`
		Locale         string `json:"locale"`
	}
	if json.Unmarshal(r.Body, &body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	fingerprint, e := world.CreationFingerprint(r.Body)
	if e != nil {
		return PublicResponse{}, worldCreationPublicError(e)
	}
	var original world.CreationReceipt
	_, e = c.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		original, e = c.World.InspectCreation(tx, owner(r.Subject), r.IdempotencyKey, fingerprint)
		return e
	})
	if e == nil {
		return jsonResponse(201, map[string]any{"instance": worldInstanceJSON(original.Instance), "compatibility": json.RawMessage(original.CompatibilityJSON)})
	}
	if !errors.Is(e, world.ErrNotFound) {
		return PublicResponse{}, worldCreationPublicError(e)
	}
	if c.Memory == nil || c.Coordinator == nil || !c.Coordinator.ready() || c.WorldEntries == nil {
		return PublicResponse{}, unavailable()
	}
	entry, e := c.WorldEntries.ResolveWorld(ctx, r.Subject, r.Body)
	if e != nil {
		return PublicResponse{}, worldCreationPublicError(e)
	}
	if c.Validator.Validate("#/$defs/CompatibilityAdmission", entry.CompatibilityJSON) != nil {
		return PublicResponse{}, unavailable()
	}
	instance, e := newPublicID("instance")
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	branch, e := newPublicID("branch")
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	scope := ownerScope(r.Subject)
	scope.InstanceID = instance
	scope.BranchID = branch
	var receipt world.CreationReceipt
	knowledge, e := c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		// Inspect the original creation before taking write authority. Existing exact
		// receipts remain readable without starting a second world or model purchase.
		original, err := c.World.InspectCreation(tx, owner(r.Subject), r.IdempotencyKey, fingerprint)
		if err == nil {
			receipt = original
			return nil
		}
		if !errors.Is(err, world.ErrNotFound) {
			return err
		}
		if _, err = c.Coordinator.authority(tx, scope, true); err != nil {
			return err
		}
		receipt, err = c.World.CreateWorld(tx, owner(r.Subject), world.CreateWorldCommand{IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fingerprint, InstanceID: instance, RootBranchID: branch, PublishedContentVersion: body.ContentVersion, Locale: body.Locale, RequestJSON: r.Body, CompatibilityJSON: entry.CompatibilityJSON, Setup: entry.Setup})
		if err != nil {
			return err
		}
		if !receipt.Replayed {
			return c.Memory.InitializeGovernance(tx, memoryScope(scope))
		}
		return nil
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, worldCreationPublicError(e)
	}
	return jsonResponse(201, map[string]any{"instance": worldInstanceJSON(receipt.Instance), "compatibility": json.RawMessage(receipt.CompatibilityJSON)})
}
func (p *PublicCore) getWorld(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.UnitOfWork == nil || c.World == nil {
		return PublicResponse{}, unavailable()
	}
	var instance world.WorldInstance
	_, e := c.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var err error
		instance, err = c.World.FindWorld(tx, owner(r.Subject), r.Parameters["instanceId"])
		return err
	})
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	return jsonResponse(200, worldInstanceJSON(instance))
}
func (p *PublicCore) locateBranch(ctx context.Context, r PublicRequest, branch string) (Scope, error) {
	if p.config.UnitOfWork == nil || p.config.World == nil {
		return Scope{}, unavailable()
	}
	var found world.Scope
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		found, e = p.config.World.LocateBranch(tx, owner(r.Subject), branch)
		return e
	})
	if e == nil && k != Committed {
		return Scope{}, unavailable()
	}
	return Scope(found), e
}
func (p *PublicCore) createTurn(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Coordinator == nil || c.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/CreateTurnRequest", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	scope, e := p.locateBranch(ctx, r, r.Parameters["branchId"])
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var body struct {
		ClientMessageID string          `json:"clientMessageId"`
		Revision        uint64          `json:"expectedWorldRevision"`
		Locale          string          `json:"locale"`
		Intent          json.RawMessage `json:"intent"`
		Price           struct {
			Kind    string `json:"kind"`
			QuoteID string `json:"acceptedQuoteId"`
		} `json:"priceAcceptance"`
	}
	if json.Unmarshal(r.Body, &body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	ids := map[string]string{}
	for _, kind := range []string{"turn", "run", "commit", "operation", "source", "job", "event"} {
		ids[kind], e = newPublicID(kind)
		if e != nil {
			return PublicResponse{}, unavailable()
		}
	}
	command := AcceptCommand{Identity: Identity{TurnID: ids["turn"], RunID: ids["run"], CommitKey: ids["commit"]}, OperationID: ids["operation"], ClientMessageID: body.ClientMessageID, IdempotencyKey: r.IdempotencyKey, InputSourceID: ids["source"], Locale: body.Locale, JobID: ids["job"], AcceptedEventID: ids["event"], ExpectedRevision: body.Revision, Fence: 1, QuoteID: body.Price.QuoteID, IntentJSON: body.Intent, RequestJSON: r.Body, SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: r.Subject.ExpiresAt.UTC().Format(time.RFC3339Nano), playerRetail: c.PlayerRetailTurns}
	command.Identity.InputFingerprint, e = RequestFingerprint(scope, command)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	result, e := c.Coordinator.Accept(ctx, scope, command)
	if result.Knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	if result.Knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	if c.OnAccepted != nil {
		c.OnAccepted(ctx, scope, result.Accepted)
	}
	a := result.Accepted
	response := map[string]any{"turnId": a.Identity.TurnID, "runId": a.Identity.RunID, "status": "accepted", "acceptedWorldRevision": a.AcceptedRevision, "operationId": a.OperationID, "reservedCredits": strconv.FormatUint(a.ReservedUnits, 10), "eventsPath": "/api/dreamecho/v1/runs/" + a.Identity.RunID + "/events"}
	if a.QuoteID != "" {
		response["quoteVersion"] = a.QuoteID
	}
	return jsonResponse(202, response)
}
func (p *PublicCore) quote(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Quotes == nil || c.Validator == nil || c.UnitOfWork == nil {
		return PublicResponse{}, unavailable()
	}
	if c.Validator.Validate("#/$defs/CreateActionQuoteRequest", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var body struct {
		Action struct {
			BranchID                         string          `json:"branchId"`
			Revision                         uint64          `json:"expectedWorldRevision"`
			Intent                           json.RawMessage `json:"intent"`
			PrivatePlaytestCompilerPolicy    json.RawMessage `json:"privatePlaytestCompilerPolicy"`
			ApprovedExperimentCompilerPolicy json.RawMessage `json:"approvedExperimentCompilerPolicy"`
		} `json:"action"`
	}
	if json.Unmarshal(r.Body, &body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	scope, e := p.locateBranch(ctx, r, body.Action.BranchID)
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	var raw []byte
	originalKnowledge, e := c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		var e error
		raw, e = c.Quotes.InspectQuote(tx, scope, r.IdempotencyKey, r.Body)
		return e
	})
	if originalKnowledge == Reconciling {
		return PublicResponse{}, unavailable()
	}
	if e == nil {
		return PublicResponse{Status: 201, Body: raw}, nil
	}
	if !errors.Is(e, commerce.ErrNotFound) {
		return PublicResponse{}, publicError(e)
	}
	if c.Coordinator == nil || c.Memory == nil {
		return PublicResponse{}, unavailable()
	}
	knowledge, e := c.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		original, e := c.Quotes.InspectQuote(tx, scope, r.IdempotencyKey, r.Body)
		if e == nil {
			raw = original
			return nil
		}
		if !errors.Is(e, commerce.ErrNotFound) {
			return e
		}
		if _, e := c.Coordinator.authority(tx, scope, true); e != nil {
			return e
		}
		entry, e := c.Coordinator.admitEntry(tx, scope)
		if e != nil {
			original, lookupErr := c.Quotes.InspectQuote(tx, scope, r.IdempotencyKey, r.Body)
			if lookupErr == nil {
				raw = original
				return nil
			}
			if !errors.Is(lookupErr, commerce.ErrNotFound) {
				return lookupErr
			}
			return e
		}
		if _, e := c.Memory.LockGovernanceMetadata(tx, memoryScope(scope)); e != nil {
			return e
		}
		branch, e := c.World.LockBranch(tx, worldScope(scope))
		if e != nil {
			return e
		}
		original, e = c.Quotes.InspectQuote(tx, scope, r.IdempotencyKey, r.Body)
		if e == nil {
			raw = original
			return nil
		}
		if !errors.Is(e, commerce.ErrNotFound) {
			return e
		}
		if branch.Revision != body.Action.Revision || branch.ActiveTurnID != "" {
			return ErrConflict
		}
		policy, e := decodePrivatePlaytestPolicy(body.Action.PrivatePlaytestCompilerPolicy)
		if e != nil {
			return e
		}
		intent, e := decodeIntent(body.Action.Intent)
		if e != nil {
			return e
		}
		if e = c.Coordinator.preflightPrivateChoice(tx, scope, entry, policy, intent); e != nil {
			return e
		}
		approvedPolicy, e := decodeApprovedExperimentPolicy(body.Action.ApprovedExperimentCompilerPolicy)
		if e != nil {
			return e
		}
		if e = c.Coordinator.preflightApprovedExperiment(entry, approvedPolicy, intent); e != nil {
			return e
		}
		raw, e = c.Quotes.IssueQuote(tx, scope, r.IdempotencyKey, r.Body)
		if e != nil {
			return e
		}
		return c.Coordinator.tailEntry(tx, scope, entry)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	return PublicResponse{Status: 201, Body: raw}, nil
}
func (p *PublicCore) wallet(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.UnitOfWork == nil || c.Commerce == nil || c.WalletCurrency == "" {
		return PublicResponse{}, unavailable()
	}
	var wallet commerce.WalletSnapshot
	_, e := c.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		var e error
		wallet, e = c.Commerce.ReadWallet(tx, commerce.OwnerScope{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region}, c.WalletCurrency)
		return e
	})
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	return jsonResponse(200, map[string]any{"walletId": wallet.Wallet.AccountID, "creditUnit": "dreamecho_credit", "postedBalance": wallet.Wallet.Balance.String(), "availableUnits": wallet.Wallet.Available.String(), "heldUnits": wallet.Wallet.Held.String(), "revision": wallet.Revision})
}
