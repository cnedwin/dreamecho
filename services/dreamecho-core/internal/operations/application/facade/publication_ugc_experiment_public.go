package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

func approvedExperimentUnsupported(feature string) error {
	return DetailedPublicFailure{PublicFailure: PublicFailure{422, "DREAMECHO_APPROVED_EXPERIMENT_UNSUPPORTED", false}, Details: map[string]any{"reason": "approved_experiment_capability_not_supported", "feature": feature}}
}

func (p *PublicCore) approvedExperimentReady() error {
	if p == nil || p.config.PublicationUGC == nil || p.config.Identity == nil || p.config.Coordinator == nil || p.config.UnitOfWork == nil || p.config.EntryGate == nil || p.config.EntryGate.approved == nil || p.config.World == nil || p.config.Memory == nil || p.config.Validator == nil || p.config.PresentationAdmitter == nil {
		return unavailable()
	}
	return nil
}

func (p *PublicCore) approvedExperimentActor(ctx context.Context, r PublicRequest, role string) (content.PublicationUGCActor, error) {
	u, err := p.config.Identity.AuthorizedUntilInTransaction(ctx, r.Subject, role, time.Now())
	if err != nil {
		return content.PublicationUGCActor{}, err
	}
	if err = p.contentAuthority(ctx, r, false); err != nil {
		return content.PublicationUGCActor{}, err
	}
	return content.PublicationUGCActor{SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: u}, nil
}

func (p *PublicCore) approvedExperimentEntryInTransaction(ctx context.Context, r PublicRequest, s Scope) (map[string]any, error) {
	if _, err := p.approvedExperimentActor(ctx, r, "PLAYER"); err != nil {
		return nil, err
	}
	a, err := p.config.EntryGate.Admit(ctx, s)
	if err != nil {
		return nil, err
	}
	proof := a.proof
	if proof == nil || proof.binding.Kind != "approved_experiment" || proof.approved == nil {
		return unavailableEntry(s.InstanceID), nil
	}
	if _, err = p.config.Memory.LockGovernance(ctx, memoryScope(s)); err != nil {
		return nil, err
	}
	if _, err = p.config.World.LockBranch(ctx, worldScope(s)); err != nil {
		return nil, err
	}
	ingress, err := p.config.Memory.ReadApprovedExperimentIngress(ctx, memoryScope(s))
	if err != nil {
		return nil, err
	}
	state, err := p.config.World.Read(ctx, worldScope(s))
	if err != nil {
		return nil, err
	}
	if proof.approved.Grant.CompilerPolicy == content.ApprovedExperimentPolicyV2 {
		return p.approvedExperimentEntryV2(ctx, r, s, a, ingress, state)
	}
	if ingress.Source.SourceID != proof.binding.IngressSourceID || ingress.Source.ContentHash != proof.binding.IngressContentHash || ingress.SceneID != state.SceneID || jsonHash(ingress.CharacterIDs) != jsonHash(state.PresentCharacterIDs) || len(ingress.Manifest.Sources) != 1 || ingress.Manifest.Sources[0] != ingress.Source || ingress.Manifest.GovernanceRevision != ingress.Watermark.GovernanceRevision {
		return nil, ErrInconsistent
	}
	issued, err := p.config.EntryGate.Tail(ctx, s, a)
	if err != nil {
		return nil, err
	}
	expiry := issued.Add(15 * time.Second)
	for _, limit := range []time.Time{proof.approved.Grant.ExpiresAt, r.Subject.ExpiresAt, proof.authorizationExpiresAt} {
		if limit.Before(expiry) {
			expiry = limit
		}
	}
	if issued.IsZero() || !expiry.After(issued) {
		return unavailableEntry(s.InstanceID), nil
	}
	scope := playtestScopeIdentity(s)
	read := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": state.SceneID, "observerCharacterIds": ingress.CharacterIDs, "purpose": "story_generation", "permissions": []string{"metadata.read", "private_body.read"}, "governanceRevision": ingress.Manifest.GovernanceRevision}
	audience := map[string]any{"kind": "public_scene", "scope": scope, "sceneId": state.SceneID, "participantCharacterIds": ingress.CharacterIDs, "audienceRevision": state.Revision}
	lease := map[string]any{"kind": "owner_bound", "principalId": r.Subject.PrincipalID, "sessionEpoch": r.Subject.SessionEpoch, "authorizationVersion": r.Subject.AuthorizationVersion, "entryBindingHash": proof.binding.BindingHash, "sourceManifestHash": ingress.Manifest.ManifestHash, "issuedAt": playtestTimestamp(issued), "expiresAt": playtestTimestamp(expiry)}
	return map[string]any{"kind": "available", "binding": json.RawMessage(proof.binding.JSON), "worldRevision": state.Revision, "projection": json.RawMessage(ingress.ProjectionJSON), "ingressSource": ingress.Source, "sourceManifest": ingress.Manifest, "watermark": ingress.Watermark, "readScope": read, "outputAudience": audience, "lease": lease}, nil
}

