package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
)

type authorGenerationResultQuery struct {
	OwnerScopeHash       string `json:"ownerScopeHash"`
	OperationID          string `json:"operationId"`
	AdmissionContentHash string `json:"admissionContentHash"`
	TerminalContentHash  string `json:"terminalContentHash"`
	ResultID             string `json:"resultId"`
	ResultContentHash    string `json:"resultContentHash"`
}

func (p *PublicCore) authorGenerationResultResponse(state commerce.PerformanceOperationState, source content.GenerationSourceRecord, query authorGenerationResultQuery) (PublicResponse, error) {
	if p == nil || p.config.Validator == nil {
		return PublicResponse{}, unavailable()
	}
	admission := state.Body.Admission
	terminal := state.Body.Terminal
	if state.Body.Status != "committed" || terminal == nil || admission.Body.OperationID != query.OperationID || admission.Body.OwnerScopeHash != query.OwnerScopeHash || admission.Metadata.ContentHash != query.AdmissionContentHash || terminal.Metadata.ContentHash != query.TerminalContentHash {
		return PublicResponse{}, commerce.ErrPerformanceOperationStateConflict
	}
	var positive commerce.PerformanceCommittedTerminalBody
	if p.config.Validator.Validate("#/$defs/PerformanceCommittedTerminalBodyV1", terminal.Body) != nil || json.Unmarshal(terminal.Body, &positive) != nil {
		return PublicResponse{}, commerce.ErrPerformanceOperationStateConflict
	}
	fingerprint, e := commerce.PerformanceAdmissionFingerprint(admission.Body.Binding)
	if e != nil || positive.OperationID != query.OperationID || positive.OwnerScopeHash != query.OwnerScopeHash || positive.AdmissionContentHash != query.AdmissionContentHash || positive.AdmissionRequestFingerprint != fingerprint || positive.Result.ResultID != query.ResultID || positive.Result.ContentHash != query.ResultContentHash {
		return PublicResponse{}, commerce.ErrPerformanceOperationStateConflict
	}
	terminalHash, e := canonicalHash(terminal.Body)
	if e != nil || terminalHash != query.TerminalContentHash {
		return PublicResponse{}, commerce.ErrPerformanceOperationStateConflict
	}
	result := positive.Result
	ref := result.Source
	expected := content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash}
	if source.Metadata.Reference != expected || source.Metadata.OperationID != query.OperationID || source.Metadata.Kind != content.GenerationResult || source.Metadata.CanonicalBytes != result.CanonicalBytes || result.ContentHash != ref.ContentHash {
		return PublicResponse{}, commerce.ErrPerformanceOperationStateConflict
	}
	if source.ResolvedState == content.GenerationErased {
		if len(source.CanonicalBody) != 0 {
			return PublicResponse{}, content.ErrGenerationSourceUnavailable
		}
		return PublicResponse{}, content.ErrGenerationSourceErased
	}
	if source.ResolvedState != content.GenerationAvailable || source.Metadata.BodyState != content.GenerationAvailable || len(source.CanonicalBody) == 0 || len(source.CanonicalBody) > 1048576 {
		return PublicResponse{}, content.ErrGenerationSourceUnavailable
	}
	raw, e := canonical(source.CanonicalBody)
	if e != nil || !bytes.Equal(raw, source.CanonicalBody) || uint64(len(raw)) != result.CanonicalBytes || hash(raw) != result.ContentHash || p.config.Validator.Validate("#/$defs/PerformanceAuthorResultPayloadV1", raw) != nil {
		return PublicResponse{}, content.ErrGenerationSourceUnavailable
	}
	var payload struct {
		Kind string   `json:"kind"`
		Tags []string `json:"tags"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.Kind != result.Kind || admission.Body.Binding.Task.Selection.Capability != "ugc_"+map[string]string{"text": "text", "tags": "tags"}[payload.Kind] {
		return PublicResponse{}, content.ErrGenerationSourceUnavailable
	}
	if payload.Kind == "tags" {
		var parameters struct {
			Kind             string `json:"kind"`
			MaxTags          uint64 `json:"maxTags"`
			MaxTagCharacters uint64 `json:"maxTagCharacters"`
		}
		if json.Unmarshal(admission.Body.Binding.Task.Parameters, &parameters) != nil || parameters.Kind != "tags" || parameters.MaxTags < 1 || parameters.MaxTags > 16 || parameters.MaxTagCharacters != 40 || uint64(len(payload.Tags)) > parameters.MaxTags {
			return PublicResponse{}, content.ErrGenerationSourceUnavailable
		}
	}
	response, e := canonical(mustPolicyJSON(map[string]any{"operationId": query.OperationID, "admissionContentHash": query.AdmissionContentHash, "terminalContentHash": query.TerminalContentHash, "result": result, "payload": json.RawMessage(raw)}))
	if e != nil || len(response) > 1052672 || len(response)-len(raw) > 4096 || p.config.Validator.Validate("#/$defs/PerformanceAuthorResultBodyV1", response) != nil {
		return PublicResponse{}, content.ErrGenerationSourceUnavailable
	}
	return PublicResponse{Status: 200, Body: response, Headers: map[string]string{"Cache-Control": "no-store"}}, nil
}
func (p *PublicCore) authorGenerationResult(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.authorGenerationReady() || p.config.GenerationSources == nil {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationUnavailable)
	}
	var query authorGenerationResultQuery
	if len(r.Body) == 0 || len(r.Body) > 4096 || p.config.Validator.Validate("#/$defs/PerformanceAuthorResultBodyReadQueryV1", r.Body) != nil || json.Unmarshal(r.Body, &query) != nil {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationInvalid)
	}
	actor := authorGenerationActor(r, "operation_current")
	owner, e := commerce.PerformanceOperationScopeHash(actor)
	if e != nil || query.OwnerScopeHash != owner {
		return PublicResponse{}, authorGenerationPublicError(commerce.ErrPerformanceOperationInvalid)
	}
	sourceActor := content.GenerationSourceActor{Scope: content.Scope{TenantID: r.Subject.TenantID, PrincipalID: r.Subject.PrincipalID, Region: r.Subject.Region}, Purpose: "author_result_read", SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: r.Subject.ExpiresAt.UTC().Format(time.RFC3339Nano)}
	var response PublicResponse
	knowledge, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.authorGenerationAuthority(tx, r, true); e != nil {
			return e
		}
		// The retained source prefix precedes any mutable operation-control read.
		if _, e := p.config.GenerationSources.LockGovernance(tx, sourceActor, content.GenerationReadLock); e != nil {
			return e
		}
		state, e := p.config.PerformanceOperations.ReadCurrent(tx, actor, query.OperationID)
		if e != nil {
			return e
		}
		if state.Body.Status != "committed" || state.Body.Terminal == nil {
			return commerce.ErrPerformanceOperationStateConflict
		}
		var terminal commerce.PerformanceCommittedTerminalBody
		if json.Unmarshal(state.Body.Terminal.Body, &terminal) != nil || terminal.Kind != "committed" {
			return commerce.ErrPerformanceOperationStateConflict
		}
		if state.Body.Admission.Metadata.ContentHash != query.AdmissionContentHash || state.Body.Terminal.Metadata.ContentHash != query.TerminalContentHash || terminal.Result.ResultID != query.ResultID || terminal.Result.ContentHash != query.ResultContentHash {
			return commerce.ErrPerformanceOperationStateConflict
		}
		ref := terminal.Result.Source
		source, e := p.config.GenerationSources.Read(tx, sourceActor, content.GenerationSourceReference{OwnerScopeHash: ref.OwnerScopeHash, SourceID: ref.SourceID, SourceRevision: ref.SourceRevision, ContentHash: ref.ContentHash})
		if e != nil {
			return e
		}
		response, e = p.authorGenerationResultResponse(state, source, query)
		if e != nil {
			return e
		}
		return p.authorGenerationAuthority(tx, r, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, p.authorGenerationRollbackError(ctx, r, e)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