func (p *PublicCore) readApprovedExperimentEntry(ctx context.Context, r PublicRequest, s Scope) (map[string]any, error) {
	var v map[string]any
	k, err := p.config.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		var e error
		v, e = p.approvedExperimentEntryInTransaction(tx, r, s)
		return e
	})
	if err != nil {
		// PostgreSQL authorization denials abort the transaction. Return the
		// redacted view only after its rollback, never from the aborted callback.
		if k == KnownNotCommitted && (errors.Is(err, content.ErrPublicationUGCBlocked) || errors.Is(err, content.ErrPublicationUGCUnavailable) || errors.Is(err, world.ErrNotFound) || errors.Is(err, memory.ErrBlocked) || errors.Is(err, memory.ErrNotFound)) {
			return unavailableEntry(s.InstanceID), nil
		}
		return nil, err
	}
	if k != Committed {
		return nil, unavailable()
	}
	return v, nil
}

func (p *PublicCore) approvedExperimentLocated(ctx context.Context, r PublicRequest, receipt world.ApprovedExperimentWorldReceipt, status int, ref string) (PublicResponse, error) {
	s := ownerScope(r.Subject)
	s.InstanceID = receipt.Instance.InstanceID
	s.BranchID = receipt.Instance.RootBranchID
	v, err := p.readApprovedExperimentEntry(ctx, r, s)
	if err != nil {
		return PublicResponse{}, publicationUGCPublicError(err)
	}
	if approvedExperimentReceiptV2(receipt.JSON) {
		if ref == "ApprovedExperimentWorldLocatedV1" {
			ref = "ApprovedExperimentWorldLocatedV2"
		} else {
			ref = "ApprovedExperimentWorldOriginalResultV2"
		}
	}
	return p.publicationUGCResponse(status, ref, map[string]any{"kind": "located", "receipt": json.RawMessage(receipt.JSON), "entryView": v})
}

func (p *PublicCore) createApprovedExperimentWorld(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if err := p.approvedExperimentReady(); err != nil {
		return PublicResponse{}, err
	}
	if len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/CreateApprovedExperimentWorldRequestV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	fp, err := p.config.World.ApprovedExperimentWorldFingerprint(r.Body)
	if err != nil {
		return PublicResponse{}, publicError(err)
	}
	var q struct {
		AuthorPrincipalID, PublicationID, ExpectedPublicationHash, Locale string
		ClientCapabilities                                                json.RawMessage
		ValidForSeconds                                                   uint64
	}
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var receipt world.ApprovedExperimentWorldReceipt
	found := false
	k, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if _, e := p.approvedExperimentActor(tx, r, "PLAYER"); e != nil {
			return e
		}
		var e error
		receipt, e = p.config.World.InspectApprovedExperimentWorld(tx, owner(r.Subject), r.IdempotencyKey, fp)
		if errors.Is(e, world.ErrNotFound) {
			return nil
		}
		found = e == nil
		return e
	})
	if err != nil {
		return PublicResponse{}, publicationUGCPublicError(err)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if found {
		return p.approvedExperimentLocated(ctx, r, receipt, 201, "ApprovedExperimentWorldLocatedV1")
	}
	ids := map[string]string{}
	for _, kind := range []string{"operation", "instance", "branch", "source", "contentgrant"} {
		ids[kind], err = newPublicID(kind)
		if err != nil {
			return PublicResponse{}, unavailable()
		}
	}
	s := ownerScope(r.Subject)
	s.InstanceID = ids["instance"]
	s.BranchID = ids["branch"]
	wrote := false
	k, err = p.config.UnitOfWork.Within(ctx, s, func(tx context.Context) error {
		actor, e := p.approvedExperimentActor(tx, r, "PLAYER")
		if e != nil {
			return e
		}
		// Owner command lock precedes fresh Content state; a concurrent retry can
		// only return the original exact command, never spend or launch twice.
		if e = p.config.Coordinator.lockApprovedExperimentCreation(tx, s, r.IdempotencyKey); e != nil {
			return e
		}
		old, e := p.config.World.InspectApprovedExperimentWorld(tx, owner(r.Subject), r.IdempotencyKey, fp)
		if e == nil {
			receipt = old
			return nil
		}
		if !errors.Is(e, world.ErrNotFound) {
			return e
		}
		requestedPolicy, e := approvedExperimentRequestedPolicies(q.ClientCapabilities)
		if e != nil {
			return e
		}
		pub, compiled, e := p.config.PublicationUGC.PrepareApprovedExperiment(tx, contentOwner(r), actor, q.AuthorPrincipalID, q.PublicationID, q.ExpectedPublicationHash, requestedPolicy...)
		if e != nil {
			return e
		}
		var caps struct {
			Locale                              string
			SupportedApprovedExperimentPolicies []string
		}
		if json.Unmarshal(q.ClientCapabilities, &caps) != nil || caps.Locale != q.Locale || pub.Binding.Locale != q.Locale {
			return approvedExperimentUnsupported("locale")
		}
		compat, e := p.config.PresentationAdmitter.Admit(q.ClientCapabilities, compiled.CompatibilityJSON)
		if e != nil {
			return e
		}
		var decision struct{ Status string }
		if json.Unmarshal(compat, &decision) != nil || decision.Status != "admitted" {
			return approvedExperimentUnsupported("fallback")
		}
		admitted, e := p.config.PublicationUGC.CreateApprovedExperimentGrant(tx, contentOwner(r), content.ApprovedExperimentGrantCommand{Actor: actor, OperationID: ids["operation"], GrantID: ids["contentgrant"], InstanceID: s.InstanceID, BranchID: s.BranchID, AuthorPrincipalID: q.AuthorPrincipalID, PublicationID: q.PublicationID, PublicationHash: q.ExpectedPublicationHash, ValidForSeconds: q.ValidForSeconds, Compiled: compiled})
		if e != nil {
			return e
		}
		origin, e := json.Marshal(map[string]any{"kind": "approved_experiment_content", "contentOwner": map[string]any{"tenantId": s.TenantID, "principalId": q.AuthorPrincipalID, "region": s.Region}, "grant": admitted.Grant})
		if e != nil {
			return e
		}
		receipt, e = p.config.World.CreateApprovedExperimentWorld(tx, owner(r.Subject), world.ApprovedExperimentWorldCommand{OperationID: ids["operation"], GrantID: admitted.Grant.GrantID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, InstanceID: s.InstanceID, RootBranchID: s.BranchID, IngressSourceID: ids["source"], OriginJSON: origin, ProjectionJSON: compiled.ProjectionJSON, RequestJSON: r.Body, CompatibilityJSON: compat})
		if e != nil {
			return e
		}
		wrote = !receipt.Replayed
		if !receipt.Replayed {
			if _, e = p.config.Memory.CreateApprovedExperimentIngress(tx, memoryScope(s), memory.ApprovedExperimentIngressCommand{SourceID: ids["source"], OperationID: receipt.OperationID, OriginJSON: origin, ProjectionJSON: compiled.ProjectionJSON, ExpiresAt: admitted.Grant.ExpiresAt}); e != nil {
				return e
			}
			if admitted.Grant.CompilerPolicy == content.ApprovedExperimentPolicyV2 {
				entries, e := p.config.PublicationUGC.ReadApprovedExperimentBehaviorsV2(tx, contentOwner(r), s.InstanceID, s.BranchID, admitted.Grant.GrantID)
				if e != nil {
					return e
				}
				if len(entries) != 0 && len(entries) != len(compiled.CharacterIDs) {
					return ErrInconsistent
				}
				for i, entry := range entries {
					if entry.CharacterID != compiled.CharacterIDs[i] {
						return ErrInconsistent
					}
					if _, e = p.config.Memory.InstallApprovedExperimentBootstrapV2(tx, memoryScope(s), memory.ApprovedCharacterBootstrap{CharacterID: entry.CharacterID, BehaviorJSON: entry.BehaviorJSON, InitialKnowledgeSources: []memory.SourceRef{}}); e != nil {
						return e
					}
				}
			}
		}
		locatedSchema := "ApprovedExperimentWorldLocatedV1"
		if admitted.Grant.CompilerPolicy == content.ApprovedExperimentPolicyV2 {
			locatedSchema = "ApprovedExperimentWorldLocatedV2"
		}
		_, e = p.publicationUGCResponse(201, locatedSchema, map[string]any{"kind": "located", "receipt": json.RawMessage(receipt.JSON), "entryView": unavailableEntry(receipt.Instance.InstanceID)})
		return e
	})
	if k == Reconciling && wrote {
		return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_WRITE_OUTCOME_UNKNOWN", false}, Details: map[string]any{"operationId": receipt.OperationID}}
	}
	if err != nil {
		return PublicResponse{}, publicationUGCPublicError(err)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return p.approvedExperimentLocated(ctx, r, receipt, 201, "ApprovedExperimentWorldLocatedV1")
}

func (p *PublicCore) readApprovedExperimentWorldOriginal(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.approvedExperimentReady(); e != nil {
		return PublicResponse{}, e
	}
	if len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/ApprovedExperimentWorldOriginalQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q struct{ AuthorPrincipalID, PublicationID, IdempotencyKey, RequestFingerprint string }
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var receipt world.ApprovedExperimentWorldReceipt
	found := false
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if _, e := p.approvedExperimentActor(tx, r, "PLAYER"); e != nil {
			return e
		}
		var err error
		receipt, err = p.config.World.InspectApprovedExperimentWorld(tx, owner(r.Subject), q.IdempotencyKey, q.RequestFingerprint)
		if errors.Is(err, world.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var target struct{ TargetID string }
		if json.Unmarshal(receipt.JSON, &target) != nil || target.TargetID != q.AuthorPrincipalID+":"+q.PublicationID {
			return ErrConflict
		}
		found = true
		return nil
	})
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if !found {
		return p.publicationUGCResponse(200, "ApprovedExperimentWorldOriginalResultV1", map[string]any{"kind": "not_located", "resultIsNoncommitProof": false})
	}
	return p.approvedExperimentLocated(ctx, r, receipt, 200, "ApprovedExperimentWorldOriginalResultV1")
}

func (p *PublicCore) getApprovedExperimentEntryView(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.approvedExperimentReady(); e != nil {
		return PublicResponse{}, e
	}
	var instance world.WorldInstance
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if _, e := p.approvedExperimentActor(tx, r, "PLAYER"); e != nil {
			return e
		}
		var err error
		instance, err = p.config.World.FindWorld(tx, owner(r.Subject), r.Parameters["instanceId"])
		return err
	})
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	s := ownerScope(r.Subject)
	s.InstanceID = instance.InstanceID
	s.BranchID = instance.RootBranchID
	if selected := r.Parameters["branchId"]; selected != "" && selected != s.BranchID {
		found, err := p.locateBranch(ctx, r, selected)
		if err != nil {
			return PublicResponse{}, publicationUGCPublicError(err)
		}
		if found.InstanceID != s.InstanceID {
			return PublicResponse{}, publicationUGCPublicError(world.ErrNotFound)
		}
		s = found
	}
	v, e := p.readApprovedExperimentEntry(ctx, r, s)
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	ref := "ApprovedExperimentEntryViewV1"
	if approvedExperimentEntryVersionV2(v) {
		ref = "ApprovedExperimentEntryViewV2"
	}
	return p.publicationUGCResponse(200, ref, v)
}

func (p *PublicCore) executePublicationRehearsalProbe(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if e := p.approvedExperimentReady(); e != nil {
		return PublicResponse{}, e
	}
	original := r.OperationID == "readPublicationRehearsalProbeOriginal"
	ref := "PublicationRehearsalProbeRequestV1"
	var requestVersion struct{ SchemaVersion string }
	if json.Unmarshal(r.Body, &requestVersion) == nil && requestVersion.SchemaVersion == "2" {
		ref = "PublicationRehearsalProbeRequestV2"
	}
	if original {
		ref = "PublicationRehearsalProbeOriginalQueryV1"
	}
	if len(r.Body) > 16384 || p.config.Validator.Validate("#/$defs/"+ref, r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var result any
	status := 200
	outref := "PublicationRehearsalProbeOriginalResultV1"
	op, report := "", ""
	var e error
	if !original {
		op, e = newPublicID("operation")
		if e != nil {
			return PublicResponse{}, unavailable()
		}
		report, e = newPublicID("playtest")
		if e != nil {
			return PublicResponse{}, unavailable()
		}
	}
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		actor, err := p.approvedExperimentActor(tx, r, "AUTHOR")
		if err != nil {
			return err
		}
		if original {
			var q struct{ SubmissionID, IdempotencyKey, RequestFingerprint string }
			if json.Unmarshal(r.Body, &q) != nil {
				return ErrInvalid
			}
			raw, err := p.config.PublicationUGC.ReadPublicationRehearsalProbeOriginal(tx, contentOwner(r), q.SubmissionID, q.IdempotencyKey, q.RequestFingerprint)
			if errors.Is(err, content.ErrNotFound) {
				result = map[string]any{"kind": "not_located", "resultIsNoncommitProof": false}
				return nil
			}
			if err != nil {
				return err
			}
			result = map[string]any{"kind": "located", "receipt": json.RawMessage(raw)}
			return nil
		}
		var q content.PublicationRehearsalProbeRequest
		if json.Unmarshal(r.Body, &q) != nil {
			return ErrInvalid
		}
		fingerprintKind := "dreamecho.publication_ugc.validation.v1"
		if q.SchemaVersion == "2" {
			fingerprintKind = "dreamecho.publication_ugc.validation.v2"
		}
		fp, err := canonicalHash(mustPolicyJSON(map[string]any{"kind": fingerprintKind, "request": q}))
		if err != nil {
			return err
		}
		raw, err := p.config.PublicationUGC.RunPublicationRehearsalProbe(tx, contentOwner(r), content.PublicationRehearsalProbeCommand{Actor: actor, OperationID: op, ReportID: report, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: fp, Request: q})
		if err != nil {
			return err
		}
		result = json.RawMessage(raw)
		status = 201
		outref = "PublicationRehearsalProbeReceiptV1"
		return nil
	})
	if e != nil {
		return PublicResponse{}, publicationUGCPublicError(e)
	}
	if k == Reconciling && !original {
		return PublicResponse{}, DetailedPublicFailure{PublicFailure: PublicFailure{503, "DREAMECHO_WRITE_OUTCOME_UNKNOWN", false}, Details: map[string]any{"operationId": op}}
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return p.publicationUGCResponse(status, outref, result)
}
