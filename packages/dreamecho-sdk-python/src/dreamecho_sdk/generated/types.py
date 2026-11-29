"""Generated DreamEcho wire types. Validate JSON against canonical schemas at runtime."""
from __future__ import annotations
from typing import Literal, NotRequired, Required, TypeAlias, TypedDict, Union

AbortDecisionId: TypeAlias = 'str'

AbortDecisionReceipt = TypedDict('AbortDecisionReceipt', {'abortDecisionId': Required['AbortDecisionId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'commitKey': Required['CommitKey'], 'inputFingerprint': Required['Hash'], 'reason': Required['AbortReason'], 'releaseOperationId': Required['OperationId'], 'closedFence': Required['Counter'], 'controlVersion': Required['Counter'], 'branchReleased': Required['Literal[True]'], 'capturedUnits': Required["Literal['0']"], 'releasedUnits': Required['CreditUnits'], 'heldUnits': Required["Literal['0']"], 'abortedAt': Required['UtcTimestamp']})

AbortReason: TypeAlias = "Literal['failed', 'conflicted', 'cancelled', 'expired', 'rejected']"

AbortedRun = TypedDict('AbortedRun', {'runId': Required['RunId'], 'turnId': Required['TurnId'], 'commitKey': Required['CommitKey'], 'status': Required["Literal['failed', 'conflicted', 'cancelled', 'expired', 'rejected']"], 'businessOutcome': Required["Literal['aborted']"], 'commitStatus': Required["Literal['known_rolled_back']"], 'deliveryStatus': Required['DeliveryStatus'], 'planRevision': Required['Counter'], 'attempt': Required['Counter'], 'operation': Required['OperationIdentity'], 'worldRevision': Required['Counter'], 'createdAt': Required['UtcTimestamp'], 'updatedAt': Required['UtcTimestamp'], 'recovery': Required['RunRecovery'], 'result': Required['AbortedRunResult']})

AbortedRunResult = TypedDict('AbortedRunResult', {'kind': Required["Literal['aborted']"], 'receipt': Required['AbortDecisionReceipt']})

AbortedTurnOperationRecovered = TypedDict('AbortedTurnOperationRecovered', {'kind': Required["Literal['located']"], 'operation': Required['TurnOperationIdentity'], 'runId': Required['RunId'], 'status': Required["Literal['aborted']"], 'receipt': Required['AbortedRunResult']})

AccountEntitlementBenefitsV1 = TypedDict('AccountEntitlementBenefitsV1', {'schemaVersion': Required["Literal['1']"], 'sourcePolicy': Required['PerformancePolicyVersionReferenceV1'], 'subscription': Required['SubscriptionOfferV1'], 'quotaPolicies': Required['list[PerformanceQuotaPolicyV1]']})

AccountEntitlementEventMetadataV1 = TypedDict('AccountEntitlementEventMetadataV1', {'operationId': Required['OperationId'], 'entitlementRevision': Required['PositiveCounter'], 'eventHash': Required['Hash'], 'etag': Required['PerformanceEntitlementEventTagV1']})

AccountEntitlementEventV1: TypeAlias = 'Union[AccountEntitlementGrantEventV1, AccountEntitlementRevocationEventV1]'

AccountEntitlementGrantEventV1 = TypedDict('AccountEntitlementGrantEventV1', {'kind': Required["Literal['grant']"], 'periodId': Required['EntitlementPeriodId'], 'targetPrincipalId': Required['PrincipalId'], 'origin': Required['EntitlementGrantOriginV1'], 'validFrom': Required['UtcTimestamp'], 'validUntil': Required['UtcTimestamp'], 'benefits': Required['AccountEntitlementBenefitsV1'], 'benefitsHash': Required['Hash'], 'issuerPrincipalId': Required['PrincipalId'], 'recordedAt': Required['UtcTimestamp'], 'issuerScopeHash': Required['Hash'], 'ownerScopeHash': Required['Hash']})

AccountEntitlementOriginalReadQueryV1: TypeAlias = 'Union[TypedDict(\'AccountEntitlementOriginalReadQueryV1_oneOf\', {\'operationType\': Required["Literal[\'entitlement.grant\']"], \'targetId\': Required["Literal[\'account-entitlement-grants\']"], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'issuerScopeHash\': Required[\'Hash\']}), TypedDict(\'AccountEntitlementOriginalReadQueryV1_oneOf\', {\'operationType\': Required["Literal[\'entitlement.revoke\']"], \'targetId\': Required[\'EntitlementPeriodId\'], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'issuerScopeHash\': Required[\'Hash\']})]'

AccountEntitlementOriginalReadResultV1: TypeAlias = 'Union[AccountEntitlementWriteResultV1, TypedDict(\'AccountEntitlementOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

AccountEntitlementReceiptV1 = TypedDict('AccountEntitlementReceiptV1', {'operationId': Required['OperationId'], 'operationType': Required["Literal['entitlement.grant', 'entitlement.revoke']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'issuerPrincipalId': Required['PrincipalId'], 'targetPrincipalId': Required['PrincipalId'], 'previousEntitlementRevision': Required['Counter'], 'metadata': Required['AccountEntitlementEventMetadataV1'], 'issuerScopeHash': Required['Hash'], 'ownerScopeHash': Required['Hash']})

AccountEntitlementRevocationEventV1 = TypedDict('AccountEntitlementRevocationEventV1', {'kind': Required["Literal['revoke']"], 'periodId': Required['EntitlementPeriodId'], 'targetPrincipalId': Required['PrincipalId'], 'effectiveAt': Required['UtcTimestamp'], 'reason': Required["Literal['support_request', 'fraud', 'operator_correction', 'development_reset']"], 'issuerPrincipalId': Required['PrincipalId'], 'recordedAt': Required['UtcTimestamp'], 'issuerScopeHash': Required['Hash'], 'ownerScopeHash': Required['Hash']})

AccountEntitlementWriteResultV1 = TypedDict('AccountEntitlementWriteResultV1', {'kind': Required["Literal['located']"], 'receipt': Required['AccountEntitlementReceiptV1'], 'event': Required['AccountEntitlementEventV1']})

AcquisitionId: TypeAlias = 'str'

ActionProposal = TypedDict('ActionProposal', {'kind': Required["Literal['world_action']"], 'action': Required["Literal['acknowledge_choice', 'request_scene_transition', 'request_item_use', 'record_observation']"], 'targetId': Required['str'], 'basisObservationIds': Required['list[ObservationId]'], 'expectedWorldRevision': Required['Counter']})

ActionQuote = TypedDict('ActionQuote', {'quoteId': Required['QuoteId'], 'principalId': Required['PrincipalId'], 'actionFingerprint': Required['Hash'], 'priceVersion': Required['Hash'], 'creditUnits': Required['CreditUnits'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'reservesFunds': Required['Literal[False]']})

ActionQuoteLocated = TypedDict('ActionQuoteLocated', {'kind': Required["Literal['located']"], 'branchId': Required['BranchId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'result': Required['ActionQuote']})

ActionQuoteReadQuery = TypedDict('ActionQuoteReadQuery', {'branchId': Required['BranchId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ActionQuoteReadResult: TypeAlias = 'Union[ActionQuoteLocated, OriginalReceiptNotLocated]'

ActorContextPack: TypeAlias = 'Union[PublicActorContextPack, PrivateActorContextPack, PersonaLearningPublicActorContextV1]'

ActorPrivateCastMemberV1: TypeAlias = 'Union[TypedDict(\'ActorPrivateCastMemberV1_oneOf\', {\'actorCharacterId\': Required[\'str\'], \'mode\': Required["Literal[\'private_then_public\']"], \'privateReadConsentHash\': Required[\'Hash\'], \'privatePlanningConsentHash\': Required[\'Hash\'], \'stages\': Required[\'list[ActorPrivateStagePlanV1]\']}), TypedDict(\'ActorPrivateCastMemberV1_oneOf\', {\'actorCharacterId\': Required[\'str\'], \'mode\': Required["Literal[\'public_only\']"], \'privateReadConsentHash\': Required["Literal[\'\']"], \'privatePlanningConsentHash\': Required["Literal[\'\']"], \'stages\': Required[\'list[ActorPrivateStagePlanV1]\']})]'

ActorPrivateCastPlanV1 = TypedDict('ActorPrivateCastPlanV1', {'schemaVersion': Required["Literal['1']"], 'quoteId': Required['str'], 'quoteHash': Required['Hash'], 'scopeHash': Required['Hash'], 'inputHash': Required['Hash'], 'releaseHash': Required['Hash'], 'userChargeUnits': Required['str'], 'supplierCurrency': Required['str'], 'supplierPoolMinor': Required['int'], 'normalCallLimit': Required['int'], 'extraCallLimit': Required['int'], 'extraSupplierPoolMinor': Required['int'], 'explicitPublicOnlyConsent': Required['bool'], 'actors': Required['list[ActorPrivateCastMemberV1]'], 'expiresAt': Required['str']})

ActorPrivateCastProcurementTermsV1 = TypedDict('ActorPrivateCastProcurementTermsV1', {'kind': Required["Literal['world_actor_cast']"], 'schemaVersion': Required["Literal['1']"], 'releaseHash': Required['Hash'], 'supplierCurrency': Required['str'], 'supplierPoolMinor': Required['int'], 'normalCallLimit': Required['int'], 'extraCallLimit': Required['int'], 'extraSupplierPoolMinor': Required['int'], 'explicitPublicOnlyConsent': Required['bool'], 'actors': Required['list[ActorPrivateCastMemberV1]']})

ActorPrivateCastQuoteV1 = TypedDict('ActorPrivateCastQuoteV1', {'kind': Required["Literal['world_actor_cast']"], 'planHash': Required['Hash'], 'plan': Required['ActorPrivateCastPlanV1']})

ActorPrivateConfigurationOriginalQueryV1 = TypedDict('ActorPrivateConfigurationOriginalQueryV1', {'schemaVersion': Required["Literal['1']"], 'idempotencyKey': Required['str'], 'requestFingerprint': Required['Hash']})

ActorPrivateConfigurationOriginalResultV1: TypeAlias = 'Union[TypedDict(\'ActorPrivateConfigurationOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']}), TypedDict(\'ActorPrivateConfigurationOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'ActorPrivateConfigurationReceiptV1\']})]'

ActorPrivateConfigurationQueryV1 = TypedDict('ActorPrivateConfigurationQueryV1', {'schemaVersion': Required["Literal['1']"], 'releaseHash': Required['Hash'], 'characterId': Required['str']})

ActorPrivateConfigurationReceiptV1 = TypedDict('ActorPrivateConfigurationReceiptV1', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['str'], 'releaseHash': Required['Hash'], 'configurationHash': Required['Hash'], 'configuration': Required['ActorPrivateConfigurationV1'], 'state': Required["Literal['saved']"]})

ActorPrivateConfigurationRequestV1 = TypedDict('ActorPrivateConfigurationRequestV1', {'schemaVersion': Required["Literal['1']"], 'releaseHash': Required['Hash'], 'configuration': Required['ActorPrivateConfigurationV1'], 'declaration': Required["Literal['i_authorize_finite_public_instructions']"]})

ActorPrivateConfigurationStateV1: TypeAlias = 'Union[TypedDict(\'ActorPrivateConfigurationStateV1_oneOf\', {\'kind\': Required["Literal[\'not_configured\']"]}), TypedDict(\'ActorPrivateConfigurationStateV1_oneOf\', {\'kind\': Required["Literal[\'configured\']"], \'configuration\': Required[\'ActorPrivateConfigurationV1\']})]'

ActorPrivateConfigurationV1 = TypedDict('ActorPrivateConfigurationV1', {'schemaVersion': Required["Literal['1']"], 'characterId': Required['str'], 'revision': Required['int'], 'mode': Required["Literal['disabled', 'private_then_public']"], 'privateModelKey': Required['str'], 'publicModelKey': Required['str'], 'privateReadConsent': Required['bool'], 'privatePlanningConsent': Required['bool'], 'publicInstructionDisclosure': Required['list[ActorPublicInstructionCodeV1]'], 'allowPublicOnly': Required['bool']})

ActorPrivateOptionV1 = TypedDict('ActorPrivateOptionV1', {'optionId': Required['str'], 'actionId': Required['str'], 'targetId': Required["Literal['']"], 'publicInstruction': Required['ActorPublicInstructionCodeV1']})

ActorPrivateProviderBillingSourceV1 = TypedDict('ActorPrivateProviderBillingSourceV1', {'kind': Required["Literal['world_actor_stage']"], 'requiredRole': Required["Literal['PLAYER']"], 'stage': Required["Literal['private_planner', 'public_realizer']"], 'dispatchId': Required['str'], 'actorCharacterId': Required['str'], 'action': Required["Literal['generate']"]})

ActorPrivateResolutionBindingV1 = TypedDict('ActorPrivateResolutionBindingV1', {'scopeHash': Required['Hash'], 'instanceId': Required['str'], 'branchId': Required['str'], 'turnId': Required['str'], 'runId': Required['str'], 'actorCharacterId': Required['str'], 'stage': Required["Literal['private_planner', 'public_realizer']"], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['str'], 'runtimeAuthorizationId': Required['str'], 'runtimeAuthorizationRevision': Required['int'], 'physicalBindingHash': Required['Hash'], 'fence': Required['int'], 'authorityGeneration': Required['int'], 'consumedAt': Required['str']})

ActorPrivateResolutionEnvelopeV1 = TypedDict('ActorPrivateResolutionEnvelopeV1', {'schemaVersion': Required["Literal['1']"], 'evidence': Required['ActorPrivateResolutionEvidenceV1'], 'signature': Required['str']})

ActorPrivateResolutionEvidenceV1 = TypedDict('ActorPrivateResolutionEvidenceV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['dreamecho.world_actor.execution_exclusion.v1']"], 'audience': Required["Literal['dreamecho.core.world_actor_resolution.v1']"], 'issuer': Required['str'], 'keyId': Required['str'], 'binding': Required['ActorPrivateResolutionBindingV1'], 'outcome': Required["Literal['not_sent', 'rejected_not_executed']"], 'noExecution': Required['Literal[True]'], 'noOutput': Required['Literal[True]'], 'issuedAt': Required['str'], 'expiresAt': Required['str']})

ActorPrivateResolutionLookupV1 = TypedDict('ActorPrivateResolutionLookupV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['dreamecho.world_actor.execution_lookup.v1']"], 'audience': Required["Literal['dreamecho.execution_audit.v2']"], 'binding': Required['ActorPrivateResolutionBindingV1']})

ActorPrivateRuntimeAuthorizationV1 = TypedDict('ActorPrivateRuntimeAuthorizationV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.actor_private_planner.v1']"], 'stage': Required["Literal['private_planner']"], 'scope': Required['ScopeIdentity'], 'turnId': Required['str'], 'runId': Required['str'], 'actorCharacterId': Required['str'], 'sceneId': Required['str'], 'worldRevision': Required['int'], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'providerIdempotencyKey': Required['str'], 'providerIdentity': Required['str'], 'configurationHash': Required['Hash'], 'routeHash': Required['Hash'], 'planHash': Required['Hash'], 'releaseHash': Required['Hash'], 'roleConsentHash': Required['Hash'], 'contextHash': Required['Hash'], 'contextCanonicalHash': Required['Hash'], 'manifestHash': Required['Hash'], 'optionsHash': Required['Hash'], 'executionFence': Required['int'], 'authorityGeneration': Required['int'], 'maxOutputTokens': Required['int'], 'supplierUpperBoundMinor': Required['int'], 'issuedAt': Required['str'], 'expiresAt': Required['str'], 'requestHash': Required['Hash'], 'proof': Required['str'], 'authorizationId': Required['str'], 'outputRightsHash': Required['Hash']})

ActorPrivateRuntimeRequestV1 = TypedDict('ActorPrivateRuntimeRequestV1', {'schemaVersion': Required["Literal['1']"], 'authorization': Required['ActorPrivateRuntimeAuthorizationV1'], 'contextPack': Required['ContextPack'], 'options': Required['list[ActorPrivateOptionV1]'], 'workingIntent': Required['WorkingTurnIntent']})

ActorPrivateRuntimeResultV1: TypeAlias = 'Union[TypedDict(\'ActorPrivateRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'proposed\']"], \'selection\': Required[\'ActorPrivateSelectionV1\'], \'transport\': Required[\'RuntimeTextTransportResponseV1\']}), TypedDict(\'ActorPrivateRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'rejected\']"], \'selection\': Required[\'None\'], \'transport\': Required[\'RuntimeTextTransportResponseV1\']}), TypedDict(\'ActorPrivateRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'not_sent\']"], \'selection\': Required[\'None\'], \'transport\': Required[\'RuntimeTextTransportNotSentV1\']}), TypedDict(\'ActorPrivateRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'unknown\']"], \'selection\': Required[\'None\'], \'transport\': Required[\'RuntimeTextTransportUnknownV1\']})]'

ActorPrivateRuntimeRouteApprovalV1 = TypedDict('ActorPrivateRuntimeRouteApprovalV1', {'schemaVersion': Required["Literal['1']"], 'stage': Required["Literal['private_planner', 'public_realizer']"], 'modelKey': Required['str'], 'routeHash': Required['Hash'], 'outputRightsHash': Required['Hash'], 'runtimeAuthorizationId': Required['str'], 'runtimeAuthorizationRevision': Required['int'], 'validUntil': Required['str'], 'approvalOperationId': Required['str'], 'declaration': Required["Literal['i_authorize_this_physical_route_for_exact_actor_stage']"]})

ActorPrivateSelectionV1 = TypedDict('ActorPrivateSelectionV1', {'schemaVersion': Required["Literal['1']"], 'optionIds': Required['list[str]']})

ActorPrivateStagePlanV1 = TypedDict('ActorPrivateStagePlanV1', {'stage': Required["Literal['private_planner', 'public_realizer']"], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'modelKey': Required['str'], 'routeHash': Required['Hash'], 'authorizationId': Required['str'], 'outputRightsHash': Required['Hash'], 'supplierUpperBoundMinor': Required['int'], 'maxOutputTokens': Required['int']})

ActorPublicCertificateV1 = TypedDict('ActorPublicCertificateV1', {'schemaVersion': Required["Literal['1']"], 'certificateId': Required['str'], 'actorCharacterId': Required['str'], 'sceneId': Required['str'], 'worldRevision': Required['int'], 'outputAudience': Required["Literal['PUBLIC']"], 'instructions': Required['list[ActorPublicInstructionV1]']})

ActorPublicInstructionCodeV1: TypeAlias = "Literal['ACKNOWLEDGE', 'ASK_PUBLIC_QUESTION', 'DECLINE_POLITELY', 'EXPRESS_CAUTION', 'OFFER_PUBLIC_HELP']"

ActorPublicInstructionV1 = TypedDict('ActorPublicInstructionV1', {'actionId': Required['str'], 'targetId': Required["Literal['']"], 'instruction': Required['ActorPublicInstructionCodeV1']})

ActorPublicRealizerInputV1 = TypedDict('ActorPublicRealizerInputV1', {'schemaVersion': Required["Literal['1']"], 'contextPack': Required['ContextPack'], 'publicCertificate': Required['ActorPublicCertificateV1']})

ActorPublicRuntimeAuthorizationV1 = TypedDict('ActorPublicRuntimeAuthorizationV1', {'schemaVersion': Required["Literal['1']"], 'scope': Required['ScopeIdentity'], 'turnId': Required['str'], 'runId': Required['str'], 'actorCharacterId': Required['str'], 'sceneId': Required['str'], 'worldRevision': Required['int'], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'providerIdempotencyKey': Required['str'], 'providerIdentity': Required['str'], 'configurationHash': Required['Hash'], 'routeHash': Required['Hash'], 'contextHash': Required['Hash'], 'executionFence': Required['int'], 'authorityGeneration': Required['int'], 'maxOutputTokens': Required['int'], 'supplierUpperBoundMinor': Required['int'], 'issuedAt': Required['str'], 'expiresAt': Required['str'], 'requestHash': Required['Hash'], 'proof': Required['str'], 'authorizationId': Required['str'], 'outputRightsHash': Required['Hash'], 'protocol': Required["Literal['dreamecho.actor_public_realizer.v1']"], 'stage': Required["Literal['public_realizer']"], 'publicContextCanonicalHash': Required['Hash'], 'publicCertificateHash': Required['Hash'], 'publicManifestHash': Required['Hash']})

ActorPublicRuntimeRequestV1 = TypedDict('ActorPublicRuntimeRequestV1', {'schemaVersion': Required["Literal['1']"], 'authorization': Required['ActorPublicRuntimeAuthorizationV1'], 'contextPack': Required['ContextPack'], 'publicCertificate': Required['ActorPublicCertificateV1'], 'executionManifest': Required['SourceManifest'], 'workingIntent': Required['WorkingTurnIntent']})

ActorPublicRuntimeResultV1: TypeAlias = 'Union[TypedDict(\'ActorPublicRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'proposed\']"], \'items\': Required[\'list[DialogueProposal]\'], \'transport\': Required[\'RuntimeTextTransportResponseV1\']}), TypedDict(\'ActorPublicRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'rejected\']"], \'items\': Required[\'None\'], \'transport\': Required[\'RuntimeTextTransportResponseV1\']}), TypedDict(\'ActorPublicRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'not_sent\']"], \'items\': Required[\'None\'], \'transport\': Required[\'RuntimeTextTransportNotSentV1\']}), TypedDict(\'ActorPublicRuntimeResultV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'dispatchId\': Required[\'str\'], \'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'status\': Required["Literal[\'unknown\']"], \'items\': Required[\'None\'], \'transport\': Required[\'RuntimeTextTransportUnknownV1\']})]'

AgentProposal = TypedDict('AgentProposal', {'schemaVersion': Required['SchemaVersion'], 'candidateId': Required['CandidateId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'planRevision': Required['Counter'], 'stepId': Required['str'], 'expectedWorldRevision': Required['Counter'], 'expectedFence': Required['Counter'], 'expectedAuthorityGeneration': Required['Counter'], 'contextId': Required['ContextId'], 'contextHash': Required['Hash'], 'proposalDigest': Required['Hash'], 'outputAudience': Required['OutputAudience'], 'items': Required['list[ProposalItem]'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision']})

AnalyticsAggregateUnitsV1: TypeAlias = 'str'

ApprovedExperimentCompilerPolicyV1: TypeAlias = "Literal['dreamecho.approved_experiment.public_projection.v1']"

ApprovedExperimentCompilerPolicyV2: TypeAlias = "Literal['dreamecho.approved_experiment.public_projection.v2']"

ApprovedExperimentContentOriginV1 = TypedDict('ApprovedExperimentContentOriginV1', {'kind': Required["Literal['approved_experiment_content']"], 'contentOwner': Required['PrivatePlaytestContentOwner'], 'grant': Required['ApprovedExperimentGrantV1']})

ApprovedExperimentContentOriginV2 = TypedDict('ApprovedExperimentContentOriginV2', {'kind': Required["Literal['approved_experiment_content']"], 'contentOwner': Required['PrivatePlaytestContentOwner'], 'grant': Required['ApprovedExperimentGrantV2']})

ApprovedExperimentContextProjectionV1 = TypedDict('ApprovedExperimentContextProjectionV1', {'origin': Required['ApprovedExperimentContentOriginV1'], 'sourceKind': Required["Literal['content_approved_experiment_projection']"], 'ingressSource': Required['SourceRef'], 'projection': Required['ApprovedExperimentCurrentPublicViewV1'], 'sourceProjectionHash': Required['Hash'], 'projectionHash': Required['Hash']})

ApprovedExperimentContextProjectionV2 = TypedDict('ApprovedExperimentContextProjectionV2', {'viewKind': Required["Literal['current_scene_approved_v2']"], 'origin': Required['ApprovedExperimentContentOriginV2'], 'sourceKind': Required["Literal['content_approved_experiment_projection']"], 'ingressSource': Required['SourceRef'], 'sourceProjectionHash': Required['Hash'], 'currentSceneId': Required['SceneId'], 'currentWorldRevision': Required['Counter'], 'projection': Required['ApprovedExperimentCurrentPublicViewV2'], 'projectionHash': Required['Hash']})

ApprovedExperimentCoverageRequirementV2 = TypedDict('ApprovedExperimentCoverageRequirementV2', {'kind': Required["Literal['scene', 'choice', 'item', 'hotspot', 'actor', 'private_planner']"], 'sceneId': Required['str'], 'objectId': Required['str'], 'decisionPointId': Required['str'], 'targetSceneId': Required['str']})

ApprovedExperimentCurrentPublicViewV1 = TypedDict('ApprovedExperimentCurrentPublicViewV1', {'schemaVersion': Required["Literal['1']"], 'compilerPolicy': Required['ApprovedExperimentCompilerPolicyV1'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['ApprovedExperimentPublicSceneV1'], 'characters': Required['list[PublicPlaytestCharacter]'], 'worldStory': Required['ApprovedExperimentCurrentStoryV1']})

ApprovedExperimentCurrentPublicViewV2 = TypedDict('ApprovedExperimentCurrentPublicViewV2', {'schemaVersion': Required["Literal['2']"], 'compilerPolicy': Required['ApprovedExperimentCompilerPolicyV2'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestSceneV5'], 'characters': Required['list[PublicPlaytestCharacter]'], 'worldStory': Required["TypedDict('ApprovedExperimentCurrentPublicViewV2_worldStory', {'background': Required['str'], 'playerIdentity': Required['str'], 'rules': Required['str'], 'statusDefinitions': Required['list[ContentWorldStatusItemV1]']})"], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV5']})

ApprovedExperimentCurrentStoryV1 = TypedDict('ApprovedExperimentCurrentStoryV1', {'background': Required['str'], 'playerIdentity': Required['str'], 'rules': Required['str']})

ApprovedExperimentEntryAvailableV1 = TypedDict('ApprovedExperimentEntryAvailableV1', {'kind': Required["Literal['available']"], 'binding': Required['ApprovedExperimentEntryBindingV1'], 'worldRevision': Required['Counter'], 'projection': Required['ApprovedExperimentProjectionV1'], 'ingressSource': Required['SourceRef'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'readScope': Required['PublicSceneReadScope'], 'outputAudience': Required['PublicAudience'], 'lease': Required['ApprovedExperimentEntryLeaseV1']})

ApprovedExperimentEntryAvailableV2 = TypedDict('ApprovedExperimentEntryAvailableV2', {'kind': Required["Literal['available']"], 'binding': Required['ApprovedExperimentEntryBindingV2'], 'worldRevision': Required['Counter'], 'projection': Required['ApprovedExperimentCurrentPublicViewV2'], 'ingressSource': Required['SourceRef'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'readScope': Required['PublicSceneReadScope'], 'outputAudience': Required['PublicAudience'], 'lease': Required['ApprovedExperimentEntryLeaseV1'], 'sourceProjectionHash': Required['Hash'], 'projectionHash': Required['Hash'], 'initialOpening': Required['ApprovedExperimentOpeningHistoryV2'], 'presentationProjection': Required['ApprovedExperimentCurrentPublicViewV2'], 'presentationProjectionHash': Required['Hash'], 'presentationAudience': Required['PublicAudience']})

ApprovedExperimentEntryBindingV1 = TypedDict('ApprovedExperimentEntryBindingV1', {'kind': Required["Literal['approved_experiment']"], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'origin': Required['ApprovedExperimentContentOriginV1'], 'contentVersion': Required['Hash'], 'ingress': Required["TypedDict('ApprovedExperimentEntryBindingV1_ingress', {'sourceId': Required['SourceId'], 'sourceRevision': Required['Literal[1]'], 'contentHash': Required['Hash']})"], 'bindingHash': Required['Hash']})

ApprovedExperimentEntryBindingV2 = TypedDict('ApprovedExperimentEntryBindingV2', {'kind': Required["Literal['approved_experiment']"], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'origin': Required['ApprovedExperimentContentOriginV2'], 'contentVersion': Required['Hash'], 'ingress': Required["TypedDict('ApprovedExperimentEntryBindingV2_ingress', {'sourceId': Required['SourceId'], 'sourceRevision': Required['Literal[1]'], 'contentHash': Required['Hash']})"], 'bindingHash': Required['Hash']})

ApprovedExperimentEntryLeaseV1 = TypedDict('ApprovedExperimentEntryLeaseV1', {'kind': Required["Literal['owner_bound']"], 'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'authorizationVersion': Required['PositiveCounter'], 'entryBindingHash': Required['Hash'], 'sourceManifestHash': Required['Hash'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

ApprovedExperimentEntryUnavailableV1 = TypedDict('ApprovedExperimentEntryUnavailableV1', {'kind': Required["Literal['unavailable']"], 'instanceId': Required['InstanceId']})

ApprovedExperimentEntryViewV1: TypeAlias = 'Union[ApprovedExperimentEntryAvailableV1, ApprovedExperimentEntryUnavailableV1]'

ApprovedExperimentEntryViewV2: TypeAlias = 'Union[ApprovedExperimentEntryAvailableV2, ApprovedExperimentEntryUnavailableV1]'

ApprovedExperimentGrantV1 = TypedDict('ApprovedExperimentGrantV1', {'schemaVersion': Required["Literal['1']"], 'grantId': Required['str'], 'viewerPrincipalId': Required['PrincipalId'], 'authorPrincipalId': Required['PrincipalId'], 'publicationId': Required['PublicationId'], 'publicationHash': Required['Hash'], 'publicationBindingHash': Required['Hash'], 'worldVersionId': Required['str'], 'compilerPolicy': Required['ApprovedExperimentCompilerPolicyV1'], 'projectionHash': Required['Hash'], 'contentVersion': Required['Hash'], 'createdAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'locale': Required['Locale']})

ApprovedExperimentGrantV2 = TypedDict('ApprovedExperimentGrantV2', {'schemaVersion': Required["Literal['2']"], 'grantId': Required['str'], 'viewerPrincipalId': Required['PrincipalId'], 'authorPrincipalId': Required['PrincipalId'], 'publicationId': Required['PublicationId'], 'publicationHash': Required['Hash'], 'publicationBindingHash': Required['Hash'], 'worldVersionId': Required['str'], 'compilerPolicy': Required['ApprovedExperimentCompilerPolicyV2'], 'projectionHash': Required['Hash'], 'contentVersion': Required['Hash'], 'createdAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'locale': Required['Locale'], 'coverageHash': Required['Hash']})

ApprovedExperimentOpeningHistoryV2 = TypedDict('ApprovedExperimentOpeningHistoryV2', {'kind': Required["Literal['authored_initial_history']"], 'entrySceneId': Required['SceneId'], 'sourceProjectionHash': Required['Hash'], 'openingHash': Required['Hash'], 'opening': Required['PublicPlaytestOpeningV5']})

ApprovedExperimentProjectionV1 = TypedDict('ApprovedExperimentProjectionV1', {'schemaVersion': Required["Literal['1']"], 'compilerPolicy': Required['ApprovedExperimentCompilerPolicyV1'], 'publicationId': Required['PublicationId'], 'publicationHash': Required['Hash'], 'publicationBindingHash': Required['Hash'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['ApprovedExperimentPublicSceneV1'], 'characters': Required['list[PublicPlaytestCharacter]'], 'worldStory': Required['ApprovedExperimentPublicStoryV1'], 'compatibilityRequirements': Required['CompatibilityRequirements']})

ApprovedExperimentProjectionV2 = TypedDict('ApprovedExperimentProjectionV2', {'schemaVersion': Required["Literal['2']"], 'compilerPolicy': Required['ApprovedExperimentCompilerPolicyV2'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestSceneV5'], 'scenes': Required['list[PublicPlaytestSceneV5]'], 'characters': Required['list[PublicPlaytestCharacter]'], 'worldStory': Required['PublicPlaytestWorldStoryV5'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV5'], 'publicationId': Required['PublicationId'], 'publicationHash': Required['Hash'], 'publicationBindingHash': Required['Hash']})

ApprovedExperimentPublicSceneV1 = TypedDict('ApprovedExperimentPublicSceneV1', {'sceneId': Required['SceneId'], 'title': Required['str'], 'description': Required['str']})

ApprovedExperimentPublicStoryV1 = TypedDict('ApprovedExperimentPublicStoryV1', {'background': Required['str'], 'playerIdentity': Required['str'], 'rules': Required['str'], 'opening': Required['PublicPlaytestOpeningV5']})

ApprovedExperimentRequiredCoverageV2: TypeAlias = 'list[ApprovedExperimentCoverageRequirementV2]'

ApprovedExperimentUnsupportedDetailsV1 = TypedDict('ApprovedExperimentUnsupportedDetailsV1', {'reason': Required["Literal['approved_experiment_capability_not_supported']"], 'feature': Required["Literal['locale', 'fallback']"]})

ApprovedExperimentWorldLocatedV1 = TypedDict('ApprovedExperimentWorldLocatedV1', {'kind': Required["Literal['located']"], 'receipt': Required['ApprovedExperimentWorldReceiptV1'], 'entryView': Required['ApprovedExperimentEntryViewV1']})

ApprovedExperimentWorldLocatedV2 = TypedDict('ApprovedExperimentWorldLocatedV2', {'kind': Required["Literal['located']"], 'receipt': Required['ApprovedExperimentWorldReceiptV2'], 'entryView': Required['Union[ApprovedExperimentEntryAvailableV2, ApprovedExperimentEntryUnavailableV1]']})

ApprovedExperimentWorldOriginalQueryV1 = TypedDict('ApprovedExperimentWorldOriginalQueryV1', {'schemaVersion': Required["Literal['1']"], 'authorPrincipalId': Required['PrincipalId'], 'publicationId': Required['PublicationId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ApprovedExperimentWorldOriginalResultV1: TypeAlias = 'Union[ApprovedExperimentWorldLocatedV1, TypedDict(\'ApprovedExperimentWorldOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

ApprovedExperimentWorldOriginalResultV2: TypeAlias = 'Union[ApprovedExperimentWorldLocatedV2, TypedDict(\'ApprovedExperimentWorldOriginalResultV2_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

ApprovedExperimentWorldReceiptV1 = TypedDict('ApprovedExperimentWorldReceiptV1', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['approved_experiment.world.create']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'instance': Required['WorldInstance'], 'entryBinding': Required['ApprovedExperimentEntryBindingV1'], 'createdAt': Required['UtcTimestamp']})

ApprovedExperimentWorldReceiptV2 = TypedDict('ApprovedExperimentWorldReceiptV2', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['approved_experiment.world.create']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'instance': Required['WorldInstance'], 'entryBinding': Required['ApprovedExperimentEntryBindingV2'], 'createdAt': Required['UtcTimestamp']})

ApprovedOwnedRoleRequirementV2 = TypedDict('ApprovedOwnedRoleRequirementV2', {'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'ownerPrincipalId': Required['PrincipalId'], 'displayName': Required['str']})

ApprovedRoleConsentRequiredDetailsV1 = TypedDict('ApprovedRoleConsentRequiredDetailsV1', {'reason': Required["Literal['actual_role_versions_require_explicit_world_use_consent']"]})

ApprovedRoleUseConsentRequestV2 = TypedDict('ApprovedRoleUseConsentRequestV2', {'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'declaration': Required["Literal['i_authorize_this_role_for_world_use']"], 'privateConfigurationUse': Required["Literal['not_permitted', 'observer_private_read']"], 'privatePlanning': Required["Literal['not_permitted', 'observer_only']"]})

ApprovedRoleUseConsentV2 = TypedDict('ApprovedRoleUseConsentV2', {'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'declaration': Required["Literal['i_authorize_this_role_for_world_use']"], 'privateConfigurationUse': Required["Literal['not_permitted', 'observer_private_read']"], 'privatePlanning': Required["Literal['not_permitted', 'observer_only']"], 'ownerPrincipalId': Required['PrincipalId']})

ApprovedText: TypeAlias = 'str'

ApprovedWorldReleaseAuthorityV2 = TypedDict('ApprovedWorldReleaseAuthorityV2', {'publicationHash': Required['Hash'], 'binding': Required['PublicationUGCBindingV1'], 'report': Required['PublicationUGCValidationV1'], 'worldVersionId': Required['PrivatePlaytestWorldVersionId'], 'locale': Required['Locale'], 'requiredCharacterConsents': Required['list[ApprovedOwnedRoleRequirementV2]'], 'scope': Required["Literal['same_owner_roles_only']"]})

ApprovedWorldReleaseOriginalQueryV2 = TypedDict('ApprovedWorldReleaseOriginalQueryV2', {'schemaVersion': Required["Literal['2']"], 'publicationId': Required['PublicationId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ApprovedWorldReleaseOriginalResultV2: TypeAlias = 'Union[TypedDict(\'ApprovedWorldReleaseOriginalResultV2_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'ApprovedWorldReleaseReceiptV2\']}), TypedDict(\'ApprovedWorldReleaseOriginalResultV2_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

ApprovedWorldReleaseReceiptV2 = TypedDict('ApprovedWorldReleaseReceiptV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['approved_experiment.world_release.v2']"], 'publicationId': Required['PublicationId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'release': Required['ApprovedWorldReleaseV2'], 'createdAt': Required['UtcTimestamp']})

ApprovedWorldReleaseStateV2 = TypedDict('ApprovedWorldReleaseStateV2', {'schemaVersion': Required["Literal['2']"], 'publicationId': Required['PublicationId'], 'state': Required["Literal['not_released', 'active', 'expired', 'revoked', 'stale']"], 'release': Required['Union[None, ApprovedWorldReleaseV2]'], 'authority': Required['Union[None, ApprovedWorldReleaseAuthorityV2]'], 'databaseNow': Required['UtcTimestamp']})

ApprovedWorldReleaseV2 = TypedDict('ApprovedWorldReleaseV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['OperationId'], 'action': Required["Literal['grant', 'revoke']"], 'purpose': Required["Literal['player_world_entry']"], 'authorPrincipalId': Required['PrincipalId'], 'publicationId': Required['PublicationId'], 'publicationHash': Required['Hash'], 'bindingHash': Required['Hash'], 'binding': Required['PublicationUGCBindingV1'], 'locale': Required['Locale'], 'worldVersionId': Required['PrivatePlaytestWorldVersionId'], 'reportHash': Required['Hash'], 'compilerPolicies': Required['list[Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]]'], 'privateConfigurationUse': Required["Literal['not_permitted', 'observer_private_read']"], 'privatePlanning': Required["Literal['not_permitted', 'observer_only']"], 'characterConsents': Required['list[ApprovedRoleUseConsentV2]'], 'previousReleaseHash': Required['Union[None, Hash]'], 'releaseHash': Required['Hash'], 'createdAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

ArchiveCharacterAssetRequest = TypedDict('ArchiveCharacterAssetRequest', {'reason': Required["Literal['owner_requested']"]})

AssetChunkEgressBounds = TypedDict('AssetChunkEgressBounds', {'kind': Required["Literal['asset_chunk']"], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'chunkIndex': Required['Counter'], 'byteOffset': Required['Counter'], 'maxBytes': Required['int']})

AssetId: TypeAlias = 'str'

AssetManifest = TypedDict('AssetManifest', {'manifestVersion': Required['Hash'], 'assets': Required['list[AssetRef]'], 'governanceRevision': Required['GovernanceRevision']})

AssetRef = TypedDict('AssetRef', {'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'objectVersionId': Required['str'], 'contentHash': Required['Hash'], 'governanceRevision': Required['GovernanceRevision'], 'licenseVersion': Required['Hash'], 'audience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest']})

AuthorCapabilityBackendV2 = TypedDict('AuthorCapabilityBackendV2', {'model': Required['CapabilityProcurementModelV2'], 'endpointBindingHash': Required['Hash'], 'maxCallsPerMinute': Required['int'], 'maxOutputTokens': Required['int']})

AuthorCapabilityCoreEndpointsV2 = TypedDict('AuthorCapabilityCoreEndpointsV2', {'schemaVersion': Required["Literal['2']"], 'initial': Required["list[TypedDict('AuthorCapabilityCoreEndpointsV2_initial_items', {'endpoint': Required['str'], 'credentialReference': Required['str']})]"], 'followOn': Required["list[TypedDict('AuthorCapabilityCoreEndpointsV2_followOn_items', {'endpoint': Required['str'], 'credentialReference': Required['str']})]"]})

AuthorCapabilityFirstDispatchV2 = TypedDict('AuthorCapabilityFirstDispatchV2', {'operationId': Required['str'], 'taskId': Required['str'], 'attemptId': Required['str'], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'providerIdempotencyKey': Required['str'], 'providerIdentity': Required['str'], 'requestHash': Required['Hash'], 'authorizedAt': Required['str']})

AuthorCapabilityFrozenQuoteV2 = TypedDict('AuthorCapabilityFrozenQuoteV2', {'Scope': Required['ImageVideoAuthorScopeV2'], 'Plan': Required['CapabilityProcurementPlanV2'], 'PlanHash': Required['Hash'], 'Backends': Required['list[AuthorCapabilityBackendV2]'], 'QuoteJSON': Required['PerformanceRetailQuoteWriteResultV1']})

AuthorCapabilityInitialRuntimeDeploymentV2 = TypedDict('AuthorCapabilityInitialRuntimeDeploymentV2', {'schemaVersion': Required["Literal['2']"], 'http': Required['TypedDict(\'AuthorCapabilityInitialRuntimeDeploymentV2_http\', {\'host\': Required[\'str\'], \'port\': Required[\'int\'], \'mode\': Required["Literal[\'production\', \'development-loopback\']"], \'tls_cert_file\': Required[\'Union[str, None]\'], \'tls_key_file\': Required[\'Union[str, None]\'], \'tls_client_ca_file\': Required[\'Union[str, None]\'], \'request_timeout_seconds\': Required[\'int\'], \'provider_timeout_seconds\': Required[\'int\']})'], 'provider': Required["TypedDict('AuthorCapabilityInitialRuntimeDeploymentV2_provider', {'provider_identity': Required['str'], 'endpoint': Required['str'], 'model': Required['str'], 'credential_reference': Required['str'], 'max_output_tokens': Required['int'], 'timeout_seconds': Required['int'], 'max_request_bytes': Required['int'], 'max_response_bytes': Required['int'], 'max_in_flight': Required['int'], 'development_loopback': Required['bool']})"], 'configurationHash': Required['Hash'], 'recipeKey': Required['str'], 'recipeVersion': Required['Hash']})

AuthorCapabilityObservationV2 = TypedDict('AuthorCapabilityObservationV2', {'schemaVersion': Required["Literal['2']"], 'requestHash': Required['Hash'], 'status': Required["Literal['proposed', 'not_sent', 'unknown']"], 'candidateHash': Required['Union[Hash, None]'], 'resultHash': Required['Hash'], 'transport': Required['RuntimeTextTransportResponseV1']})

AuthorCapabilityQuoteRequestV2 = TypedDict('AuthorCapabilityQuoteRequestV2', {'schemaVersion': Required["Literal['2']"], 'request': Required["TypedDict('AuthorCapabilityQuoteRequestV2_request', {'ownerScopeHash': Required['Hash'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'entitlementRevision': Required['Counter'], 'task': Required['PerformanceAuthorRetailTaskV1']})"], 'procurement': Required["TypedDict('AuthorCapabilityQuoteRequestV2_procurement', {'allowBackup': Required['bool'], 'allowUncertainPrimaryBackup': Required['bool'], 'maxGenerationCalls': Required['int'], 'maxReadOnlyPollCalls': Required['Literal[0]']})"]})

AuthorCapabilityQuoteResultV2 = TypedDict('AuthorCapabilityQuoteResultV2', {'schemaVersion': Required["Literal['2']"], 'quote': Required['PerformanceRetailQuoteWriteResultV1'], 'procurementPlan': Required['CapabilityProcurementPlanV2'], 'planHash': Required['Hash'], 'expiresAt': Required['str']})

AuthorCapabilityRuntimeBindingV2 = TypedDict('AuthorCapabilityRuntimeBindingV2', {'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'physicalBindingHash': Required['Hash'], 'providerConfigurationHash': Required['Hash'], 'providerProfileKey': Required['str']})

AuthorCapabilityRuntimeDeploymentV2 = TypedDict('AuthorCapabilityRuntimeDeploymentV2', {'schemaVersion': Required["Literal['2']"], 'http': Required['TypedDict(\'AuthorCapabilityRuntimeDeploymentV2_http\', {\'host\': Required[\'str\'], \'port\': Required[\'int\'], \'mode\': Required["Literal[\'production\', \'development-loopback\']"], \'tls_cert_file\': Required[\'Union[str, None]\'], \'tls_key_file\': Required[\'Union[str, None]\'], \'tls_client_ca_file\': Required[\'Union[str, None]\'], \'request_timeout_seconds\': Required[\'int\'], \'provider_timeout_seconds\': Required[\'int\']})'], 'provider': Required["TypedDict('AuthorCapabilityRuntimeDeploymentV2_provider', {'provider_identity': Required['str'], 'endpoint': Required['str'], 'model': Required['str'], 'credential_reference': Required['str'], 'max_output_tokens': Required['int'], 'timeout_seconds': Required['int'], 'max_request_bytes': Required['int'], 'max_response_bytes': Required['int'], 'max_in_flight': Required['int'], 'development_loopback': Required['bool']})"], 'configurationHash': Required['Hash'], 'recipeKey': Required['str'], 'recipeVersion': Required['Hash'], 'binding': Required['AuthorCapabilityRuntimeBindingV2']})

AuthorCapabilityTextAuthorizationV2 = TypedDict('AuthorCapabilityTextAuthorizationV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['dreamecho.author_capability.text_consumption.v2']"], 'audience': Required["Literal['dreamecho-author-capability-runtime']"], 'permission': Required["Literal['authoring.text.generate']"], 'anchor': Required['RoutingOperationAnchorV1'], 'taskId': Required['JobId'], 'taskHash': Required['Hash'], 'contextHash': Required['Hash'], 'contextCanonicalBytes': Required['int'], 'configurationHash': Required['Hash'], 'dependencyManifestHash': Required['Hash'], 'targetField': Required["Literal['publicDescription', 'tags', 'synopsis']"], 'routingAttemptId': Required['RoutingAttemptIdV1'], 'dispatchAuthorizationId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'providerIdempotencyKey': Required['str'], 'providerIdentity': Required['str'], 'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'controlVersion': Required['PositiveCounter'], 'executionFence': Required['PositiveCounter'], 'authorityGeneration': Required['Counter'], 'budgetVersion': Required['Hash'], 'attemptNumber': Required['int'], 'budgetKind': Required["Literal['normal', 'extra']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'requestHash': Required['Hash'], 'proof': Required['str'], 'adapterKey': Required["Literal['dreamecho_author_capability_text_v2']"], 'adapterVersion': Required["Literal['2']"], 'planHash': Required['Hash'], 'firstDispatchHash': Required['Hash'], 'modelIndex': Required['int'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerConfigurationHash': Required['Hash'], 'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'physicalBindingHash': Required['Hash'], 'claimId': Required['str'], 'leaseEpoch': Required['int']})

AuthorCapabilityTextExecutionNoCandidateV2 = TypedDict('AuthorCapabilityTextExecutionNoCandidateV2', {'schemaVersion': Required["Literal['2']"], 'status': Required["Literal['not_sent', 'unknown']"], 'binding': Required['AuthorCapabilityTextResultBindingV2'], 'candidate': Required['None'], 'candidateHash': Required['None'], 'candidateCanonicalBytes': Required['None'], 'transport': Required['RuntimeTextTransportObservationV1']})

AuthorCapabilityTextExecutionProposedV2 = TypedDict('AuthorCapabilityTextExecutionProposedV2', {'schemaVersion': Required["Literal['2']"], 'status': Required["Literal['proposed']"], 'binding': Required['AuthorCapabilityTextResultBindingV2'], 'candidate': Required['PerformanceAuthorResultPayloadV1'], 'candidateHash': Required['Hash'], 'candidateCanonicalBytes': Required['int'], 'transport': Required['RuntimeTextTransportResponseV1']})

AuthorCapabilityTextExecutionRequestV2 = TypedDict('AuthorCapabilityTextExecutionRequestV2', {'schemaVersion': Required["Literal['2']"], 'task': Required['PerformanceAuthorRetailTaskV1'], 'context': Required['AuthorRuntimeContextV1'], 'authorization': Required['AuthorCapabilityTextAuthorizationV2'], 'procurementPlan': Required['CapabilityProcurementPlanV2'], 'firstDispatch': Required['AuthorCapabilityFirstDispatchV2']})

AuthorCapabilityTextExecutionResultV2: TypeAlias = 'Union[AuthorCapabilityTextExecutionNoCandidateV2, AuthorCapabilityTextExecutionProposedV2]'

AuthorCapabilityTextResultBindingV2 = TypedDict('AuthorCapabilityTextResultBindingV2', {'anchor': Required['RoutingOperationAnchorV1'], 'taskId': Required['JobId'], 'taskHash': Required['Hash'], 'contextHash': Required['Hash'], 'contextCanonicalBytes': Required['int'], 'configurationHash': Required['Hash'], 'dependencyManifestHash': Required['Hash'], 'targetField': Required["Literal['publicDescription', 'tags', 'synopsis']"], 'routingAttemptId': Required['RoutingAttemptIdV1'], 'dispatchAuthorizationId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'providerIdentity': Required['str'], 'controlVersion': Required['PositiveCounter'], 'executionFence': Required['PositiveCounter'], 'authorityGeneration': Required['Counter'], 'requestHash': Required['Hash'], 'adapterKey': Required["Literal['dreamecho_author_capability_text_v2']"], 'adapterVersion': Required["Literal['2']"], 'planHash': Required['Hash'], 'firstDispatchHash': Required['Hash'], 'modelIndex': Required['int'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerConfigurationHash': Required['Hash'], 'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'physicalBindingHash': Required['Hash'], 'claimId': Required['str'], 'leaseEpoch': Required['int']})

AuthorRuntimeBusinessCauseV1: TypeAlias = 'Union[AuthorRuntimeBusinessUserCauseV1, AuthorRuntimeBusinessSourceCauseV1, AuthorRuntimeBusinessDeadlineCauseV1]'

AuthorRuntimeBusinessDeadlineCauseV1 = TypedDict('AuthorRuntimeBusinessDeadlineCauseV1', {'kind': Required["Literal['execution_deadline_reached']"], 'executionDeadlineAt': Required['UtcTimestamp']})

AuthorRuntimeBusinessDispatchClaimV1 = TypedDict('AuthorRuntimeBusinessDispatchClaimV1', {'claimId': Required['str'], 'leaseEpoch': Required['PositiveCounter']})

AuthorRuntimeBusinessExclusionBodyV1 = TypedDict('AuthorRuntimeBusinessExclusionBodyV1', {'kind': Required["Literal['dreamecho.operations.author_runtime.business_exclusion.v1']"], 'ownerScopeHash': Required['Hash'], 'operationId': Required['str'], 'taskId': Required['JobId'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'exclusionId': Required['DecisionId'], 'dispatchId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'attemptId': Required['RoutingAttemptIdV1'], 'requestHash': Required['Hash'], 'beforeControlVersion': Required['PositiveCounter'], 'closedFence': Required['PositiveCounter'], 'nextFence': Required['PositiveCounter'], 'beforeTaskVersion': Required['PositiveCounter'], 'dispatchClaim': Required['AuthorRuntimeBusinessDispatchClaimV1'], 'currentTaskClaim': Required['AuthorRuntimeBusinessTaskClaimV1'], 'worker': Required['AuthorRuntimeBusinessWorkerV1'], 'authorityGeneration': Required['PositiveCounter'], 'authorityIdentityHash': Required['Hash'], 'writerEvidenceHash': Required['Hash'], 'cause': Required['AuthorRuntimeBusinessCauseV1'], 'decidedAt': Required['UtcTimestamp']})

AuthorRuntimeBusinessExclusionV1 = TypedDict('AuthorRuntimeBusinessExclusionV1', {'body': Required['AuthorRuntimeBusinessExclusionBodyV1'], 'contentHash': Required['Hash']})

AuthorRuntimeBusinessSourceCauseV1 = TypedDict('AuthorRuntimeBusinessSourceCauseV1', {'kind': Required["Literal['source_erased']"], 'inputSource': Required['PerformanceGenerationSourceReferenceV1'], 'ownerGovernanceEpoch': Required['Counter'], 'resolvedState': Required["Literal['ERASED']"]})

AuthorRuntimeBusinessTaskClaimV1 = TypedDict('AuthorRuntimeBusinessTaskClaimV1', {'runnerId': Required['str'], 'claimId': Required['str'], 'leaseEpoch': Required['PositiveCounter'], 'leaseUntil': Required['UtcTimestamp']})

AuthorRuntimeBusinessUserCauseV1 = TypedDict('AuthorRuntimeBusinessUserCauseV1', {'kind': Required["Literal['user_cancelled']"], 'cancellationCommandKey': Required['IdempotencyKey'], 'cancellationRequestFingerprint': Required['Hash'], 'expectedControlVersion': Required['PositiveCounter'], 'authorizationVersion': Required['PositiveCounter'], 'sessionEpoch': Required['Counter'], 'subjectExpiresAt': Required['UtcTimestamp']})

AuthorRuntimeBusinessWorkerV1 = TypedDict('AuthorRuntimeBusinessWorkerV1', {'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'assignedServiceLogin': Required['str']})

AuthorRuntimeCharacterBaselineV1 = TypedDict('AuthorRuntimeCharacterBaselineV1', {'source': Required['TypedDict(\'AuthorRuntimeCharacterBaselineV1_source\', {\'kind\': Required["Literal[\'character_revision\']"], \'characterAssetId\': Required[\'CharacterAssetId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\']})'], 'projectionKind': Required["Literal['character_public_v1']"], 'fields': Required["TypedDict('AuthorRuntimeCharacterBaselineV1_fields', {'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]']})"]})

AuthorRuntimeContextV1 = TypedDict('AuthorRuntimeContextV1', {'schemaVersion': Required["Literal['1']"], 'capability': Required["Literal['ugc_text', 'ugc_tags']"], 'recipeKey': Required['str'], 'recipeVersion': Required['Hash'], 'configurationHash': Required['Hash'], 'input': Required['PerformanceAuthorInputV1'], 'directReferences': Required['list[AuthorRuntimeDirectReferenceV1]'], 'editorBaseline': Required['AuthorRuntimeEditorBaselineV1'], 'locale': Required['Locale'], 'parameters': Required['Union[PerformanceTextParametersV1, PerformanceTagParametersV1]']})

AuthorRuntimeDirectReferenceV1: TypeAlias = 'Union[AuthorRuntimeInputReferenceV1, AuthorRuntimeResultReferenceV1]'

AuthorRuntimeEditorBaselineV1: TypeAlias = 'Union[AuthorRuntimeCharacterBaselineV1, AuthorRuntimeWorldBaselineV1]'

AuthorRuntimeInputReferenceV1 = TypedDict('AuthorRuntimeInputReferenceV1', {'source': Required['PerformanceGenerationSourceReferenceV1'], 'kind': Required["Literal['INPUT']"], 'payload': Required['PerformanceAuthorInputV1']})

AuthorRuntimeResultReferenceV1 = TypedDict('AuthorRuntimeResultReferenceV1', {'source': Required['PerformanceGenerationSourceReferenceV1'], 'kind': Required["Literal['RESULT']"], 'payload': Required['PerformanceAuthorResultPayloadV1']})

AuthorRuntimeTextAuthorizationV1 = TypedDict('AuthorRuntimeTextAuthorizationV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['dreamecho.author_runtime.text_consumption.v1']"], 'audience': Required["Literal['dreamecho-author-runtime']"], 'permission': Required["Literal['authoring.text.generate']"], 'anchor': Required['RoutingOperationAnchorV1'], 'taskId': Required['JobId'], 'taskHash': Required['Hash'], 'contextHash': Required['Hash'], 'contextCanonicalBytes': Required['int'], 'configurationHash': Required['Hash'], 'dependencyManifestHash': Required['Hash'], 'targetField': Required["Literal['publicDescription', 'tags', 'synopsis']"], 'routingAttemptId': Required['RoutingAttemptIdV1'], 'dispatchAuthorizationId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'providerIdempotencyKey': Required['str'], 'providerIdentity': Required['str'], 'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'controlVersion': Required['PositiveCounter'], 'executionFence': Required['PositiveCounter'], 'authorityGeneration': Required['Counter'], 'budgetVersion': Required['Hash'], 'attemptNumber': Required['int'], 'budgetKind': Required["Literal['normal', 'extra']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'requestHash': Required['Hash'], 'proof': Required['str'], 'adapterKey': Required["Literal['dreamecho_author_runtime_text_v1']"], 'adapterVersion': Required['Hash']})

AuthorRuntimeTextExecutionNoCandidateV1 = TypedDict('AuthorRuntimeTextExecutionNoCandidateV1', {'schemaVersion': Required["Literal['1']"], 'status': Required["Literal['not_sent', 'unknown']"], 'binding': Required['AuthorRuntimeTextResultBindingV1'], 'candidate': Required['None'], 'candidateHash': Required['None'], 'candidateCanonicalBytes': Required['None'], 'transport': Required['RuntimeTextTransportObservationV1']})

AuthorRuntimeTextExecutionProposedV1 = TypedDict('AuthorRuntimeTextExecutionProposedV1', {'schemaVersion': Required["Literal['1']"], 'status': Required["Literal['proposed']"], 'binding': Required['AuthorRuntimeTextResultBindingV1'], 'candidate': Required['PerformanceAuthorResultPayloadV1'], 'candidateHash': Required['Hash'], 'candidateCanonicalBytes': Required['int'], 'transport': Required['RuntimeTextTransportResponseV1']})

AuthorRuntimeTextExecutionRequestV1 = TypedDict('AuthorRuntimeTextExecutionRequestV1', {'schemaVersion': Required["Literal['1']"], 'task': Required['PerformanceAuthorRetailTaskV1'], 'context': Required['AuthorRuntimeContextV1'], 'authorization': Required['AuthorRuntimeTextAuthorizationV1']})

AuthorRuntimeTextExecutionResultV1: TypeAlias = 'Union[AuthorRuntimeTextExecutionProposedV1, AuthorRuntimeTextExecutionNoCandidateV1]'

AuthorRuntimeTextResultBindingV1 = TypedDict('AuthorRuntimeTextResultBindingV1', {'anchor': Required['RoutingOperationAnchorV1'], 'taskId': Required['JobId'], 'taskHash': Required['Hash'], 'contextHash': Required['Hash'], 'contextCanonicalBytes': Required['int'], 'configurationHash': Required['Hash'], 'dependencyManifestHash': Required['Hash'], 'targetField': Required["Literal['publicDescription', 'tags', 'synopsis']"], 'routingAttemptId': Required['RoutingAttemptIdV1'], 'dispatchAuthorizationId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'providerIdentity': Required['str'], 'controlVersion': Required['PositiveCounter'], 'executionFence': Required['PositiveCounter'], 'authorityGeneration': Required['Counter'], 'requestHash': Required['Hash'], 'adapterKey': Required["Literal['dreamecho_author_runtime_text_v1']"], 'adapterVersion': Required['Hash']})

AuthorRuntimeWorldBaselineV1 = TypedDict('AuthorRuntimeWorldBaselineV1', {'source': Required['TypedDict(\'AuthorRuntimeWorldBaselineV1_source\', {\'kind\': Required["Literal[\'world_draft_revision\']"], \'packageId\': Required[\'PackageId\'], \'draftId\': Required[\'DraftId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\']})'], 'projectionKind': Required["Literal['world_synopsis_v1']"], 'fields': Required["TypedDict('AuthorRuntimeWorldBaselineV1_fields', {'title': Required['str'], 'synopsis': Required['str']})"]})

AuthoringAdoptionRequest = TypedDict('AuthoringAdoptionRequest', {'candidateId': Required['CandidateId'], 'expectedDraftRevision': Required['Counter'], 'selectedFieldPaths': Required['list[str]'], 'localFieldValues': Required['list[AuthoringFieldDiff]']})

AuthoringAssetBindingIdV2: TypeAlias = 'str'

AuthoringAssetBindingV2 = TypedDict('AuthoringAssetBindingV2', {'schemaVersion': Required["Literal['2']"], 'bindingId': Required['AuthoringAssetBindingIdV2'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'originHash': Required['Hash'], 'target': Required['AuthoringAssetTargetV2'], 'slot': Required["Literal['portrait', 'motion', 'voice_sample', 'background', 'music', 'effect', 'ambient', 'voice']"], 'cue': NotRequired['MediaCueBindingRequestV1']})

AuthoringAssetCharacterTargetV2 = TypedDict('AuthoringAssetCharacterTargetV2', {'kind': Required["Literal['character']"], 'id': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash']})

AuthoringAssetEmptyBodyV2 = TypedDict('AuthoringAssetEmptyBodyV2', {})

AuthoringAssetListQueryV2 = TypedDict('AuthoringAssetListQueryV2', {'search': Required['str'], 'limit': Required['int'], 'afterAssetId': NotRequired['AssetId']})

AuthoringAssetListV2 = TypedDict('AuthoringAssetListV2', {'schemaVersion': Required["Literal['2']"], 'items': Required['list[AuthoringAssetV2]'], 'nextAssetId': NotRequired['AssetId']})

AuthoringAssetMetadataLeaseV2 = TypedDict('AuthoringAssetMetadataLeaseV2', {'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int']})

AuthoringAssetMetadataV2 = TypedDict('AuthoringAssetMetadataV2', {'title': Required['str'], 'tags': Required['list[str]'], 'sourceDeclarationUrl': NotRequired['str'], 'rights': Required['AuthoringAssetRightsV2']})

AuthoringAssetMutationLocatedV2 = TypedDict('AuthoringAssetMutationLocatedV2', {'kind': Required["Literal['located']"], 'mutationKind': Required["Literal['binding', 'share', 'review_ticket', 'review_decision']"], 'originalKey': Required['str'], 'requestFingerprint': Required['Hash'], 'createdAt': Required['UtcTimestamp'], 'receipt': Required['TypedDict(\'AuthoringAssetMutationLocatedV2_receipt\', {\'kind\': Required["Literal[\'recorded\']"]})']})

AuthoringAssetMutationNotLocatedV2 = TypedDict('AuthoringAssetMutationNotLocatedV2', {'kind': Required["Literal['not_located']"]})

AuthoringAssetMutationOriginalQueryV2 = TypedDict('AuthoringAssetMutationOriginalQueryV2', {'mutationKind': Required["Literal['binding', 'share', 'review_ticket', 'review_decision']"], 'originalKey': Required['str'], 'requestFingerprint': Required['Hash']})

AuthoringAssetMutationOriginalV2: TypeAlias = 'Union[AuthoringAssetMutationLocatedV2, AuthoringAssetMutationNotLocatedV2]'

AuthoringAssetOriginIdV2: TypeAlias = 'str'

AuthoringAssetOriginalQueryV2 = TypedDict('AuthoringAssetOriginalQueryV2', {'commandId': Required['OperationId'], 'idempotencyKey': Required['str'], 'requestFingerprint': Required['Hash']})

AuthoringAssetPreviewLeaseV2 = TypedDict('AuthoringAssetPreviewLeaseV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['ready']"], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'contentType': Required['str'], 'totalBytes': Required['int'], 'lease': Required['str'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int'], 'maxRangeBytes': Required['Literal[1048576]']})

AuthoringAssetPreviewRequestV2 = TypedDict('AuthoringAssetPreviewRequestV2', {'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter']})

AuthoringAssetReviewDecisionV2 = TypedDict('AuthoringAssetReviewDecisionV2', {'schemaVersion': Required["Literal['2']"], 'ticketId': Required['AuthoringAssetReviewTicketIdV2'], 'targetOwnerPrincipalId': Required['PrincipalId'], 'decision': Required["Literal['approve', 'reject', 'revoke']"], 'evidenceHash': Required['Hash'], 'validUntil': Required['UtcTimestamp']})

AuthoringAssetReviewRecordV2 = TypedDict('AuthoringAssetReviewRecordV2', {'ticket': Required['AuthoringAssetReviewTicketV2'], 'ownerPrincipalId': Required['PrincipalId'], 'contentHash': Required['Hash'], 'rights': Required['AuthoringAssetRightsV2'], 'state': Required["Literal['unreviewed', 'approved', 'rejected', 'revoked']"], 'lease': Required['AuthoringAssetMetadataLeaseV2']})

AuthoringAssetReviewTicketIdV2: TypeAlias = 'str'

AuthoringAssetReviewTicketV2 = TypedDict('AuthoringAssetReviewTicketV2', {'schemaVersion': Required["Literal['2']"], 'ticketId': Required['AuthoringAssetReviewTicketIdV2'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'originHash': Required['Hash'], 'licenseVersion': Required['Hash'], 'reviewerPrincipalId': Required['PrincipalId'], 'consent': Required['Literal[True]']})

AuthoringAssetRightsV2 = TypedDict('AuthoringAssetRightsV2', {'basis': Required["Literal['original_work', 'licensed']"], 'issuer': Required['str'], 'evidence': Required['str'], 'validUntil': Required['UtcTimestamp']})

AuthoringAssetShareRequestV2 = TypedDict('AuthoringAssetShareRequestV2', {'bindingId': Required['AuthoringAssetBindingIdV2'], 'grantId': Required['PrivatePlaytestGrantId'], 'expiresAt': Required['UtcTimestamp']})

AuthoringAssetTargetV2: TypeAlias = 'Union[AuthoringAssetCharacterTargetV2, AuthoringAssetWorldTargetV2]'

AuthoringAssetUploadReceiptV2 = TypedDict('AuthoringAssetUploadReceiptV2', {'schemaVersion': Required["Literal['2']"], 'commandId': Required['OperationId'], 'idempotencyKey': Required['str'], 'requestFingerprint': Required['Hash'], 'asset': Required['AuthoringAssetV2'], 'createdAt': Required['UtcTimestamp']})

AuthoringAssetUploadRequestV2 = TypedDict('AuthoringAssetUploadRequestV2', {'schemaVersion': Required["Literal['2']"], 'commandId': Required['OperationId'], 'assetId': Required['AssetId'], 'expectedVersion': Required['int'], 'contentType': Required["Literal['image/png', 'image/jpeg', 'audio/mpeg', 'audio/wav', 'audio/ogg', 'audio/flac', 'audio/mp4', 'video/mp4', 'video/webm', 'video/ogg']"], 'contentHash': Required['Hash'], 'totalBytes': Required['int'], 'metadata': Required['AuthoringAssetMetadataV2']})

AuthoringAssetUseParentManifestV2 = TypedDict('AuthoringAssetUseParentManifestV2', {'manifestHash': Required['Hash'], 'sources': Required['list[SourceRef]'], 'governanceRevision': Required['GovernanceRevision']})

AuthoringAssetUseSourceBodyV2 = TypedDict('AuthoringAssetUseSourceBodyV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['authoring_asset_use']"], 'scope': Required['ScopeIdentity'], 'assetOwnerPrincipalId': Required['PrincipalId'], 'bindingId': Required['AuthoringAssetBindingIdV2'], 'grantId': Required['PrivatePlaytestGrantId'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'originHash': Required['Hash'], 'contentHash': Required['Hash'], 'objectVersionId': Required['str'], 'licenseVersion': Required['Hash'], 'audience': Required['OutputAudience'], 'sourceManifest': Required['AuthoringAssetUseParentManifestV2']})

AuthoringAssetV2 = TypedDict('AuthoringAssetV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['author_upload']"], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'originId': Required['AuthoringAssetOriginIdV2'], 'originHash': Required['Hash'], 'contentHash': Required['Hash'], 'contentType': Required['str'], 'totalBytes': Required['int'], 'licenseVersion': Required['Hash'], 'reviewState': Required["Literal['unreviewed', 'approved', 'rejected', 'revoked']"], 'metadata': Required['AuthoringAssetMetadataV2'], 'createdAt': Required['UtcTimestamp']})

AuthoringAssetValue = TypedDict('AuthoringAssetValue', {'kind': Required["Literal['asset']"], 'value': Required['AssetRef']})

AuthoringAssetWorldTargetV2 = TypedDict('AuthoringAssetWorldTargetV2', {'kind': Required["Literal['world']"], 'id': Required['PackageId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'sceneId': Required['SceneId']})

AuthoringCandidate = TypedDict('AuthoringCandidate', {'candidateId': Required['CandidateId'], 'draftId': Required['DraftId'], 'baseRevision': Required['Counter'], 'baseContentHash': Required['Hash'], 'fieldDiffs': Required['list[AuthoringFieldDiff]'], 'sourceManifest': Required['SourceManifest'], 'purpose': Required["Literal['story_generation']"], 'routeSnapshotHash': Required['Hash'], 'taskResult': Required["Literal['succeeded', 'failed', 'reconciling']"], 'acceptedOperationId': Required['OperationId'], 'acceptedAt': Required['UtcTimestamp'], 'governanceRevision': Required['GovernanceRevision']})

AuthoringFieldDiff = TypedDict('AuthoringFieldDiff', {'fieldPath': Required['str'], 'baseValue': Required['AuthoringFieldValue'], 'candidateValue': Required['AuthoringFieldValue'], 'baseValueHash': Required['Hash']})

AuthoringFieldValue: TypeAlias = 'Union[AuthoringTextValue, AuthoringAssetValue]'

AuthoringTextValue = TypedDict('AuthoringTextValue', {'kind': Required["Literal['text']"], 'value': Required['str']})

AuthorityContinuity: TypeAlias = 'Union[ReadySameAuthority, ReadyPreservedAuthority, UnavailableAuthority]'

AuthorityPreservationScope = TypedDict('AuthorityPreservationScope', {'tenantIds': Required['list[TenantId]'], 'commitHistoryHash': Required['Hash'], 'idempotencyHistoryHash': Required['Hash'], 'ledgerHistoryHash': Required['Hash'], 'preparedIdentityHash': Required['Hash'], 'dispatchConsumptionHash': Required['Hash'], 'providerCallIdentityHash': Required['Hash'], 'budgetConsumptionHash': Required['Hash'], 'costResponsibilityHash': Required['Hash'], 'governanceHistoryHash': Required['Hash']})

AuthorizedDispatchAuthorization = TypedDict('AuthorizedDispatchAuthorization', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'stepId': Required['str'], 'planRevision': Required['Counter'], 'callAttempt': Required['PositiveCounter'], 'routeSnapshotHash': Required['Hash'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'budget': Required['CallBudget'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'status': Required["Literal['authorized']"], 'authorizedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

AvailableCurrentProfiles = TypedDict('AvailableCurrentProfiles', {'availability': Required["Literal['available']"], 'views': Required['list[ExplicitAddressPreferenceView]'], 'profileRevision': Required['PositiveCounter'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

BackgroundCue = TypedDict('BackgroundCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['background']"], 'asset': Required['AssetRef'], 'fit': Required["Literal['cover', 'contain']"]})

BoundedMetadata = TypedDict('BoundedMetadata', {'traceId': NotRequired['str'], 'label': NotRequired['str'], 'sourceTag': NotRequired['str']})

BranchForkEdgeV1 = TypedDict('BranchForkEdgeV1', {'fromBranchId': Required['BranchId'], 'toBranchId': Required['BranchId'], 'forkAtEventSequence': Required['Counter'], 'snapshotHash': Required['Hash'], 'snapshotCapturedAt': Required['UtcTimestamp']})

BranchForkInheritedMemoryV1 = TypedDict('BranchForkInheritedMemoryV1', {'kind': Required["Literal['inherited_cognition']"], 'memory': Required['Union[SessionMemory, EpisodicMemory, EpisodicMemoryV2, SemanticMemory, RelationshipMemory]'], 'originScope': Required['ScopeIdentity'], 'inheritedVia': Required['list[BranchForkEdgeV1]'], 'originalRecordHash': Required['Hash'], 'primarySourceId': Required['SourceId'], 'evidenceStatus': Required["Literal['claimed', 'confirmed', 'inferred', 'believed', 'disputed']"]})

BranchForkInheritedSourceV1 = TypedDict('BranchForkInheritedSourceV1', {'source': Required['BranchForkOriginalSourceV1'], 'originScope': Required['ScopeIdentity'], 'inheritedVia': Required['list[BranchForkEdgeV1]'], 'parentCertificate': Required['Hash']})

BranchForkOriginalSourceV1 = TypedDict('BranchForkOriginalSourceV1', {'sourceId': Required['SourceId'], 'sourceRevision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'sourceKind': Required['str'], 'origin': Required["TypedDict('BranchForkOriginalSourceV1_origin', {'turnId': NotRequired['TurnId'], 'runId': NotRequired['RunId']})"]})

BranchId: TypeAlias = 'str'

BuildFile = TypedDict('BuildFile', {'path': Required['RepoPath'], 'sha256': Required['Hash'], 'byteLength': Required['Counter']})

BuildTooling = TypedDict('BuildTooling', {'python': Required['str'], 'jsonschema': Required["Literal['4.25.1']"], 'referencing': Required['str'], 'openapiSpecValidator': Required["Literal['0.7.2']"], 'psycopg': Required["Literal['3.2.10']"], 'generatorVersion': Required["Literal['dreamecho-d0-1']"]})

BusinessOutcome: TypeAlias = "Literal['open', 'committed', 'aborted']"

CallBudget = TypedDict('CallBudget', {'budgetVersion': Required['Hash'], 'normalLimit': Required['int'], 'normalUsed': Required['int'], 'extraLimit': Required['int'], 'extraUsed': Required['int'], 'callOrdinal': Required['PositiveCounter'], 'pool': Required["Literal['normal', 'shared_extra']"], 'costUpperBound': Required['CreditUnits'], 'costCurrency': Required['str'], 'maxOutputTokens': NotRequired['int']})

CameraCue = TypedDict('CameraCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['camera']"], 'shot': Required["Literal['wide', 'medium', 'close']"], 'targetCharacterId': NotRequired['CharacterId'], 'motion': Required["Literal['static', 'pan_left', 'pan_right', 'zoom_in', 'zoom_out']"], 'fallback': Required["Literal['static']"]})

CancellationAborted = TypedDict('CancellationAborted', {'status': Required["Literal['cancelled']"], 'receipt': Required['AbortDecisionReceipt']})

CancellationCommitted = TypedDict('CancellationCommitted', {'status': Required["Literal['already_committed']"], 'receipt': Required['CommitReceipt']})

CancellationPending = TypedDict('CancellationPending', {'status': Required["Literal['reconciling']"], 'runId': Required['RunId'], 'commitKey': Required['CommitKey']})

CancellationRequest = TypedDict('CancellationRequest', {'reason': Required["Literal['user_requested', 'session_closed']"]})

CancellationResult: TypeAlias = 'Union[CancellationPending, CancellationCommitted, CancellationAborted]'

CandidateId: TypeAlias = 'str'

CapabilityBillingSourceV2: TypeAlias = 'Union[TypedDict(\'CapabilityBillingSourceV2_oneOf\', {\'taskId\': Required[\'str\'], \'dispatchId\': Required[\'str\'], \'kind\': Required["Literal[\'author_creator\']"], \'requiredRole\': Required["Literal[\'AUTHOR\']"], \'action\': Required["Literal[\'generate\']"]}), TypedDict(\'CapabilityBillingSourceV2_oneOf\', {\'taskId\': Required[\'str\'], \'dispatchId\': Required[\'str\'], \'kind\': Required["Literal[\'author_creator\']"], \'requiredRole\': Required["Literal[\'AUTHOR\']"], \'action\': Required["Literal[\'poll\']"], \'originalProviderCallId\': Required[\'str\'], \'providerJobId\': Required[\'str\']}), TypedDict(\'CapabilityBillingSourceV2_oneOf\', {\'taskId\': Required[\'str\'], \'dispatchId\': Required[\'str\'], \'kind\': Required["Literal[\'author_text\']"], \'requiredRole\': Required["Literal[\'AUTHOR\']"], \'action\': Required["Literal[\'generate\']"]}), TypedDict(\'CapabilityBillingSourceV2_oneOf\', {\'taskId\': Required[\'str\'], \'dispatchId\': Required[\'str\'], \'kind\': Required["Literal[\'world_committed\']"], \'requiredRole\': Required["Literal[\'PLAYER\']"], \'action\': Required["Literal[\'generate\']"], \'instanceId\': Required[\'str\'], \'branchId\': Required[\'str\'], \'sourceRunId\': Required[\'str\']}), TypedDict(\'CapabilityBillingSourceV2_oneOf\', {\'taskId\': Required[\'str\'], \'dispatchId\': Required[\'str\'], \'kind\': Required["Literal[\'world_committed\']"], \'requiredRole\': Required["Literal[\'PLAYER\']"], \'action\': Required["Literal[\'poll\']"], \'instanceId\': Required[\'str\'], \'branchId\': Required[\'str\'], \'sourceRunId\': Required[\'str\'], \'originalProviderCallId\': Required[\'str\'], \'providerJobId\': Required[\'str\']})]'

CapabilityDeploymentIdV2: TypeAlias = 'str'

CapabilityExecutionObservationV2: TypeAlias = 'Union[TypedDict(\'CapabilityExecutionObservationV2_oneOf\', {\'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'outputHash\': Required[\'Hash\'], \'transport\': Required[\'ImageVideoRuntimeTransportV2\'], \'recordedAt\': Required[\'str\'], \'outcome\': Required["Literal[\'unknown\']"]}), TypedDict(\'CapabilityExecutionObservationV2_oneOf\', {\'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'outputHash\': Required[\'Hash\'], \'transport\': Required[\'ImageVideoRuntimeTransportV2\'], \'recordedAt\': Required[\'str\'], \'outcome\': Required["Literal[\'pending\']"], \'providerJobId\': Required[\'str\']}), TypedDict(\'CapabilityExecutionObservationV2_oneOf\', {\'providerCallId\': Required[\'str\'], \'requestHash\': Required[\'Hash\'], \'outputHash\': Required[\'Hash\'], \'transport\': Required[\'ImageVideoRuntimeTransportV2\'], \'recordedAt\': Required[\'str\'], \'outcome\': Required["Literal[\'proposed\']"], \'providerJobId\': NotRequired[\'str\'], \'mimeType\': Required["Literal[\'image/png\', \'image/jpeg\', \'video/mp4\', \'video/webm\']"], \'contentHash\': Required[\'Hash\'], \'byteSize\': Required[\'int\']})]'

CapabilityExecutionResolutionBindingV2 = TypedDict('CapabilityExecutionResolutionBindingV2', {'ownerScopeHash': Required['Hash'], 'providerCallId': Required['str'], 'dispatchId': Required['str'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['str'], 'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'physicalBindingHash': Required['Hash'], 'consumedAt': Required['str']})

CapabilityExecutionResolutionConfigV2 = TypedDict('CapabilityExecutionResolutionConfigV2', {'authorityId': Required['str'], 'endpoint': Required['str'], 'issuer': Required['str'], 'keyId': Required['str'], 'providerIdentity': Required['str'], 'publicKey': Required['str'], 'credentialReference': Required['str'], 'credentialGeneration': Required['int'], 'developmentLoopback': Required['bool']})

CapabilityExecutionResolutionEnvelopeV2 = TypedDict('CapabilityExecutionResolutionEnvelopeV2', {'schemaVersion': Required["Literal['2']"], 'evidence': Required['CapabilityExecutionResolutionEvidenceV2'], 'signature': Required['str']})

CapabilityExecutionResolutionEvidenceV2 = TypedDict('CapabilityExecutionResolutionEvidenceV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['dreamecho.capability.execution_exclusion.v2']"], 'audience': Required["Literal['dreamecho.core.execution_resolution.v2']"], 'issuer': Required['str'], 'keyId': Required['str'], 'binding': Required['CapabilityExecutionResolutionBindingV2'], 'outcome': Required["Literal['not_sent', 'rejected_not_executed']"], 'noExecution': Required['Literal[True]'], 'noOutput': Required['Literal[True]'], 'issuedAt': Required['str'], 'expiresAt': Required['str']})

CapabilityExecutionResolutionLookupV2 = TypedDict('CapabilityExecutionResolutionLookupV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['dreamecho.capability.execution_lookup.v2']"], 'audience': Required["Literal['dreamecho.execution_audit.v2']"], 'binding': Required['CapabilityExecutionResolutionBindingV2']})

CapabilityExecutionResolutionRegistryV2: TypeAlias = 'list[CapabilityExecutionResolutionConfigV2]'

CapabilityGenerationClosureV2 = TypedDict('CapabilityGenerationClosureV2', {'entries': Required["list[TypedDict('CapabilityGenerationClosureV2_entries_items', {'sourceKey': Required['str'], 'depth': Required['int'], 'erased': Required['bool'], 'parents': Required['list[str]']})]"]})

CapabilityGenerationDependencyV2: TypeAlias = 'Union[TypedDict(\'CapabilityGenerationDependencyV2_oneOf\', {\'kind\': Required["Literal[\'generation_source\']"], \'source\': Required[\'PerformanceGenerationSourceReferenceV1\']}), TypedDict(\'CapabilityGenerationDependencyV2_oneOf\', {\'kind\': Required["Literal[\'character_revision\']"], \'characterAssetId\': Required[\'CharacterAssetId\'], \'revision\': Required[\'int\'], \'contentHash\': Required[\'Hash\']}), TypedDict(\'CapabilityGenerationDependencyV2_oneOf\', {\'kind\': Required["Literal[\'world_draft_revision\']"], \'packageId\': Required[\'PackageId\'], \'draftId\': Required[\'str\'], \'revision\': Required[\'int\'], \'contentHash\': Required[\'Hash\']}), TypedDict(\'CapabilityGenerationDependencyV2_oneOf\', {\'kind\': Required["Literal[\'world_delivery\']"], \'worldSource\': Required[\'ImageVideoWorldDependencyV2\']})]'

CapabilityGrant: TypeAlias = 'Union[RuntimeCapabilityGrant, EgressCapabilityGrant]'

CapabilityHealthStateV2 = TypedDict('CapabilityHealthStateV2', {'identity': Required['TypedDict(\'CapabilityHealthStateV2_identity\', {\'tenantId\': Required[\'str\'], \'region\': Required[\'Region\'], \'capability\': Required["Literal[\'chat_text\', \'chat_tts\', \'story_image\', \'story_video\', \'ugc_text\', \'ugc_tags\', \'ugc_image\', \'ugc_video\']"], \'providerProfileKey\': Required[\'str\'], \'deploymentId\': Required[\'CapabilityDeploymentIdV2\']})'], 'revision': Required['int'], 'generation': Required['int'], 'state': Required["Literal['closed', 'open', 'half_open', 'probe_resolution_pending']"], 'failureTimes': Required['list[str]'], 'cooldownUntil': Required['str'], 'probeCallId': Required["Union[Literal[''], str]"], 'probeLeaseUntil': Required['str'], 'rateWindowStartedAt': Required['str'], 'rateCalls': Required['int']})

CapabilityId: TypeAlias = 'str'

CapabilityProcurementModelV2 = TypedDict('CapabilityProcurementModelV2', {'logicalModelKey': Required['str'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'configurationHash': Required['Hash'], 'physicalBindingHash': Required['Hash'], 'upperBoundMinor': Required['int'], 'supplierCurrency': Required['str'], 'minorExponent': Required['int'], 'outputRightsEvidenceHash': Required['Hash'], 'validUntil': Required['str']})

CapabilityProcurementPlanV2 = TypedDict('CapabilityProcurementPlanV2', {'schemaVersion': Required["Literal['2']"], 'quoteId': Required['PerformanceRetailQuoteId'], 'quoteContentHash': Required['Hash'], 'ownerScopeHash': Required['Hash'], 'inputHash': Required['Hash'], 'capability': Required["Literal['chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags', 'ugc_image', 'ugc_video']"], 'requiredRole': Required["Literal['AUTHOR', 'PLAYER']"], 'policyHash': Required['Hash'], 'circuitPolicy': Required['PerformanceRouteV1'], 'userChargeUnits': Required['str'], 'pool': Required['CapabilityProcurementPoolV2'], 'models': Required['list[CapabilityProcurementModelV2]'], 'knownFailureMaxAttempts': Required['int'], 'retryBackoffMs': Required['int'], 'deadlineAt': Required['str'], 'validUntil': Required['str']})

CapabilityProcurementPoolV2 = TypedDict('CapabilityProcurementPoolV2', {'currency': Required['str'], 'minorExponent': Required['int'], 'upperBoundMinor': Required['int'], 'maxUnknownLiabilityMinor': Required['int'], 'normalCallLimit': Required['int'], 'extraCallLimit': Required['int'], 'explicitBackupConsent': Required['bool'], 'noAdditionalUserCharge': Required['Literal[True]'], 'readOnlyPollCallLimit': Required['int'], 'readOnlyPollUpperBoundMinor': Required['int']})

CapabilityProcurementTermsV2 = TypedDict('CapabilityProcurementTermsV2', {'schemaVersion': Required["Literal['2']"], 'ownerScopeHash': Required['Hash'], 'inputHash': Required['Hash'], 'capability': Required["Literal['chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags', 'ugc_image', 'ugc_video']"], 'requiredRole': Required["Literal['AUTHOR', 'PLAYER']"], 'policyHash': Required['Hash'], 'circuitPolicy': Required['PerformanceRouteV1'], 'pool': Required['CapabilityProcurementPoolV2'], 'models': Required['list[CapabilityProcurementModelV2]'], 'knownFailureMaxAttempts': Required['int'], 'retryBackoffMs': Required['int'], 'deadlineAt': Required['str'], 'validUntil': Required['str'], 'kind': Required["Literal['capability_execution']"]})

CapabilityProviderJobV2 = TypedDict('CapabilityProviderJobV2', {'operationId': Required['str'], 'planHash': Required['Hash'], 'modelIndex': Required['int'], 'originalProviderCallId': Required['str'], 'originalRequestHash': Required['Hash'], 'providerJobId': Required['str'], 'observationHash': Required['Hash'], 'recordedAt': Required['str'], 'minIntervalMs': Required['int'], 'terminal': Required['bool']})

ChangeApprovedWorldReleaseRequestV2: TypeAlias = 'Union[GrantApprovedWorldReleaseRequestV2, RevokeApprovedWorldReleaseRequestV2]'

CharacterAssetArchiveFingerprintInput = TypedDict('CharacterAssetArchiveFingerprintInput', {'kind': Required["Literal['dreamecho.content.character_asset.archive.v1']"], 'characterAssetId': Required['CharacterAssetId'], 'ifMatch': Required['CharacterAssetEntityTag'], 'request': Required['ArchiveCharacterAssetRequest']})

CharacterAssetArchiveReadQuery = TypedDict('CharacterAssetArchiveReadQuery', {'operationType': Required["Literal['character.archive']"], 'targetId': Required['CharacterAssetId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

CharacterAssetArchiveReceipt = TypedDict('CharacterAssetArchiveReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['character.archive']"], 'targetId': Required['CharacterAssetId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousMetadata': Required['CharacterAssetMetadata'], 'metadata': Required['CharacterAssetMetadata'], 'createdAt': Required['UtcTimestamp']})

CharacterAssetArchivedDetails = TypedDict('CharacterAssetArchivedDetails', {'reason': Required["Literal['character_archived']"]})

CharacterAssetAvailable = TypedDict('CharacterAssetAvailable', {'availability': Required["Literal['available']"], 'metadata': Required['CharacterAssetMetadata'], 'definition': Required['CharacterAssetDefinition']})

CharacterAssetCommittedErased = TypedDict('CharacterAssetCommittedErased', {'kind': Required["Literal['located']"], 'receipt': Required['CharacterAssetReceipt'], 'snapshot': Required['CharacterAssetErased']})

CharacterAssetCreateFingerprintInput = TypedDict('CharacterAssetCreateFingerprintInput', {'kind': Required["Literal['dreamecho.content.character_asset.create.v1']"], 'request': Required['CreateCharacterAssetRequest']})

CharacterAssetCreateReadQuery = TypedDict('CharacterAssetCreateReadQuery', {'operationType': Required["Literal['character.create']"], 'targetId': Required["Literal['character-assets']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

CharacterAssetCreateReceipt = TypedDict('CharacterAssetCreateReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['character.create']"], 'targetId': Required["Literal['character-assets']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousMetadata': Required['None'], 'metadata': Required['CharacterAssetMetadata'], 'createdAt': Required['UtcTimestamp']})

CharacterAssetDefinition: TypeAlias = 'Union[CharacterAssetDefinitionV1, CharacterAssetDefinitionV2, CharacterAssetDefinitionV3, CharacterAssetDefinitionV4, CharacterAssetDefinitionV5]'

CharacterAssetDefinitionV1 = TypedDict('CharacterAssetDefinitionV1', {'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]'], 'extensions': Required['list[CharacterExtension]']})

CharacterAssetDefinitionV2 = TypedDict('CharacterAssetDefinitionV2', {'schemaVersion': Required["Literal['2']"], 'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]'], 'extensions': Required['list[CharacterExtension]'], 'profile': Required['CharacterProfileV2'], 'portrayal': Required['CharacterPortrayalV2'], 'knowledge': Required['CharacterKnowledgeV2'], 'media': Required['CharacterMediaV2'], 'creation': Required['CharacterCreationV2'], 'distribution': Required['CharacterDistributionIntentV2']})

CharacterAssetDefinitionV3 = TypedDict('CharacterAssetDefinitionV3', {'schemaVersion': Required["Literal['3']"], 'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]'], 'extensions': Required['list[CharacterExtension]'], 'profile': Required['CharacterProfileV3'], 'portrayal': Required['CharacterPortrayalV3'], 'knowledge': Required['CharacterKnowledgeV2'], 'media': Required['CharacterMediaV3'], 'creation': Required['CharacterCreationV3'], 'distribution': Required['CharacterDistributionIntentV2']})

CharacterAssetDefinitionV4 = TypedDict('CharacterAssetDefinitionV4', {'schemaVersion': Required["Literal['4']"], 'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]'], 'extensions': Required['list[CharacterExtension]'], 'profile': Required['CharacterProfileV4'], 'portrayal': Required['CharacterPortrayalV3'], 'knowledge': Required['CharacterKnowledgeV2'], 'media': Required['CharacterMediaV3'], 'creation': Required['CharacterCreationV3'], 'distribution': Required['CharacterDistributionIntentV2']})

CharacterAssetDefinitionV5 = TypedDict('CharacterAssetDefinitionV5', {'schemaVersion': Required["Literal['5']"], 'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]'], 'extensions': Required['list[CharacterExtension]'], 'profile': Required['CharacterProfileV4'], 'portrayal': Required['CharacterPortrayalV3'], 'knowledge': Required['CharacterKnowledgeV5'], 'media': Required['CharacterMediaV3'], 'creation': Required['CharacterCreationV3'], 'distribution': Required['CharacterDistributionIntentV2']})

CharacterAssetDisplayName: TypeAlias = 'str'

CharacterAssetEntityTag: TypeAlias = 'str'

CharacterAssetErased = TypedDict('CharacterAssetErased', {'availability': Required["Literal['erased']"], 'metadata': Required['CharacterAssetMetadata'], 'erasedAt': Required['UtcTimestamp'], 'erasureScope': NotRequired['ContentErasureScope']})

CharacterAssetEtagInput = TypedDict('CharacterAssetEtagInput', {'kind': Required["Literal['dreamecho.content.character_asset_etag.v1']"], 'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'status': Required["Literal['active', 'archived']"]})

CharacterAssetHead = TypedDict('CharacterAssetHead', {'metadata': Required['CharacterAssetMetadata'], 'headOperationId': Required['OperationId'], 'snapshot': Required['CharacterAssetSnapshot']})

CharacterAssetId: TypeAlias = 'str'

CharacterAssetInvalidDetails = TypedDict('CharacterAssetInvalidDetails', {'reason': Required["Literal['character_invalid']"]})

CharacterAssetList = TypedDict('CharacterAssetList', {'items': Required['list[CharacterAssetSummary]'], 'watermark': Required['Counter'], 'nextCursor': Required['Union[OpaqueToken, None]']})

CharacterAssetListQuery = TypedDict('CharacterAssetListQuery', {'search': Required['str'], 'tags': Required['list[CharacterAssetTag]'], 'status': Required["Literal['active', 'archived', 'all']"], 'limit': Required['int'], 'cursor': Required['Union[OpaqueToken, None]']})

CharacterAssetMetadata = TypedDict('CharacterAssetMetadata', {'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'etag': Required['CharacterAssetEntityTag'], 'status': Required["Literal['active', 'archived']"], 'createdAt': Required['UtcTimestamp']})

CharacterAssetNotLocated = TypedDict('CharacterAssetNotLocated', {'kind': Required["Literal['not_located']"], 'resultIsNoncommitProof': Required['Literal[False]']})

CharacterAssetOriginalReadQuery: TypeAlias = 'Union[CharacterAssetCreateReadQuery, CharacterAssetUpdateReadQuery, CharacterAssetArchiveReadQuery]'

CharacterAssetOriginalReadResult: TypeAlias = 'Union[CharacterAssetWriteResult, CharacterAssetNotLocated]'

CharacterAssetPublicDescription: TypeAlias = 'str'

CharacterAssetReceipt: TypeAlias = 'Union[CharacterAssetCreateReceipt, CharacterAssetUpdateReceipt, CharacterAssetArchiveReceipt]'

CharacterAssetRevisionReadQuery = TypedDict('CharacterAssetRevisionReadQuery', {'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter']})

CharacterAssetSnapshot: TypeAlias = 'Union[CharacterAssetAvailable, CharacterAssetErased]'

CharacterAssetSummary = TypedDict('CharacterAssetSummary', {'metadata': Required['CharacterAssetMetadata'], 'displayName': Required['CharacterAssetDisplayName'], 'publicDescription': Required['CharacterAssetPublicDescription'], 'tags': Required['list[CharacterAssetTag]']})

CharacterAssetTag: TypeAlias = 'str'

CharacterAssetUpdateFingerprintInput = TypedDict('CharacterAssetUpdateFingerprintInput', {'kind': Required["Literal['dreamecho.content.character_asset.update.v1']"], 'characterAssetId': Required['CharacterAssetId'], 'ifMatch': Required['CharacterAssetEntityTag'], 'request': Required['UpdateCharacterAssetRequest']})

CharacterAssetUpdateReadQuery = TypedDict('CharacterAssetUpdateReadQuery', {'operationType': Required["Literal['character.update']"], 'targetId': Required['CharacterAssetId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

CharacterAssetUpdateReceipt = TypedDict('CharacterAssetUpdateReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['character.update']"], 'targetId': Required['CharacterAssetId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousMetadata': Required['CharacterAssetMetadata'], 'metadata': Required['CharacterAssetMetadata'], 'createdAt': Required['UtcTimestamp']})

CharacterAssetWriteResult = TypedDict('CharacterAssetWriteResult', {'kind': Required["Literal['located']"], 'receipt': Required['CharacterAssetReceipt'], 'snapshot': Required['CharacterAssetSnapshot']})

CharacterAudience = TypedDict('CharacterAudience', {'kind': Required["Literal['private_character']"], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'observerCharacterId': Required['CharacterId'], 'audienceRevision': Required['Counter']})

CharacterAuditionSpecV2 = TypedDict('CharacterAuditionSpecV2', {'key': Required['str'], 'scenario': Required["Literal['opening', 'care', 'tease', 'custom']"], 'openingKey': Required['Union[None, str]'], 'binding': Required['Union[None, CharacterVoiceBindingV2]'], 'text': Required['str'], 'language': Required['str'], 'style': Required['str'], 'speed': Required['Union[None, float]'], 'candidateMaterialKey': Required['Union[None, str]']})

CharacterAuthorMaterialV2 = TypedDict('CharacterAuthorMaterialV2', {'key': Required['str'], 'kind': Required["Literal['image', 'video', 'audio']"], 'label': Required['str'], 'locator': Required['CharacterMaterialLocatorV2']})

CharacterBehaviorConfigurationV1 = TypedDict('CharacterBehaviorConfigurationV1', {'profile': Required['Union[None, CharacterProfileV4]'], 'portrayal': Required["Union[None, TypedDict('CharacterBehaviorConfigurationV1_portrayal_oneOf', {'backgroundStory': Required['str'], 'openingBackground': Required['str'], 'speakingStyle': Required['str'], 'boundaries': Required['str'], 'relationshipSetting': Required['str'], 'dialogueExamples': Required['list[CharacterDialogueExampleV2]'], 'expressionPreferences': Required['CharacterExpressionPreferencesV2'], 'intimacyLevel': Required['Union[None, str]'], 'relationshipMode': Required['Union[None, str]'], 'narrativeMode': Required['Union[None, str]']})]"], 'casting': Required['Union[None, TypedDict(\'CharacterBehaviorConfigurationV1_casting_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'displayColor\': Required[\'Union[None, str]\'], \'identity\': Required[\'str\'], \'motivation\': Required[\'str\'], \'relationships\': Required[\'str\'], \'secret\': Required[\'str\'], \'initialRelationship\': Required["TypedDict(\'CharacterBehaviorConfigurationV1_casting_oneOf_initialRelationship\', {\'favorability\': Required[\'int\'], \'summary\': Required[\'str\']})"]})]']})

CharacterBooleanExtensionValue = TypedDict('CharacterBooleanExtensionValue', {'kind': Required["Literal['boolean']"], 'boolean': Required['bool']})

CharacterBootstrapProjectionV1 = TypedDict('CharacterBootstrapProjectionV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['authored_character_configuration']"], 'characterId': Required['CharacterId'], 'source': Required['SourceRef'], 'behavior': Required['CharacterBehaviorConfigurationV1'], 'initialKnowledgeSources': Required['list[SourceRef]']})

CharacterCastingV1 = TypedDict('CharacterCastingV1', {'schemaVersion': Required["Literal['1']"], 'displayColor': Required['Union[None, str]'], 'identity': Required['str'], 'motivation': Required['str'], 'relationships': Required['str'], 'secret': Required['str'], 'knownFactsDeclaration': Required['str'], 'initialRelationship': Required["TypedDict('CharacterCastingV1_initialRelationship', {'favorability': Required['int'], 'summary': Required['str']})"]})

CharacterCatalogExhaustedDetails = TypedDict('CharacterCatalogExhaustedDetails', {'reason': Required["Literal['catalog_exhausted']"], 'maximum': Required['Literal[9007199254740991]']})

CharacterCloneCandidateV2 = TypedDict('CharacterCloneCandidateV2', {'key': Required['str'], 'label': Required['str'], 'binding': Required['CharacterVoiceBindingV2'], 'sampleMaterialKey': Required['Union[None, str]']})

CharacterCloneCreationV2 = TypedDict('CharacterCloneCreationV2', {'sourceMaterialKeys': Required['list[str]'], 'model': Required['Union[None, CharacterModelDeclarationV2]'], 'candidates': Required['list[CharacterCloneCandidateV2]']})

CharacterCreationV2 = TypedDict('CharacterCreationV2', {'image': Required['CharacterImageCreationV2'], 'motion': Required['CharacterMotionCreationV2'], 'voiceClone': Required['CharacterCloneCreationV2'], 'auditions': Required['list[CharacterAuditionSpecV2]']})

CharacterCreationV3 = TypedDict('CharacterCreationV3', {'image': Required['CharacterImageCreationV3'], 'motion': Required['CharacterMotionCreationV2'], 'voiceClone': Required['CharacterCloneCreationV2'], 'auditions': Required['list[CharacterAuditionSpecV2]']})

CharacterCursorInvalidDetails = TypedDict('CharacterCursorInvalidDetails', {'reason': Required["Literal['cursor_invalid']"]})

CharacterDialogueExampleV2 = TypedDict('CharacterDialogueExampleV2', {'key': Required['str'], 'userText': Required['str'], 'characterText': Required['str']})

CharacterDistributionIntentV2 = TypedDict('CharacterDistributionIntentV2', {'usageScope': Required["Literal['conversation', 'interactive_story', 'both']"], 'plannedVisibility': Required["Literal['private', 'unlisted', 'public']"]})

CharacterDynamicSpeedV2 = TypedDict('CharacterDynamicSpeedV2', {'enabled': Required['bool'], 'minimum': Required['float'], 'maximum': Required['float'], 'emotionOffsets': Required["TypedDict('CharacterDynamicSpeedV2_emotionOffsets', {'angry': Required['float'], 'excited': Required['float'], 'teasing': Required['float'], 'daily': Required['float'], 'shy': Required['float'], 'gentle': Required['float'], 'storytelling': Required['float'], 'whisper': Required['float']})"]})

CharacterExpressionPreferencesV2 = TypedDict('CharacterExpressionPreferencesV2', {'enabled': Required['bool'], 'tone': Required['CharacterTonePreferenceV2'], 'verbosity': Required['CharacterVerbosityPreferenceV2'], 'helpStyle': Required['CharacterHelpPreferenceV2'], 'expressionNotes': Required['str'], 'languagePolicy': Required['CharacterLanguagePreferenceV2']})

CharacterExtension = TypedDict('CharacterExtension', {'namespace': Required['CharacterExtensionNamespace'], 'key': Required['CharacterExtensionKey'], 'schemaVersion': Required["Literal['1']"], 'value': Required['CharacterExtensionValue']})

CharacterExtensionKey: TypeAlias = 'str'

CharacterExtensionNamespace: TypeAlias = 'str'

CharacterExtensionValue: TypeAlias = 'Union[CharacterTextExtensionValue, CharacterIntegerExtensionValue, CharacterBooleanExtensionValue]'

CharacterHelpPreferenceV2: TypeAlias = 'Union[TypedDict(\'CharacterHelpPreferenceV2_oneOf\', {\'kind\': Required["Literal[\'unspecified\', \'direct\', \'step_by_step\', \'coaching\']"]}), TypedDict(\'CharacterHelpPreferenceV2_oneOf\', {\'kind\': Required["Literal[\'custom\']"], \'text\': Required[\'str\']})]'

CharacterId: TypeAlias = 'str'

CharacterImageCreationV2 = TypedDict('CharacterImageCreationV2', {'model': Required['Union[None, CharacterModelDeclarationV2]'], 'styleLabel': Required['str'], 'prompt': Required['str'], 'inputMaterialKey': Required['Union[None, str]'], 'referenceMaterialKeys': Required['list[str]'], 'desiredCount': Required['int'], 'candidateMaterialKeys': Required['list[str]']})

CharacterImageCreationV3 = TypedDict('CharacterImageCreationV3', {'model': Required['Union[None, CharacterModelDeclarationV2]'], 'styleLabel': Required['str'], 'prompt': Required['str'], 'inputMaterialKey': Required['Union[None, str]'], 'referenceMaterialKeys': Required['list[str]'], 'desiredCount': Required['int'], 'candidateMaterialKeys': Required['list[str]'], 'stylePromptVariants': Required['list[CharacterStylePromptVariantV3]']})

CharacterIntegerExtensionValue = TypedDict('CharacterIntegerExtensionValue', {'kind': Required["Literal['integer']"], 'integer': Required['int']})

CharacterKnowledgeEntryV2 = TypedDict('CharacterKnowledgeEntryV2', {'key': Required['str'], 'keyword': Required['str'], 'content': Required['str']})

CharacterKnowledgeV2 = TypedDict('CharacterKnowledgeV2', {'entries': Required['list[CharacterKnowledgeEntryV2]']})

CharacterKnowledgeV5 = TypedDict('CharacterKnowledgeV5', {'entries': Required['list[CharacterKnowledgeEntryV2]']})

CharacterLanguagePreferenceV2: TypeAlias = 'Union[TypedDict(\'CharacterLanguagePreferenceV2_oneOf\', {\'kind\': Required["Literal[\'inherit_story\', \'prefer_player_language\']"]}), TypedDict(\'CharacterLanguagePreferenceV2_oneOf\', {\'kind\': Required["Literal[\'fixed\']"], \'languageTag\': Required[\'str\']})]'

CharacterMaterialLocatorV2: TypeAlias = 'Union[TypedDict(\'CharacterMaterialLocatorV2_oneOf\', {\'kind\': Required["Literal[\'https_url\']"], \'url\': Required[\'str\']}), TypedDict(\'CharacterMaterialLocatorV2_oneOf\', {\'kind\': Required["Literal[\'creator_upload_label\']"], \'label\': Required[\'str\']})]'

CharacterMediaV2 = TypedDict('CharacterMediaV2', {'materials': Required['list[CharacterAuthorMaterialV2]'], 'portraitMaterialKey': Required['Union[None, str]'], 'motionMaterialKey': Required['Union[None, str]'], 'voice': Required['CharacterVoiceMediaV2']})

CharacterMediaV3 = TypedDict('CharacterMediaV3', {'materials': Required['list[CharacterAuthorMaterialV2]'], 'portraitMaterialKey': Required['Union[None, str]'], 'motionMaterialKey': Required['Union[None, str]'], 'voice': Required['CharacterVoiceMediaV3']})

CharacterModelDeclarationV2 = TypedDict('CharacterModelDeclarationV2', {'provider': Required['str'], 'catalogueKey': Required['str'], 'model': Required['str']})

CharacterMotionCreationV2 = TypedDict('CharacterMotionCreationV2', {'model': Required['Union[None, CharacterModelDeclarationV2]'], 'prompt': Required['str'], 'firstFrameMaterialKey': Required['Union[None, str]'], 'referenceMaterialKeys': Required['list[str]'], 'durationSeconds': Required['Union[None, int]'], 'candidateMaterialKeys': Required['list[str]']})

CharacterOpeningV2 = TypedDict('CharacterOpeningV2', {'key': Required['str'], 'label': Required['str'], 'message': Required['str']})

CharacterPerspectiveFact = TypedDict('CharacterPerspectiveFact', {'factId': Required['FactId'], 'subjectKind': Required["Literal['character_perspective']"], 'subjectId': Required['PrincipalId'], 'scope': Required['CharacterReadScope'], 'facet': Required["Literal['address', 'language', 'response_length', 'input_mode', 'story_pace', 'exploration', 'challenge', 'animation', 'current_goal', 'relationship_impression']"], 'value': Required['ProfileValue'], 'evidenceStatus': Required['EvidenceStatus'], 'sourceRefs': Required['list[SourceRef]'], 'sourceRevision': Required['PositiveCounter'], 'validPeriod': Required['ValidPeriod'], 'recordedAt': Required['UtcTimestamp'], 'purpose': Required['Purpose'], 'visibility': Required['OutputAudience'], 'supportingEvidence': Required['list[EvidenceGroupId]'], 'counterEvidence': Required['list[EvidenceGroupId]'], 'revision': Required['PositiveCounter'], 'deletionEpoch': Required['Counter'], 'lifecycle': Required['Lifecycle'], 'governanceRevision': Required['GovernanceRevision'], 'observerCharacterId': Required['CharacterId']})

CharacterPerspectiveView = TypedDict('CharacterPerspectiveView', {'kind': Required["Literal['character_perspective']"], 'profileId': Required['ProfileId'], 'principalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'profileRevision': Required['Counter'], 'facts': Required['list[CharacterPerspectiveFact]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

CharacterPortrayalV2 = TypedDict('CharacterPortrayalV2', {'backgroundStory': Required['str'], 'openingBackground': Required['str'], 'speakingStyle': Required['str'], 'boundaries': Required['str'], 'relationshipSetting': Required['str'], 'characterNotes': Required['str'], 'openings': Required['list[CharacterOpeningV2]'], 'defaultOpeningKey': Required['Union[None, str]'], 'dialogueExamples': Required['list[CharacterDialogueExampleV2]'], 'expressionPreferences': Required['CharacterExpressionPreferencesV2']})

CharacterPortrayalV3 = TypedDict('CharacterPortrayalV3', {'backgroundStory': Required['str'], 'openingBackground': Required['str'], 'speakingStyle': Required['str'], 'boundaries': Required['str'], 'relationshipSetting': Required['str'], 'characterNotes': Required['str'], 'openings': Required['list[CharacterOpeningV2]'], 'defaultOpeningKey': Required['Union[None, str]'], 'dialogueExamples': Required['list[CharacterDialogueExampleV2]'], 'expressionPreferences': Required['CharacterExpressionPreferencesV2'], 'intimacyLevel': Required['Union[None, str]'], 'relationshipMode': Required['Union[None, str]'], 'narrativeMode': Required['Union[None, str]']})

CharacterProfileControlTarget = TypedDict('CharacterProfileControlTarget', {'kind': Required["Literal['character']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'observerCharacterId': Required['CharacterId']})

CharacterProfileTagV4: TypeAlias = 'str'

CharacterProfileV2 = TypedDict('CharacterProfileV2', {'gender': Required['str'], 'age': Required['Union[None, int]'], 'occupation': Required['str'], 'city': Required['str'], 'headline': Required['str'], 'genreTags': Required['list[CharacterAssetTag]'], 'personalityTags': Required['list[CharacterAssetTag]']})

CharacterProfileV3 = TypedDict('CharacterProfileV3', {'gender': Required['str'], 'age': Required['Union[None, int]'], 'occupation': Required['str'], 'city': Required['str'], 'headline': Required['str'], 'genreTags': Required['list[CharacterAssetTag]'], 'personalityTags': Required['list[CharacterAssetTag]'], 'apparentAge': Required['Union[None, int]'], 'isHuman': Required['Union[None, bool]'], 'occupationEnglish': Required['Union[None, str]']})

CharacterProfileV4 = TypedDict('CharacterProfileV4', {'gender': Required['str'], 'age': Required['Union[None, int]'], 'occupation': Required['str'], 'city': Required['str'], 'headline': Required['str'], 'genreTags': Required['list[CharacterProfileTagV4]'], 'personalityTags': Required['list[CharacterProfileTagV4]'], 'apparentAge': Required['Union[None, int]'], 'isHuman': Required['Union[None, bool]'], 'occupationEnglish': Required['Union[None, str]']})

CharacterReadScope = TypedDict('CharacterReadScope', {'kind': Required["Literal['character']"], 'scope': Required['ScopeIdentity'], 'sceneId': Required['SceneId'], 'observerCharacterId': Required['CharacterId'], 'purpose': Required['Purpose'], 'permissions': Required['list[Permission]'], 'governanceRevision': Required['GovernanceRevision']})

CharacterStylePromptVariantV3 = TypedDict('CharacterStylePromptVariantV3', {'styleKey': Required['str'], 'prompt': Required['str']})

CharacterTextExtensionValue = TypedDict('CharacterTextExtensionValue', {'kind': Required["Literal['text']"], 'text': Required['str']})

CharacterTonePreferenceV2: TypeAlias = 'Union[TypedDict(\'CharacterTonePreferenceV2_oneOf\', {\'kind\': Required["Literal[\'unspecified\', \'warm\', \'professional\', \'playful\', \'gentle\', \'direct\']"]}), TypedDict(\'CharacterTonePreferenceV2_oneOf\', {\'kind\': Required["Literal[\'custom\']"], \'text\': Required[\'str\']})]'

CharacterVerbosityPreferenceV2: TypeAlias = 'Union[TypedDict(\'CharacterVerbosityPreferenceV2_oneOf\', {\'kind\': Required["Literal[\'unspecified\', \'brief\', \'balanced\', \'detailed\']"]}), TypedDict(\'CharacterVerbosityPreferenceV2_oneOf\', {\'kind\': Required["Literal[\'custom\']"], \'text\': Required[\'str\']})]'

CharacterVoiceBindingV2: TypeAlias = 'Union[TypedDict(\'CharacterVoiceBindingV2_oneOf\', {\'kind\': Required["Literal[\'provider_declaration\']"], \'provider\': Required[\'str\'], \'catalogueKey\': Required[\'str\'], \'voiceKey\': Required[\'str\'], \'label\': Required[\'str\'], \'language\': Required[\'str\']}), TypedDict(\'CharacterVoiceBindingV2_oneOf\', {\'kind\': Required["Literal[\'clone_material\']"], \'materialKey\': Required[\'str\'], \'label\': Required[\'str\']})]'

CharacterVoiceMediaV2 = TypedDict('CharacterVoiceMediaV2', {'binding': Required['Union[None, CharacterVoiceBindingV2]'], 'characteristics': Required['str'], 'ttsStyle': Required['str'], 'speed': Required['Union[None, float]'], 'dynamicSpeed': Required['Union[None, CharacterDynamicSpeedV2]'], 'performance': Required['Union[None, CharacterVoicePerformanceV2]'], 'samples': Required['list[CharacterVoiceSampleV2]'], 'defaultSampleKey': Required['Union[None, str]']})

CharacterVoiceMediaV3 = TypedDict('CharacterVoiceMediaV3', {'binding': Required['Union[None, CharacterVoiceBindingV2]'], 'characteristics': Required['str'], 'ttsStyle': Required['str'], 'speed': Required['Union[None, float]'], 'dynamicSpeed': Required['Union[None, CharacterDynamicSpeedV2]'], 'performance': Required['Union[None, CharacterVoicePerformanceV2]'], 'samples': Required['list[CharacterVoiceSampleV2]'], 'defaultSampleKey': Required['Union[None, str]'], 'auditionLanguageKey': Required['Union[None, str]']})

CharacterVoicePerformanceV2 = TypedDict('CharacterVoicePerformanceV2', {'tone': Required['str'], 'pace': Required['str'], 'expressiveness': Required['str'], 'pauseStyle': Required['str'], 'direction': Required["TypedDict('CharacterVoicePerformanceV2_direction', {'environment': Required['str'], 'delivery': Required['str'], 'subtext': Required['str']})"]})

CharacterVoiceSampleV2 = TypedDict('CharacterVoiceSampleV2', {'key': Required['str'], 'scenario': Required["Literal['opening', 'care', 'tease', 'custom']"], 'openingKey': Required['Union[None, str]'], 'label': Required['str'], 'materialKey': Required['str']})

CheckpointCue = TypedDict('CheckpointCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['checkpoint']"], 'checkpointId': Required['CheckpointId'], 'committedEventId': Required['EventId'], 'worldRevision': Required['Counter'], 'presentationSequence': Required['Counter']})

CheckpointEgressBounds = TypedDict('CheckpointEgressBounds', {'kind': Required["Literal['checkpoint']"], 'checkpointId': Required['CheckpointId'], 'maxBytes': Required['int']})

CheckpointId: TypeAlias = 'str'

ChooseIntent = TypedDict('ChooseIntent', {'type': Required["Literal['choose']"], 'decisionPointId': Required['DecisionPointId'], 'optionId': Required['OptionId']})

ClaimEvidence = TypedDict('ClaimEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['claim']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

ClearedAddressPreferenceView = TypedDict('ClearedAddressPreferenceView', {'kind': Required["Literal['user_preference']"], 'profileId': Required['ProfileId'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'profileRevision': Required['PositiveCounter'], 'facts': Required['list[ExplicitAddressFact]'], 'sourceManifest': Required['EmptyExplicitPreferenceSourceManifest'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

ClearedCurrentProfiles = TypedDict('ClearedCurrentProfiles', {'availability': Required["Literal['cleared']"], 'views': Required['list[ClearedAddressPreferenceView]'], 'profileRevision': Required['PositiveCounter'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

ClientCapabilities = TypedDict('ClientCapabilities', {'protocolVersion': Required["Literal['1']"], 'clientKind': Required["Literal['web', 'native']"], 'appVersion': Required['str'], 'presentationSchemaVersions': Required["list[Literal['1']]"], 'renderers': Required["list[Literal['static_2d', 'live2d', 'lightweight_2d']]"], 'audio': Required["Literal['none', 'playback', 'playback_lipsync']"], 'inputModes': Required["list[Literal['text', 'choice', 'touch', 'voice']]"], 'maxAssetBytes': Required['Counter'], 'reducedMotion': Required['bool'], 'locale': Required['Locale'], 'supportedCueKinds': Required['list[CueKind]'], 'supportedDecisionSemantics': Required["list[Literal['core_validated_idempotent_v1']]"], 'supportedFallbackSemanticIdentities': Required['list[Hash]'], 'supportedPrivatePlaytestPolicies': NotRequired['list[SupportedPrivatePlaytestCompilerPolicy]'], 'supportedApprovedExperimentPolicies': NotRequired['list[Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]]']})

ClientMessageId: TypeAlias = 'str'

CommitAttemptId: TypeAlias = 'str'

CommitIntent = TypedDict('CommitIntent', {'commitKey': Required['CommitKey'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'inputFingerprint': Required['Hash'], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'reservationId': NotRequired['ReservationId'], 'createdAt': Required['UtcTimestamp']})

CommitKey: TypeAlias = 'str'

CommitPreparedRequest = TypedDict('CommitPreparedRequest', {'preparedCommit': Required['PreparedCommit']})

CommitReceipt = TypedDict('CommitReceipt', {'receiptId': Required['ReceiptId'], 'commitKey': Required['CommitKey'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'inputFingerprint': Required['Hash'], 'proposalDigest': Required['Hash'], 'commitAttemptId': Required['CommitAttemptId'], 'authorityGeneration': Required['Counter'], 'worldRevisionAfter': Required['Counter'], 'userSettlementId': Required['SettlementId'], 'capturedUnits': Required['CreditUnits'], 'releasedUnits': Required['CreditUnits'], 'heldUnits': Required["Literal['0']"], 'resultRefs': Required['list[DeliveryId]'], 'eventRefs': Required['list[EventId]'], 'sourceManifestHash': Required['Hash'], 'committedAt': Required['UtcTimestamp']})

CommitStatus: TypeAlias = "Literal['not_started', 'reconciling', 'committed', 'known_rolled_back']"

CommittedExperienceCertificateV1 = TypedDict('CommittedExperienceCertificateV1', {'observationId': Required['ObservationId'], 'observerId': Required['CharacterId'], 'sceneId': Required['SceneId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'eventId': Required['EventId'], 'kind': Required["Literal['player_input', 'approved_delivery']"], 'source': Required['CommittedExperienceSourceV1'], 'eventSequence': Required['PositiveCounter'], 'worldRevision': Required['PositiveCounter'], 'occurredAt': Required['UtcTimestamp']})

CommittedExperienceSourceV1 = TypedDict('CommittedExperienceSourceV1', {'sourceId': Required['SourceId'], 'sourceRevision': Required['PositiveCounter'], 'contentHash': Required['Hash']})

CommittedRun = TypedDict('CommittedRun', {'runId': Required['RunId'], 'turnId': Required['TurnId'], 'commitKey': Required['CommitKey'], 'status': Required["Literal['committed']"], 'businessOutcome': Required["Literal['committed']"], 'commitStatus': Required["Literal['committed']"], 'deliveryStatus': Required['DeliveryStatus'], 'planRevision': Required['Counter'], 'attempt': Required['Counter'], 'operation': Required['OperationIdentity'], 'worldRevision': Required['Counter'], 'createdAt': Required['UtcTimestamp'], 'updatedAt': Required['UtcTimestamp'], 'recovery': Required['RunRecovery'], 'result': Required['CommittedRunResult']})

CommittedRunResult = TypedDict('CommittedRunResult', {'kind': Required["Literal['committed']"], 'receipt': Required['CommitReceipt'], 'deliveryId': Required['DeliveryId'], 'presentationPlanId': Required['PlanId'], 'bodyAvailability': Required["Literal['available', 'revoked', 'erased']"]})

CommittedTurnOperationRecovered = TypedDict('CommittedTurnOperationRecovered', {'kind': Required["Literal['located']"], 'operation': Required['TurnOperationIdentity'], 'runId': Required['RunId'], 'status': Required["Literal['committed']"], 'receipt': Required['CommittedRunResult']})

CommunityCommandReceiptV1 = TypedDict('CommunityCommandReceiptV1', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['str'], 'originalKey': Required['str'], 'requestFingerprint': Required['str'], 'action': Required["Literal['create', 'edit', 'submit', 'delete', 'like', 'follow', 'block', 'report', 'erase_account', 'moderate', 'resolve_report']"], 'itemId': Required['Union[None, CommunityItemIDV1]'], 'revision': Required['Union[None, int]'], 'bodyHash': Required['Union[None, str]'], 'erasure': Required["Union[None, Literal['live_body_removed']]"], 'committedAt': Required['UtcTimestamp']})

CommunityCountV1 = TypedDict('CommunityCountV1', {'value': Required['int'], 'truncated': Required['Literal[False]']})

CommunityCountsV1 = TypedDict('CommunityCountsV1', {'likes': Required['CommunityCountV1'], 'replies': Required['CommunityCountV1'], 'followers': Required['CommunityCountV1']})

CommunityDisplayLeaseV1 = TypedDict('CommunityDisplayLeaseV1', {'schemaVersion': Required["Literal['1']"], 'tenantId': Required['TenantId'], 'viewerPrincipalId': Required['PrincipalId'], 'region': Required['str'], 'role': Required["Literal['PLAYER', 'OPERATOR']"], 'sessionEpoch': Required['int'], 'authorizationVersion': Required['int'], 'privacyEpoch': Required['int'], 'visibilityRevision': Required['int'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int']})

CommunityItemIDV1: TypeAlias = 'str'

CommunityItemV1: TypeAlias = 'Union[TypedDict(\'CommunityItemV1_oneOf\', {\'itemId\': Required[\'CommunityItemIDV1\'], \'ownerPrincipalId\': Required[\'PrincipalId\'], \'kind\': Required["Literal[\'profile\']"], \'parentId\': Required[\'None\'], \'depth\': Required[\'Literal[0]\'], \'revision\': Required[\'int\'], \'bodyHash\': Required[\'str\'], \'status\': Required["Literal[\'DRAFT\', \'PENDING\', \'APPROVED\', \'REJECTED\', \'REMOVED\']"], \'publiclyVisible\': Required[\'bool\'], \'body\': Required[\'CommunityProfileBodyV1\'], \'source\': Required[\'CommunityNativeSourceV1\'], \'counts\': Required[\'CommunityCountsV1\'], \'viewerLiked\': Required[\'bool\'], \'viewerFollows\': Required[\'bool\'], \'createdAt\': Required[\'UtcTimestamp\'], \'updatedAt\': Required[\'UtcTimestamp\']}), TypedDict(\'CommunityItemV1_oneOf\', {\'itemId\': Required[\'CommunityItemIDV1\'], \'ownerPrincipalId\': Required[\'PrincipalId\'], \'kind\': Required["Literal[\'post\']"], \'parentId\': Required[\'None\'], \'depth\': Required[\'Literal[0]\'], \'revision\': Required[\'int\'], \'bodyHash\': Required[\'str\'], \'status\': Required["Literal[\'DRAFT\', \'PENDING\', \'APPROVED\', \'REJECTED\', \'REMOVED\']"], \'publiclyVisible\': Required[\'bool\'], \'body\': Required[\'CommunityTextBodyV1\'], \'source\': Required[\'CommunityNativeSourceV1\'], \'counts\': Required[\'CommunityCountsV1\'], \'viewerLiked\': Required[\'bool\'], \'viewerFollows\': Required[\'bool\'], \'createdAt\': Required[\'UtcTimestamp\'], \'updatedAt\': Required[\'UtcTimestamp\']}), TypedDict(\'CommunityItemV1_oneOf\', {\'itemId\': Required[\'CommunityItemIDV1\'], \'ownerPrincipalId\': Required[\'PrincipalId\'], \'kind\': Required["Literal[\'reply\']"], \'parentId\': Required[\'CommunityItemIDV1\'], \'depth\': Required[\'int\'], \'revision\': Required[\'int\'], \'bodyHash\': Required[\'str\'], \'status\': Required["Literal[\'DRAFT\', \'PENDING\', \'APPROVED\', \'REJECTED\', \'REMOVED\']"], \'publiclyVisible\': Required[\'bool\'], \'body\': Required[\'CommunityTextBodyV1\'], \'source\': Required[\'CommunityNativeSourceV1\'], \'counts\': Required[\'CommunityCountsV1\'], \'viewerLiked\': Required[\'bool\'], \'viewerFollows\': Required[\'bool\'], \'createdAt\': Required[\'UtcTimestamp\'], \'updatedAt\': Required[\'UtcTimestamp\']})]'

CommunityModeratorCommandV1: TypeAlias = 'Union[TypedDict(\'CommunityModeratorCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'moderate\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required["Literal[\'spam\', \'harassment\', \'unsafe_content\', \'privacy\', \'other\']"], \'decision\': Required["Literal[\'approve\', \'reject\', \'remove\']"]}), TypedDict(\'CommunityModeratorCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'resolve_report\']"], \'reportId\': Required[\'CommunityReportIDV1\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required["Literal[\'spam\', \'harassment\', \'unsafe_content\', \'privacy\', \'other\']"], \'decision\': Required["Literal[\'dismiss\', \'action_taken\']"]})]'

CommunityNativeSourceV1 = TypedDict('CommunityNativeSourceV1', {'kind': Required["Literal['community_account']"], 'sourceId': Required['CommunityItemIDV1'], 'ownerPrivacyEpoch': Required['int'], 'revision': Required['int'], 'contentHash': Required['str']})

CommunityPlayerCommandV1: TypeAlias = 'Union[TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'create\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'None\'], \'kind\': Required["Literal[\'profile\']"], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'CommunityProfileBodyV1\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'create\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'None\'], \'kind\': Required["Literal[\'post\']"], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'CommunityTextBodyV1\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'create\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'CommunityItemIDV1\'], \'kind\': Required["Literal[\'reply\']"], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'CommunityTextBodyV1\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'edit\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required["Literal[\'profile\']"], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'CommunityProfileBodyV1\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'edit\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required["Literal[\'post\']"], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'CommunityTextBodyV1\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'edit\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required["Literal[\'reply\']"], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'CommunityTextBodyV1\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'submit\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'delete\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'like\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'bool\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'follow\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'PrincipalId\'], \'desired\': Required[\'bool\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'block\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'PrincipalId\'], \'desired\': Required[\'bool\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'report\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'CommunityItemIDV1\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'int\'], \'expectedHash\': Required[\'str\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required["Literal[\'spam\', \'harassment\', \'unsafe_content\', \'privacy\', \'other\']"], \'decision\': Required[\'None\']}), TypedDict(\'CommunityPlayerCommandV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'action\': Required["Literal[\'erase_account\']"], \'reportId\': Required[\'None\'], \'itemId\': Required[\'None\'], \'parentId\': Required[\'None\'], \'kind\': Required[\'None\'], \'expectedRevision\': Required[\'None\'], \'expectedHash\': Required[\'None\'], \'body\': Required[\'None\'], \'targetPrincipalId\': Required[\'None\'], \'desired\': Required[\'None\'], \'reason\': Required[\'None\'], \'decision\': Required[\'None\']})]'

CommunityProfileBodyV1 = TypedDict('CommunityProfileBodyV1', {'text': Required['str'], 'displayName': Required['str']})

CommunityRelationV1 = TypedDict('CommunityRelationV1', {'kind': Required["Literal['block', 'follow']"], 'targetPrincipalId': Required['PrincipalId']})

CommunityReportIDV1: TypeAlias = 'str'

CommunityReportV1 = TypedDict('CommunityReportV1', {'status': Required["Literal['pending']"], 'reportId': Required['CommunityReportIDV1'], 'itemId': Required['CommunityItemIDV1'], 'reporterPrincipalId': Required['PrincipalId'], 'reason': Required["Literal['spam', 'harassment', 'unsafe_content', 'privacy', 'other']"], 'createdAt': Required['UtcTimestamp'], 'revision': Required['int'], 'bodyHash': Required['str']})

CommunityResultV1 = TypedDict('CommunityResultV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['community_result']"], 'items': Required['list[CommunityItemV1]'], 'reports': Required['list[CommunityReportV1]'], 'command': Required['Union[None, CommunityCommandReceiptV1]'], 'nextCursor': Required['Union[None, str]'], 'lease': Required['CommunityDisplayLeaseV1'], 'relations': Required['list[CommunityRelationV1]']})

CommunityTextBodyV1 = TypedDict('CommunityTextBodyV1', {'text': Required['str'], 'displayName': Required["Literal['']"]})

CompatibilityAccepted = TypedDict('CompatibilityAccepted', {'admissionId': Required['RequestId'], 'protocolVersion': Required["Literal['1']"], 'presentationSchemaVersion': Required["Literal['1']"], 'clientKind': Required["Literal['web', 'native']"], 'status': Required["Literal['admitted', 'admitted_with_fallback']"], 'selectedRenderer': Required["Literal['static_2d', 'live2d', 'lightweight_2d']"], 'fallbacks': Required["list[Literal['static_avatars', 'text_only', 'no_camera_motion', 'reduced_effects']]"], 'capabilitiesHash': Required['Hash'], 'expiresAt': Required['UtcTimestamp'], 'requirementsHash': Required['Hash'], 'admittedMinReaderProtocol': Required["Literal['1']"], 'decisionSemantics': Required["Literal['core_validated_idempotent_v1']"], 'selectedCueKinds': Required['list[CueKind]'], 'approvedFallbackSemanticIdentity': Required['Hash']})

CompatibilityAdmission: TypeAlias = 'Union[CompatibilityAccepted, CompatibilityRejected]'

CompatibilityAdmissionRequest = TypedDict('CompatibilityAdmissionRequest', {'clientCapabilities': Required['ClientCapabilities'], 'contentVersion': Required['Hash'], 'requirementsHash': Required['Hash']})

CompatibilityRejected = TypedDict('CompatibilityRejected', {'admissionId': Required['RequestId'], 'status': Required["Literal['upgrade_required']"], 'capabilitiesHash': Required['Hash'], 'requirementsHash': Required['Hash'], 'minReaderProtocol': Required["Literal['1']"], 'reason': Required["Literal['unsupported_protocol', 'unsupported_cue', 'unsupported_decision_semantics', 'unapproved_fallback']"], 'expiresAt': Required['UtcTimestamp']})

CompatibilityRequirements = TypedDict('CompatibilityRequirements', {'minReaderProtocol': Required["Literal['1']"], 'presentationSchemaVersion': Required["Literal['1']"], 'requiredCueKinds': Required['list[CueKind]'], 'decisionSemantics': Required["Literal['core_validated_idempotent_v1']"], 'approvedFallbackSemanticIdentity': Required['Hash']})

ConditionEvidence = TypedDict('ConditionEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['condition']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

ConsumeDispatchRequest = TypedDict('ConsumeDispatchRequest', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'requestHash': Required['Hash'], 'expectedFence': Required['Counter'], 'expectedAuthorityGeneration': Required['Counter'], 'consumptionOperationId': Required['OperationId']})

ConsumeDispatchResponse = TypedDict('ConsumeDispatchResponse', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'sendBoundary': Required['DispatchSendBoundary'], 'dispatchPermit': Required['OpaqueToken']})

ContentCharacter = TypedDict('ContentCharacter', {'characterId': Required['CharacterId'], 'displayName': Required['str'], 'publicDescription': Required['str'], 'initialKnowledgeSources': Required['list[SourceRef]'], 'avatarAsset': NotRequired['AssetRef'], 'casting': NotRequired['CharacterCastingV1']})

ContentCharacterReference = TypedDict('ContentCharacterReference', {'characterId': Required['CharacterId'], 'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash']})

ContentChoiceConsequenceOptionV1 = TypedDict('ContentChoiceConsequenceOptionV1', {'optionId': Required['OptionId'], 'delta': Required['int']})

ContentChoiceConsequencesV1 = TypedDict('ContentChoiceConsequencesV1', {'schemaVersion': Required["Literal['1']"], 'decisionPointId': Required['DecisionPointId'], 'characterId': Required['CharacterId'], 'metric': Required["Literal['trust']"], 'initialValue': Required['Literal[50]'], 'minimum': Required['Literal[0]'], 'maximum': Required['Literal[100]'], 'optionEffects': Required['list[ContentChoiceConsequenceOptionV1]']})

ContentChoiceOptionV1 = TypedDict('ContentChoiceOptionV1', {'optionId': Required['OptionId'], 'label': Required['str']})

ContentChoiceSceneTargetV1 = TypedDict('ContentChoiceSceneTargetV1', {'optionId': Required['OptionId'], 'targetSceneId': Required['SceneId']})

ContentChoiceSceneTransitionsV1 = TypedDict('ContentChoiceSceneTransitionsV1', {'schemaVersion': Required["Literal['1']"], 'decisionPointId': Required['DecisionPointId'], 'optionTargets': Required['list[ContentChoiceSceneTargetV1]']})

ContentChoiceTemplateV1 = TypedDict('ContentChoiceTemplateV1', {'schemaVersion': Required["Literal['1']"], 'decisionPointId': Required['DecisionPointId'], 'options': Required['list[ContentChoiceOptionV1]']})

ContentCursorInvalidDetails = TypedDict('ContentCursorInvalidDetails', {'reason': Required["Literal['content_cursor_invalid']"]})

ContentDefinition = TypedDict('ContentDefinition', {'schemaVersion': Required['SchemaVersion'], 'title': Required['str'], 'synopsis': Required['str'], 'characters': Required['list[ContentCharacter]'], 'scenes': Required['list[ContentScene]'], 'assetManifest': Required['AssetManifest'], 'sourceManifest': Required['SourceManifest'], 'compatibilityRequirements': Required['CompatibilityRequirements'], 'characterReferences': NotRequired['list[ContentCharacterReference]'], 'entrySceneId': NotRequired['SceneId'], 'worldAuthoring': NotRequired['ContentWorldAuthoringV1'], 'componentAssembly': NotRequired['GameplayComponentAssemblyV1'], 'directorConfiguration': NotRequired['DirectorConfigurationV1']})

ContentDraftAvailableSnapshot = TypedDict('ContentDraftAvailableSnapshot', {'availability': Required["Literal['available']"], 'package': Required['ContentDraftPackage'], 'locale': Required['Locale']})

ContentDraftCreateFingerprintInput = TypedDict('ContentDraftCreateFingerprintInput', {'kind': Required["Literal['dreamecho.content.package.create.v1']"], 'request': Required['CreateContentPackageRequest']})

ContentDraftCreationReceipt = TypedDict('ContentDraftCreationReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['package.create']"], 'targetId': Required["Literal['content-packages']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'metadata': Required['ContentDraftMetadata'], 'createdAt': Required['UtcTimestamp']})

ContentDraftDefinitionSizeDetails = TypedDict('ContentDraftDefinitionSizeDetails', {'reason': Required["Literal['definition_too_large']"], 'limitBytes': Required['Literal[983040]']})

ContentDraftEntityTag: TypeAlias = 'str'

ContentDraftErasedSnapshot = TypedDict('ContentDraftErasedSnapshot', {'availability': Required["Literal['erased']"], 'metadata': Required['ContentDraftMetadata'], 'erasedAt': Required['UtcTimestamp'], 'erasureScope': Required['ContentErasureScope']})

ContentDraftEtagConflictDetails = TypedDict('ContentDraftEtagConflictDetails', {'reason': Required["Literal['etag_conflict']"]})

ContentDraftEtagInput = TypedDict('ContentDraftEtagInput', {'kind': Required["Literal['dreamecho.content.draft_etag.v1']"], 'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['Literal[1]'], 'contentHash': Required['Hash'], 'locale': Required['Locale']})

ContentDraftHead = TypedDict('ContentDraftHead', {'metadata': Required['ContentRevisionMetadata'], 'headOperationId': Required['OperationId'], 'snapshot': Required['ContentRevisionSnapshot']})

ContentDraftMetadata = TypedDict('ContentDraftMetadata', {'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['Literal[1]'], 'contentHash': Required['Hash'], 'etag': Required['ContentDraftEntityTag'], 'locale': Required['Locale']})

ContentDraftPackage = TypedDict('ContentDraftPackage', {'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['Literal[1]'], 'contentHash': Required['Hash'], 'definition': Required['ContentDefinition'], 'etag': Required['ContentDraftEntityTag'], 'status': Required["Literal['draft']"]})

ContentDraftRequestSizeDetails = TypedDict('ContentDraftRequestSizeDetails', {'reason': Required["Literal['request_too_large']"], 'limitBytes': Required['Literal[1048576]']})

ContentDraftResponseSizeDetails = TypedDict('ContentDraftResponseSizeDetails', {'reason': Required["Literal['response_too_large']"], 'limitBytes': Required['Literal[1048576]']})

ContentDraftRevisionExhaustedDetails = TypedDict('ContentDraftRevisionExhaustedDetails', {'reason': Required["Literal['revision_exhausted']"], 'maxRevision': Required['Literal[9007199254740991]']})

ContentDraftRevisionReadQuery = TypedDict('ContentDraftRevisionReadQuery', {'packageId': Required['PackageId'], 'revision': Required['PositiveCounter']})

ContentDraftSizeDetails: TypeAlias = 'Union[ContentDraftRequestSizeDetails, ContentDraftDefinitionSizeDetails, ContentDraftResponseSizeDetails]'

ContentDraftSnapshot: TypeAlias = 'Union[ContentDraftAvailableSnapshot, ContentDraftErasedSnapshot]'

ContentDraftSuppressionDetails = TypedDict('ContentDraftSuppressionDetails', {'reason': Required["Literal['content_suppressed']"]})

ContentDraftUpdateErased = TypedDict('ContentDraftUpdateErased', {'kind': Required["Literal['located']"], 'receipt': Required['ContentDraftUpdateReceipt'], 'snapshot': Required['ContentRevisionErased']})

ContentDraftUpdateFingerprintInput = TypedDict('ContentDraftUpdateFingerprintInput', {'kind': Required["Literal['dreamecho.content.package.update.v1']"], 'packageId': Required['PackageId'], 'ifMatch': Required['ContentRevisionEntityTag'], 'request': Required['UpdateContentDraftRequest']})

ContentDraftUpdateLocated = TypedDict('ContentDraftUpdateLocated', {'kind': Required["Literal['located']"], 'receipt': Required['ContentDraftUpdateReceipt'], 'snapshot': Required['ContentRevisionSnapshot']})

ContentDraftUpdateNotLocated: TypeAlias = 'ContentPackageCreationNotLocated'

ContentDraftUpdateReadQuery = TypedDict('ContentDraftUpdateReadQuery', {'packageId': Required['PackageId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ContentDraftUpdateReadResult: TypeAlias = 'Union[ContentDraftUpdateLocated, ContentDraftUpdateNotLocated]'

ContentDraftUpdateReceipt = TypedDict('ContentDraftUpdateReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['package.update']"], 'targetId': Required['PackageId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousMetadata': Required['ContentRevisionMetadata'], 'metadata': Required['ContentRevisionMetadata'], 'createdAt': Required['UtcTimestamp']})

ContentDraftValidationDetails = TypedDict('ContentDraftValidationDetails', {'reason': Required["Literal['unsupported_reference', 'manifest_hash_mismatch', 'unsupported_draft_feature', 'draft_invalid']"]})

ContentErasureScope: TypeAlias = "Literal['logical_revision', 'owner_body_hash']"

ContentId: TypeAlias = 'str'

ContentPackage = TypedDict('ContentPackage', {'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['Counter'], 'contentHash': Required['Hash'], 'definition': Required['ContentDefinition'], 'etag': Required['str'], 'status': Required["Literal['draft', 'in_review', 'published']"]})

ContentPackageCreationErased = TypedDict('ContentPackageCreationErased', {'kind': Required["Literal['located']"], 'receipt': Required['ContentDraftCreationReceipt'], 'snapshot': Required['ContentDraftErasedSnapshot']})

ContentPackageCreationLocated = TypedDict('ContentPackageCreationLocated', {'kind': Required["Literal['located']"], 'receipt': Required['ContentDraftCreationReceipt'], 'snapshot': Required['ContentDraftSnapshot']})

ContentPackageCreationNotLocated: TypeAlias = 'OriginalReceiptNotLocated'

ContentPackageCreationReadQuery: TypeAlias = 'OriginalRequestReadQuery'

ContentPackageCreationReadResult: TypeAlias = 'Union[ContentPackageCreationLocated, ContentPackageCreationNotLocated]'

ContentPackageList = TypedDict('ContentPackageList', {'items': Required['list[ContentPackageSummary]'], 'watermark': Required['Counter'], 'nextCursor': Required['Union[OpaqueToken, None]']})

ContentPackageListQuery = TypedDict('ContentPackageListQuery', {'limit': Required['int'], 'cursor': Required['Union[OpaqueToken, None]']})

ContentPackageSummary = TypedDict('ContentPackageSummary', {'metadata': Required['ContentRevisionMetadata'], 'title': Required['str'], 'updatedAt': Required['UtcTimestamp']})

ContentRevisionAvailable = TypedDict('ContentRevisionAvailable', {'availability': Required["Literal['available']"], 'metadata': Required['ContentRevisionMetadata'], 'definition': Required['ContentDefinition']})

ContentRevisionEntityTag: TypeAlias = 'str'

ContentRevisionErased = TypedDict('ContentRevisionErased', {'availability': Required["Literal['erased']"], 'metadata': Required['ContentRevisionMetadata'], 'erasedAt': Required['UtcTimestamp'], 'erasureScope': Required['ContentErasureScope']})

ContentRevisionEtagInput = TypedDict('ContentRevisionEtagInput', {'kind': Required["Literal['dreamecho.content.draft_etag.v1']"], 'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'locale': Required['Locale']})

ContentRevisionMetadata = TypedDict('ContentRevisionMetadata', {'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'etag': Required['ContentRevisionEntityTag'], 'locale': Required['Locale']})

ContentRevisionSnapshot: TypeAlias = 'Union[ContentRevisionAvailable, ContentRevisionErased]'

ContentScene = TypedDict('ContentScene', {'sceneId': Required['SceneId'], 'title': Required['str'], 'characterIds': Required['list[CharacterId]'], 'background': NotRequired['AssetRef'], 'decisionPoints': Required['list[DecisionPoint]'], 'authoredChoices': NotRequired['list[ContentChoiceTemplateV1]'], 'authoredChoiceConsequences': NotRequired['list[ContentChoiceConsequencesV1]'], 'authoredSceneTransitions': NotRequired['list[ContentChoiceSceneTransitionsV1]']})

ContentTransferDiagnosticV1 = TypedDict('ContentTransferDiagnosticV1', {'severity': Required["Literal['info', 'warning', 'error']"], 'code': Required['str'], 'path': Required['str'], 'message': Required['str']})

ContentTransferEnvelopeV1: TypeAlias = 'Union[TypedDict(\'ContentTransferEnvelopeV1_oneOf\', {\'format\': Required["Literal[\'dreamecho.content-transfer\']"], \'schemaVersion\': Required["Literal[\'1\']"], \'kind\': Required["Literal[\'character\']"], \'originPlatform\': Required["Literal[\'jtgo\', \'dreamecho\']"], \'payloadFormat\': Required["Literal[\'jtgo.role_content.v1\']"], \'payloadJson\': Required[\'str\'], \'payloadSha256\': Required[\'Hash\'], \'sourceReference\': Required[\'ContentTransferSourceReferenceV1\'], \'sidecar\': Required[\'ContentTransferSidecarV1\']}), TypedDict(\'ContentTransferEnvelopeV1_oneOf\', {\'format\': Required["Literal[\'dreamecho.content-transfer\']"], \'schemaVersion\': Required["Literal[\'1\']"], \'kind\': Required["Literal[\'character\']"], \'originPlatform\': Required["Literal[\'jtgo\', \'dreamecho\']"], \'payloadFormat\': Required["Literal[\'dreamecho.character_definition\']"], \'payloadJson\': Required[\'str\'], \'payloadSha256\': Required[\'Hash\'], \'sourceReference\': Required[\'ContentTransferSourceReferenceV1\'], \'sidecar\': Required[\'ContentTransferSidecarV1\']}), TypedDict(\'ContentTransferEnvelopeV1_oneOf\', {\'format\': Required["Literal[\'dreamecho.content-transfer\']"], \'schemaVersion\': Required["Literal[\'1\']"], \'kind\': Required["Literal[\'world\']"], \'originPlatform\': Required["Literal[\'jtgo\', \'dreamecho\']"], \'payloadFormat\': Required["Literal[\'jtgo.theater_definition.v1\']"], \'payloadJson\': Required[\'str\'], \'payloadSha256\': Required[\'Hash\'], \'sourceReference\': Required[\'ContentTransferSourceReferenceV1\'], \'sidecar\': Required[\'ContentTransferSidecarV1\']}), TypedDict(\'ContentTransferEnvelopeV1_oneOf\', {\'format\': Required["Literal[\'dreamecho.content-transfer\']"], \'schemaVersion\': Required["Literal[\'1\']"], \'kind\': Required["Literal[\'world\']"], \'originPlatform\': Required["Literal[\'jtgo\', \'dreamecho\']"], \'payloadFormat\': Required["Literal[\'dreamecho.world_definition\']"], \'payloadJson\': Required[\'str\'], \'payloadSha256\': Required[\'Hash\'], \'sourceReference\': Required[\'ContentTransferSourceReferenceV1\'], \'sidecar\': Required[\'ContentTransferSidecarV1\']})]'

ContentTransferPreservedFieldV1 = TypedDict('ContentTransferPreservedFieldV1', {'path': Required['str'], 'rawJson': Required['str']})

ContentTransferReferenceBindingV1 = TypedDict('ContentTransferReferenceBindingV1', {'kind': Required["Literal['character', 'scene', 'asset']"], 'sourceKey': Required['str'], 'targetKey': Required['str']})

ContentTransferSidecarV1 = TypedDict('ContentTransferSidecarV1', {'originalPayloadJson': NotRequired['str'], 'preservedFields': Required['list[ContentTransferPreservedFieldV1]'], 'diagnostics': Required['list[ContentTransferDiagnosticV1]'], 'referenceBindings': Required['list[ContentTransferReferenceBindingV1]']})

ContentTransferSourceReferenceV1 = TypedDict('ContentTransferSourceReferenceV1', {'sourceId': Required['Union[None, str]'], 'sourceRevision': Required['Union[None, str]']})

ContentWorldAuthoringSourceV1 = TypedDict('ContentWorldAuthoringSourceV1', {'archiveId': Required['str'], 'sourceSha256': Required['Hash'], 'sourceUtf8Bytes': Required['int'], 'castBindings': Required['list[ContentWorldSourceCastBindingV1]'], 'sceneBindings': Required['list[ContentWorldSourceSceneBindingV1]']})

ContentWorldAuthoringV1 = TypedDict('ContentWorldAuthoringV1', {'schemaVersion': Required["Literal['1']"], 'source': Required['Union[ContentWorldAuthoringSourceV1, None]'], 'background': Required['str'], 'playerIdentity': Required['str'], 'rules': Required['str'], 'opening': Required['ContentWorldOpeningV1'], 'statusItems': Required['list[ContentWorldStatusItemV1]'], 'locationDetails': Required['list[ContentWorldLocationDetailsV1]'], 'mediaDeclarations': Required['list[ContentWorldMediaDeclarationV1]'], 'gameplay': NotRequired['ContentWorldGameplayV1']})

ContentWorldGameplayV1 = TypedDict('ContentWorldGameplayV1', {'items': Required['list[ContentWorldItemV1]'], 'hotspots': Required['list[ContentWorldHotspotV1]'], 'relationshipRules': Required['list[ContentWorldRelationshipRuleV1]']})

ContentWorldHotspotV1 = TypedDict('ContentWorldHotspotV1', {'hotspotId': Required['ItemId'], 'sceneId': Required['SceneId'], 'title': Required['str'], 'description': Required['str'], 'visible': Required['bool']})

ContentWorldItemV1 = TypedDict('ContentWorldItemV1', {'itemId': Required['ItemId'], 'displayName': Required['str'], 'description': Required['str'], 'initialQuantity': Required['int']})

ContentWorldLocationDetailsV1 = TypedDict('ContentWorldLocationDetailsV1', {'sceneId': Required['SceneId'], 'description': Required['str']})

ContentWorldMediaDeclarationV1 = TypedDict('ContentWorldMediaDeclarationV1', {'kind': Required["Literal['world_cover', 'scene_background', 'opening_voice']"], 'sceneId': Required['Union[SceneId, None]'], 'characterId': Required['Union[CharacterId, None]'], 'openingLineIndex': Required['Union[int, None]'], 'sourceKey': Required['str'], 'uri': Required['str'], 'durationMs': Required['Union[int, None]'], 'sourceRoleId': Required['Union[str, None]'], 'sourceRoleVersionId': Required['Union[str, None]']})

ContentWorldOpeningLineV1 = TypedDict('ContentWorldOpeningLineV1', {'characterId': Required['CharacterId'], 'action': Required['str'], 'dialogue': Required['str'], 'speechDirection': Required['str']})

ContentWorldOpeningV1 = TypedDict('ContentWorldOpeningV1', {'narration': Required['str'], 'lines': Required['list[ContentWorldOpeningLineV1]'], 'suggestions': Required['list[str]']})

ContentWorldRelationshipRuleV1 = TypedDict('ContentWorldRelationshipRuleV1', {'ruleId': Required['str'], 'trigger': Required["Literal['choose', 'use_item', 'explore']"], 'objectId': Required['Union[ItemId, OptionId]'], 'characterId': Required['CharacterId'], 'metric': Required["Literal['trust', 'affinity', 'tension']"], 'delta': Required['int'], 'minimum': Required['Literal[0]'], 'maximum': Required['Literal[100]'], 'initialValue': Required['Literal[50]']})

ContentWorldSourceCastBindingV1 = TypedDict('ContentWorldSourceCastBindingV1', {'characterId': Required['CharacterId'], 'sourceCastId': Required['str'], 'sourceRoleId': Required['str'], 'sourceRoleVersionId': Required['str']})

ContentWorldSourceSceneBindingV1 = TypedDict('ContentWorldSourceSceneBindingV1', {'sceneId': Required['SceneId'], 'sourceLocationId': Required['str']})

ContentWorldStatusItemV1 = TypedDict('ContentWorldStatusItemV1', {'id': Required['str'], 'name': Required['str'], 'kind': Required["Literal['number', 'text']"], 'minimum': Required['int'], 'maximum': Required['int'], 'initialValue': Required['str'], 'unit': Required['str'], 'rule': Required['str']})

ContextDelta = TypedDict('ContextDelta', {'fromWatermark': Required['SourceWatermark'], 'toWatermark': Required['SourceWatermark'], 'addedSources': Required['list[SourceRef]'], 'invalidatedSourceIds': Required['list[SourceId]'], 'updatedFactIds': Required['list[FactId]']})

ContextId: TypeAlias = 'str'

ContextPack: TypeAlias = 'Union[DirectorContextPack, ActorContextPack]'

ContextReceipt = TypedDict('ContextReceipt', {'contextId': Required['ContextId'], 'contextHash': Required['Hash'], 'selections': Required['list[ContextSelection]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'policyVersion': Required['Hash'], 'budgetVersion': Required['Hash'], 'governanceRevision': Required['GovernanceRevision']})

ContextSelection = TypedDict('ContextSelection', {'groupId': Required['EvidenceGroupId'], 'disposition': Required["Literal['selected', 'excluded']"], 'reason': Required["Literal['required', 'relevant', 'budget_whole_group_excluded', 'revoked', 'purpose_denied', 'audience_denied']"], 'sourceRefs': Required['list[SourceRef]']})

ContextWorkBudgetV2 = TypedDict('ContextWorkBudgetV2', {'policy': Required["Literal['dreamecho.context_work_budget.v2']"], 'maximumContextBytes': Required['int'], 'optionalQueryStarts': Required['Literal[512]'], 'optionalQueryAdmissionWindowMs': Required['Literal[200]'], 'maximumGroupSources': Required['Literal[32]'], 'maximumSelectedGroups': Required['Literal[64]'], 'maximumDeltaInvalidations': Required['Literal[128]']})

ContractBuildManifest = TypedDict('ContractBuildManifest', {'schemaVersion': Required['SchemaVersion'], 'buildId': Required['Hash'], 'generatedAt': Required['UtcTimestamp'], 'tooling': Required['BuildTooling'], 'inputs': Required['list[BuildFile]'], 'generatedFiles': Required['list[BuildFile]'], 'migrationPlan': Required['MigrationPlan'], 'frozenDesignFiles': Required['list[BuildFile]'], 'compatibility': Required['ContractCompatibility']})

ContractCompatibility = TypedDict('ContractCompatibility', {'publicApiVersion': Required["Literal['1']"], 'internalApiVersion': Required["Literal['1']"], 'presentationSchemaVersions': Required["list[Literal['1']]"], 'clientProtocolVersions': Required["list[Literal['1']]"], 'jsonSchemaDialect': Required["Literal['2020-12']"], 'databaseMigrationCount': Required['PositiveCounter']})

ControlSuccessor = TypedDict('ControlSuccessor', {'previousControlVersion': Required['Counter'], 'newControlVersion': Required['Counter'], 'predecessorKind': Required["Literal['intent', 'decision', 'commit_receipt', 'abort_receipt']"], 'predecessorId': Required['str'], 'effectsHash': Required['Hash']})

CoreActorReceipt = TypedDict('CoreActorReceipt', {'stepId': Required['str'], 'contextId': Required['ContextId'], 'contextHash': Required['Hash'], 'observerCharacterId': Required['CharacterId'], 'readScope': Required['CharacterReadScope'], 'outputAudience': Required['OutputAudience'], 'evidenceGroupIds': Required['list[EvidenceGroupId]'], 'sourceManifest': Required['SourceManifest']})

CoreTurnCandidate = TypedDict('CoreTurnCandidate', {'schemaVersion': Required['SchemaVersion'], 'candidateId': Required['CandidateId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'contextId': Required['ContextId'], 'contextHash': Required['Hash'], 'expectedWorldRevision': Required['Counter'], 'expectedFence': Required['Counter'], 'expectedAuthorityGeneration': Required['Counter'], 'planRevision': Required['Counter'], 'actorReceipts': Required['list[CoreActorReceipt]'], 'actorProposals': Required['list[AgentProposal]'], 'sourceManifest': Required['SourceManifest'], 'proposalDigest': Required['Hash']})

CorrectionEvidence = TypedDict('CorrectionEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['correction']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

CostFinalityEvidence = TypedDict('CostFinalityEvidence', {'kind': Required["Literal['provider_final_response', 'invoice_finalized', 'provider_no_further_cost_confirmation', 'reconciliation_statement']"], 'evidenceHash': Required['Hash'], 'recordedAt': Required['UtcTimestamp']})

Counter: TypeAlias = 'int'

CounterEvidence = TypedDict('CounterEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['counterexample']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

CreateActionQuoteRequest = TypedDict('CreateActionQuoteRequest', {'action': Required['QuoteAction']})

CreateApprovedExperimentWorldRequestV1 = TypedDict('CreateApprovedExperimentWorldRequestV1', {'schemaVersion': Required["Literal['1']"], 'authorPrincipalId': Required['PrincipalId'], 'publicationId': Required['PublicationId'], 'expectedPublicationHash': Required['Hash'], 'locale': Required['Locale'], 'clientCapabilities': Required['ClientCapabilities'], 'validForSeconds': Required['int']})

CreateAuthoringPerformanceOperationRequestV1 = TypedDict('CreateAuthoringPerformanceOperationRequestV1', {'ownerScopeHash': Required['Hash'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'input': Required['PerformanceAuthorInputV1']})

CreateCharacterAssetRequest = TypedDict('CreateCharacterAssetRequest', {'definition': Required['CharacterAssetDefinition']})

CreateContentPackageRequest = TypedDict('CreateContentPackageRequest', {'definition': Required['ContentDefinition'], 'locale': Required['Locale'], 'worldSourceArchive': NotRequired['WorldSourceArchiveInputV1']})

CreatePerformancePolicyRequest = TypedDict('CreatePerformancePolicyRequest', {'definition': Required['PerformancePolicyDefinitionV1']})

CreatePerformanceRetailQuoteRequest = TypedDict('CreatePerformanceRetailQuoteRequest', {'ownerScopeHash': Required['Hash'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'entitlementRevision': Required['Counter'], 'task': Required['PerformanceRetailTaskV1']})

CreatePrivatePlaytestGrantRequest = TypedDict('CreatePrivatePlaytestGrantRequest', {'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'viewer': Required["Literal['paired_development_player']"], 'validForSeconds': Required['Literal[600]']})

CreatePrivatePlaytestWorldRequest = TypedDict('CreatePrivatePlaytestWorldRequest', {'locale': Required['Locale'], 'clientCapabilities': Required['ClientCapabilities']})

CreatePurchaseOrderRequest = TypedDict('CreatePurchaseOrderRequest', {'productId': Required['ProductId'], 'acceptedQuoteId': Required['QuoteId'], 'channel': Required["Literal['web', 'native']"]})

CreateTimelineBranchRequest = TypedDict('CreateTimelineBranchRequest', {'fromBranchId': Required['BranchId'], 'forkAtEventSequence': Required['Counter'], 'expectedWorldRevision': Required['Counter']})

CreateTurnRequest = TypedDict('CreateTurnRequest', {'clientMessageId': Required['ClientMessageId'], 'expectedWorldRevision': Required['Counter'], 'priceAcceptance': Required['PriceAcceptance'], 'intent': Required['PlayerIntent'], 'locale': Required['Locale'], 'privatePlaytestCompilerPolicy': NotRequired['SupportedPrivatePlaytestCompilerPolicy'], 'approvedExperimentCompilerPolicy': NotRequired['Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]'], 'actorPrivateCastPlanHash': NotRequired['Hash']})

CreateWorldInstanceRequest = TypedDict('CreateWorldInstanceRequest', {'publishedContentVersion': Required['Hash'], 'locale': Required['Locale'], 'clientCapabilities': Required['ClientCapabilities']})

CreateWorldInstanceResponse = TypedDict('CreateWorldInstanceResponse', {'instance': Required['WorldInstance'], 'compatibility': Required['CompatibilityAdmission']})

CreatorWorkspaceAccessV1 = TypedDict('CreatorWorkspaceAccessV1', {'schemaVersion': Required["Literal['1']"], 'principalId': Required['PrincipalId'], 'canAuthor': Required['bool'], 'canReview': Required['bool'], 'enrollment': Required["Literal['requires_configured_identity_authorization']"], 'checkedAt': Required['UtcTimestamp'], 'validUntil': Required['UtcTimestamp']})

CreditUnits: TypeAlias = 'str'

CueId: TypeAlias = 'str'

CueKind: TypeAlias = "Literal['scene', 'background', 'dialogue', 'expression', 'gesture', 'voice', 'sound', 'transition', 'camera', 'interaction', 'checkpoint']"

CurrentAccountEntitlementPeriodV1 = TypedDict('CurrentAccountEntitlementPeriodV1', {'periodId': Required['EntitlementPeriodId'], 'subscriptionOfferKey': Required['CustomerPerformanceKeyV1'], 'label': Required['PerformanceLabelV1'], 'origin': Required["Literal['operations_grant', 'development_fixture', 'verified_payment']"], 'validFrom': Required['UtcTimestamp'], 'validUntil': Required['UtcTimestamp'], 'state': Required["Literal['scheduled', 'active']"], 'grantedModeKeys': Required['list[ExperienceModeKey]'], 'benefitsAvailable': Required['bool']})

CurrentPrincipalProfileControlTarget = TypedDict('CurrentPrincipalProfileControlTarget', {'kind': Required["Literal['current_principal']"]})

CurrentProfiles: TypeAlias = 'Union[UninitializedCurrentProfiles, AvailableCurrentProfiles, ClearedCurrentProfiles]'

CurrentPublicPlaytestProjectionV5 = TypedDict('CurrentPublicPlaytestProjectionV5', {'schemaVersion': Required["Literal['5']"], 'compilerPolicy': Required['PrivatePlaytestCompilerPolicyV5'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestSceneV5'], 'characters': Required['list[PublicPlaytestCharacter]'], 'worldStory': Required["TypedDict('CurrentPublicPlaytestProjectionV5_worldStory', {'background': Required['str'], 'playerIdentity': Required['str'], 'rules': Required['str'], 'statusDefinitions': Required['list[ContentWorldStatusItemV1]']})"], 'openingPreview': Required['Union[None, TypedDict(\'CurrentPublicPlaytestProjectionV5_openingPreview_oneOf\', {\'kind\': Required["Literal[\'authored_preview\']"], \'opening\': Required[\'PublicPlaytestOpeningV5\']})]'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV5']})

CustomerModeEligibilityV1 = TypedDict('CustomerModeEligibilityV1', {'key': Required['ExperienceModeKey'], 'eligible': Required['bool'], 'reason': Required["Union[Literal['catalog_not_configured', 'mode_disabled', 'not_entitled', 'origin_unavailable'], None]"]})

CustomerOfferResolutionV1 = TypedDict('CustomerOfferResolutionV1', {'capability': Required['CustomerPerformanceCapabilityKeyV1'], 'modeKey': Required['Union[ExperienceModeKey, None]'], 'preferredOfferKey': Required['Union[CustomerPerformanceKeyV1, None]'], 'effectiveOfferKey': Required['Union[CustomerPerformanceKeyV1, None]'], 'source': Required["Literal['explicit', 'policy_default', 'none']"], 'selectionState': Required["Literal['eligible', 'unavailable', 'not_selected']"], 'reason': Required["Union[Literal['catalog_not_configured', 'mode_disabled', 'not_entitled', 'offer_unavailable', 'offer_not_in_mode', 'no_configured_default', 'not_selected', 'origin_unavailable'], None]"]})

CustomerPerformanceAccountStateBodyV1 = TypedDict('CustomerPerformanceAccountStateBodyV1', {'schemaVersion': Required["Literal['1']"], 'principalId': Required['PrincipalId'], 'evaluatedAt': Required['UtcTimestamp'], 'nextTransitionAt': Required['Union[UtcTimestamp, None]'], 'entitlementRevision': Required['Counter'], 'catalog': Required['CustomerPerformanceCatalogV1'], 'periods': Required['list[CurrentAccountEntitlementPeriodV1]'], 'grantedModeKeys': Required['list[ExperienceModeKey]'], 'activeModeKeys': Required['list[ExperienceModeKey]'], 'preferences': Required['PerformancePreferenceSnapshotV1'], 'modes': Required['list[CustomerModeEligibilityV1]'], 'offerResolutions': Required['list[CustomerOfferResolutionV1]'], 'ownerScopeHash': Required['Hash']})

CustomerPerformanceAccountStateV1 = TypedDict('CustomerPerformanceAccountStateV1', {'contentHash': Required['Hash'], 'body': Required['CustomerPerformanceAccountStateBodyV1']})

CustomerPerformanceCapabilityKeyV1: TypeAlias = "Literal['chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags', 'ugc_image', 'ugc_video', 'voice_clone']"

CustomerPerformanceCatalogDefinitionV1: TypeAlias = 'Union[TypedDict(\'CustomerPerformanceCatalogDefinitionV1_oneOf\', {\'kind\': Required["Literal[\'not_configured\']"], \'schemaVersion\': Required["Literal[\'1\']"], \'availability\': Required[\'CustomerPerformanceStageAvailabilityV1\']}), TypedDict(\'CustomerPerformanceCatalogDefinitionV1_oneOf\', {\'kind\': Required["Literal[\'configured\']"], \'schemaVersion\': Required["Literal[\'1\']"], \'modes\': Required[\'list[CustomerPerformanceModeV1]\'], \'offers\': Required[\'list[CustomerPerformanceOfferV1]\'], \'subscriptions\': Required[\'list[CustomerPerformanceSubscriptionV1]\'], \'availability\': Required[\'CustomerPerformanceStageAvailabilityV1\']})]'

CustomerPerformanceCatalogTagV1: TypeAlias = 'str'

CustomerPerformanceCatalogV1 = TypedDict('CustomerPerformanceCatalogV1', {'definition': Required['CustomerPerformanceCatalogDefinitionV1'], 'contentHash': Required['Hash'], 'etag': Required['CustomerPerformanceCatalogTagV1']})

CustomerPerformanceKeyV1: TypeAlias = 'str'

CustomerPerformanceModeV1 = TypedDict('CustomerPerformanceModeV1', {'key': Required['ExperienceModeKey'], 'label': Required['PerformanceLabelV1'], 'enabled': Required['bool'], 'defaultTextOfferKey': Required['Union[CustomerPerformanceKeyV1, None]'], 'defaultTtsOfferKey': Required['Union[CustomerPerformanceKeyV1, None]'], 'textOfferKeys': Required['list[CustomerPerformanceKeyV1]'], 'ttsOfferKeys': Required['list[CustomerPerformanceKeyV1]']})

CustomerPerformanceOfferV1 = TypedDict('CustomerPerformanceOfferV1', {'key': Required['CustomerPerformanceKeyV1'], 'capability': Required['CustomerPerformanceCapabilityKeyV1'], 'label': Required['PerformanceLabelV1'], 'fixedDiamondUnits': Required['CreditUnits'], 'requiredModeKeys': Required['list[ExperienceModeKey]']})

CustomerPerformanceStageAvailabilityV1 = TypedDict('CustomerPerformanceStageAvailabilityV1', {'execution': Required["Literal['not_configured']"], 'payments': Required["Literal['not_configured']"], 'quotaEnforcement': Required["Literal['not_configured']"]})

CustomerPerformanceSubscriptionV1 = TypedDict('CustomerPerformanceSubscriptionV1', {'key': Required['CustomerPerformanceKeyV1'], 'label': Required['PerformanceLabelV1'], 'grantedModeKeys': Required['list[ExperienceModeKey]'], 'price': Required['TypedDict(\'CustomerPerformanceSubscriptionV1_price\', {\'currency\': Required[\'str\'], \'minorUnits\': Required[\'CreditUnits\'], \'billingInterval\': Required["Literal[\'month\']"]})']})

DecisionId: TypeAlias = 'str'

DecisionOption = TypedDict('DecisionOption', {'optionId': Required['OptionId'], 'label': Required['str'], 'intent': Required['PlayerIntent']})

DecisionPoint = TypedDict('DecisionPoint', {'decisionPointId': Required['DecisionPointId'], 'expectedWorldRevision': Required['Counter'], 'state': Required["Literal['available', 'consumed', 'expired']"], 'validUntil': Required['UtcTimestamp'], 'options': Required['list[DecisionOption]'], 'submissionRule': Required["Literal['core_validated_idempotent']"]})

DecisionPointId: TypeAlias = 'str'

DeliveryId: TypeAlias = 'str'

DeliveryPermit = TypedDict('DeliveryPermit', {'permitId': Required['EgressPermitId'], 'admissionOperationId': Required['OperationId'], 'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'admittedBounds': Required['EgressBounds'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'maxLifetimeMs': Required['int'], 'singleUse': Required['Literal[True]'], 'permitProof': Required['OpaqueToken']})

DeliveryStatus: TypeAlias = "Literal['pending', 'ready', 'failed', 'revoked']"

DeliveryTextEgressBounds = TypedDict('DeliveryTextEgressBounds', {'kind': Required["Literal['delivery_text']"], 'deliveryId': Required['DeliveryId'], 'firstCharacter': Required['Counter'], 'maxCharacters': Required['int'], 'maxBytes': Required['int']})

DialogueCue = TypedDict('DialogueCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['dialogue']"], 'speakerCharacterId': Required['CharacterId'], 'approvedText': Required['ApprovedText'], 'observationId': Required['ObservationId'], 'audience': Required['OutputAudience']})

DialogueProposal = TypedDict('DialogueProposal', {'kind': Required["Literal['dialogue']"], 'speakerCharacterId': Required['CharacterId'], 'text': Required['str'], 'audience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest']})

DirectorActionSlotV1 = TypedDict('DirectorActionSlotV1', {'slotId': Required['Hash'], 'kind': Required["Literal['choice', 'item', 'exploration']"], 'label': Required['str'], 'intent': Required['PlayerIntent']})

DirectorCandidateV1: TypeAlias = 'Union[DirectorIntentCandidateV1, DirectorStageCandidateV1, DirectorPromptCandidateV1]'

DirectorConfigurationV1 = TypedDict('DirectorConfigurationV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.director_method.v1']"], 'method': Required['DirectorMethodDefinitionV1'], 'prompts': Required['list[DirectorPromptV1]']})

DirectorContextPack = TypedDict('DirectorContextPack', {'role': Required["Literal['director']"], 'contextId': Required['ContextId'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'readScope': Required['PublicSceneReadScope'], 'outputAudience': Required['PublicAudience'], 'worldPerception': Required['PublicWorldPerception'], 'publicEvidenceGroups': Required['list[PublicEvidenceGroup]'], 'presentationPreferences': Required['DirectorPreferences'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'delta': Required['PublicContextDelta'], 'contextReceipt': Required['ContextReceipt'], 'contentProjection': NotRequired['Union[PlaytestContextProjection, PlaytestContextProjectionV5, ApprovedExperimentContextProjectionV1, ApprovedExperimentContextProjectionV2]'], 'inheritedSourceLineage': NotRequired['list[BranchForkInheritedSourceV1]']})

DirectorGuidancePlanV1 = TypedDict('DirectorGuidancePlanV1', {'planId': Required['PlanId'], 'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.director_method.v1']"], 'executionKind': Required["Literal['local_deterministic']"], 'contentVersion': Required['Hash'], 'configuration': Required['DirectorConfigurationV1'], 'publicInput': Required['DirectorMethodPublicInputV1'], 'proposal': Required['DirectorProposalV1'], 'proposalHash': Required['Hash'], 'skillDefinition': Required['SkillDefinition']})

DirectorGuidanceReadQueryV1 = TypedDict('DirectorGuidanceReadQueryV1', {'protocol': Required["Literal['dreamecho.director_method.v1']"], 'clientCapabilities': Required['ClientCapabilities']})

DirectorGuidanceReadResultV1: TypeAlias = 'Union[DirectorGuidanceReadyV1, DirectorGuidanceUnavailableV1]'

DirectorGuidanceReadyV1 = TypedDict('DirectorGuidanceReadyV1', {'kind': Required["Literal['ready']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'worldRevision': Required['Counter'], 'plan': Required['DirectorGuidancePlanV1'], 'planHash': Required['Hash'], 'admission': Required['CompatibilityAdmission'], 'lease': Required['PrivatePlaytestEntryLease']})

DirectorGuidanceUnavailableV1 = TypedDict('DirectorGuidanceUnavailableV1', {'kind': Required["Literal['unavailable']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'reason': Required["Literal['not_configured', 'source_unavailable', 'turn_in_progress', 'model_dispatch_authorization_required', 'unsupported_client', 'method_unavailable']"]})

DirectorIntentCandidateV1 = TypedDict('DirectorIntentCandidateV1', {'kind': Required["Literal['existing_intent']"], 'slotId': Required['Hash']})

DirectorMethodBudgetV1 = TypedDict('DirectorMethodBudgetV1', {'kind': Required["Literal['unfunded_pre_turn_read']"], 'providerCalls': Required['Literal[0]'], 'depth': Required['Literal[1]'], 'maxDepth': Required['int'], 'maxSuggestions': Required['int'], 'deadlineAt': Required['UtcTimestamp']})

DirectorMethodDefinitionV1 = TypedDict('DirectorMethodDefinitionV1', {'methodId': Required["Literal['builtin.public_scene_guidance']"], 'mode': Required["Literal['deterministic_local', 'requires_model_dispatch']"], 'focus': Required["Literal['dialogue', 'exploration', 'decision']"], 'maxSuggestions': Required['int'], 'maxDepth': Required['int'], 'deadlineMs': Required['int'], 'failurePolicy': Required["Literal['reject', 'controlled_fallback']"], 'expression': Required["Literal['neutral', 'smile', 'sad', 'surprised', 'concerned', 'angry']"], 'gesture': Required["Literal['none', 'nod', 'shake_head', 'wave', 'point']"], 'intensity': Required['int']})

DirectorMethodPublicInputV1 = TypedDict('DirectorMethodPublicInputV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.director_method.v1']"], 'readScope': Required['PublicSceneReadScope'], 'outputAudience': Required['PublicAudience'], 'worldRevision': Required['Counter'], 'scene': Required['DirectorPublicSceneV1'], 'characters': Required['list[PublicPlaytestCharacter]'], 'availableIntents': Required['list[DirectorActionSlotV1]'], 'configuredPrompts': Required['list[DirectorPromptV1]'], 'sourceManifest': Required['PrivatePlaytestEntryManifest'], 'governanceRevision': Required['GovernanceRevision'], 'methodVersion': Required['Hash'], 'budget': Required['DirectorMethodBudgetV1']})

DirectorPreferences = TypedDict('DirectorPreferences', {'pace': Required["Literal['slow', 'balanced', 'fast']"], 'responseLength': Required["Literal['brief', 'standard', 'detailed']"], 'focus': Required["Literal['dialogue', 'exploration', 'decision']"], 'governanceRevision': Required['GovernanceRevision']})

DirectorPromptCandidateV1 = TypedDict('DirectorPromptCandidateV1', {'kind': Required["Literal['configured_prompt']"], 'promptId': Required['str']})

DirectorPromptV1 = TypedDict('DirectorPromptV1', {'promptId': Required['str'], 'category': Required["Literal['event_prompt', 'campaign_prompt']"], 'sceneId': Required['SceneId'], 'title': Required['str'], 'message': Required['str']})

DirectorProposalV1 = TypedDict('DirectorProposalV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.director_method.v1']"], 'methodVersion': Required['Hash'], 'publicInputHash': Required['Hash'], 'expectedWorldRevision': Required['Counter'], 'sourceManifest': Required['PrivatePlaytestEntryManifest'], 'outputAudience': Required['PublicAudience'], 'candidates': Required['list[DirectorCandidateV1]']})

DirectorPublicSceneV1 = TypedDict('DirectorPublicSceneV1', {'sceneId': Required['SceneId'], 'title': Required['str'], 'description': Required['str']})

DirectorStageCandidateV1 = TypedDict('DirectorStageCandidateV1', {'kind': Required["Literal['public_stage']"], 'characterId': Required['CharacterId'], 'expression': Required["Literal['neutral', 'smile', 'sad', 'surprised', 'concerned', 'angry']"], 'gesture': Required["Literal['none', 'nod', 'shake_head', 'wave', 'point']"], 'intensity': Required['int']})

DisclosureGrant = TypedDict('DisclosureGrant', {'disclosureGrantId': Required['DisclosureId'], 'source': Required['SourceRef'], 'fromReadScope': Required['ReadScope'], 'toAudience': Required['OutputAudience'], 'authorizedByPrincipalId': Required['PrincipalId'], 'purpose': Required['Purpose'], 'validPeriod': Required['ValidPeriod'], 'disclosedObservationId': Required['ObservationId'], 'governanceRevision': Required['GovernanceRevision']})

DisclosureId: TypeAlias = 'str'

DispatchAuthorization: TypeAlias = 'Union[AuthorizedDispatchAuthorization, SentDispatchAuthorization, SucceededDispatchAuthorization, FailedDispatchAuthorization, UnknownDispatchAuthorization]'

DispatchId: TypeAlias = 'str'

DispatchSendBoundary = TypedDict('DispatchSendBoundary', {'consumptionOperationId': Required['OperationId'], 'consumedAt': Required['UtcTimestamp'], 'consumedAuthorityGeneration': Required['Counter'], 'consumedFence': Required['Counter'], 'consumptionProofHash': Required['Hash']})

DomainEvent: TypeAlias = 'Union[WorldCommittedDomainEvent]'

DraftId: TypeAlias = 'str'

EgressAdmissionRequest = TypedDict('EgressAdmissionRequest', {'admissionOperationId': Required['OperationId'], 'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'requestedBounds': Required['EgressBounds']})

EgressAdmissionResponse: TypeAlias = 'Union[EgressAdmitted, EgressBlocked]'

EgressAdmitted = TypedDict('EgressAdmitted', {'status': Required["Literal['admitted']"], 'permit': Required['DeliveryPermit']})

EgressBlocked = TypedDict('EgressBlocked', {'status': Required["Literal['blocked']"], 'admissionOperationId': Required['OperationId'], 'reason': Required["Literal['source_revoked', 'source_erased', 'purpose_denied', 'audience_denied', 'permission_changed', 'session_changed', 'governance_unready', 'bounds_rejected', 'permit_expired', 'permit_consumed']"], 'retryable': Required['Literal[False]']})

EgressBounds: TypeAlias = 'Union[StreamEgressBounds, DeliveryTextEgressBounds, AssetChunkEgressBounds, CheckpointEgressBounds]'

EgressCapabilityGrant = TypedDict('EgressCapabilityGrant', {'capabilityId': Required['CapabilityId'], 'audience': Required["Literal['dreamecho-core-egress']"], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'agentRole': Required["Literal['egress']"], 'action': Required["Literal['egress.admit']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'sourceVersion': Required['Hash'], 'budgetVersion': Required['Hash'], 'proof': Required['OpaqueToken']})

EgressPermitId: TypeAlias = 'str'

EmptyErrorDetails = TypedDict('EmptyErrorDetails', {})

EmptyExplicitPreferenceSourceManifest = TypedDict('EmptyExplicitPreferenceSourceManifest', {'manifestHash': Required['Hash'], 'sources': Required['list[SourceRef]'], 'governanceRevision': Required['GovernanceRevision']})

EntitlementGrantOriginV1: TypeAlias = "Literal['operations_grant', 'development_fixture']"

EntitlementPeriodId: TypeAlias = 'str'

EntityTag: TypeAlias = 'str'

EpisodicMemory = TypedDict('EpisodicMemory', {'memoryId': Required['MemoryId'], 'ownerPrincipalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'recordedAt': Required['UtcTimestamp'], 'validPeriod': Required['ValidPeriod'], 'lifecycle': Required['Lifecycle'], 'revision': Required['PositiveCounter'], 'layer': Required["Literal['l3_episodic']"], 'eventSequence': Required['Counter'], 'observationId': Required['ObservationId'], 'eventSummary': Required['ApprovedText'], 'acquisitionId': Required['AcquisitionId']})

EpisodicMemoryV2 = TypedDict('EpisodicMemoryV2', {'memoryId': Required['MemoryId'], 'ownerPrincipalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'recordedAt': Required['UtcTimestamp'], 'validPeriod': Required['ValidPeriod'], 'lifecycle': Required['Lifecycle'], 'revision': Required['PositiveCounter'], 'layer': Required["Literal['l3_episodic']"], 'eventSequence': Required['Counter'], 'observationId': Required['ObservationId'], 'eventSummary': Required['ApprovedText'], 'acquisitionId': Required['AcquisitionId'], 'schemaVersion': Required["Literal['2']"], 'evidenceGroups': Required['list[EvidenceGroupId]']})

ErasureArtifactProgress = TypedDict('ErasureArtifactProgress', {'kind': Required["Literal['source', 'memory', 'profile', 'context', 'delivery', 'stream_event', 'translation', 'voice', 'image', 'checkpoint', 'asset', 'index', 'cache']"], 'status': Required["Literal['pending', 'processing', 'complete', 'failed']"], 'remainingCount': Required['Counter']})

ErasureByScope = TypedDict('ErasureByScope', {'kind': Required["Literal['scope']"], 'instanceId': Required['InstanceId'], 'branchId': NotRequired['BranchId'], 'includeProfileDerivatives': Required['bool']})

ErasureBySources = TypedDict('ErasureBySources', {'kind': Required["Literal['sources']"], 'sourceIds': Required['list[SourceId]']})

ErasureDependencies = TypedDict('ErasureDependencies', {'sourceManifest': Required['SourceManifest'], 'dependencies': Required['list[ErasureDependency]'], 'closureHash': Required['Hash'], 'budget': Required['LineageBudget'], 'complete': Required['Literal[True]']})

ErasureDependency = TypedDict('ErasureDependency', {'derivativeKind': Required["Literal['memory', 'profile', 'context', 'delivery', 'stream_event', 'translation', 'voice', 'image', 'checkpoint', 'asset', 'index', 'cache']"], 'derivativeId': Required['str'], 'source': Required['SourceRef'], 'governanceRevision': Required['GovernanceRevision']})

ErasureId: TypeAlias = 'str'

ErasureSelection: TypeAlias = 'Union[ErasureBySources, ErasureByScope]'

ErrorCode: TypeAlias = "Literal['DREAMECHO_IDENTITY_UNAUTHENTICATED', 'DREAMECHO_IDENTITY_FORBIDDEN', 'DREAMECHO_RESOURCE_NOT_FOUND', 'DREAMECHO_REQUEST_INVALID', 'DREAMECHO_REQUEST_RATE_LIMITED', 'DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT', 'DREAMECHO_OPERATION_UNKNOWN_OUTCOME', 'DREAMECHO_OPERATION_PRECONDITION_REQUIRED', 'DREAMECHO_WORLD_REVISION_CONFLICT', 'DREAMECHO_WORLD_BRANCH_BUSY', 'DREAMECHO_CONTENT_ETAG_CONFLICT', 'DREAMECHO_CONTENT_PUBLICATION_REJECTED', 'DREAMECHO_COMMERCE_QUOTE_INVALID', 'DREAMECHO_COMMERCE_INSUFFICIENT_CREDITS', 'DREAMECHO_MEMORY_SOURCE_REVOKED', 'DREAMECHO_MEMORY_EVIDENCE_INCOMPLETE', 'DREAMECHO_MEMORY_LINEAGE_LIMIT', 'DREAMECHO_PROFILE_PURPOSE_DENIED', 'DREAMECHO_PRESENTATION_INCOMPATIBLE', 'DREAMECHO_STREAM_SNAPSHOT_REQUIRED', 'DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN', 'DREAMECHO_AUTHORITY_INCONSISTENT', 'DREAMECHO_DISPATCH_ALREADY_CONSUMED', 'DREAMECHO_DISPATCH_FENCE_STALE', 'DREAMECHO_SERVICE_UNAVAILABLE', 'DREAMECHO_CONTENT_DRAFT_INVALID', 'DREAMECHO_CONTENT_SUPPRESSED', 'DREAMECHO_CONTENT_REVISION_EXHAUSTED', 'DREAMECHO_PROFILE_REVISION_CONFLICT', 'DREAMECHO_PROFILE_COUNTER_EXHAUSTED', 'DREAMECHO_PROFILE_STATE_UNAVAILABLE', 'DREAMECHO_PROFILE_FACT_NOT_ACTIVE', 'DREAMECHO_CHARACTER_ASSET_INVALID', 'DREAMECHO_CHARACTER_CURSOR_INVALID', 'DREAMECHO_CHARACTER_ASSET_ARCHIVED', 'DREAMECHO_CONTENT_CURSOR_INVALID', 'DREAMECHO_CHARACTER_CATALOG_EXHAUSTED', 'DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE', 'DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT', 'DREAMECHO_PRIVATE_PLAYTEST_LIMIT', 'DREAMECHO_PRIVATE_PLAYTEST_ETAG_CONFLICT', 'DREAMECHO_PRIVATE_PLAYTEST_GRANT_CONSUMED', 'DREAMECHO_PRIVATE_PLAYTEST_DEVELOPMENT_ONLY', 'DREAMECHO_PERFORMANCE_POLICY_INVALID', 'DREAMECHO_PERFORMANCE_POLICY_ETAG_CONFLICT', 'DREAMECHO_PERFORMANCE_POLICY_ALREADY_EXISTS', 'DREAMECHO_PERFORMANCE_POLICY_REVISION_EXHAUSTED', 'DREAMECHO_PERFORMANCE_ACCOUNT_INVALID', 'DREAMECHO_PERFORMANCE_PREFERENCE_ETAG_CONFLICT', 'DREAMECHO_PERFORMANCE_CATALOG_ETAG_CONFLICT', 'DREAMECHO_ENTITLEMENT_REVISION_CONFLICT', 'DREAMECHO_PERFORMANCE_SELECTION_UNAVAILABLE', 'DREAMECHO_ENTITLEMENT_CAPACITY_EXHAUSTED', 'DREAMECHO_ENTITLEMENT_ALREADY_REVOKED', 'DREAMECHO_PERFORMANCE_ACCOUNT_REVISION_EXHAUSTED', 'DREAMECHO_PERFORMANCE_CATALOG_NOT_CONFIGURED', 'DREAMECHO_PERFORMANCE_QUOTE_INVALID', 'DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED', 'DREAMECHO_PERFORMANCE_QUOTA_EXHAUSTED', 'DREAMECHO_PERFORMANCE_QUOTA_CONFIGURATION_UNSUPPORTED', 'DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED', 'DREAMECHO_PERFORMANCE_QUOTE_EXPIRED', 'DREAMECHO_PERFORMANCE_OPERATION_CAPACITY_EXHAUSTED', 'DREAMECHO_PERFORMANCE_OPERATION_STATE_CONFLICT', 'DREAMECHO_GENERATION_SOURCE_ERASED', 'DREAMECHO_WORLD_FORK_HISTORY_UNAVAILABLE', 'DREAMECHO_ANALYTICS_BUDGET_EXCEEDED', 'DREAMECHO_PUBLICATION_EVIDENCE_REQUIRED', 'DREAMECHO_APPROVED_EXPERIMENT_UNSUPPORTED', 'DREAMECHO_APPROVED_ROLE_CONSENT_REQUIRED']"

EventId: TypeAlias = 'str'

EvidenceComponents = TypedDict('EvidenceComponents', {'claim': Required['ClaimEvidence'], 'corrections': Required['list[CorrectionEvidence]'], 'negations': Required['list[NegationEvidence]'], 'conditions': Required['list[ConditionEvidence]'], 'counterEvidence': Required['list[CounterEvidence]'], 'subjectBinding': Required['SubjectBindingEvidence'], 'temporalLimits': Required['list[TemporalLimitEvidence]']})

EvidenceGroup = TypedDict('EvidenceGroup', {'groupId': Required['EvidenceGroupId'], 'subjectId': Required['PrincipalId'], 'scope': Required['ReadScope'], 'completeness': Required["Literal['complete']"], 'validPeriod': Required['ValidPeriod'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'components': Required['EvidenceComponents']})

EvidenceGroupId: TypeAlias = 'str'

EvidenceStatement = TypedDict('EvidenceStatement', {'source': Required['SourceRef'], 'role': Required["Literal['claim', 'correction', 'negation', 'condition', 'counterexample', 'subject_binding', 'temporal_limit']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

EvidenceStatus: TypeAlias = "Literal['unknown', 'explicit', 'confirmed', 'observed', 'inferred', 'conflicted', 'expired', 'revoked']"

ExecutionStatus: TypeAlias = "Literal['accepted', 'running', 'reconciling', 'committed', 'failed', 'conflicted', 'cancelled', 'expired', 'rejected']"

ExperienceModeKey: TypeAlias = "Literal['quick_chat', 'deep_story', 'soul_mate']"

ExperienceModeV1 = TypedDict('ExperienceModeV1', {'key': Required['ExperienceModeKey'], 'label': Required['PerformanceLabelV1'], 'enabled': Required['bool'], 'defaultTextOfferKey': Required['Union[None, str]'], 'defaultTtsOfferKey': Required['Union[None, str]'], 'textOfferKeys': Required['list[str]'], 'ttsOfferKeys': Required['list[str]']})

ExplicitAddressFact = TypedDict('ExplicitAddressFact', {'factId': Required['FactId'], 'subjectKind': Required["Literal['real_user']"], 'subjectId': Required['PrincipalId'], 'scope': Required['ExplicitAddressReadScope'], 'facet': Required["Literal['address']"], 'value': Required['ExplicitAddressValue'], 'evidenceStatus': Required["Literal['explicit']"], 'sourceRefs': Required['list[SourceRef]'], 'sourceRevision': Required['Literal[1]'], 'validPeriod': Required['ValidPeriod'], 'recordedAt': Required['UtcTimestamp'], 'purpose': Required["Literal['profile_personalization']"], 'visibility': Required['PrincipalAudience'], 'supportingEvidence': Required['list[EvidenceGroupId]'], 'counterEvidence': Required['list[EvidenceGroupId]'], 'revision': Required['Literal[1]'], 'deletionEpoch': Required['Counter'], 'lifecycle': Required["Literal['active']"], 'governanceRevision': Required['GovernanceRevision']})

ExplicitAddressPreferenceView = TypedDict('ExplicitAddressPreferenceView', {'kind': Required["Literal['user_preference']"], 'profileId': Required['ProfileId'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'profileRevision': Required['PositiveCounter'], 'facts': Required['list[ExplicitAddressFact]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

ExplicitAddressReadScope = TypedDict('ExplicitAddressReadScope', {'kind': Required["Literal['principal']"], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'purpose': Required["Literal['profile_personalization']"], 'permissions': Required["list[Literal['metadata.read', 'private_body.read']]"], 'governanceRevision': Required['GovernanceRevision']})

ExplicitAddressValue = TypedDict('ExplicitAddressValue', {'kind': Required["Literal['text']"], 'text': Required['str']})

ExplicitPreferenceCommandLocated = TypedDict('ExplicitPreferenceCommandLocated', {'kind': Required["Literal['located']"], 'receipt': Required['ExplicitPreferenceCommandReceipt']})

ExplicitPreferenceCommandNotLocated: TypeAlias = 'ContentPackageCreationNotLocated'

ExplicitPreferenceCommandReadQuery: TypeAlias = 'Union[ExplicitPreferenceSettingReadQuery, ProfileCorrectionReadQuery, ExplicitPreferenceForgetReadQuery]'

ExplicitPreferenceCommandReadResult: TypeAlias = 'Union[ExplicitPreferenceCommandLocated, ExplicitPreferenceCommandNotLocated]'

ExplicitPreferenceCommandReceipt: TypeAlias = 'Union[ExplicitPreferenceSettingReceipt, ProfileCorrectionReceipt, ExplicitPreferenceForgetReceipt]'

ExplicitPreferenceForgetFingerprintInput = TypedDict('ExplicitPreferenceForgetFingerprintInput', {'kind': Required["Literal['dreamecho.profile.explicit_preference.forget.v1']"], 'request': Required['ExplicitPreferenceForgetRequest']})

ExplicitPreferenceForgetReadQuery = TypedDict('ExplicitPreferenceForgetReadQuery', {'operationType': Required["Literal['profile.preference.forget']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ExplicitPreferenceForgetReceipt = TypedDict('ExplicitPreferenceForgetReceipt', {'operationId': Required['OperationId'], 'targetId': Required["Literal['current-user-preferences']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousProfileRevision': Required['Counter'], 'profileRevision': Required['PositiveCounter'], 'createdAt': Required['UtcTimestamp'], 'operationType': Required["Literal['profile.preference.forget']"], 'erasedFactId': Required['FactId'], 'erasedSourceId': Required['SourceId'], 'erasedSourceRevision': Required['Literal[1]'], 'suppressionId': Required['SuppressionId']})

ExplicitPreferenceForgetRequest = TypedDict('ExplicitPreferenceForgetRequest', {'factId': Required['FactId'], 'expectedProfileRevision': Required['Counter'], 'reason': Required["Literal['user_requested']"]})

ExplicitPreferenceSettingFingerprintInput = TypedDict('ExplicitPreferenceSettingFingerprintInput', {'kind': Required["Literal['dreamecho.profile.explicit_preference.set.v1']"], 'request': Required['ExplicitPreferenceSettingRequest']})

ExplicitPreferenceSettingReadQuery = TypedDict('ExplicitPreferenceSettingReadQuery', {'operationType': Required["Literal['profile.preference.set']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ExplicitPreferenceSettingReceipt = TypedDict('ExplicitPreferenceSettingReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['profile.preference.set']"], 'targetId': Required["Literal['current-user-preferences']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousProfileRevision': Required['Counter'], 'profileRevision': Required['PositiveCounter'], 'factId': Required['FactId'], 'sourceId': Required['SourceId'], 'sourceRevision': Required['Literal[1]'], 'supersededFactIds': Required['list[FactId]'], 'suppressionIds': Required['list[SuppressionId]'], 'createdAt': Required['UtcTimestamp']})

ExplicitPreferenceSettingRequest = TypedDict('ExplicitPreferenceSettingRequest', {'facet': Required["Literal['address']"], 'value': Required['ExplicitAddressValue'], 'expectedProfileRevision': Required['Counter']})

ExplicitPreferenceSourceAvailable = TypedDict('ExplicitPreferenceSourceAvailable', {'kind': Required["Literal['available']"], 'factId': Required['FactId'], 'source': Required['SourceRef'], 'sourceKind': Required["Literal['explicit_setting']"], 'recordedAt': Required['UtcTimestamp'], 'facet': Required["Literal['address']"], 'value': Required['ExplicitAddressValue']})

ExplicitPreferenceSourceReadQuery = TypedDict('ExplicitPreferenceSourceReadQuery', {'factId': Required['FactId'], 'source': Required['SourceRef']})

ExplicitPreferenceSourceReadResult: TypeAlias = 'Union[ExplicitPreferenceSourceAvailable, ExplicitPreferenceSourceUnavailable]'

ExplicitPreferenceSourceUnavailable = TypedDict('ExplicitPreferenceSourceUnavailable', {'kind': Required["Literal['unavailable']"], 'reason': Required["Literal['not_available']"], 'factId': Required['FactId'], 'sourceId': Required['SourceId']})

ExploreIntent = TypedDict('ExploreIntent', {'type': Required["Literal['explore']"], 'sceneId': Required['SceneId'], 'hotspotId': Required['ItemId']})

ExpressionCue = TypedDict('ExpressionCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['expression']"], 'characterId': Required['CharacterId'], 'expression': Required["Literal['neutral', 'smile', 'sad', 'surprised', 'concerned', 'angry']"], 'intensity': Required['int']})

FactId: TypeAlias = 'str'

FailedDispatchAuthorization = TypedDict('FailedDispatchAuthorization', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'stepId': Required['str'], 'planRevision': Required['Counter'], 'callAttempt': Required['PositiveCounter'], 'routeSnapshotHash': Required['Hash'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'budget': Required['CallBudget'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'status': Required["Literal['failed']"], 'authorizedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'sendBoundary': Required['DispatchSendBoundary']})

FinalProviderUsageReceipt = TypedDict('FinalProviderUsageReceipt', {'receiptId': Required['ReceiptId'], 'providerIdentity': Required['str'], 'providerCallId': Required['ProviderCallId'], 'callAttempt': Required['PositiveCounter'], 'dispatchAuthorizationId': Required['DispatchId'], 'providerRequestHash': Required['Hash'], 'billingItemId': Required['str'], 'rawUsage': Required['RawProviderUsage'], 'rawReceiptHash': Required['Hash'], 'priceTableVersion': Required['Hash'], 'costUnits': Required['CreditUnits'], 'costCurrency': Required['str'], 'usageKnown': Required['Literal[True]'], 'noFurtherCost': Required['Literal[True]'], 'finalityEvidence': Required['CostFinalityEvidence'], 'status': Required["Literal['known']"], 'disputeStatus': Required["Literal['none', 'open', 'resolved']"], 'responsibilityRetained': Required['Literal[True]'], 'receivedAt': Required['UtcTimestamp']})

FinanceProviderAggregateV1: TypeAlias = 'Union[TypedDict(\'FinanceProviderAggregateV1_oneOf\', {\'currency\': Required[\'str\'], \'knownReceipts\': Required[\'int\'], \'unknown\': Required[\'int\'], \'reconciling\': Required[\'int\'], \'disputed\': Required[\'int\'], \'knownCostUnits\': Required[\'AnalyticsAggregateUnitsV1\'], \'amountBasis\': Required["Literal[\'legacy_units\']"], \'minorExponent\': Required[\'None\']}), TypedDict(\'FinanceProviderAggregateV1_oneOf\', {\'currency\': Required[\'str\'], \'knownReceipts\': Required[\'Literal[0]\'], \'unknown\': Required[\'int\'], \'reconciling\': Required[\'int\'], \'disputed\': Required[\'int\'], \'knownCostUnits\': Required[\'AnalyticsAggregateUnitsV1\'], \'amountBasis\': Required["Literal[\'currency_minor\']"], \'minorExponent\': Required[\'Union[int, None]\']}), TypedDict(\'FinanceProviderAggregateV1_oneOf\', {\'currency\': Required[\'str\'], \'knownReceipts\': Required[\'int\'], \'unknown\': Required[\'int\'], \'reconciling\': Required[\'int\'], \'disputed\': Required[\'int\'], \'knownCostUnits\': Required[\'AnalyticsAggregateUnitsV1\'], \'amountBasis\': Required["Literal[\'currency_minor\']"], \'minorExponent\': Required[\'int\']})]'

FinanceReportQueryV1 = TypedDict('FinanceReportQueryV1', {'schemaVersion': Required["Literal['1']"]})

FinanceReportV1 = TypedDict('FinanceReportV1', {'schemaVersion': Required["Literal['1']"], 'purpose': Required["Literal['financial_reporting']"], 'basis': Required["Literal['current_bounded_authoritative_snapshot']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'wallets': Required['list[FinanceWalletAggregateV1]'], 'providerCosts': Required['list[FinanceProviderAggregateV1]'], 'coverage': Required['list[FinanceSourceCoverageV1]']})

FinanceSourceCoverageV1: TypeAlias = 'Union[TypedDict(\'FinanceSourceCoverageV1_oneOf\', {\'family\': Required["Literal[\'world_provider_receipts\']"], \'state\': Required["Literal[\'known_receipts_and_pending_calls\']"]}), TypedDict(\'FinanceSourceCoverageV1_oneOf\', {\'family\': Required["Literal[\'author_generation_cost\']"], \'state\': Required["Literal[\'known_receipts_and_pending_calls\']"]}), TypedDict(\'FinanceSourceCoverageV1_oneOf\', {\'family\': Required["Literal[\'player_media_cost\']"], \'state\': Required["Literal[\'known_receipts_and_pending_calls\']"]})]'

FinanceWalletAggregateV1 = TypedDict('FinanceWalletAggregateV1', {'currency': Required['str'], 'accounts': Required['int'], 'balanceUnits': Required['AnalyticsAggregateUnitsV1'], 'heldUnits': Required['AnalyticsAggregateUnitsV1'], 'availableUnits': Required['AnalyticsAggregateUnitsV1']})

FreeAcceptance = TypedDict('FreeAcceptance', {'kind': Required["Literal['server_free_rule']"], 'ruleVersion': Required['Hash']})

GameplayComponentAssemblyV1 = TypedDict('GameplayComponentAssemblyV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.gameplay_components.v1']"], 'registryVersion': Required["Literal['1.0.0']"], 'registryHash': Required['Hash'], 'templateId': Required['str'], 'templateVersion': Required["Literal['1.0.0']"], 'components': Required['list[GameplayComponentReferenceV1]'], 'requiredCapabilities': Required["list[Literal['content.scene_catalog.v1', 'world.public_choices.v1', 'world.relationship_effects.v1', 'world.public_scene_transition.v1', 'world.inventory.v1', 'world.exploration.v1']]"]})

GameplayComponentCatalogV1 = TypedDict('GameplayComponentCatalogV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.gameplay_components.v1']"], 'registryVersion': Required["Literal['1.0.0']"], 'registryHash': Required['Hash'], 'components': Required['list[GameplayComponentDescriptorV1]'], 'templates': Required['list[GameplayTemplateDescriptorV1]'], 'externalCodePolicy': Required['GameplayExternalCodePolicyV1']})

GameplayComponentDescriptorV1 = TypedDict('GameplayComponentDescriptorV1', {'componentId': Required['str'], 'version': Required["Literal['1.0.0']"], 'implementationHash': Required['Hash'], 'providerKind': Required["Literal['builtin']"], 'configurationProjection': Required["Literal['scene_catalog_v1', 'public_choices_v1', 'relationship_effects_v1', 'scene_transitions_v1', 'inventory_v1', 'exploration_v1']"], 'requiredCapabilities': Required["list[Literal['content.scene_catalog.v1', 'world.public_choices.v1', 'world.relationship_effects.v1', 'world.public_scene_transition.v1', 'world.inventory.v1', 'world.exploration.v1']]"]})

GameplayComponentReferenceV1 = TypedDict('GameplayComponentReferenceV1', {'componentId': Required['str'], 'version': Required["Literal['1.0.0']"], 'implementationHash': Required['Hash'], 'configurationHash': Required['Hash']})

GameplayExternalCodePolicyV1 = TypedDict('GameplayExternalCodePolicyV1', {'execution': Required["Literal['installed_deterministic_handlers']"], 'remoteScripts': Required['Literal[False]'], 'publicInstallation': Required['Literal[False]'], 'authority': Required["Literal['core_rules_only']"]})

GameplayTemplateDescriptorV1 = TypedDict('GameplayTemplateDescriptorV1', {'templateId': Required['str'], 'version': Required["Literal['1.0.0']"], 'requiredComponentIds': Required['list[str]'], 'allowedComponentIds': Required['list[str]']})

GenerationAdoptionCharacterTargetV1 = TypedDict('GenerationAdoptionCharacterTargetV1', {'kind': Required["Literal['character_asset']"], 'characterAssetId': Required['CharacterAssetId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'etag': Required['CharacterAssetEntityTag']})

GenerationAdoptionLocatedV1 = TypedDict('GenerationAdoptionLocatedV1', {'kind': Required["Literal['located']"], 'receipt': Required['GenerationAdoptionReceiptV1']})

GenerationAdoptionNotLocatedV1 = TypedDict('GenerationAdoptionNotLocatedV1', {'kind': Required["Literal['not_located']"], 'resultIsNoncommitProof': Required['Literal[False]']})

GenerationAdoptionOriginalQueryV1 = TypedDict('GenerationAdoptionOriginalQueryV1', {'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

GenerationAdoptionOriginalResultV1: TypeAlias = 'Union[GenerationAdoptionLocatedV1, GenerationAdoptionNotLocatedV1]'

GenerationAdoptionReceiptV1 = TypedDict('GenerationAdoptionReceiptV1', {'operationId': Required['OperationId'], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'source': Required['PerformanceAuthorResultBodyReadQueryV1'], 'resultSource': Required['PerformanceGenerationSourceReferenceV1'], 'field': Required["Literal['publicDescription', 'tags', 'synopsis']"], 'previous': Required['GenerationAdoptionTargetV1'], 'metadata': Required['GenerationAdoptionTargetV1'], 'definitionHash': Required['Hash'], 'createdAt': Required['UtcTimestamp']})

GenerationAdoptionRequestV1: TypeAlias = 'Union[TypedDict(\'GenerationAdoptionRequestV1_oneOf\', {\'ownerScopeHash\': Required[\'Hash\'], \'source\': Required[\'PerformanceAuthorResultBodyReadQueryV1\'], \'target\': Required[\'GenerationAdoptionCharacterTargetV1\'], \'field\': Required["Literal[\'publicDescription\']"], \'definition\': Required[\'Union[TypedDict(\\\'GenerationAdoptionRequestV1_oneOf_definition_oneOf\\\', {\\\'displayName\\\': Required[\\\'CharacterAssetDisplayName\\\'], \\\'publicDescription\\\': Required[\\\'str\\\'], \\\'tags\\\': Required[\\\'list[CharacterAssetTag]\\\'], \\\'extensions\\\': Required[\\\'list[CharacterExtension]\\\']}), TypedDict(\\\'GenerationAdoptionRequestV1_oneOf_definition_oneOf\\\', {\\\'schemaVersion\\\': Required["Literal[\\\'2\\\']"], \\\'displayName\\\': Required[\\\'CharacterAssetDisplayName\\\'], \\\'publicDescription\\\': Required[\\\'str\\\'], \\\'tags\\\': Required[\\\'list[CharacterAssetTag]\\\'], \\\'extensions\\\': Required[\\\'list[CharacterExtension]\\\'], \\\'profile\\\': Required[\\\'CharacterProfileV2\\\'], \\\'portrayal\\\': Required[\\\'CharacterPortrayalV2\\\'], \\\'knowledge\\\': Required[\\\'CharacterKnowledgeV2\\\'], \\\'media\\\': Required[\\\'CharacterMediaV2\\\'], \\\'creation\\\': Required[\\\'CharacterCreationV2\\\'], \\\'distribution\\\': Required[\\\'CharacterDistributionIntentV2\\\']}), TypedDict(\\\'GenerationAdoptionRequestV1_oneOf_definition_oneOf\\\', {\\\'schemaVersion\\\': Required["Literal[\\\'3\\\']"], \\\'displayName\\\': Required[\\\'CharacterAssetDisplayName\\\'], \\\'publicDescription\\\': Required[\\\'str\\\'], \\\'tags\\\': Required[\\\'list[CharacterAssetTag]\\\'], \\\'extensions\\\': Required[\\\'list[CharacterExtension]\\\'], \\\'profile\\\': Required[\\\'CharacterProfileV3\\\'], \\\'portrayal\\\': Required[\\\'CharacterPortrayalV3\\\'], \\\'knowledge\\\': Required[\\\'CharacterKnowledgeV2\\\'], \\\'media\\\': Required[\\\'CharacterMediaV3\\\'], \\\'creation\\\': Required[\\\'CharacterCreationV3\\\'], \\\'distribution\\\': Required[\\\'CharacterDistributionIntentV2\\\']}), TypedDict(\\\'GenerationAdoptionRequestV1_oneOf_definition_oneOf\\\', {\\\'schemaVersion\\\': Required["Literal[\\\'4\\\']"], \\\'displayName\\\': Required[\\\'CharacterAssetDisplayName\\\'], \\\'publicDescription\\\': Required[\\\'str\\\'], \\\'tags\\\': Required[\\\'list[CharacterAssetTag]\\\'], \\\'extensions\\\': Required[\\\'list[CharacterExtension]\\\'], \\\'profile\\\': Required[\\\'CharacterProfileV4\\\'], \\\'portrayal\\\': Required[\\\'CharacterPortrayalV3\\\'], \\\'knowledge\\\': Required[\\\'CharacterKnowledgeV2\\\'], \\\'media\\\': Required[\\\'CharacterMediaV3\\\'], \\\'creation\\\': Required[\\\'CharacterCreationV3\\\'], \\\'distribution\\\': Required[\\\'CharacterDistributionIntentV2\\\']}), TypedDict(\\\'GenerationAdoptionRequestV1_oneOf_definition_oneOf\\\', {\\\'schemaVersion\\\': Required["Literal[\\\'5\\\']"], \\\'displayName\\\': Required[\\\'CharacterAssetDisplayName\\\'], \\\'publicDescription\\\': Required[\\\'str\\\'], \\\'tags\\\': Required[\\\'list[CharacterAssetTag]\\\'], \\\'extensions\\\': Required[\\\'list[CharacterExtension]\\\'], \\\'profile\\\': Required[\\\'CharacterProfileV4\\\'], \\\'portrayal\\\': Required[\\\'CharacterPortrayalV3\\\'], \\\'knowledge\\\': Required[\\\'CharacterKnowledgeV5\\\'], \\\'media\\\': Required[\\\'CharacterMediaV3\\\'], \\\'creation\\\': Required[\\\'CharacterCreationV3\\\'], \\\'distribution\\\': Required[\\\'CharacterDistributionIntentV2\\\']})]\']}), TypedDict(\'GenerationAdoptionRequestV1_oneOf\', {\'ownerScopeHash\': Required[\'Hash\'], \'source\': Required[\'PerformanceAuthorResultBodyReadQueryV1\'], \'target\': Required[\'GenerationAdoptionCharacterTargetV1\'], \'field\': Required["Literal[\'tags\']"], \'definition\': Required[\'CharacterAssetDefinition\']}), TypedDict(\'GenerationAdoptionRequestV1_oneOf\', {\'ownerScopeHash\': Required[\'Hash\'], \'source\': Required[\'PerformanceAuthorResultBodyReadQueryV1\'], \'target\': Required[\'GenerationAdoptionWorldTargetV1\'], \'field\': Required["Literal[\'synopsis\']"], \'definition\': Required["TypedDict(\'GenerationAdoptionRequestV1_oneOf_definition\', {\'schemaVersion\': Required[\'SchemaVersion\'], \'title\': Required[\'str\'], \'synopsis\': Required[\'str\'], \'characters\': Required[\'list[ContentCharacter]\'], \'scenes\': Required[\'list[ContentScene]\'], \'assetManifest\': Required[\'AssetManifest\'], \'sourceManifest\': Required[\'SourceManifest\'], \'compatibilityRequirements\': Required[\'CompatibilityRequirements\'], \'characterReferences\': NotRequired[\'list[ContentCharacterReference]\'], \'entrySceneId\': NotRequired[\'SceneId\'], \'worldAuthoring\': NotRequired[\'ContentWorldAuthoringV1\']})"]})]'

GenerationAdoptionTargetV1: TypeAlias = 'Union[GenerationAdoptionCharacterTargetV1, GenerationAdoptionWorldTargetV1]'

GenerationAdoptionWorldTargetV1 = TypedDict('GenerationAdoptionWorldTargetV1', {'kind': Required["Literal['world_draft']"], 'packageId': Required['PackageId'], 'draftId': Required['DraftId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'etag': Required['ContentDraftEntityTag'], 'locale': Required['Locale']})

GenerationProgressEvent = TypedDict('GenerationProgressEvent', {'eventId': Required['EventId'], 'schemaVersion': Required['SchemaVersion'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'attempt': Required['Counter'], 'sequence': Required['Counter'], 'occurredAt': Required['UtcTimestamp'], 'commitStatus': Required['CommitStatus'], 'eventType': Required["Literal['generation.progress']"], 'payload': Required['GenerationProgressPayload']})

GenerationProgressPayload = TypedDict('GenerationProgressPayload', {'phase': Required["Literal['context', 'generating', 'validating', 'preparing']"], 'completedSteps': Required['Counter'], 'totalSteps': Required['Counter']})

GestureCue = TypedDict('GestureCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['gesture']"], 'characterId': Required['CharacterId'], 'gesture': Required["Literal['none', 'nod', 'shake_head', 'wave', 'point']"], 'intensity': Required['int']})

GovernanceRevision = TypedDict('GovernanceRevision', {'scopeRevision': Required['Counter'], 'sourceEpoch': Required['Counter'], 'deletionEpoch': Required['Counter'], 'suppressionEpoch': Required['Counter'], 'purposeControlRevision': Required['Counter'], 'permissionRevision': Required['Counter']})

GrantAccountEntitlementRequest = TypedDict('GrantAccountEntitlementRequest', {'targetPrincipalId': Required['PrincipalId'], 'subscriptionOfferKey': Required['CustomerPerformanceKeyV1'], 'validFrom': Required['UtcTimestamp'], 'validUntil': Required['UtcTimestamp'], 'origin': Required['EntitlementGrantOriginV1'], 'issuerScopeHash': Required['Hash']})

GrantApprovedWorldReleaseRequestV2: TypeAlias = 'Union[TypedDict(\'GrantApprovedWorldReleaseRequestV2_oneOf\', {\'schemaVersion\': Required["Literal[\'2\']"], \'action\': Required["Literal[\'grant\']"], \'publicationId\': Required[\'PublicationId\'], \'expectedPublicationHash\': Required[\'Hash\'], \'expectedBindingHash\': Required[\'Hash\'], \'expectedReportHash\': Required[\'Hash\'], \'compilerPolicies\': Required[\'list[Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]]\'], \'privateConfigurationUse\': Required["Literal[\'not_permitted\']"], \'privatePlanning\': Required["Literal[\'not_permitted\']"], \'characterConsents\': Required[\'list[ApprovedRoleUseConsentRequestV2]\'], \'locale\': Required[\'Locale\'], \'declaration\': Required["Literal[\'i_authorize_player_world_entry\']"], \'validForSeconds\': Required[\'int\']}), TypedDict(\'GrantApprovedWorldReleaseRequestV2_oneOf\', {\'schemaVersion\': Required["Literal[\'2\']"], \'action\': Required["Literal[\'grant\']"], \'publicationId\': Required[\'PublicationId\'], \'expectedPublicationHash\': Required[\'Hash\'], \'expectedBindingHash\': Required[\'Hash\'], \'expectedReportHash\': Required[\'Hash\'], \'compilerPolicies\': Required[\'Union[list[ApprovedExperimentCompilerPolicyV2], list[Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]]]\'], \'privateConfigurationUse\': Required["Literal[\'observer_private_read\']"], \'privatePlanning\': Required["Literal[\'not_permitted\']"], \'characterConsents\': Required[\'list[ApprovedRoleUseConsentRequestV2]\'], \'locale\': Required[\'Locale\'], \'declaration\': Required["Literal[\'i_authorize_player_world_entry\']"], \'validForSeconds\': Required[\'int\']}), TypedDict(\'GrantApprovedWorldReleaseRequestV2_oneOf\', {\'schemaVersion\': Required["Literal[\'2\']"], \'action\': Required["Literal[\'grant\']"], \'publicationId\': Required[\'PublicationId\'], \'expectedPublicationHash\': Required[\'Hash\'], \'expectedBindingHash\': Required[\'Hash\'], \'expectedReportHash\': Required[\'Hash\'], \'compilerPolicies\': Required[\'Union[list[ApprovedExperimentCompilerPolicyV2], list[Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]]]\'], \'privateConfigurationUse\': Required["Literal[\'observer_private_read\']"], \'privatePlanning\': Required["Literal[\'observer_only\']"], \'characterConsents\': Required[\'list[ApprovedRoleUseConsentRequestV2]\'], \'locale\': Required[\'Locale\'], \'declaration\': Required["Literal[\'i_authorize_player_world_entry\']"], \'validForSeconds\': Required[\'int\']})]'

Hash: TypeAlias = 'str'

IdempotencyKey: TypeAlias = 'str'

ImageVideoAdoptedBoundV2 = TypedDict('ImageVideoAdoptedBoundV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['bound']"], 'bindingVersion': Required['int'], 'result': Required['ImageVideoAuthorResultViewV2']})

ImageVideoAdoptedUnboundV2 = TypedDict('ImageVideoAdoptedUnboundV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['unbound']"], 'bindingVersion': Required['Literal[0]']})

ImageVideoAdoptedViewV2: TypeAlias = 'Union[ImageVideoAdoptedUnboundV2, ImageVideoAdoptedBoundV2]'

ImageVideoAdoptionHeadQueryV2 = TypedDict('ImageVideoAdoptionHeadQueryV2', {'schemaVersion': Required["Literal['2']"], 'target': Required['AuthoringAssetTargetV2'], 'slot': Required["Literal['portrait', 'background', 'motion']"]})

ImageVideoAdoptionHeadV2 = TypedDict('ImageVideoAdoptionHeadV2', {'schemaVersion': Required["Literal['2']"], 'bindingVersion': Required['int']})

ImageVideoAdoptionOriginalV2: TypeAlias = 'Union[TypedDict(\'ImageVideoAdoptionOriginalV2_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]}), TypedDict(\'ImageVideoAdoptionOriginalV2_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'ImageVideoAdoptionReceiptV2\']})]'

ImageVideoAdoptionReceiptV2 = TypedDict('ImageVideoAdoptionReceiptV2', {'schemaVersion': Required["Literal['2']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'bindingId': Required['str'], 'bindingVersion': Required['int'], 'request': Required['ImageVideoAdoptionRequestV2'], 'resultSource': Required['PerformanceGenerationSourceReferenceV1'], 'createdAt': Required['str']})

ImageVideoAdoptionRequestV2 = TypedDict('ImageVideoAdoptionRequestV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str'], 'asset': Required['ImageVideoAssetReferenceV2'], 'target': Required['AuthoringAssetTargetV2'], 'slot': Required["Literal['portrait', 'background', 'motion']"], 'expectedBindingVersion': Required['int']})

ImageVideoAssetReferenceV2 = TypedDict('ImageVideoAssetReferenceV2', {'kind': Required["Literal['generated_visual']"], 'assetId': Required['AssetId'], 'assetVersion': Required['int'], 'ownerScopeHash': Required['Hash'], 'contentHash': Required['Hash']})

ImageVideoAuthorAudienceV2 = TypedDict('ImageVideoAuthorAudienceV2', {'kind': Required["Literal['author_private']"], 'ownerScopeHash': Required['Hash']})

ImageVideoAuthorCreateRequestV2 = TypedDict('ImageVideoAuthorCreateRequestV2', {'schemaVersion': Required["Literal['2']"], 'clientMessageId': Required['ClientMessageId'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'planHash': Required['Hash'], 'source': Required['ImageVideoAuthorSourceV2'], 'input': Required['PerformanceAuthorInstructionInputV1']})

ImageVideoAuthorCreatorLeaseV2 = TypedDict('ImageVideoAuthorCreatorLeaseV2', {'kind': Required["Literal['author_creator_lease_v2']"], 'creator': Required['ImageVideoCreatorSelectorV2'], 'baselineSource': Required['CapabilityGenerationDependencyV2'], 'baselineCertificateHash': Required['Hash'], 'input': Required['PerformanceGenerationSourceReferenceV1'], 'ownerGovernanceEpoch': Required['int']})

ImageVideoAuthorFinancialTaskV2 = TypedDict('ImageVideoAuthorFinancialTaskV2', {'purpose': Required['PerformanceAuthorPurposeV1'], 'selection': Required['TypedDict(\'ImageVideoAuthorFinancialTaskV2_selection\', {\'capability\': Required["Literal[\'ugc_image\', \'ugc_video\']"], \'modeKey\': Required[\'None\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']})'], 'quantity': Required['Literal[1]'], 'inputHash': Required['Hash'], 'inputCanonicalBytes': Required['int'], 'parameters': Required['ImageVideoParametersV2']})

ImageVideoAuthorPerformanceAdmissionBindingV1V2 = TypedDict('ImageVideoAuthorPerformanceAdmissionBindingV1V2', {'operationType': Required["Literal['authoring_performance_operation.create']"], 'targetId': Required["Literal['authoring-performance-operations']"], 'ownerScopeHash': Required['Hash'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'task': Required['ImageVideoAuthorFinancialTaskV2'], 'clientMessageId': Required['None']})

ImageVideoAuthorPerformanceAdmissionBodyV1V2 = TypedDict('ImageVideoAuthorPerformanceAdmissionBodyV1V2', {'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'binding': Required['ImageVideoAuthorPerformanceAdmissionBindingV1V2'], 'anchor': Required['PerformanceReservationAnchorV1'], 'quote': Required['PerformanceRetailQuoteV1'], 'inputSource': Required['PerformanceGenerationSourceReferenceV1'], 'funding': Required['PerformanceFundingStateV1'], 'acceptedAt': Required['UtcTimestamp']})

ImageVideoAuthorPerformanceAdmissionV1V2 = TypedDict('ImageVideoAuthorPerformanceAdmissionV1V2', {'body': Required['ImageVideoAuthorPerformanceAdmissionBodyV1V2'], 'metadata': Required['PerformanceAdmissionMetadataV1']})

ImageVideoAuthorPerformanceAdmissionWriteResultV1V2 = TypedDict('ImageVideoAuthorPerformanceAdmissionWriteResultV1V2', {'admission': Required['ImageVideoAuthorPerformanceAdmissionV1V2'], 'receipt': Required['PerformanceAdmissionReceiptV1']})

ImageVideoAuthorPerformanceAuthorResultBodyV1V2 = TypedDict('ImageVideoAuthorPerformanceAuthorResultBodyV1V2', {'operationId': Required['PerformanceOwnerOperationId'], 'admissionContentHash': Required['Hash'], 'terminalContentHash': Required['Hash'], 'result': Required['ImageVideoAuthorPerformanceGeneratedResultReferenceV1V2'], 'payload': Required['ImageVideoAuthorPerformanceAuthorResultPayloadV1V2']})

ImageVideoAuthorPerformanceAuthorResultPayloadV1V2 = TypedDict('ImageVideoAuthorPerformanceAuthorResultPayloadV1V2', {'kind': Required["Literal['media']"], 'asset': Required['ImageVideoAssetReferenceV2'], 'provenance': Required['TypedDict(\'ImageVideoAuthorPerformanceAuthorResultPayloadV1V2_provenance\', {\'kind\': Required["Literal[\'author_creator\']"], \'sourceManifest\': Required[\'ImageVideoAuthorSourceManifestV2\'], \'creatorLease\': Required[\'ImageVideoAuthorCreatorLeaseV2\'], \'outputAudience\': Required[\'ImageVideoAuthorAudienceV2\'], \'outputRightsHash\': Required[\'Hash\']})'], 'mimeType': Required["Literal['image/png', 'image/jpeg', 'video/mp4', 'video/webm']"], 'width': Required['int'], 'height': Required['int'], 'frameCount': Required['int'], 'durationMs': Required['int'], 'byteSize': Required['int'], 'providerCallId': Required['str'], 'requestHash': Required['Hash']})

ImageVideoAuthorPerformanceCommittedTerminalBodyV1V2 = TypedDict('ImageVideoAuthorPerformanceCommittedTerminalBodyV1V2', {'kind': Required["Literal['committed']"], 'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'commitKey': Required['CommitKey'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'generationManifestHash': Required['Hash'], 'settlementId': Required['SettlementId'], 'result': Required['ImageVideoAuthorPerformanceGeneratedResultReferenceV1V2'], 'funding': Required['PerformanceFundingStateV1'], 'occurredAt': Required['UtcTimestamp']})

ImageVideoAuthorPerformanceGeneratedResultReferenceV1V2 = TypedDict('ImageVideoAuthorPerformanceGeneratedResultReferenceV1V2', {'resultId': Required['PerformanceGeneratedResultIdV1'], 'kind': Required["Literal['media']"], 'source': Required['PerformanceGenerationSourceReferenceV1'], 'contentHash': Required['Hash'], 'canonicalBytes': Required['int']})

ImageVideoAuthorPerformanceOperationStateBodyV1V2 = TypedDict('ImageVideoAuthorPerformanceOperationStateBodyV1V2', {'admission': Required['ImageVideoAuthorPerformanceAdmissionV1V2'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'status': Required["Literal['accepted', 'running', 'prepared', 'reconciling', 'committed', 'aborted']"], 'funding': Required['PerformanceFundingStateV1'], 'terminal': Required['Union[ImageVideoAuthorPerformanceTerminalV1V2, None]']})

ImageVideoAuthorPerformanceOperationStateV1V2 = TypedDict('ImageVideoAuthorPerformanceOperationStateV1V2', {'body': Required['ImageVideoAuthorPerformanceOperationStateBodyV1V2'], 'metadata': Required['PerformanceOperationStateMetadataV1']})

ImageVideoAuthorPerformanceTerminalBodyV1V2: TypeAlias = 'Union[ImageVideoAuthorPerformanceCommittedTerminalBodyV1V2, PerformanceAbortedTerminalBodyV1]'

ImageVideoAuthorPerformanceTerminalV1V2 = TypedDict('ImageVideoAuthorPerformanceTerminalV1V2', {'body': Required['ImageVideoAuthorPerformanceTerminalBodyV1V2'], 'metadata': Required['PerformanceTerminalMetadataV1']})

ImageVideoAuthorQuoteRequestV2 = TypedDict('ImageVideoAuthorQuoteRequestV2', {'schemaVersion': Required["Literal['2']"], 'modeKey': Required['None'], 'offerKey': Required['str'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'entitlementRevision': Required['int'], 'parameters': Required['ImageVideoParametersV2'], 'procurement': Required['ImageVideoProcurementConsentV2'], 'source': Required['ImageVideoAuthorSourceV2'], 'capability': Required["Literal['ugc_image', 'ugc_video']"], 'inputHash': Required['Hash'], 'inputCanonicalBytes': Required['int']})

ImageVideoAuthorResultViewV2 = TypedDict('ImageVideoAuthorResultViewV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str'], 'terminalContentHash': Required['Hash'], 'payload': Required['ImageVideoAuthorPerformanceAuthorResultPayloadV1V2']})

ImageVideoAuthorScopeV2 = TypedDict('ImageVideoAuthorScopeV2', {'TenantID': Required['str'], 'PrincipalID': Required['str'], 'Region': Required['Region'], 'InstanceID': Required["Literal['']"], 'BranchID': Required["Literal['']"]})

ImageVideoAuthorSourceManifestV2 = TypedDict('ImageVideoAuthorSourceManifestV2', {'kind': Required["Literal['author_generation_dag_v2']"], 'input': Required['PerformanceGenerationSourceReferenceV1'], 'dependencies': Required['list[CapabilityGenerationDependencyV2]'], 'closure': Required['CapabilityGenerationClosureV2'], 'dagHash': Required['Hash'], 'certificateHash': Required['Hash'], 'ownerGovernanceEpoch': Required['int']})

ImageVideoAuthorSourceV2 = TypedDict('ImageVideoAuthorSourceV2', {'kind': Required["Literal['author_creator']"], 'creator': Required['ImageVideoCreatorSelectorV2']})

ImageVideoBackendV2 = TypedDict('ImageVideoBackendV2', {'Model': Required['CapabilityProcurementModelV2'], 'AuthorizationID': Required['str'], 'AuthorizationRevision': Required['int'], 'WorkerID': Required['str'], 'WriterID': Required['str'], 'AssignedServiceLogin': Required['str'], 'AuthorityIdentityHash': Required['Hash'], 'MaxInputBytes': Required['int'], 'MaxWidth': Required['int'], 'MaxHeight': Required['int'], 'MaxDurationMs': Required['int'], 'MaxFrames': Required['int'], 'ReadOnlyPollUpperBoundMinor': Required['int'], 'ReadOnlyPollMinIntervalMs': Required['int'], 'MaxCallsPerMinute': Required['int'], 'EndpointBindingHash': Required['Hash']})

ImageVideoByteEvidenceV2: TypeAlias = 'Union[TypedDict(\'ImageVideoByteEvidenceV2_oneOf\', {\'contentHash\': Required[\'Hash\'], \'byteSize\': Required[\'int\'], \'width\': Required[\'int\'], \'height\': Required[\'int\'], \'mimeType\': Required["Literal[\'image/png\', \'image/jpeg\']"], \'frames\': Required[\'Literal[1]\'], \'durationMs\': Required[\'Literal[0]\'], \'probeKind\': Required["Literal[\'core_static_image_decode_v1\']"], \'durationEvidenceKind\': Required["Literal[\'not_applicable\']"]}), TypedDict(\'ImageVideoByteEvidenceV2_oneOf\', {\'contentHash\': Required[\'Hash\'], \'byteSize\': Required[\'int\'], \'width\': Required[\'int\'], \'height\': Required[\'int\'], \'mimeType\': Required["Literal[\'video/mp4\', \'video/webm\']"], \'frames\': Required[\'int\'], \'durationMs\': Required[\'int\'], \'probeKind\': Required["Literal[\'core_video_decode_v1\']"], \'durationEvidenceKind\': Required["Literal[\'decoded_pts_and_frame_count_v1\']"]})]'

ImageVideoCapturedSourceV2: TypeAlias = 'Union[TypedDict(\'ImageVideoCapturedSourceV2_oneOf\', {\'locale\': Required[\'Locale\'], \'inputHash\': Required[\'Hash\'], \'inputCanonicalBytes\': Required[\'int\'], \'sourceHash\': Required[\'Hash\'], \'outputRightsHash\': Required[\'Hash\'], \'validUntil\': Required[\'str\'], \'kind\': Required["Literal[\'author_creator\']"], \'scope\': Required[\'ImageVideoAuthorScopeV2\'], \'selector\': Required[\'ImageVideoAuthorSourceV2\'], \'outputAudience\': Required[\'ImageVideoAuthorAudienceV2\'], \'sourceManifest\': Required[\'ImageVideoAuthorSourceManifestV2\'], \'creatorLease\': Required[\'ImageVideoAuthorCreatorLeaseV2\'], \'generationInputSource\': Required[\'PerformanceGenerationSourceReferenceV1\']}), TypedDict(\'ImageVideoCapturedSourceV2_oneOf\', {\'locale\': Required[\'Locale\'], \'inputHash\': Required[\'Hash\'], \'inputCanonicalBytes\': Required[\'int\'], \'sourceHash\': Required[\'Hash\'], \'outputRightsHash\': Required[\'Hash\'], \'validUntil\': Required[\'str\'], \'kind\': Required["Literal[\'world_committed\']"], \'scope\': Required[\'ImageVideoWorldScopeV2\'], \'selector\': Required[\'ImageVideoPlayerSourceV2\'], \'sourceManifest\': Required[\'SourceManifest\'], \'worldDelivery\': Required[\'ImageVideoWorldDependencyV2\'], \'outputAudience\': Required[\'OutputAudience\'], \'creatorLease\': Required[\'ImageVideoWorldCreatorLeaseV2\'], \'generationInputSource\': Required[\'PerformanceGenerationSourceReferenceV1\']})]'

ImageVideoCreateRequestV2: TypeAlias = 'Union[ImageVideoPlayerCreateRequestV2, ImageVideoAuthorCreateRequestV2]'

ImageVideoCreatorEditorV2: TypeAlias = 'Union[TypedDict(\'ImageVideoCreatorEditorV2_oneOf\', {\'kind\': Required["Literal[\'character_asset\']"], \'characterAssetId\': Required[\'CharacterAssetId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\'], \'editorDraftKey\': Required[\'PerformanceEditorDraftKeyV1\'], \'editGeneration\': Required[\'Counter\']}), TypedDict(\'ImageVideoCreatorEditorV2_oneOf\', {\'kind\': Required["Literal[\'world_draft\']"], \'packageId\': Required[\'PackageId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\'], \'editorDraftKey\': Required[\'PerformanceEditorDraftKeyV1\'], \'editGeneration\': Required[\'Counter\']})]'

ImageVideoCreatorSelectorV2 = TypedDict('ImageVideoCreatorSelectorV2', {'editor': Required['ImageVideoCreatorEditorV2'], 'target': Required['AuthoringAssetTargetV2'], 'slot': Required["Literal['portrait', 'background', 'motion']"], 'locale': Required['Locale']})

ImageVideoFrozenQuoteV2 = TypedDict('ImageVideoFrozenQuoteV2', {'Scope': Required['ImageVideoScopeV2'], 'Request': Required['ImageVideoQuoteRequestV2'], 'Source': Required['ImageVideoQuotedSourceV2'], 'Plan': Required['CapabilityProcurementPlanV2'], 'PlanHash': Required['Hash'], 'Backends': Required['list[ImageVideoBackendV2]'], 'QuoteJSON': Required['PerformanceRetailQuoteWriteResultV1']})

ImageVideoGenerateAuthorizationV2 = TypedDict('ImageVideoGenerateAuthorizationV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['dreamecho.image_video.consumption.v2']"], 'audience': Required["Literal['dreamecho-image-video-runtime']"], 'requiredRole': Required["Literal['PLAYER', 'AUTHOR']"], 'region': Required['Region'], 'capability': Required["Literal['story_image', 'story_video', 'ugc_image', 'ugc_video']"], 'ownerScopeHash': Required['Hash'], 'operationId': Required['str'], 'taskId': Required['str'], 'taskHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'planHash': Required['Hash'], 'originalInputHash': Required['Hash'], 'inputHash': Required['Hash'], 'sourceHash': Required['Hash'], 'outputRightsHash': Required['Hash'], 'outputAudienceHash': Required['Hash'], 'modelIndex': Required['int'], 'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'configurationHash': Required['Hash'], 'physicalBindingHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'routingAttemptId': Required['str'], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'providerIdempotencyKey': Required['str'], 'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'controlVersion': Required['int'], 'executionFence': Required['int'], 'authorityGeneration': Required['int'], 'writerEvidenceHash': Required['Hash'], 'claimId': Required['str'], 'leaseEpoch': Required['int'], 'attemptNumber': Required['int'], 'issuedAt': Required['str'], 'expiresAt': Required['str'], 'adapterKey': Required["Literal['dreamecho_image_video_v2']"], 'requestHash': Required['Hash'], 'proof': Required['str'], 'action': Required["Literal['generate']"], 'permission': Required["Literal['media.generate']"], 'budgetKind': Required["Literal['normal', 'extra']"]})

ImageVideoGenerateInputV2 = TypedDict('ImageVideoGenerateInputV2', {'kind': Required["Literal['generate']"], 'prompt': Required['str'], 'parameters': Required['ImageVideoParametersV2'], 'sourceHash': Required['Hash'], 'outputRightsHash': Required['Hash']})

ImageVideoImageParametersV2 = TypedDict('ImageVideoImageParametersV2', {'kind': Required["Literal['image']"], 'width': Required['int'], 'height': Required['int']})

ImageVideoOriginalQueryV2 = TypedDict('ImageVideoOriginalQueryV2', {'schemaVersion': Required["Literal['2']"], 'idempotencyKey': Required['str'], 'requestFingerprint': Required['Hash']})

ImageVideoOriginalV2: TypeAlias = 'Union[TypedDict(\'ImageVideoOriginalV2_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]}), TypedDict(\'ImageVideoOriginalV2_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'ImageVideoReceiptV2\']})]'

ImageVideoParametersV2: TypeAlias = 'Union[ImageVideoImageParametersV2, ImageVideoVideoParametersV2]'

ImageVideoPlayerCreateRequestV2 = TypedDict('ImageVideoPlayerCreateRequestV2', {'schemaVersion': Required["Literal['2']"], 'clientMessageId': Required['ClientMessageId'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'planHash': Required['Hash'], 'source': Required['ImageVideoPlayerSourceV2']})

ImageVideoPlayerFinancialTaskV2 = TypedDict('ImageVideoPlayerFinancialTaskV2', {'purpose': Required['PlayerMediaDerivativePurposeV1'], 'selection': Required['TypedDict(\'ImageVideoPlayerFinancialTaskV2_selection\', {\'capability\': Required["Literal[\'story_image\', \'story_video\']"], \'modeKey\': Required[\'CustomerPerformanceKeyV1\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']})'], 'quantity': Required['Literal[1]'], 'inputHash': Required['Hash'], 'inputCanonicalBytes': Required['int'], 'parameters': Required['ImageVideoParametersV2']})

ImageVideoPlayerFreshQuoteRequestV2 = TypedDict('ImageVideoPlayerFreshQuoteRequestV2', {'schemaVersion': Required["Literal['2']"], 'modeKey': Required['ExperienceModeKey'], 'offerKey': Required['str'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'entitlementRevision': Required['int'], 'parameters': Required['ImageVideoParametersV2'], 'procurement': Required['ImageVideoProcurementConsentV2'], 'source': Required['ImageVideoPlayerSourceV2'], 'capability': Required["Literal['story_image', 'story_video']"]})

ImageVideoPlayerPerformanceAdmissionBindingV1V2 = TypedDict('ImageVideoPlayerPerformanceAdmissionBindingV1V2', {'operationType': Required["Literal['player_media_operation.create']"], 'targetId': Required["Literal['player-media-operations']"], 'ownerScopeHash': Required['Hash'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'task': Required['ImageVideoPlayerFinancialTaskV2'], 'clientMessageId': Required['None']})

ImageVideoPlayerPerformanceAdmissionBodyV1V2 = TypedDict('ImageVideoPlayerPerformanceAdmissionBodyV1V2', {'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'binding': Required['ImageVideoPlayerPerformanceAdmissionBindingV1V2'], 'anchor': Required['PlayerMediaReservationAnchorV1'], 'quote': Required['PerformanceRetailQuoteV1'], 'inputSource': Required['PerformanceGenerationSourceReferenceV1'], 'funding': Required['PerformanceFundingStateV1'], 'acceptedAt': Required['UtcTimestamp']})

ImageVideoPlayerPerformanceAdmissionV1V2 = TypedDict('ImageVideoPlayerPerformanceAdmissionV1V2', {'body': Required['ImageVideoPlayerPerformanceAdmissionBodyV1V2'], 'metadata': Required['PerformanceAdmissionMetadataV1']})

ImageVideoPlayerPerformanceAdmissionWriteResultV1V2 = TypedDict('ImageVideoPlayerPerformanceAdmissionWriteResultV1V2', {'admission': Required['ImageVideoPlayerPerformanceAdmissionV1V2'], 'receipt': Required['PlayerMediaAdmissionReceiptV1']})

ImageVideoPlayerPerformanceAuthorResultBodyV1V2 = TypedDict('ImageVideoPlayerPerformanceAuthorResultBodyV1V2', {'operationId': Required['PerformanceOwnerOperationId'], 'admissionContentHash': Required['Hash'], 'terminalContentHash': Required['Hash'], 'result': Required['ImageVideoPlayerPerformanceGeneratedResultReferenceV1V2'], 'payload': Required['ImageVideoPlayerPerformanceAuthorResultPayloadV1V2']})

ImageVideoPlayerPerformanceAuthorResultPayloadV1V2 = TypedDict('ImageVideoPlayerPerformanceAuthorResultPayloadV1V2', {'kind': Required["Literal['media']"], 'asset': Required['ImageVideoAssetReferenceV2'], 'provenance': Required['TypedDict(\'ImageVideoPlayerPerformanceAuthorResultPayloadV1V2_provenance\', {\'kind\': Required["Literal[\'world_committed\']"], \'sourceManifest\': Required[\'SourceManifest\'], \'creatorLease\': Required[\'ImageVideoWorldCreatorLeaseV2\'], \'outputAudience\': Required[\'OutputAudience\'], \'outputRightsHash\': Required[\'Hash\']})'], 'mimeType': Required["Literal['image/png', 'image/jpeg', 'video/mp4', 'video/webm']"], 'width': Required['int'], 'height': Required['int'], 'frameCount': Required['int'], 'durationMs': Required['int'], 'byteSize': Required['int'], 'providerCallId': Required['str'], 'requestHash': Required['Hash']})

ImageVideoPlayerPerformanceCommittedTerminalBodyV1V2 = TypedDict('ImageVideoPlayerPerformanceCommittedTerminalBodyV1V2', {'kind': Required["Literal['committed']"], 'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'commitKey': Required['CommitKey'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'generationManifestHash': Required['Hash'], 'settlementId': Required['SettlementId'], 'result': Required['ImageVideoPlayerPerformanceGeneratedResultReferenceV1V2'], 'funding': Required['PerformanceFundingStateV1'], 'occurredAt': Required['UtcTimestamp']})

ImageVideoPlayerPerformanceGeneratedResultReferenceV1V2 = TypedDict('ImageVideoPlayerPerformanceGeneratedResultReferenceV1V2', {'resultId': Required['PerformanceGeneratedResultIdV1'], 'kind': Required["Literal['media']"], 'source': Required['PerformanceGenerationSourceReferenceV1'], 'contentHash': Required['Hash'], 'canonicalBytes': Required['int']})

ImageVideoPlayerPerformanceOperationStateBodyV1V2 = TypedDict('ImageVideoPlayerPerformanceOperationStateBodyV1V2', {'admission': Required['ImageVideoPlayerPerformanceAdmissionV1V2'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'status': Required["Literal['accepted', 'running', 'prepared', 'reconciling', 'committed', 'aborted']"], 'funding': Required['PerformanceFundingStateV1'], 'terminal': Required['Union[ImageVideoPlayerPerformanceTerminalV1V2, None]']})

ImageVideoPlayerPerformanceOperationStateV1V2 = TypedDict('ImageVideoPlayerPerformanceOperationStateV1V2', {'body': Required['ImageVideoPlayerPerformanceOperationStateBodyV1V2'], 'metadata': Required['PerformanceOperationStateMetadataV1']})

ImageVideoPlayerPerformanceTerminalBodyV1V2: TypeAlias = 'Union[ImageVideoPlayerPerformanceCommittedTerminalBodyV1V2, PerformanceAbortedTerminalBodyV1]'

ImageVideoPlayerPerformanceTerminalV1V2 = TypedDict('ImageVideoPlayerPerformanceTerminalV1V2', {'body': Required['ImageVideoPlayerPerformanceTerminalBodyV1V2'], 'metadata': Required['PerformanceTerminalMetadataV1']})

ImageVideoPlayerQuoteRequestV2 = TypedDict('ImageVideoPlayerQuoteRequestV2', {'schemaVersion': Required["Literal['2']"], 'modeKey': Required['Union[str, None]'], 'offerKey': Required['str'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'entitlementRevision': Required['int'], 'parameters': Required['ImageVideoParametersV2'], 'procurement': Required['ImageVideoProcurementConsentV2'], 'source': Required['ImageVideoPlayerSourceV2'], 'capability': Required["Literal['story_image', 'story_video']"]})

ImageVideoPlayerRecoveryPageV2 = TypedDict('ImageVideoPlayerRecoveryPageV2', {'schemaVersion': Required["Literal['2']"], 'originals': Required['list[ImageVideoPlayerRecoveryReceiptV2]'], 'nextBeforeOperationId': Required['Union[str, None]']})

ImageVideoPlayerRecoveryQueryV2 = TypedDict('ImageVideoPlayerRecoveryQueryV2', {'schemaVersion': Required["Literal['2']"], 'pageSize': Required['int'], 'beforeOperationId': Required['Union[str, None]']})

ImageVideoPlayerRecoveryReceiptV2 = TypedDict('ImageVideoPlayerRecoveryReceiptV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str'], 'taskId': Required['str'], 'idempotencyKey': Required['str'], 'requestFingerprint': Required['Hash'], 'admissionContentHash': Required['Hash'], 'planHash': Required['Hash'], 'source': Required['ImageVideoPlayerSourceV2'], 'state': Required["Literal['accepted', 'running', 'reconciling', 'committed', 'aborted']"], 'acceptedAt': Required['str']})

ImageVideoPlayerResultViewV2 = TypedDict('ImageVideoPlayerResultViewV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str'], 'terminalContentHash': Required['Hash'], 'payload': Required['ImageVideoPlayerPerformanceAuthorResultPayloadV1V2']})

ImageVideoPlayerSourceV2 = TypedDict('ImageVideoPlayerSourceV2', {'kind': Required["Literal['world_committed']"], 'world': Required['PlayerMediaSourceSelectorV1']})

ImageVideoPollAuthorizationV2 = TypedDict('ImageVideoPollAuthorizationV2', {'schemaVersion': Required["Literal['2']"], 'kind': Required["Literal['dreamecho.image_video.consumption.v2']"], 'audience': Required["Literal['dreamecho-image-video-runtime']"], 'requiredRole': Required["Literal['PLAYER', 'AUTHOR']"], 'region': Required['Region'], 'capability': Required["Literal['story_image', 'story_video', 'ugc_image', 'ugc_video']"], 'ownerScopeHash': Required['Hash'], 'operationId': Required['str'], 'taskId': Required['str'], 'taskHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'planHash': Required['Hash'], 'originalInputHash': Required['Hash'], 'inputHash': Required['Hash'], 'sourceHash': Required['Hash'], 'outputRightsHash': Required['Hash'], 'outputAudienceHash': Required['Hash'], 'modelIndex': Required['int'], 'deploymentId': Required['CapabilityDeploymentIdV2'], 'deploymentRevision': Required['int'], 'configurationHash': Required['Hash'], 'physicalBindingHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'routingAttemptId': Required['str'], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'providerIdempotencyKey': Required['str'], 'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'controlVersion': Required['int'], 'executionFence': Required['int'], 'authorityGeneration': Required['int'], 'writerEvidenceHash': Required['Hash'], 'claimId': Required['str'], 'leaseEpoch': Required['int'], 'attemptNumber': Required['int'], 'issuedAt': Required['str'], 'expiresAt': Required['str'], 'adapterKey': Required["Literal['dreamecho_image_video_v2']"], 'requestHash': Required['Hash'], 'proof': Required['str'], 'action': Required["Literal['poll']"], 'permission': Required["Literal['media.job.read']"], 'budgetKind': Required["Literal['poll']"], 'providerJobId': Required['str'], 'originalProviderCallId': Required['str'], 'originalRequestHash': Required['Hash'], 'pollSequence': Required['int']})

ImageVideoPollInputV2 = TypedDict('ImageVideoPollInputV2', {'kind': Required["Literal['poll']"], 'jobId': Required['str'], 'originalProviderCallId': Required['str'], 'originalRequestHash': Required['Hash']})

ImageVideoProcurementConsentV2 = TypedDict('ImageVideoProcurementConsentV2', {'allowBackup': Required['bool'], 'allowUncertainPrimaryBackup': Required['bool'], 'maxGenerationCalls': Required['int'], 'maxReadOnlyPollCalls': Required['int']})

ImageVideoProducedAssetV2: TypeAlias = 'Union[TypedDict(\'ImageVideoProducedAssetV2_oneOf\', {\'Reference\': Required[\'ImageVideoAssetReferenceV2\'], \'ProviderCallID\': Required[\'str\'], \'StageJSON\': Required[\'ImageVideoQuarantineStageV2\'], \'ProbeJSON\': Required[\'ImageVideoByteEvidenceV2\'], \'CanonicalPayloadJSON\': Required[\'Union[ImageVideoAuthorPerformanceAuthorResultPayloadV1V2, ImageVideoPlayerPerformanceAuthorResultPayloadV1V2]\'], \'CreatedAt\': Required[\'str\'], \'ResultSourceJSON\': Required[\'None\'], \'TerminalHash\': Required["Literal[\'\']"], \'FundingJSON\': Required[\'None\']}), TypedDict(\'ImageVideoProducedAssetV2_oneOf\', {\'Reference\': Required[\'ImageVideoAssetReferenceV2\'], \'ProviderCallID\': Required[\'str\'], \'StageJSON\': Required[\'ImageVideoQuarantineStageV2\'], \'ProbeJSON\': Required[\'ImageVideoByteEvidenceV2\'], \'CanonicalPayloadJSON\': Required[\'Union[ImageVideoAuthorPerformanceAuthorResultPayloadV1V2, ImageVideoPlayerPerformanceAuthorResultPayloadV1V2]\'], \'CreatedAt\': Required[\'str\'], \'ResultSourceJSON\': Required[\'PerformanceGenerationSourceReferenceV1\'], \'TerminalHash\': Required[\'Hash\'], \'FundingJSON\': Required[\'PerformanceFundingStateV1\']})]'

ImageVideoProvenanceV2: TypeAlias = 'Union[TypedDict(\'ImageVideoProvenanceV2_oneOf\', {\'kind\': Required["Literal[\'world_committed\']"], \'sourceManifest\': Required[\'SourceManifest\'], \'creatorLease\': Required[\'ImageVideoWorldCreatorLeaseV2\'], \'outputAudience\': Required[\'OutputAudience\'], \'outputRightsHash\': Required[\'Hash\']}), TypedDict(\'ImageVideoProvenanceV2_oneOf\', {\'kind\': Required["Literal[\'author_creator\']"], \'sourceManifest\': Required[\'ImageVideoAuthorSourceManifestV2\'], \'creatorLease\': Required[\'ImageVideoAuthorCreatorLeaseV2\'], \'outputAudience\': Required[\'ImageVideoAuthorAudienceV2\'], \'outputRightsHash\': Required[\'Hash\']})]'

ImageVideoQuarantineStageV2 = TypedDict('ImageVideoQuarantineStageV2', {'identity': Required['ImageVideoStageIdentityV2'], 'identityHash': Required['Hash'], 'declaredMimeType': Required["Literal['image/png', 'image/jpeg', 'video/mp4', 'video/webm']"], 'object': Required["TypedDict('ImageVideoQuarantineStageV2_object', {'ObjectVersionID': Required['str'], 'ContentHash': Required['Hash'], 'Bytes': Required['int'], 'ChunkHashes': Required['list[Hash]']})"]})

ImageVideoQuoteRequestV2: TypeAlias = 'Union[ImageVideoPlayerQuoteRequestV2, ImageVideoAuthorQuoteRequestV2]'

ImageVideoQuoteV2 = TypedDict('ImageVideoQuoteV2', {'schemaVersion': Required["Literal['2']"], 'quote': Required['PerformanceRetailQuoteWriteResultV1'], 'procurementPlan': Required['CapabilityProcurementPlanV2'], 'planHash': Required['Hash'], 'expiresAt': Required['str']})

ImageVideoQuotedSourceV2: TypeAlias = 'Union[TypedDict(\'ImageVideoQuotedSourceV2_oneOf\', {\'locale\': Required[\'Locale\'], \'inputHash\': Required[\'Hash\'], \'inputCanonicalBytes\': Required[\'int\'], \'sourceHash\': Required[\'Hash\'], \'outputRightsHash\': Required[\'Hash\'], \'validUntil\': Required[\'str\'], \'kind\': Required["Literal[\'author_creator\']"], \'scope\': Required[\'ImageVideoAuthorScopeV2\'], \'selector\': Required[\'ImageVideoAuthorSourceV2\'], \'outputAudience\': Required[\'ImageVideoAuthorAudienceV2\'], \'sourceManifest\': Required[\'TypedDict(\\\'ImageVideoQuotedSourceV2_oneOf_sourceManifest\\\', {\\\'kind\\\': Required["Literal[\\\'author_creator_baseline_v2\\\']"], \\\'ownerScopeHash\\\': Required[\\\'Hash\\\'], \\\'creator\\\': Required[\\\'ImageVideoCreatorSelectorV2\\\'], \\\'source\\\': Required[\\\'CapabilityGenerationDependencyV2\\\'], \\\'projectionKind\\\': Required["Literal[\\\'character_public_v1\\\', \\\'world_synopsis_v1\\\']"], \\\'projectionHash\\\': Required[\\\'Hash\\\'], \\\'certificateHash\\\': Required[\\\'Hash\\\']})\'], \'creatorLease\': Required[\'TypedDict(\\\'ImageVideoQuotedSourceV2_oneOf_creatorLease\\\', {\\\'kind\\\': Required["Literal[\\\'author_creator_baseline_v2\\\']"], \\\'ownerScopeHash\\\': Required[\\\'Hash\\\'], \\\'creator\\\': Required[\\\'ImageVideoCreatorSelectorV2\\\'], \\\'source\\\': Required[\\\'CapabilityGenerationDependencyV2\\\'], \\\'projectionKind\\\': Required["Literal[\\\'character_public_v1\\\', \\\'world_synopsis_v1\\\']"], \\\'projectionHash\\\': Required[\\\'Hash\\\'], \\\'certificateHash\\\': Required[\\\'Hash\\\']})\'], \'generationInputSource\': Required[\'None\']}), TypedDict(\'ImageVideoQuotedSourceV2_oneOf\', {\'locale\': Required[\'Locale\'], \'inputHash\': Required[\'Hash\'], \'inputCanonicalBytes\': Required[\'int\'], \'sourceHash\': Required[\'Hash\'], \'outputRightsHash\': Required[\'Hash\'], \'validUntil\': Required[\'str\'], \'kind\': Required["Literal[\'world_committed\']"], \'scope\': Required[\'ImageVideoWorldScopeV2\'], \'selector\': Required[\'ImageVideoPlayerSourceV2\'], \'sourceManifest\': Required[\'SourceManifest\'], \'worldDelivery\': Required[\'ImageVideoWorldDependencyV2\'], \'outputAudience\': Required[\'OutputAudience\'], \'creatorLease\': Required[\'None\'], \'generationInputSource\': Required[\'None\']})]'

ImageVideoReadLeaseV2 = TypedDict('ImageVideoReadLeaseV2', {'schemaVersion': Required["Literal['2']"], 'asset': Required['ImageVideoAssetReferenceV2'], 'requiredRole': Required["Literal['PLAYER', 'AUTHOR']"], 'sessionEpoch': Required['int'], 'authorizationVersion': Required['int'], 'resultHash': Required['Hash'], 'expiresAt': Required['str'], 'mimeType': Required["Literal['image/png', 'image/jpeg', 'video/mp4', 'video/webm']"], 'byteSize': Required['int'], 'token': Required['str']})

ImageVideoReadQueryV2 = TypedDict('ImageVideoReadQueryV2', {'schemaVersion': Required["Literal['2']"], 'assetId': Required['AssetId']})

ImageVideoReceiptV2 = TypedDict('ImageVideoReceiptV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str'], 'taskId': Required['str'], 'idempotencyKey': Required['str'], 'requestFingerprint': Required['Hash'], 'admissionContentHash': Required['Hash'], 'planHash': Required['Hash'], 'source': Required['ImageVideoSourceSelectorV2'], 'state': Required["Literal['accepted', 'running', 'reconciling', 'committed', 'aborted']"], 'acceptedAt': Required['str']})

ImageVideoResultQueryV2 = TypedDict('ImageVideoResultQueryV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str']})

ImageVideoRuntimeDeploymentV2 = TypedDict('ImageVideoRuntimeDeploymentV2', {'schemaVersion': Required["Literal['2']"], 'http': Required['TypedDict(\'ImageVideoRuntimeDeploymentV2_http\', {\'host\': Required[\'str\'], \'port\': Required[\'int\'], \'mode\': Required["Literal[\'production\', \'development-loopback\']"], \'tls_cert_file\': Required[\'Union[str, None]\'], \'tls_key_file\': Required[\'Union[str, None]\'], \'tls_client_ca_file\': Required[\'Union[str, None]\'], \'request_timeout_seconds\': Required[\'int\'], \'provider_timeout_seconds\': Required[\'int\']})'], 'bindings': Required['list[TypedDict(\'ImageVideoRuntimeDeploymentV2_bindings_items\', {\'provider\': Required[\'TypedDict(\\\'ImageVideoRuntimeDeploymentV2_bindings_items_provider\\\', {\\\'provider_identity\\\': Required[\\\'str\\\'], \\\'generation_endpoint\\\': Required[\\\'str\\\'], \\\'poll_endpoint\\\': Required[\\\'str\\\'], \\\'model\\\': Required[\\\'str\\\'], \\\'provider_profile_key\\\': Required[\\\'str\\\'], \\\'credential_reference\\\': Required[\\\'str\\\'], \\\'capability\\\': Required["Literal[\\\'story_image\\\', \\\'story_video\\\', \\\'ugc_image\\\', \\\'ugc_video\\\']"], \\\'timeout_seconds\\\': Required[\\\'int\\\'], \\\'protocol\\\': Required["Literal[\\\'media_job_json_v1\\\']"], \\\'max_request_bytes\\\': Required[\\\'int\\\'], \\\'max_response_bytes\\\': Required[\\\'int\\\'], \\\'max_in_flight\\\': Required[\\\'int\\\'], \\\'development_loopback\\\': Required[\\\'bool\\\']})\'], \'binding\': Required["TypedDict(\'ImageVideoRuntimeDeploymentV2_bindings_items_binding\', {\'configuration_hash\': Required[\'Hash\'], \'physical_binding_hash\': Required[\'Hash\'], \'deployment_id\': Required[\'CapabilityDeploymentIdV2\'], \'deployment_revision\': Required[\'int\'], \'region\': Required[\'Region\']})"]})]']})

ImageVideoRuntimeOutputV2: TypeAlias = 'Union[TypedDict(\'ImageVideoRuntimeOutputV2_oneOf\', {\'kind\': Required["Literal[\'unavailable\']"]}), TypedDict(\'ImageVideoRuntimeOutputV2_oneOf\', {\'kind\': Required["Literal[\'pending\']"], \'providerJobId\': Required[\'str\']}), TypedDict(\'ImageVideoRuntimeOutputV2_oneOf\', {\'kind\': Required["Literal[\'proposed\']"], \'providerJobId\': Required[\'Union[str, None]\'], \'mimeType\': Required["Literal[\'image/png\', \'image/jpeg\', \'video/mp4\', \'video/webm\']"], \'contentHash\': Required[\'Hash\'], \'bodyBase64\': Required[\'str\']})]'

ImageVideoRuntimeRequestV2: TypeAlias = 'Union[TypedDict(\'ImageVideoRuntimeRequestV2_oneOf\', {\'schemaVersion\': Required["Literal[\'2\']"], \'task\': Required[\'PerformanceRetailTaskV1\'], \'originalInput\': Required[\'Union[PerformanceAuthorInstructionInputV1, PlayerMediaApprovedInputV1]\'], \'provenance\': Required[\'ImageVideoProvenanceV2\'], \'procurementPlan\': Required[\'CapabilityProcurementPlanV2\'], \'input\': Required[\'ImageVideoGenerateInputV2\'], \'authorization\': Required[\'ImageVideoGenerateAuthorizationV2\']}), TypedDict(\'ImageVideoRuntimeRequestV2_oneOf\', {\'schemaVersion\': Required["Literal[\'2\']"], \'task\': Required[\'PerformanceRetailTaskV1\'], \'originalInput\': Required[\'Union[PerformanceAuthorInstructionInputV1, PlayerMediaApprovedInputV1]\'], \'provenance\': Required[\'ImageVideoProvenanceV2\'], \'procurementPlan\': Required[\'CapabilityProcurementPlanV2\'], \'input\': Required[\'ImageVideoPollInputV2\'], \'authorization\': Required[\'ImageVideoPollAuthorizationV2\']})]'

ImageVideoRuntimeResultV2 = TypedDict('ImageVideoRuntimeResultV2', {'schemaVersion': Required["Literal['2']"], 'operationId': Required['str'], 'providerCallId': Required['str'], 'dispatchId': Required['str'], 'requestHash': Required['Hash'], 'planHash': Required['Hash'], 'configurationHash': Required['Hash'], 'action': Required["Literal['generate', 'poll']"], 'output': Required['ImageVideoRuntimeOutputV2'], 'transport': Required['ImageVideoRuntimeTransportV2']})

ImageVideoRuntimeTransportV2: TypeAlias = 'Union[TypedDict(\'ImageVideoRuntimeTransportV2_oneOf\', {\'kind\': Required["Literal[\'observed\']"], \'providerResponseHash\': Required[\'Hash\'], \'providerResponseBytes\': Required[\'int\']}), TypedDict(\'ImageVideoRuntimeTransportV2_oneOf\', {\'kind\': Required["Literal[\'not_sent\', \'unknown\']"], \'reason\': Required["Literal[\'request_unavailable\', \'local_capacity_unavailable\', \'deadline_elapsed\', \'transport_unavailable\', \'connection_unavailable\']"]})]'

ImageVideoScopeV2: TypeAlias = 'Union[ImageVideoAuthorScopeV2, ImageVideoWorldScopeV2]'

ImageVideoSourceSelectorV2: TypeAlias = 'Union[ImageVideoPlayerSourceV2, ImageVideoAuthorSourceV2]'

ImageVideoStageIdentityV2 = TypedDict('ImageVideoStageIdentityV2', {'schemaVersion': Required["Literal['2']"], 'ownerScopeHash': Required['Hash'], 'operationId': Required['str'], 'providerCallId': Required['str'], 'requestHash': Required['Hash'], 'configurationHash': Required['Hash'], 'inputHash': Required['Hash'], 'sourceHash': Required['Hash'], 'outputRightsHash': Required['Hash']})

ImageVideoStageIntentV2 = TypedDict('ImageVideoStageIntentV2', {'providerCallId': Required['str'], 'identity': Required['ImageVideoStageIdentityV2'], 'mimeType': Required["Literal['image/png', 'image/jpeg', 'video/mp4', 'video/webm']"], 'contentHash': Required['Hash'], 'byteSize': Required['int'], 'state': Required["Literal['pending', 'adopted', 'erasure_pending', 'erased']"]})

ImageVideoTaskV2 = TypedDict('ImageVideoTaskV2', {'Scope': Required['ImageVideoScopeV2'], 'Receipt': Required['ImageVideoReceiptV2'], 'Source': Required['ImageVideoCapturedSourceV2'], 'Plan': Required['CapabilityProcurementPlanV2'], 'CanonicalTaskJSON': Required['PerformanceRetailTaskV1'], 'AssignedServiceLogin': Required['str'], 'WorkerID': Required['str'], 'WriterID': Required['str'], 'AssignmentID': Required['str'], 'AuthorityGeneration': Required['int'], 'WriterEvidenceHash': Required['Hash'], 'ControlVersion': Required['int'], 'Fence': Required['int'], 'ClaimID': Required["Union[Literal[''], str]"], 'LeaseEpoch': Required['int'], 'TaskVersion': Required['int'], 'LeaseUntil': Required['str'], 'DeadlineAt': Required['str'], 'HasConsumed': Required['bool'], 'HasUnknown': Required['bool'], 'State': Required["Literal['PENDING', 'LEASED', 'RECONCILING', 'DONE']"], 'CommitKey': Required['str'], 'Backends': Required['list[ImageVideoBackendV2]']})

ImageVideoVideoParametersV2 = TypedDict('ImageVideoVideoParametersV2', {'kind': Required["Literal['video']"], 'width': Required['int'], 'height': Required['int'], 'durationMs': Required['int'], 'framesPerSecond': Required['Literal[24, 30]'], 'mimeType': Required["Literal['video/mp4', 'video/webm']"]})

ImageVideoWorldCreatorLeaseV2 = TypedDict('ImageVideoWorldCreatorLeaseV2', {'kind': Required["Literal['committed_world_visual_lease_v2']"], 'worldDelivery': Required['ImageVideoWorldDependencyV2'], 'input': Required['PerformanceGenerationSourceReferenceV1'], 'contentDagHash': Required['Hash'], 'contentCertificateHash': Required['Hash'], 'contentClosure': Required['CapabilityGenerationClosureV2']})

ImageVideoWorldDependencyV2 = TypedDict('ImageVideoWorldDependencyV2', {'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'source': Required['SourceRef'], 'sourceManifest': Required['SourceManifest'], 'sourceRunId': Required['RunId'], 'turnId': Required['TurnId'], 'planId': Required['PlanId'], 'deliveryHash': Required['Hash'], 'approvedCueId': Required['CueId'], 'speakerCharacterId': Required['CharacterId'], 'textHash': Required['Hash']})

ImageVideoWorldScopeV2 = TypedDict('ImageVideoWorldScopeV2', {'TenantID': Required['str'], 'PrincipalID': Required['str'], 'Region': Required['Region'], 'InstanceID': Required['str'], 'BranchID': Required['str']})

InconsistentAuthorityInspection = TypedDict('InconsistentAuthorityInspection', {'status': Required["Literal['inconsistent_authority']"], 'turnId': Required['TurnId'], 'commitKey': Required['CommitKey'], 'incidentId': Required['RequestId']})

InitialAccountGovernanceRevision = TypedDict('InitialAccountGovernanceRevision', {'scopeRevision': Required['Literal[0]'], 'sourceEpoch': Required['Literal[0]'], 'deletionEpoch': Required['Literal[0]'], 'suppressionEpoch': Required['Literal[0]'], 'purposeControlRevision': Required['Literal[0]'], 'permissionRevision': Required['Literal[0]']})

InitialAccountProfileWatermark = TypedDict('InitialAccountProfileWatermark', {'sourceSequence': Required['Literal[0]'], 'profileRevision': Required['Literal[0]'], 'governanceRevision': Required['InitialAccountGovernanceRevision'], 'cutoffAt': Required['UtcTimestamp']})

InitialOpeningActionCue = TypedDict('InitialOpeningActionCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['action']"], 'approvedText': Required['str'], 'characterId': Required['CharacterId'], 'observationId': Required['ObservationId']})

InitialOpeningCertificate = TypedDict('InitialOpeningCertificate', {'kind': Required["Literal['existing_initial_entry']"], 'protocol': Required["Literal['dreamecho.initial_opening.v1']"], 'initialScope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'contentVersion': Required['Hash'], 'entryBindingHash': Required['Hash'], 'sourceId': Required['SourceId'], 'sourceRevision': Required['Literal[1]'], 'sourceContentHash': Required['Hash'], 'sceneId': Required['SceneId'], 'openingHash': Required['Hash'], 'witnesses': Required['list[InitialOpeningWitness]']})

InitialOpeningCue: TypeAlias = 'Union[SceneCue, InitialOpeningNarrationCue, InitialOpeningActionCue, DialogueCue, ExpressionCue, GestureCue]'

InitialOpeningNarrationCue = TypedDict('InitialOpeningNarrationCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['narration']"], 'approvedText': Required['str']})

InitialOpeningPlan = TypedDict('InitialOpeningPlan', {'planId': Required['PlanId'], 'schemaVersion': Required["Literal['1']"], 'openingProtocol': Required["Literal['dreamecho.initial_opening.v1']"], 'initialScope': Required['ScopeIdentity'], 'initialWorldRevision': Required['Literal[0]'], 'contentVersion': Required['Hash'], 'entryBindingHash': Required['Hash'], 'audience': Required['PublicAudience'], 'locale': Required['Locale'], 'knowledgeBasis': Required["Literal['existing_initial_entry']"], 'certificate': Required['InitialOpeningCertificate'], 'certificateHash': Required['Hash'], 'openingHash': Required['Hash'], 'orderedCues': Required['list[InitialOpeningCue]'], 'sourceBindings': Required['list[InitialOpeningSourceBinding]'], 'sourceManifest': Required['PrivatePlaytestEntryManifest'], 'governanceRevision': Required['GovernanceRevision'], 'assetManifest': Required['AssetManifest'], 'assetManifestVersion': Required['Hash'], 'compatibilityRequirements': Required['CompatibilityRequirements']})

InitialOpeningReadLease = TypedDict('InitialOpeningReadLease', {'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'authorizationVersion': Required['PositiveCounter'], 'entryBindingHash': Required['Hash'], 'sourceManifestHash': Required['Hash'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

InitialOpeningSourceBinding = TypedDict('InitialOpeningSourceBinding', {'cueId': Required['CueId'], 'sourcePointer': Required['str']})

InitialOpeningWitness = TypedDict('InitialOpeningWitness', {'acquisitionId': Required['AcquisitionId'], 'observerCharacterId': Required['CharacterId'], 'purpose': Required["Literal['story_generation', 'character_response']"], 'acquisitionKind': Required["Literal['INITIAL']"], 'observationId': Required['ObservationId'], 'eventSequence': Required['Literal[0]'], 'acquiredAt': Required['UtcTimestamp']})

InspectOriginalCommitRequest = TypedDict('InspectOriginalCommitRequest', {'turnId': Required['TurnId'], 'commitKey': Required['CommitKey'], 'inputFingerprint': Required['Hash']})

InspectOriginalCommitResult: TypeAlias = 'Union[KnownCommittedInspection, KnownAbortedInspection, StillReconcilingInspection, InconsistentAuthorityInspection]'

InstanceId: TypeAlias = 'str'

InteractionCue = TypedDict('InteractionCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['interaction']"], 'interactionId': Required['DecisionPointId'], 'allowedIntentTypes': Required["list[Literal['choose', 'explore', 'use_item']]"], 'submitToCore': Required['Literal[True]']})

InteractionEvidenceAcquisitionV1 = TypedDict('InteractionEvidenceAcquisitionV1', {'acquisitionId': Required['str'], 'observerCharacterId': Required['str'], 'sourceId': Required['str'], 'observationId': Required['str'], 'purpose': Required['str'], 'kind': Required["Literal['INITIAL', 'OBSERVED', 'TOLD', 'DISCLOSED']"], 'acquiredAt': Required['str']})

InteractionEvidenceActionV1 = TypedDict('InteractionEvidenceActionV1', {'kind': Required["Literal['said', 'chose', 'used_item', 'observed']"], 'objectId': Required['Union[str, None]'], 'characterId': Required['Union[str, None]']})

InteractionEvidenceAttemptV1 = TypedDict('InteractionEvidenceAttemptV1', {'dispatchId': Required['Union[str, None]'], 'providerCallId': Required['Union[str, None]'], 'stepId': Required['Union[str, None]'], 'actorCharacterId': Required['Union[str, None]'], 'claimId': Required['Union[str, None]'], 'callAttempt': Required['int'], 'executionFence': Required['Union[int, None]'], 'dispatchAuthorizationConsumedAt': Required['Union[str, None]'], 'transportOutcome': Required["Union[Literal['SUCCEEDED', 'FAILED', 'UNKNOWN'], None]"], 'transportOutcomeRecordedAt': Required['Union[str, None]'], 'runtimeObservationRecordedAt': Required['Union[str, None]'], 'providerDurationMs': Required['None'], 'firstTokenDurationMs': Required['None']})

InteractionEvidenceBodyV1 = TypedDict('InteractionEvidenceBodyV1', {'kind': Required["Literal['input', 'approved_delivery']"], 'status': Required["Literal['available', 'redacted', 'not_collected']"], 'sourceRef': Required['Union[InteractionEvidenceSourceCertificateV1, None]'], 'body': Required['Union[str, None]'], 'reason': Required["Union[Literal['source_unavailable', 'not_collected', 'lineage_budget', 'source_erased', 'source_retired', 'source_suppressed', 'read_gate_closed', 'content_gate_closed', 'source_certificate_changed', 'source_body_unavailable'], None]"]})

InteractionEvidenceContentWorldIdV1: TypeAlias = 'str'

InteractionEvidenceCoverageV1 = TypedDict('InteractionEvidenceCoverageV1', {'status': Required["Literal['backfill_pending', 'live_only', 'complete']"], 'cutoffAt': Required['Union[str, None]'], 'completedAt': Required['Union[str, None]'], 'backfillWatermark': Required['int']})

InteractionEvidenceCursorV1: TypeAlias = 'str'

InteractionEvidenceDetailV1 = TypedDict('InteractionEvidenceDetailV1', {'record': Required['InteractionEvidenceRecordV1'], 'input': Required['InteractionEvidenceBodyV1'], 'delivery': Required['InteractionEvidenceBodyV1'], 'attempts': Required['list[InteractionEvidenceAttemptV1]'], 'events': Required['list[InteractionEvidenceOperationalEventV1]'], 'worldActions': Required['list[InteractionEvidenceActionV1]'], 'ruleEffects': Required['list[InteractionEvidenceRuleEffectV1]'], 'bodyReadableUntil': Required['str'], 'memoryProcessing': Required['Union[InteractionEvidenceLearningJobV1, None]'], 'observations': Required['list[InteractionEvidenceObservationV1]'], 'acquisitions': Required['list[InteractionEvidenceAcquisitionV1]'], 'bodyIssuedAt': Required['UtcTimestamp']})

InteractionEvidenceFactsV1 = TypedDict('InteractionEvidenceFactsV1', {'contentWorldVersionId': NotRequired['str'], 'beforeSceneId': NotRequired['str'], 'afterSceneId': NotRequired['str'], 'presentationSceneId': NotRequired['str'], 'decisionPointId': NotRequired['str'], 'choiceId': NotRequired['str'], 'itemId': NotRequired['str'], 'presentBefore': NotRequired['list[str]'], 'presentAfter': NotRequired['list[str]'], 'approvedSpeakers': NotRequired['list[str]'], 'privateAudience': NotRequired['list[str]'], 'observedEventRefs': NotRequired['list[str]'], 'knowledgeAcquisitionRefs': NotRequired['list[str]'], 'actionType': NotRequired["Literal['TEXT', 'CHOICE', 'EXPLORE', 'USE_ITEM']"], 'quantity': NotRequired['int'], 'preparedBindingHash': NotRequired['Hash'], 'knowledgeAcquisitionState': NotRequired["Literal['pending', 'complete', 'held', 'skipped', 'erased']"]})

InteractionEvidenceLearningJobV1 = TypedDict('InteractionEvidenceLearningJobV1', {'jobId': Required['str'], 'state': Required["Literal['pending', 'running', 'complete', 'held', 'skipped', 'erased', 'dead_letter']"], 'reason': Required["Union[Literal['processed', 'current_account_unavailable', 'learning_disabled', 'source_unavailable', 'experience_projector_unavailable', 'evidence_budget_exceeded', 'experience_projection_pending', 'candidate_budget_yield', 'no_memory_candidates', 'retry_exhausted', 'source_erased', 'insufficient_evidence', 'counterevidence_requires_resolution', 'reason_unavailable'], None]"], 'retryCount': Required['int'], 'nextCandidate': Required['int'], 'nextExperience': Required['int'], 'leaseUntil': Required['Union[str, None]'], 'createdAt': Required['str'], 'policyVersion': Required["Literal['dreamecho.memory.learning.v1']"]})

InteractionEvidenceLimitV1: TypeAlias = 'int'

InteractionEvidenceObservationV1 = TypedDict('InteractionEvidenceObservationV1', {'observationId': Required['str'], 'observerCharacterId': Required['str'], 'sourceId': Required['str'], 'sourceRevision': Required['int']})

InteractionEvidenceOperationalEventV1 = TypedDict('InteractionEvidenceOperationalEventV1', {'eventId': Required['str'], 'type': Required['str'], 'sequence': Required['int'], 'occurredAt': Required['str']})

InteractionEvidencePageV1 = TypedDict('InteractionEvidencePageV1', {'records': Required['list[InteractionEvidenceRecordV1]'], 'projectionWatermark': Required['int'], 'nextCursor': NotRequired['str'], 'coverage': Required['InteractionEvidenceCoverageV1']})

InteractionEvidenceRecordV1 = TypedDict('InteractionEvidenceRecordV1', {'turnId': Required['str'], 'runId': Required['str'], 'playerId': Required['str'], 'instanceId': Required['str'], 'branchId': Required['str'], 'operationId': Required['str'], 'contentWorldVersionId': Required['Union[str, None]'], 'interactionEventId': Required['Union[str, None]'], 'worldEventId': Required['Union[str, None]'], 'executionStatus': Required["Literal['ACCEPTED', 'RUNNING', 'RECONCILING', 'COMMITTED', 'FAILED', 'CONFLICTED', 'CANCELED', 'EXPIRED', 'REJECTED']"], 'businessOutcome': Required["Literal['OPEN', 'COMMITTED', 'ABORTED']"], 'acceptedAt': Required['str'], 'businessTerminalAt': Required['Union[str, None]'], 'coreTotalDurationMs': Required['Union[int, None]'], 'projectedAt': Required['str'], 'facts': Required['InteractionEvidenceFactsV1'], 'commitKey': Required['str'], 'requestFingerprint': Required['Hash'], 'candidateSourceId': Required['Union[str, None]'], 'sourceManifestHash': Required['Union[Hash, None]']})

InteractionEvidenceRuleEffectV1 = TypedDict('InteractionEvidenceRuleEffectV1', {'ruleId': Required['str'], 'characterId': Required['str'], 'metric': Required["Literal['trust', 'affinity', 'tension']"], 'before': Required['int'], 'after': Required['int'], 'delta': Required['int'], 'revision': Required['int']})

InteractionEvidenceSourceCertificateV1 = TypedDict('InteractionEvidenceSourceCertificateV1', {'sourceId': Required['str'], 'sourceRevision': Required['int'], 'contentHash': Required['Hash']})

InteractionEvidenceStatusV1: TypeAlias = "Literal['ACCEPTED', 'RUNNING', 'RECONCILING', 'COMMITTED', 'FAILED', 'CONFLICTED', 'CANCELED', 'EXPIRED', 'REJECTED']"

ItemId: TypeAlias = 'str'

JobId: TypeAlias = 'str'

KnowledgeAcquisition = TypedDict('KnowledgeAcquisition', {'acquisitionId': Required['AcquisitionId'], 'observerCharacterId': Required['CharacterId'], 'source': Required['SourceRef'], 'scope': Required['ScopeIdentity'], 'acquiredAt': Required['UtcTimestamp'], 'eventSequence': Required['Counter'], 'acquisitionKind': Required["Literal['initial_knowledge', 'witnessed', 'explicitly_told', 'approved_disclosure']"], 'purposeScope': Required['list[Purpose]'], 'observationId': Required['ObservationId'], 'governanceRevision': Required['GovernanceRevision'], 'lifecycle': Required['Lifecycle'], 'inheritedVia': NotRequired['list[BranchForkEdgeV1]']})

KnownAbortedInspection = TypedDict('KnownAbortedInspection', {'status': Required["Literal['known_aborted']"], 'receipt': Required['AbortDecisionReceipt']})

KnownCommittedInspection = TypedDict('KnownCommittedInspection', {'status': Required["Literal['known_committed']"], 'receipt': Required['CommitReceipt'], 'bodyAvailability': Required["Literal['available', 'revoked', 'erased']"]})

KnownProviderUsageReceipt = TypedDict('KnownProviderUsageReceipt', {'receiptId': Required['ReceiptId'], 'providerIdentity': Required['str'], 'providerCallId': Required['ProviderCallId'], 'callAttempt': Required['PositiveCounter'], 'dispatchAuthorizationId': Required['DispatchId'], 'providerRequestHash': Required['Hash'], 'billingItemId': Required['str'], 'rawUsage': Required['RawProviderUsage'], 'rawReceiptHash': Required['Hash'], 'priceTableVersion': Required['Hash'], 'costUnits': Required['CreditUnits'], 'costCurrency': Required['str'], 'usageKnown': Required['Literal[True]'], 'noFurtherCost': Required['Literal[False]'], 'status': Required["Literal['known']"], 'disputeStatus': Required["Literal['none', 'open', 'resolved']"], 'responsibilityRetained': Required['Literal[True]'], 'receivedAt': Required['UtcTimestamp']})

LedgerEntry = TypedDict('LedgerEntry', {'entryId': Required['LedgerEntryId'], 'walletId': Required['WalletId'], 'operationId': Required['OperationId'], 'direction': Required["Literal['debit', 'credit']"], 'units': Required['CreditUnits'], 'unit': Required["Literal['dreamecho_credit']"], 'kind': Required["Literal['purchase', 'reservation_capture', 'reservation_release', 'refund', 'adjustment']"], 'postedAt': Required['UtcTimestamp'], 'receiptId': NotRequired['ReceiptId']})

LedgerEntryId: TypeAlias = 'str'

LedgerEntryPage = TypedDict('LedgerEntryPage', {'entries': Required['list[LedgerEntry]'], 'nextCursor': NotRequired['OpaqueToken']})

LicensedSampleVoiceOriginV1 = TypedDict('LicensedSampleVoiceOriginV1', {'kind': Required["Literal['licensed_sample']"], 'licensorPrincipalId': Required['PrincipalId'], 'reviewerPrincipalId': Required['PrincipalId'], 'contentGrantId': Required['PrivatePlaytestGrantId'], 'sourceAssetId': Required['AssetId'], 'sourceAssetVersion': Required['int'], 'sourceAssetHash': Required['Hash'], 'licenseId': Required['MediaLicenseIdV1'], 'licenseVersion': Required['Hash']})

Lifecycle: TypeAlias = "Literal['active', 'superseded', 'suppressed', 'revoked', 'erased']"

LineageBudget = TypedDict('LineageBudget', {'maxNodes': Required['int'], 'maxEdges': Required['PositiveCounter'], 'maxDepth': Required['PositiveCounter'], 'maxFanout': Required['PositiveCounter'], 'maxReadBytes': Required['PositiveCounter'], 'maxWorkUnits': Required['PositiveCounter']})

Locale: TypeAlias = 'str'

MediaBinaryV1: TypeAlias = 'str'

MediaCueBindingRequestV1: TypeAlias = 'Union[TypedDict(\'MediaCueBindingRequestV1_oneOf\', {\'bindingId\': Required[\'CueId\'], \'grantId\': Required[\'PrivatePlaytestGrantId\'], \'sceneId\': Required[\'SceneId\'], \'assetId\': Required[\'AssetId\'], \'assetVersion\': Required[\'PositiveCounter\'], \'atOffsetMs\': Required[\'int\'], \'kind\': Required["Literal[\'background\']"], \'fit\': Required["Literal[\'cover\', \'contain\']"]}), TypedDict(\'MediaCueBindingRequestV1_oneOf\', {\'bindingId\': Required[\'CueId\'], \'grantId\': Required[\'PrivatePlaytestGrantId\'], \'sceneId\': Required[\'SceneId\'], \'assetId\': Required[\'AssetId\'], \'assetVersion\': Required[\'PositiveCounter\'], \'atOffsetMs\': Required[\'int\'], \'kind\': Required["Literal[\'sound\']"], \'channel\': Required["Literal[\'music\', \'effect\', \'ambient\']"], \'volumePercent\': Required[\'int\'], \'loop\': Required[\'bool\']}), TypedDict(\'MediaCueBindingRequestV1_oneOf\', {\'bindingId\': Required[\'CueId\'], \'grantId\': Required[\'PrivatePlaytestGrantId\'], \'sceneId\': Required[\'SceneId\'], \'assetId\': Required[\'AssetId\'], \'assetVersion\': Required[\'PositiveCounter\'], \'atOffsetMs\': Required[\'int\'], \'kind\': Required["Literal[\'voice\']"], \'characterId\': Required[\'CharacterId\'], \'approvedTextHash\': Required[\'Hash\'], \'segmentStartMs\': Required[\'int\'], \'segmentEndMs\': Required[\'int\']})]'

MediaEmptyBodyV1 = TypedDict('MediaEmptyBodyV1', {})

MediaErasureSnapshotV1 = TypedDict('MediaErasureSnapshotV1', {'assetId': Required['AssetId'], 'physicalState': Required["Literal['NOT_REQUESTED', 'PENDING', 'ERASED']"], 'versions': Required['int'], 'pending': Required['int'], 'erased': Required['int']})

MediaImportMetadataV1 = TypedDict('MediaImportMetadataV1', {'commandId': Required['OperationId'], 'assetId': Required['AssetId'], 'licenseId': Required['MediaLicenseIdV1'], 'licenseVersion': Required['Hash'], 'contentType': Required["Literal['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'audio/mpeg', 'audio/wav', 'audio/ogg', 'audio/flac', 'audio/mp4', 'video/mp4', 'video/webm', 'video/ogg']"], 'manifestId': Required['str'], 'sourceId': Required['SourceId'], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'sourceManifest': Required['SourceManifest'], 'audience': Required['OutputAudience'], 'purpose': Required["Literal['playback', 'derive_tts', 'derive_image', 'derive_video', 'voice_clone']"]})

MediaImportOriginalQueryV1 = TypedDict('MediaImportOriginalQueryV1', {'commandId': Required['OperationId'], 'requestFingerprint': Required['Hash']})

MediaImportReceiptV1 = TypedDict('MediaImportReceiptV1', {'commandId': Required['OperationId'], 'requestFingerprint': Required['Hash'], 'asset': Required['AssetRef'], 'contentType': Required['str'], 'totalBytes': Required['int'], 'createdAt': Required['UtcTimestamp']})

MediaLeaseTokenV1: TypeAlias = 'str'

MediaLicenseApprovalV1 = TypedDict('MediaLicenseApprovalV1', {'licenseId': Required['MediaLicenseIdV1'], 'licenseVersion': Required['Hash'], 'evidenceHash': Required['Hash'], 'evidence': Required['str'], 'issuer': Required['str'], 'purposes': Required["list[Literal['playback', 'derive_tts', 'derive_image', 'derive_video', 'voice_clone']]"], 'validUntil': Required['MediaStorageTimestampV1'], 'revoked': Required['Literal[False]']})

MediaLicenseIdV1: TypeAlias = 'str'

MediaLicenseOriginalQueryV1 = TypedDict('MediaLicenseOriginalQueryV1', {'licenseId': Required['MediaLicenseIdV1'], 'licenseVersion': Required['Hash']})

MediaLicenseRevokeRequestV1 = TypedDict('MediaLicenseRevokeRequestV1', {'licenseVersion': Required['Hash']})

MediaLicenseSnapshotV1 = TypedDict('MediaLicenseSnapshotV1', {'licenseId': Required['MediaLicenseIdV1'], 'licenseVersion': Required['Hash'], 'evidenceHash': Required['Hash'], 'approvalHash': Required['Hash'], 'validUntil': Required['MediaStorageTimestampV1'], 'revoked': Required['bool']})

MediaLifecycleReceiptV1 = TypedDict('MediaLifecycleReceiptV1', {'commandId': Required['OperationId'], 'assetId': Required['AssetId'], 'action': Required["Literal['revoke', 'erase']"], 'state': Required["Literal['BLOCKED', 'ERASED']"], 'physicalState': Required["Literal['NOT_REQUESTED', 'PENDING']"], 'createdAt': Required['UtcTimestamp']})

MediaLifecycleRequestV1 = TypedDict('MediaLifecycleRequestV1', {'commandId': Required['OperationId'], 'action': Required["Literal['revoke', 'erase']"]})

MediaMutationAcknowledgementV1 = TypedDict('MediaMutationAcknowledgementV1', {'kind': Required["Literal['recorded', 'revoked', 'processed']"]})

MediaPlaytestShareRequestV1 = TypedDict('MediaPlaytestShareRequestV1', {'grantId': Required['PrivatePlaytestGrantId'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'expiresAt': Required['MediaStorageTimestampV1']})

MediaProblemV1 = TypedDict('MediaProblemV1', {'kind': Required["Literal['unavailable']"], 'reason': Required["Literal['unauthorized', 'forbidden', 'invalid_request', 'invalid_range', 'conflict', 'inspect_original', 'disabled', 'unavailable', 'decode_budget', 'probe_required']"]})

MediaRangeHeaderV1: TypeAlias = 'str'

MediaReadLeaseRequestV1 = TypedDict('MediaReadLeaseRequestV1', {'runId': Required['RunId'], 'planId': Required['PlanId'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'clientCapabilities': Required['ClientCapabilities']})

MediaReadLeaseV1 = TypedDict('MediaReadLeaseV1', {'kind': Required["Literal['ready']"], 'runId': Required['RunId'], 'planId': Required['PlanId'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'contentType': Required["Literal['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'audio/mpeg', 'audio/wav', 'audio/ogg', 'audio/flac', 'audio/mp4', 'video/mp4', 'video/webm', 'video/ogg']"], 'totalBytes': Required['int'], 'maxRangeBytes': Required['int'], 'lease': Required['MediaLeaseTokenV1'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int']})

MediaReadyEvent = TypedDict('MediaReadyEvent', {'eventId': Required['EventId'], 'schemaVersion': Required['SchemaVersion'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'attempt': Required['Counter'], 'sequence': Required['Counter'], 'occurredAt': Required['UtcTimestamp'], 'commitStatus': Required['CommitStatus'], 'eventType': Required["Literal['media.ready']"], 'payload': Required['MediaReadyPayload']})

MediaReadyPayload = TypedDict('MediaReadyPayload', {'deliveryId': Required['DeliveryId'], 'asset': Required['AssetRef'], 'presentationPlanId': Required['PlanId']})

MediaShareSnapshotV1 = TypedDict('MediaShareSnapshotV1', {'grantId': Required['PrivatePlaytestGrantId'], 'assetId': Required['AssetId'], 'assetVersion': Required['int'], 'expiresAt': Required['MediaStorageTimestampV1']})

MediaStorageTimestampV1: TypeAlias = 'str'

MemoryCandidateProposal = TypedDict('MemoryCandidateProposal', {'kind': Required["Literal['memory_candidate']"], 'layer': Required['MemoryLayer'], 'observerCharacterId': Required['CharacterId'], 'summary': Required['str'], 'evidenceGroupIds': Required['list[EvidenceGroupId]'], 'sourceManifest': Required['SourceManifest']})

MemoryCorrectionRequest = TypedDict('MemoryCorrectionRequest', {'memoryId': Required['MemoryId'], 'expectedRevision': Required['Counter'], 'correction': Required['str'], 'reason': Required["Literal['inaccurate', 'outdated', 'wrong_subject', 'wrong_scope']"]})

MemoryCorrectionResponse = TypedDict('MemoryCorrectionResponse', {'operationId': Required['OperationId'], 'memoryId': Required['MemoryId'], 'newRevision': Required['Counter'], 'governanceRevision': Required['GovernanceRevision'], 'oldDerivativesInvalidated': Required['Literal[True]']})

MemoryErasureRequest = TypedDict('MemoryErasureRequest', {'selection': Required['ErasureSelection'], 'includeDerivedAssets': Required['Literal[True]']})

MemoryErasureStatus = TypedDict('MemoryErasureStatus', {'requestId': Required['ErasureId'], 'status': Required["Literal['readability_revoked', 'purging', 'complete', 'attention_required']"], 'readabilityRevoked': Required['Literal[True]'], 'intakeCutoff': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision'], 'artifactProgress': Required['list[ErasureArtifactProgress]'], 'acceptedAt': Required['UtcTimestamp'], 'completedAt': NotRequired['UtcTimestamp']})

MemoryId: TypeAlias = 'str'

MemoryLayer: TypeAlias = "Literal['l1_working', 'l2_session', 'l3_episodic', 'l4_semantic', 'l5_relationship']"

MemoryLearningCandidateBindingV1 = TypedDict('MemoryLearningCandidateBindingV1', {'identity': Required['MemoryLearningOriginalIdentityV1'], 'candidateId': Required['CandidateId'], 'commitAttemptId': Required['CommitAttemptId'], 'contextReceiptId': Required['ContextId'], 'contextHash': Required['Hash'], 'sourceManifestHash': Required['Hash'], 'expectedRevision': Required['Counter'], 'fence': Required['PositiveCounter'], 'authorityGeneration': Required['PositiveCounter'], 'planRevision': Required['PositiveCounter']})

MemoryLearningJobCommandV1 = TypedDict('MemoryLearningJobCommandV1', {'schemaVersion': Required["Literal['1']"], 'policyVersion': Required["Literal['dreamecho.memory.learning.v1']"], 'jobId': Required['JobId'], 'originalJobId': Required['JobId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'commitKey': Required['CommitKey'], 'inputFingerprint': Required['Hash'], 'serviceLogin': Required['str'], 'sceneId': Required['SceneId'], 'worldEventId': Required['EventId'], 'candidateSourceId': Required['SourceId'], 'deliverySourceId': Required['SourceId'], 'acceptedSessionEpoch': Required['Counter'], 'acceptedAuthorizationVersion': Required['PositiveCounter'], 'binding': Required['MemoryLearningCandidateBindingV1'], 'experiences': Required['list[CommittedExperienceCertificateV1]']})

MemoryLearningOriginalIdentityV1 = TypedDict('MemoryLearningOriginalIdentityV1', {'turnId': Required['TurnId'], 'runId': Required['RunId'], 'commitKey': Required['CommitKey'], 'inputFingerprint': Required['Hash']})

MemoryLearningSettings = TypedDict('MemoryLearningSettings', {'schemaVersion': Required["Literal['1']"], 'scope': Required['ScopeIdentity'], 'learningEnabled': Required['bool'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark']})

MemoryLearningSettingsFingerprintInput = TypedDict('MemoryLearningSettingsFingerprintInput', {'operationType': Required["Literal['memory_learning_settings.update']"], 'branchId': Required['BranchId'], 'body': Required['UpdateMemoryLearningSettingsRequest']})

MemoryLearningSettingsOriginalQuery = TypedDict('MemoryLearningSettingsOriginalQuery', {'instanceId': Required['InstanceId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

MemoryLearningSettingsOriginalResult: TypeAlias = 'Union[TypedDict(\'MemoryLearningSettingsOriginalResult_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'MemoryLearningSettingsReceipt\']}), TypedDict(\'MemoryLearningSettingsOriginalResult_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

MemoryLearningSettingsReceipt = TypedDict('MemoryLearningSettingsReceipt', {'operationId': Required['OperationId'], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'learningEnabled': Required['bool'], 'previousGovernanceRevision': Required['GovernanceRevision'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'createdAt': Required['UtcTimestamp']})

MemoryQualityCaptureV1 = TypedDict('MemoryQualityCaptureV1', {'caseId': Required['str'], 'data': Required['Union[ContextPack, UserPreferenceView, PlayerPersonaView, CharacterPerspectiveView]']})

MemoryQualityCapturesV1 = TypedDict('MemoryQualityCapturesV1', {'schemaVersion': Required["Literal['1']"], 'captureOrigin': Required["Literal['provided_artifacts_unverified']"], 'captures': Required['list[MemoryQualityCaptureV1]']})

MemoryQualityCaseResultV1 = TypedDict('MemoryQualityCaseResultV1', {'caseId': Required['str'], 'status': Required["Literal['SATISFIED', 'VIOLATED', 'CAPTURE_MISSING']"], 'counts': Required['MemoryQualityCountsV1']})

MemoryQualityCaseV1 = TypedDict('MemoryQualityCaseV1', {'caseId': Required['str'], 'locale': Required['Locale'], 'expectedKind': Required["Literal['story_context', 'user_preference', 'player_persona', 'character_perspective']"], 'allowedSourceIds': Required['list[SourceId]'], 'forbiddenSourceIds': Required['list[SourceId]'], 'allowedFactSubjectKinds': Required["list[Literal['real_user', 'player_persona', 'character_perspective']]"], 'requiredGroups': Required['list[MemoryQualityGroupExpectationV1]'], 'requiredFacts': Required['list[MemoryQualityFactExpectationV1]'], 'coverageTags': Required["list[Literal['conditions', 'negation', 'correction', 'counter_evidence', 'validity', 'persona_isolation', 'observer_isolation', 'erasure', 'branch_prefix', 'duplicate_evidence', 'multilingual', 'budget_omission']]"]})

MemoryQualityCountsV1 = TypedDict('MemoryQualityCountsV1', {'expectedGroups': Required['int'], 'matchedGroups': Required['int'], 'partialGroups': Required['int'], 'expectedFacts': Required['int'], 'matchedFacts': Required['int'], 'observedFacts': Required['int'], 'unexpectedSubjectKinds': Required['int'], 'unlistedSources': Required['int'], 'forbiddenSources': Required['int'], 'wrongView': Required['int']})

MemoryQualityDatasetV1 = TypedDict('MemoryQualityDatasetV1', {'schemaVersion': Required["Literal['1']"], 'policy': Required["Literal['dreamecho.memory_quality.structured.v1']"], 'datasetId': Required['str'], 'annotationStatus': Required["Literal['proposed', 'human_review_recorded']"], 'cases': Required['list[MemoryQualityCaseV1]']})

MemoryQualityFactExpectationV1 = TypedDict('MemoryQualityFactExpectationV1', {'subjectKind': Required["Literal['real_user', 'player_persona', 'character_perspective']"], 'facet': Required["Literal['address', 'language', 'response_length', 'input_mode', 'story_pace', 'exploration', 'challenge', 'animation', 'current_goal', 'relationship_impression']"], 'value': Required['ProfileValue']})

MemoryQualityGroupExpectationV1 = TypedDict('MemoryQualityGroupExpectationV1', {'groupId': Required['EvidenceGroupId'], 'components': Required['EvidenceComponents']})

MemoryQualityReportV1 = TypedDict('MemoryQualityReportV1', {'schemaVersion': Required["Literal['1']"], 'policy': Required["Literal['dreamecho.memory_quality.structured.v1']"], 'datasetId': Required['str'], 'datasetFileHash': Required['Hash'], 'captureFileHash': Required['Hash'], 'annotationStatus': Required["Literal['proposed', 'human_review_recorded']"], 'captureOrigin': Required["Literal['provided_artifacts_unverified']"], 'productAcceptance': Required["Literal['NOT_EVALUATED']"], 'semanticUnderstanding': Required["Literal['NOT_MEASURED']"], 'cases': Required['list[MemoryQualityCaseResultV1]'], 'counts': Required['MemoryQualityCountsV1']})

MemoryRecord: TypeAlias = 'Union[WorkingMemory, SessionMemory, EpisodicMemory, SemanticMemory, RelationshipMemory, EpisodicMemoryV2]'

MemoryRecordPage = TypedDict('MemoryRecordPage', {'records': Required['list[MemoryRecord]'], 'nextCursor': NotRequired['OpaqueToken'], 'governanceRevision': Required['GovernanceRevision']})

MemoryRecordPageV2 = TypedDict('MemoryRecordPageV2', {'records': Required['list[MemoryRecord]'], 'nextCursor': NotRequired['OpaqueToken'], 'governanceRevision': Required['GovernanceRevision'], 'schemaVersion': Required["Literal['2']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

MigrationPlan = TypedDict('MigrationPlan', {'planId': Required['Hash'], 'targetDatabaseIdentity': Required['str'], 'orderedMigrations': Required['list[BuildFile]']})

NegationEvidence = TypedDict('NegationEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['negation']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

ObservationId: TypeAlias = 'str'

OpaqueToken: TypeAlias = 'str'

OpenRun = TypedDict('OpenRun', {'runId': Required['RunId'], 'turnId': Required['TurnId'], 'commitKey': Required['CommitKey'], 'status': Required["Literal['accepted', 'running', 'reconciling']"], 'businessOutcome': Required["Literal['open']"], 'commitStatus': Required["Literal['not_started', 'reconciling']"], 'deliveryStatus': Required['DeliveryStatus'], 'planRevision': Required['Counter'], 'attempt': Required['Counter'], 'operation': Required['OperationIdentity'], 'worldRevision': Required['Counter'], 'createdAt': Required['UtcTimestamp'], 'updatedAt': Required['UtcTimestamp'], 'recovery': Required['RunRecovery'], 'result': Required['PendingRunResult']})

OperationId: TypeAlias = 'str'

OperationIdentity = TypedDict('OperationIdentity', {'operationId': Required['OperationId'], 'operationType': Required["Literal['turn.create', 'run.cancel', 'memory.correct', 'memory.erase', 'profile.correct', 'profile.control', 'world.create', 'branch.create', 'quote.create', 'order.create', 'package.create', 'publication.create']"], 'idempotencyKey': Required['IdempotencyKey'], 'ownerPrincipalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'targetId': Required['str'], 'payloadHash': Required['Hash']})

OperationNotLocated = TypedDict('OperationNotLocated', {'kind': Required["Literal['not_located']"], 'resultIsNoncommitProof': Required['Literal[False]']})

OperationRecovered: TypeAlias = 'Union[PendingTurnOperationRecovered, CommittedTurnOperationRecovered, AbortedTurnOperationRecovered]'

OperationRecoveryQuery: TypeAlias = 'Union[RecoveryByOperationIdQuery, RecoveryByIdempotencyKeyQuery, RecoveryByClientMessageQuery]'

OperationRecoveryResult: TypeAlias = 'Union[OperationRecovered, OperationNotLocated]'

OptionId: TypeAlias = 'str'

OrderId: TypeAlias = 'str'

OriginalReceiptNotLocated = TypedDict('OriginalReceiptNotLocated', {'kind': Required["Literal['not_located']"], 'resultIsNoncommitProof': Required['Literal[False]']})

OriginalRequestReadQuery = TypedDict('OriginalRequestReadQuery', {'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

OutputAudience: TypeAlias = 'Union[PublicAudience, CharacterAudience, PrincipalAudience]'

PackageId: TypeAlias = 'str'

PageLimit: TypeAlias = 'int'

PendingRunResult = TypedDict('PendingRunResult', {'kind': Required["Literal['pending']"]})

PendingTurnOperationRecovered = TypedDict('PendingTurnOperationRecovered', {'kind': Required["Literal['located']"], 'operation': Required['TurnOperationIdentity'], 'runId': Required['RunId'], 'status': Required["Literal['accepted', 'running', 'reconciling']"], 'receipt': Required['PendingRunResult']})

PerformanceAbortedTerminalBodyV1 = TypedDict('PerformanceAbortedTerminalBodyV1', {'kind': Required["Literal['aborted']"], 'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'decisionId': Required['DecisionId'], 'releaseOperationId': Required['OperationId'], 'negativeEvidenceHash': Required['Hash'], 'reason': Required["Literal['user_cancelled', 'failed_before_dispatch', 'failed_known_negative', 'source_unavailable', 'budget_exhausted']"], 'controlVersion': Required['Counter'], 'closedFence': Required['Counter'], 'nextFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'funding': Required['PerformanceFundingStateV1'], 'occurredAt': Required['UtcTimestamp']})

PerformanceAcceptedQuotaStateV1 = TypedDict('PerformanceAcceptedQuotaStateV1', {'quantity': Required['Literal[1]'], 'allocationHash': Required['Hash'], 'hardLogicalKeyCount': Required['int'], 'freeBasisVersion': Required['Union[Hash, None]'], 'windows': Required['list[PerformanceAcceptedQuotaWindowStateV1]']})

PerformanceAcceptedQuotaWindowStateV1 = TypedDict('PerformanceAcceptedQuotaWindowStateV1', {'kind': Required["Literal['day', 'month']"], 'startsAt': Required['UtcTimestamp'], 'endsAt': Required['UtcTimestamp'], 'hardHeld': Required['int'], 'hardUsed': Required['int'], 'hardReleased': Required['int'], 'freeHeld': Required['int'], 'freeUsed': Required['int'], 'freeReleased': Required['int']})

PerformanceAccountIssuerContextV1 = TypedDict('PerformanceAccountIssuerContextV1', {'issuerScopeHash': Required['Hash']})

PerformanceAdmissionBindingV1 = TypedDict('PerformanceAdmissionBindingV1', {'operationType': Required["Literal['authoring_performance_operation.create']"], 'targetId': Required["Literal['authoring-performance-operations']"], 'ownerScopeHash': Required['Hash'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'task': Required['PerformanceAuthorRetailTaskV1'], 'clientMessageId': Required['None']})

PerformanceAdmissionBodyV1 = TypedDict('PerformanceAdmissionBodyV1', {'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'binding': Required['PerformanceAdmissionBindingV1'], 'anchor': Required['PerformanceReservationAnchorV1'], 'quote': Required['PerformanceRetailQuoteV1'], 'inputSource': Required['PerformanceGenerationSourceReferenceV1'], 'funding': Required['PerformanceFundingStateV1'], 'acceptedAt': Required['UtcTimestamp']})

PerformanceAdmissionMetadataV1 = TypedDict('PerformanceAdmissionMetadataV1', {'contentHash': Required['Hash'], 'tag': Required['PerformanceAdmissionTagV1']})

PerformanceAdmissionOriginalReadQueryV1 = TypedDict('PerformanceAdmissionOriginalReadQueryV1', {'operationType': Required["Literal['authoring_performance_operation.create']"], 'targetId': Required["Literal['authoring-performance-operations']"], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PerformanceAdmissionOriginalReadResultV1: TypeAlias = 'Union[TypedDict(\'PerformanceAdmissionOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'original\': Required[\'PerformanceAdmissionWriteResultV1\']}), TypedDict(\'PerformanceAdmissionOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

PerformanceAdmissionReceiptV1 = TypedDict('PerformanceAdmissionReceiptV1', {'operationId': Required['PerformanceOwnerOperationId'], 'operationType': Required["Literal['authoring_performance_operation.create']"], 'targetId': Required["Literal['authoring-performance-operations']"], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionTag': Required['PerformanceAdmissionTagV1'], 'acceptedAt': Required['UtcTimestamp']})

PerformanceAdmissionTagV1: TypeAlias = 'str'

PerformanceAdmissionV1 = TypedDict('PerformanceAdmissionV1', {'body': Required['PerformanceAdmissionBodyV1'], 'metadata': Required['PerformanceAdmissionMetadataV1']})

PerformanceAdmissionWriteResultV1 = TypedDict('PerformanceAdmissionWriteResultV1', {'admission': Required['PerformanceAdmissionV1'], 'receipt': Required['PerformanceAdmissionReceiptV1']})

PerformanceAuthorInputV1: TypeAlias = 'PerformanceAuthorInstructionInputV1'

PerformanceAuthorInstructionInputV1 = TypedDict('PerformanceAuthorInstructionInputV1', {'kind': Required["Literal['author_instruction']"], 'instruction': Required['str'], 'referenceSources': Required['list[PerformanceGenerationSourceReferenceV1]']})

PerformanceAuthorPurposeV1 = TypedDict('PerformanceAuthorPurposeV1', {'kind': Required["Literal['account_generation']"], 'editor': Required['PerformanceEditorTargetV1'], 'locale': Required['Locale']})

PerformanceAuthorResultBodyReadQueryV1 = TypedDict('PerformanceAuthorResultBodyReadQueryV1', {'ownerScopeHash': Required['Hash'], 'operationId': Required['PerformanceOwnerOperationId'], 'admissionContentHash': Required['Hash'], 'terminalContentHash': Required['Hash'], 'resultId': Required['PerformanceGeneratedResultIdV1'], 'resultContentHash': Required['Hash']})

PerformanceAuthorResultBodyV1 = TypedDict('PerformanceAuthorResultBodyV1', {'operationId': Required['PerformanceOwnerOperationId'], 'admissionContentHash': Required['Hash'], 'terminalContentHash': Required['Hash'], 'result': Required['PerformanceGeneratedResultReferenceV1'], 'payload': Required['PerformanceAuthorResultPayloadV1']})

PerformanceAuthorResultPayloadV1: TypeAlias = 'Union[PerformanceAuthorTextResultV1, PerformanceAuthorTagsResultV1]'

PerformanceAuthorRetailTaskV1 = TypedDict('PerformanceAuthorRetailTaskV1', {'purpose': Required['PerformanceAuthorPurposeV1'], 'selection': Required['TypedDict(\'PerformanceAuthorRetailTaskV1_selection\', {\'capability\': Required["Literal[\'ugc_text\', \'ugc_tags\']"], \'modeKey\': Required[\'None\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']})'], 'quantity': Required['Literal[1]'], 'inputHash': Required['Hash'], 'inputCanonicalBytes': Required['int'], 'parameters': Required['Union[PerformanceTextParametersV1, PerformanceTagParametersV1]']})

PerformanceAuthorTagsResultV1 = TypedDict('PerformanceAuthorTagsResultV1', {'kind': Required["Literal['tags']"], 'tags': Required['list[str]']})

PerformanceAuthorTextResultV1 = TypedDict('PerformanceAuthorTextResultV1', {'kind': Required["Literal['text']"], 'text': Required['str']})

PerformanceAuthorWalletV1: TypeAlias = 'Union[TypedDict(\'PerformanceAuthorWalletV1_oneOf\', {\'kind\': Required["Literal[\'existing\']"], \'wallet\': Required[\'Wallet\']}), TypedDict(\'PerformanceAuthorWalletV1_oneOf\', {\'kind\': Required["Literal[\'absent\']"], \'creditUnit\': Required["Literal[\'dreamecho_credit\']"], \'postedBalance\': Required["Literal[\'0\']"], \'availableUnits\': Required["Literal[\'0\']"], \'heldUnits\': Required["Literal[\'0\']"], \'revision\': Required[\'Literal[0]\']})]'

PerformanceCancellationDecisionBodyV1 = TypedDict('PerformanceCancellationDecisionBodyV1', {'operationId': Required['PerformanceOwnerOperationId'], 'request': Required['RequestAuthoringPerformanceCancellationV1'], 'disposition': Required["Literal['aborted', 'already_terminal']"], 'terminal': Required['PerformanceTerminalV1'], 'decidedAt': Required['UtcTimestamp']})

PerformanceCancellationDecisionV1 = TypedDict('PerformanceCancellationDecisionV1', {'body': Required['PerformanceCancellationDecisionBodyV1'], 'metadata': Required['PerformanceCancellationMetadataV1']})

PerformanceCancellationMetadataV1 = TypedDict('PerformanceCancellationMetadataV1', {'contentHash': Required['Hash'], 'tag': Required['PerformanceCancellationTagV1']})

PerformanceCancellationOriginalReadQueryV1 = TypedDict('PerformanceCancellationOriginalReadQueryV1', {'operationType': Required["Literal['authoring_performance_operation.cancel']"], 'targetId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PerformanceCancellationOriginalReadResultV1: TypeAlias = 'Union[TypedDict(\'PerformanceCancellationOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'original\': Required[\'PerformanceCancellationWriteResultV1\']}), TypedDict(\'PerformanceCancellationOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

PerformanceCancellationReceiptV1 = TypedDict('PerformanceCancellationReceiptV1', {'operationId': Required['PerformanceOwnerOperationId'], 'operationType': Required["Literal['authoring_performance_operation.cancel']"], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'decisionContentHash': Required['Hash'], 'decisionTag': Required['PerformanceCancellationTagV1'], 'decidedAt': Required['UtcTimestamp']})

PerformanceCancellationTagV1: TypeAlias = 'str'

PerformanceCancellationWriteResultV1 = TypedDict('PerformanceCancellationWriteResultV1', {'decision': Required['PerformanceCancellationDecisionV1'], 'receipt': Required['PerformanceCancellationReceiptV1']})

PerformanceCapabilityKey: TypeAlias = "Literal['chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags', 'ugc_image', 'ugc_video', 'voice_clone', 'director_text', 'memory_extract', 'memory_consolidate', 'embedding', 'moderation']"

PerformanceCommittedTerminalBodyV1 = TypedDict('PerformanceCommittedTerminalBodyV1', {'kind': Required["Literal['committed']"], 'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'commitKey': Required['CommitKey'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'generationManifestHash': Required['Hash'], 'settlementId': Required['SettlementId'], 'result': Required['PerformanceGeneratedResultReferenceV1'], 'funding': Required['PerformanceFundingStateV1'], 'occurredAt': Required['UtcTimestamp']})

PerformanceEditorDraftKeyV1: TypeAlias = 'str'

PerformanceEditorTargetV1: TypeAlias = 'Union[TypedDict(\'PerformanceEditorTargetV1_oneOf\', {\'kind\': Required["Literal[\'character_asset\']"], \'characterAssetId\': Required[\'CharacterAssetId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\'], \'editorDraftKey\': Required[\'PerformanceEditorDraftKeyV1\'], \'editGeneration\': Required[\'Counter\']}), TypedDict(\'PerformanceEditorTargetV1_oneOf\', {\'kind\': Required["Literal[\'world_draft\']"], \'packageId\': Required[\'PackageId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\'], \'editorDraftKey\': Required[\'PerformanceEditorDraftKeyV1\'], \'editGeneration\': Required[\'Counter\']}), TypedDict(\'PerformanceEditorTargetV1_oneOf\', {\'kind\': Required["Literal[\'scratch\']"], \'editorDraftKey\': Required[\'PerformanceEditorDraftKeyV1\'], \'editGeneration\': Required[\'Counter\'], \'contentHash\': Required[\'Hash\']})]'

PerformanceEntitlementEventTagV1: TypeAlias = 'str'

PerformanceFundingStateV1 = TypedDict('PerformanceFundingStateV1', {'reservationId': Required['ReservationId'], 'phase': Required["Literal['OPEN', 'COMMITTED', 'ABORTED']"], 'money': Required['PerformanceMoneyStateV1'], 'quota': Required['PerformanceAcceptedQuotaStateV1']})

PerformanceGeneratedResultIdV1: TypeAlias = 'str'

PerformanceGeneratedResultReferenceV1 = TypedDict('PerformanceGeneratedResultReferenceV1', {'resultId': Required['PerformanceGeneratedResultIdV1'], 'kind': Required["Literal['text', 'tags']"], 'source': Required['PerformanceGenerationSourceReferenceV1'], 'contentHash': Required['Hash'], 'canonicalBytes': Required['int']})

PerformanceGenerationCapabilityReadinessV1: TypeAlias = 'Union[TypedDict(\'PerformanceGenerationCapabilityReadinessV1_oneOf\', {\'capability\': Required["Literal[\'ugc_text\', \'ugc_tags\']"], \'available\': Required[\'Literal[True]\'], \'reason\': Required[\'None\'], \'eligibleOffers\': Required[\'list[PerformanceGenerationEligibleOfferReadinessV1]\']}), TypedDict(\'PerformanceGenerationCapabilityReadinessV1_oneOf\', {\'capability\': Required["Literal[\'ugc_text\', \'ugc_tags\']"], \'available\': Required[\'Literal[False]\'], \'reason\': Required[\'PerformanceGenerationUnavailableReasonV1\'], \'eligibleOffers\': Required[\'list[PerformanceGenerationEligibleOfferReadinessV1]\']})]'

PerformanceGenerationEligibleOfferReadinessV1 = TypedDict('PerformanceGenerationEligibleOfferReadinessV1', {'offerKey': Required['CustomerPerformanceKeyV1'], 'availability': Required['PerformanceGenerationOfferAvailabilityV1']})

PerformanceGenerationOfferAvailabilityV1: TypeAlias = 'Union[TypedDict(\'PerformanceGenerationOfferAvailabilityV1_oneOf\', {\'available\': Required[\'Literal[True]\'], \'executionKind\': Required["Literal[\'production\', \'synthetic_fixture\']"], \'reason\': Required[\'None\']}), TypedDict(\'PerformanceGenerationOfferAvailabilityV1_oneOf\', {\'available\': Required[\'Literal[False]\'], \'executionKind\': Required[\'None\'], \'reason\': Required[\'PerformanceGenerationUnavailableReasonV1\']})]'

PerformanceGenerationReadinessBodyV1 = TypedDict('PerformanceGenerationReadinessBodyV1', {'schemaVersion': Required["Literal['1']"], 'principalId': Required['PrincipalId'], 'ownerScopeHash': Required['Hash'], 'evaluatedAt': Required['UtcTimestamp'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'entitlementRevision': Required['Counter'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'readinessVersion': Required['Hash'], 'capabilities': Required['list[PerformanceGenerationCapabilityReadinessV1]']})

PerformanceGenerationReadinessMetadataV1 = TypedDict('PerformanceGenerationReadinessMetadataV1', {'contentHash': Required['Hash'], 'tag': Required['PerformanceGenerationReadinessTagV1']})

PerformanceGenerationReadinessTagV1: TypeAlias = 'str'

PerformanceGenerationReadinessV1 = TypedDict('PerformanceGenerationReadinessV1', {'body': Required['PerformanceGenerationReadinessBodyV1'], 'metadata': Required['PerformanceGenerationReadinessMetadataV1']})

PerformanceGenerationSourceId: TypeAlias = 'str'

PerformanceGenerationSourceReferenceV1 = TypedDict('PerformanceGenerationSourceReferenceV1', {'ownerScopeHash': Required['Hash'], 'sourceId': Required['PerformanceGenerationSourceId'], 'sourceRevision': Required['PositiveCounter'], 'contentHash': Required['Hash']})

PerformanceGenerationUnavailableReasonV1: TypeAlias = "Literal['policy_not_configured', 'offer_unavailable', 'no_eligible_offer', 'execution_not_configured', 'content_governance_unavailable', 'operation_control_unavailable', 'negative_recovery_unavailable', 'quota_backend_unavailable', 'funding_unavailable']"

PerformanceImageParametersV1 = TypedDict('PerformanceImageParametersV1', {'kind': Required["Literal['image']"], 'width': Required['int'], 'height': Required['int']})

PerformanceLabelV1 = TypedDict('PerformanceLabelV1', {'en': Required['str'], 'zh': Required['str']})

PerformanceModelV1: TypeAlias = 'Union[StandardPerformanceModelV1, RelationshipLearningPerformanceModelV1, PersonaLearningPerformanceModelV1]'

PerformanceMoneyStateV1 = TypedDict('PerformanceMoneyStateV1', {'reservedUnits': Required['CreditUnits'], 'heldUnits': Required['CreditUnits'], 'capturedUnits': Required['CreditUnits'], 'releasedUnits': Required['CreditUnits']})

PerformanceOfferV1 = TypedDict('PerformanceOfferV1', {'key': Required['str'], 'capability': Required['PerformanceCapabilityKey'], 'label': Required['PerformanceLabelV1'], 'routeKey': Required['str'], 'enabled': Required['bool'], 'userSelectable': Required['bool'], 'fixedDiamondUnits': Required['CreditUnits'], 'requiredModeKeys': Required['list[ExperienceModeKey]'], 'quotaPolicyKeys': Required['list[str]']})

PerformanceOperationStateBodyV1 = TypedDict('PerformanceOperationStateBodyV1', {'admission': Required['PerformanceAdmissionV1'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'status': Required["Literal['accepted', 'running', 'prepared', 'reconciling', 'committed', 'aborted']"], 'funding': Required['PerformanceFundingStateV1'], 'terminal': Required['Union[PerformanceTerminalV1, None]']})

PerformanceOperationStateMetadataV1 = TypedDict('PerformanceOperationStateMetadataV1', {'contentHash': Required['Hash'], 'tag': Required['PerformanceOperationStateTagV1']})

PerformanceOperationStateTagV1: TypeAlias = 'str'

PerformanceOperationStateV1 = TypedDict('PerformanceOperationStateV1', {'body': Required['PerformanceOperationStateBodyV1'], 'metadata': Required['PerformanceOperationStateMetadataV1']})

PerformanceOwnerOperationId: TypeAlias = 'str'

PerformanceParameterSetV1: TypeAlias = 'Union[PerformanceTextParametersV1, PerformanceTagParametersV1, PerformanceSpeechParametersV1, PerformanceImageParametersV1, PerformanceVideoParametersV1, PerformanceVoiceCloneParametersV1]'

PerformancePlayerTurnInputV1 = TypedDict('PerformancePlayerTurnInputV1', {'schemaVersion': Required["Literal['1']"], 'intent': Required['PlayerIntent'], 'locale': Required['Locale'], 'privatePlaytestCompilerPolicy': NotRequired['SupportedPrivatePlaytestCompilerPolicy'], 'approvedExperimentCompilerPolicy': NotRequired['Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]']})

PerformancePlayerTurnQuoteAcceptanceV1 = TypedDict('PerformancePlayerTurnQuoteAcceptanceV1', {'kind': Required["Literal['performance_quote']"], 'quoteId': Required['PerformanceRetailQuoteId'], 'quoteTag': Required['PerformanceRetailQuoteTagV1'], 'priceVersion': Required['Hash'], 'taskHash': Required['Hash']})

PerformancePolicyDefinitionV1 = TypedDict('PerformancePolicyDefinitionV1', {'schemaVersion': Required["Literal['1']"], 'models': Required['list[PerformanceModelV1]'], 'routes': Required['list[PerformanceRouteV1]'], 'offers': Required['list[PerformanceOfferV1]'], 'modes': Required['list[ExperienceModeV1]'], 'subscriptions': Required['list[SubscriptionOfferV1]'], 'quotaPolicies': Required['list[PerformanceQuotaPolicyV1]'], 'quotaCalendar': Required['TypedDict(\'PerformancePolicyDefinitionV1_quotaCalendar\', {\'timezone\': Required["Literal[\'UTC\']"], \'monthKind\': Required["Literal[\'calendar\']"], \'counterSettlement\': Required["Literal[\'committed_success\']"]})']})

PerformancePolicyId: TypeAlias = 'str'

PerformancePolicyMetadataV1 = TypedDict('PerformancePolicyMetadataV1', {'policyId': Required['PerformancePolicyId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'etag': Required['EntityTag'], 'publishedBy': Required['PrincipalId'], 'publishedAt': Required['UtcTimestamp']})

PerformancePolicyOriginalReadQueryV1 = TypedDict('PerformancePolicyOriginalReadQueryV1', {'operationType': Required["Literal['performance_policy.create', 'performance_policy.update']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PerformancePolicyOriginalReadResultV1: TypeAlias = 'Union[PerformancePolicyWriteResultV1, TypedDict(\'PerformancePolicyOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

PerformancePolicyReceiptV1 = TypedDict('PerformancePolicyReceiptV1', {'operationId': Required['OperationId'], 'operationType': Required["Literal['performance_policy.create', 'performance_policy.update']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousMetadata': Required['Union[None, PerformancePolicyMetadataV1]'], 'metadata': Required['PerformancePolicyMetadataV1']})

PerformancePolicySnapshotV1 = TypedDict('PerformancePolicySnapshotV1', {'metadata': Required['PerformancePolicyMetadataV1'], 'definition': Required['PerformancePolicyDefinitionV1']})

PerformancePolicyVersionReferenceV1 = TypedDict('PerformancePolicyVersionReferenceV1', {'policyId': Required['PerformancePolicyId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash']})

PerformancePolicyWriteResultV1 = TypedDict('PerformancePolicyWriteResultV1', {'kind': Required["Literal['located']"], 'receipt': Required['PerformancePolicyReceiptV1'], 'snapshot': Required['PerformancePolicySnapshotV1']})

PerformancePreferenceDefinitionV1 = TypedDict('PerformancePreferenceDefinitionV1', {'schemaVersion': Required["Literal['1']"], 'selectedModeKey': Required['Union[ExperienceModeKey, None]'], 'offerSelections': Required['list[PerformancePreferredOfferV1]']})

PerformancePreferenceMetadataV1: TypeAlias = "Union[TypedDict('PerformancePreferenceMetadataV1_oneOf', {'principalId': Required['PrincipalId'], 'revision': Required['Literal[0]'], 'contentHash': Required['Hash'], 'etag': Required['PerformancePreferenceTagV1'], 'updatedAt': Required['None'], 'ownerScopeHash': Required['Hash']}), TypedDict('PerformancePreferenceMetadataV1_oneOf', {'principalId': Required['PrincipalId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'etag': Required['PerformancePreferenceTagV1'], 'updatedAt': Required['UtcTimestamp'], 'ownerScopeHash': Required['Hash']})]"

PerformancePreferenceOriginalReadQueryV1 = TypedDict('PerformancePreferenceOriginalReadQueryV1', {'operationType': Required["Literal['performance_preferences.replace']"], 'targetId': Required["Literal['performance-preferences']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'ownerScopeHash': Required['Hash']})

PerformancePreferenceOriginalReadResultV1: TypeAlias = 'Union[PerformancePreferenceWriteResultV1, TypedDict(\'PerformancePreferenceOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

PerformancePreferenceReceiptV1 = TypedDict('PerformancePreferenceReceiptV1', {'operationId': Required['OperationId'], 'operationType': Required["Literal['performance_preferences.replace']"], 'targetId': Required["Literal['performance-preferences']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousMetadata': Required['PerformancePreferenceMetadataV1'], 'metadata': Required['PerformancePreferenceMetadataV1'], 'acceptedCatalogTag': Required['CustomerPerformanceCatalogTagV1'], 'acceptedEntitlementRevision': Required['Counter'], 'ownerScopeHash': Required['Hash']})

PerformancePreferenceSnapshotV1 = TypedDict('PerformancePreferenceSnapshotV1', {'metadata': Required['PerformancePreferenceMetadataV1'], 'definition': Required['PerformancePreferenceDefinitionV1']})

PerformancePreferenceTagV1: TypeAlias = 'str'

PerformancePreferenceWriteResultV1 = TypedDict('PerformancePreferenceWriteResultV1', {'kind': Required["Literal['located']"], 'receipt': Required['PerformancePreferenceReceiptV1'], 'snapshot': Required['PerformancePreferenceSnapshotV1']})

PerformancePreferredOfferV1: TypeAlias = 'Union[TypedDict(\'PerformancePreferredOfferV1_oneOf\', {\'capability\': Required["Literal[\'chat_text\', \'chat_tts\']"], \'modeKey\': Required[\'ExperienceModeKey\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']}), TypedDict(\'PerformancePreferredOfferV1_oneOf\', {\'capability\': Required["Literal[\'story_image\', \'story_video\', \'ugc_text\', \'ugc_tags\', \'ugc_image\', \'ugc_video\', \'voice_clone\']"], \'modeKey\': Required[\'None\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']})]'

PerformanceQuotaPolicyV1 = TypedDict('PerformanceQuotaPolicyV1', {'key': Required['str'], 'capability': Required['PerformanceCapabilityKey'], 'scope': Required["Literal['account_capability', 'account_mode', 'account_offer']"], 'modeKey': Required['Union[None, ExperienceModeKey]'], 'offerKey': Required['Union[None, str]'], 'dailyHardLimit': Required['Union[None, int]'], 'monthlyHardLimit': Required['Union[None, int]'], 'dailyFreeLimit': Required['Union[None, int]'], 'monthlyFreeLimit': Required['Union[None, int]']})

PerformanceQuoteAcceptanceV1 = TypedDict('PerformanceQuoteAcceptanceV1', {'kind': Required["Literal['performance_quote']"], 'quoteId': Required['PerformanceRetailQuoteId'], 'quoteTag': Required['PerformanceRetailQuoteTagV1'], 'priceVersion': Required['Hash'], 'taskHash': Required['Hash']})

PerformanceQuoteEntitlementSnapshotV1 = TypedDict('PerformanceQuoteEntitlementSnapshotV1', {'entitlementRevision': Required['Counter'], 'requiredModeKeys': Required['list[ExperienceModeKey]'], 'supportingPeriods': Required['list[CurrentAccountEntitlementPeriodV1]'], 'supportHash': Required['Hash'], 'validUntil': Required['Union[UtcTimestamp, None]']})

PerformanceQuoteProcurementV2: TypeAlias = 'Union[CapabilityProcurementTermsV2, ActorPrivateCastProcurementTermsV1]'

PerformanceQuotePurposeV1: TypeAlias = 'Union[TypedDict(\'PerformanceQuotePurposeV1_oneOf\', {\'kind\': Required["Literal[\'world_turn\']"], \'branchId\': Required[\'BranchId\'], \'expectedWorldRevision\': Required[\'Counter\'], \'locale\': Required[\'Locale\']}), TypedDict(\'PerformanceQuotePurposeV1_oneOf\', {\'kind\': Required["Literal[\'world_derivative\']"], \'branchId\': Required[\'BranchId\'], \'sourceRunId\': Required[\'RunId\'], \'source\': Required[\'SourceRef\'], \'approvedCueId\': Required[\'Union[CueId, None]\'], \'locale\': Required[\'Locale\']}), TypedDict(\'PerformanceQuotePurposeV1_oneOf\', {\'kind\': Required["Literal[\'account_generation\']"], \'editor\': Required[\'PerformanceEditorTargetV1\'], \'locale\': Required[\'Locale\']})]'

PerformanceQuoteQuotaSnapshotV1 = TypedDict('PerformanceQuoteQuotaSnapshotV1', {'evaluatedAt': Required['UtcTimestamp'], 'windows': Required['list[PerformanceQuoteQuotaWindowV1]'], 'freeBasisVersion': Required['Union[Hash, None]'], 'quotaVersion': Required['Hash']})

PerformanceQuoteQuotaWindowV1 = TypedDict('PerformanceQuoteQuotaWindowV1', {'kind': Required["Literal['day', 'month']"], 'startsAt': Required['UtcTimestamp'], 'endsAt': Required['UtcTimestamp'], 'hardRemaining': Required['Union[Counter, None]'], 'freeRemaining': Required['Union[Counter, None]']})

PerformanceReservationAnchorV1 = TypedDict('PerformanceReservationAnchorV1', {'kind': Required["Literal['account_operation']"], 'operationId': Required['PerformanceOwnerOperationId'], 'purpose': Required['PerformanceAuthorPurposeV1']})

PerformanceRetailPriceV1 = TypedDict('PerformanceRetailPriceV1', {'creditUnit': Required["Literal['dreamecho_credit']"], 'displayUnit': Required["Literal['diamond']"], 'creditUnitsPerDisplayUnit': Required["Literal['1']"], 'retailBaseUnits': Required['CreditUnits'], 'chargeUnits': Required['CreditUnits'], 'chargeKind': Required["Literal['retail_zero', 'free_allowance', 'diamonds']"], 'priceVersion': Required['Hash']})

PerformanceRetailQuoteId: TypeAlias = 'str'

PerformanceRetailQuoteMetadataV1 = TypedDict('PerformanceRetailQuoteMetadataV1', {'quoteId': Required['PerformanceRetailQuoteId'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'contentHash': Required['Hash'], 'etag': Required['PerformanceRetailQuoteTagV1']})

PerformanceRetailQuoteOriginalReadQueryV1: TypeAlias = 'Union[TypedDict(\'PerformanceRetailQuoteOriginalReadQueryV1_oneOf\', {\'operationType\': Required["Literal[\'performance_quote.create\']"], \'targetId\': Required["Literal[\'performance-quotes\']"], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'ownerScopeHash\': Required[\'Hash\']}), TypedDict(\'PerformanceRetailQuoteOriginalReadQueryV1_oneOf\', {\'operationType\': Required["Literal[\'authoring_performance_quote.create\']"], \'targetId\': Required["Literal[\'authoring-performance-quotes\']"], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'ownerScopeHash\': Required[\'Hash\']})]'

PerformanceRetailQuoteOriginalReadResultV1: TypeAlias = 'Union[PerformanceRetailQuoteWriteResultV1, TypedDict(\'PerformanceRetailQuoteOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

PerformanceRetailQuoteReceiptV1: TypeAlias = 'Union[TypedDict(\'PerformanceRetailQuoteReceiptV1_oneOf\', {\'operationType\': Required["Literal[\'performance_quote.create\']"], \'targetId\': Required["Literal[\'performance-quotes\']"], \'operationId\': Required[\'OperationId\'], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'ownerScopeHash\': Required[\'Hash\'], \'quoteId\': Required[\'PerformanceRetailQuoteId\'], \'quoteContentHash\': Required[\'Hash\']}), TypedDict(\'PerformanceRetailQuoteReceiptV1_oneOf\', {\'operationType\': Required["Literal[\'authoring_performance_quote.create\']"], \'targetId\': Required["Literal[\'authoring-performance-quotes\']"], \'operationId\': Required[\'OperationId\'], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'ownerScopeHash\': Required[\'Hash\'], \'quoteId\': Required[\'PerformanceRetailQuoteId\'], \'quoteContentHash\': Required[\'Hash\']})]'

PerformanceRetailQuoteTagV1: TypeAlias = 'str'

PerformanceRetailQuoteTermsV1 = TypedDict('PerformanceRetailQuoteTermsV1', {'ownerScopeHash': Required['Hash'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'task': Required['PerformanceRetailTaskV1'], 'entitlement': Required['PerformanceQuoteEntitlementSnapshotV1'], 'price': Required['PerformanceRetailPriceV1'], 'quota': Required['PerformanceQuoteQuotaSnapshotV1']})

PerformanceRetailQuoteTermsV2 = TypedDict('PerformanceRetailQuoteTermsV2', {'ownerScopeHash': Required['Hash'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'task': Required['PerformanceRetailTaskV1'], 'entitlement': Required['PerformanceQuoteEntitlementSnapshotV1'], 'price': Required['PerformanceRetailPriceV1'], 'quota': Required['PerformanceQuoteQuotaSnapshotV1'], 'schemaVersion': Required["Literal['2']"], 'procurement': Required['PerformanceQuoteProcurementV2']})

PerformanceRetailQuoteV1 = TypedDict('PerformanceRetailQuoteV1', {'metadata': Required['PerformanceRetailQuoteMetadataV1'], 'terms': Required['Union[PerformanceRetailQuoteTermsV1, PerformanceRetailQuoteTermsV2]'], 'reservesFunds': Required['Literal[False]'], 'reservesQuota': Required['Literal[False]'], 'authorizesExecution': Required['Literal[False]']})

PerformanceRetailQuoteWriteResultV1 = TypedDict('PerformanceRetailQuoteWriteResultV1', {'kind': Required["Literal['located']"], 'receipt': Required['PerformanceRetailQuoteReceiptV1'], 'quote': Required['PerformanceRetailQuoteV1']})

PerformanceRetailTaskV1 = TypedDict('PerformanceRetailTaskV1', {'purpose': Required['PerformanceQuotePurposeV1'], 'selection': Required['PerformanceTaskOfferSelectionV1'], 'quantity': Required['Literal[1]'], 'inputHash': Required['Hash'], 'inputCanonicalBytes': Required['int'], 'parameters': Required['PerformanceParameterSetV1']})

PerformanceRouteV1 = TypedDict('PerformanceRouteV1', {'key': Required['str'], 'capability': Required['PerformanceCapabilityKey'], 'primaryModelKey': Required['str'], 'backupModelKeys': Required['list[str]'], 'knownFailureMaxAttempts': Required['int'], 'failureThreshold': Required['int'], 'failureWindowSeconds': Required['int'], 'cooldownSeconds': Required['int'], 'halfOpenLeaseSeconds': Required['int'], 'retryBackoffMs': Required['int'], 'operationDeadlineMs': Required['int']})

PerformanceSpeechParametersV1 = TypedDict('PerformanceSpeechParametersV1', {'kind': Required["Literal['speech']"], 'voiceGrantId': Required['PerformanceVoiceGrantId'], 'maxDurationMs': Required['int'], 'mimeType': Required["Literal['audio/mpeg', 'audio/wav']"]})

PerformanceTagParametersV1 = TypedDict('PerformanceTagParametersV1', {'kind': Required["Literal['tags']"], 'maxTags': Required['int'], 'maxTagCharacters': Required['Literal[40]'], 'maxOutputTokens': Required['int']})

PerformanceTaskOfferSelectionV1: TypeAlias = 'Union[TypedDict(\'PerformanceTaskOfferSelectionV1_oneOf\', {\'capability\': Required["Literal[\'chat_text\', \'chat_tts\']"], \'modeKey\': Required[\'ExperienceModeKey\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']}), TypedDict(\'PerformanceTaskOfferSelectionV1_oneOf\', {\'capability\': Required["Literal[\'story_image\', \'story_video\']"], \'modeKey\': Required[\'Union[ExperienceModeKey, None]\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']}), TypedDict(\'PerformanceTaskOfferSelectionV1_oneOf\', {\'capability\': Required["Literal[\'ugc_text\', \'ugc_tags\', \'ugc_image\', \'ugc_video\', \'voice_clone\']"], \'modeKey\': Required[\'None\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']})]'

PerformanceTerminalBodyV1: TypeAlias = 'Union[PerformanceCommittedTerminalBodyV1, PerformanceAbortedTerminalBodyV1]'

PerformanceTerminalMetadataV1 = TypedDict('PerformanceTerminalMetadataV1', {'contentHash': Required['Hash'], 'tag': Required['PerformanceTerminalTagV1']})

PerformanceTerminalOriginalReadQueryV1 = TypedDict('PerformanceTerminalOriginalReadQueryV1', {'ownerScopeHash': Required['Hash'], 'operationId': Required['PerformanceOwnerOperationId'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash']})

PerformanceTerminalOriginalReadResultV1: TypeAlias = 'Union[TypedDict(\'PerformanceTerminalOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'terminal\': Required[\'PerformanceTerminalV1\']}), TypedDict(\'PerformanceTerminalOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'pending\']"], \'operationId\': Required[\'PerformanceOwnerOperationId\'], \'admissionContentHash\': Required[\'Hash\']}), TypedDict(\'PerformanceTerminalOriginalReadResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]})]'

PerformanceTerminalTagV1: TypeAlias = 'str'

PerformanceTerminalV1 = TypedDict('PerformanceTerminalV1', {'body': Required['PerformanceTerminalBodyV1'], 'metadata': Required['PerformanceTerminalMetadataV1']})

PerformanceTextParametersV1 = TypedDict('PerformanceTextParametersV1', {'kind': Required["Literal['text']"], 'maxOutputTokens': Required['int']})

PerformanceVideoParametersV1 = TypedDict('PerformanceVideoParametersV1', {'kind': Required["Literal['video']"], 'width': Required['int'], 'height': Required['int'], 'durationMs': Required['int'], 'framesPerSecond': Required['Literal[24, 30]'], 'mimeType': Required["Literal['video/mp4', 'video/webm']"]})

PerformanceVoiceCloneParametersV1 = TypedDict('PerformanceVoiceCloneParametersV1', {'kind': Required["Literal['voice_clone']"], 'consentGrantId': Required['PerformanceVoiceGrantId'], 'sampleAssetIds': Required['list[AssetId]'], 'maxSampleDurationMs': Required['int']})

PerformanceVoiceGrantId: TypeAlias = 'str'

Permission: TypeAlias = "Literal['metadata.read', 'private_body.read', 'generation.use', 'source.govern', 'profile.personalize', 'export']"

PersonaLearningPerformanceModelV1 = TypedDict('PersonaLearningPerformanceModelV1', {'key': Required['str'], 'capability': Required["Literal['chat_text']"], 'label': Required['PerformanceLabelV1'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'enabled': Required['bool'], 'providerCostUpperBound': Required['CreditUnits'], 'providerCostCurrency': Required['str'], 'maxInputTokens': Required['int'], 'maxOutputTokens': Required['int'], 'requestTimeoutMs': Required['int'], 'personaLearningPolicy': Required["Literal['dreamecho.persona_learning.public_evidence_private_output.v1']"]})

PersonaLearningPublicActorContextV1 = TypedDict('PersonaLearningPublicActorContextV1', {'role': Required["Literal['actor']"], 'contextId': Required['ContextId'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'readScope': Required['CharacterReadScope'], 'outputAudience': Required['PublicAudience'], 'worldPerception': Required['PublicActorWorldPerception'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'delta': Required['PublicContextDelta'], 'contextReceipt': Required['ContextReceipt'], 'projectionKind': Required["Literal['public']"], 'publicEvidenceGroups': Required['list[PublicEvidenceGroup]'], 'presentationPreferences': Required['DirectorPreferences'], 'contentProjection': NotRequired['Union[PlaytestContextProjection, PlaytestContextProjectionV5, ApprovedExperimentContextProjectionV1, ApprovedExperimentContextProjectionV2]'], 'inheritedSourceLineage': NotRequired['list[BranchForkInheritedSourceV1]'], 'relationshipLearning': NotRequired['RuntimeRelationshipLearningDirectiveV1'], 'personaLearning': Required['RuntimePersonaLearningDirectiveV1']})

PlanId: TypeAlias = 'str'

PlayerGameplayStateV1 = TypedDict('PlayerGameplayStateV1', {'schemaVersion': Required["Literal['1']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'worldRevision': Required['Counter'], 'sceneId': Required['SceneId'], 'presentCharacterIds': Required['list[CharacterId]'], 'items': Required["list[TypedDict('PlayerGameplayStateV1_items_items', {'itemId': Required['ItemId'], 'quantity': Required['PositiveCounter']})]"], 'hotspots': Required["list[TypedDict('PlayerGameplayStateV1_hotspots_items', {'hotspotId': Required['ItemId'], 'sceneId': Required['SceneId']})]"], 'decisions': Required["list[TypedDict('PlayerGameplayStateV1_decisions_items', {'decisionPointId': Required['DecisionPointId'], 'availableOptionIds': Required['list[OptionId]']})]"], 'turnInProgress': Required['bool'], 'expiresAt': Required['UtcTimestamp']})

PlayerIntent: TypeAlias = 'Union[SayIntent, ChooseIntent, ExploreIntent, UseItemIntent]'

PlayerMediaAdmissionBindingV1 = TypedDict('PlayerMediaAdmissionBindingV1', {'operationType': Required["Literal['player_media_operation.create']"], 'targetId': Required["Literal['player-media-operations']"], 'ownerScopeHash': Required['Hash'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'task': Required['PlayerMediaRetailTaskV1'], 'clientMessageId': Required['None']})

PlayerMediaAdmissionBodyV1 = TypedDict('PlayerMediaAdmissionBodyV1', {'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'binding': Required['PlayerMediaAdmissionBindingV1'], 'anchor': Required['PlayerMediaReservationAnchorV1'], 'quote': Required['PerformanceRetailQuoteV1'], 'inputSource': Required['PerformanceGenerationSourceReferenceV1'], 'funding': Required['PerformanceFundingStateV1'], 'acceptedAt': Required['UtcTimestamp']})

PlayerMediaAdmissionReceiptV1 = TypedDict('PlayerMediaAdmissionReceiptV1', {'operationId': Required['PerformanceOwnerOperationId'], 'operationType': Required["Literal['player_media_operation.create']"], 'targetId': Required["Literal['player-media-operations']"], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionTag': Required['PerformanceAdmissionTagV1'], 'acceptedAt': Required['UtcTimestamp']})

PlayerMediaAdmissionV1 = TypedDict('PlayerMediaAdmissionV1', {'body': Required['PlayerMediaAdmissionBodyV1'], 'metadata': Required['PerformanceAdmissionMetadataV1']})

PlayerMediaAdmissionWriteResultV1 = TypedDict('PlayerMediaAdmissionWriteResultV1', {'admission': Required['PlayerMediaAdmissionV1'], 'receipt': Required['PlayerMediaAdmissionReceiptV1']})

PlayerMediaApprovedInputV1 = TypedDict('PlayerMediaApprovedInputV1', {'kind': Required["Literal['approved_dialogue']"], 'instruction': Required['str'], 'referenceSources': Required['list[PerformanceGenerationSourceReferenceV1]']})

PlayerMediaAvailabilityV1 = TypedDict('PlayerMediaAvailabilityV1', {'enabled': Required['Literal[True]']})

PlayerMediaCommittedTerminalBodyV1 = TypedDict('PlayerMediaCommittedTerminalBodyV1', {'kind': Required["Literal['committed']"], 'operationId': Required['PerformanceOwnerOperationId'], 'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'commitKey': Required['CommitKey'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'generationManifestHash': Required['Hash'], 'settlementId': Required['SettlementId'], 'result': Required['PlayerMediaGeneratedResultReferenceV1'], 'funding': Required['PerformanceFundingStateV1'], 'occurredAt': Required['UtcTimestamp']})

PlayerMediaCreateRequestV1 = TypedDict('PlayerMediaCreateRequestV1', {'source': Required['PlayerMediaSourceSelectorV1'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'clientMessageId': Required['ClientMessageId']})

PlayerMediaDerivativePurposeV1 = TypedDict('PlayerMediaDerivativePurposeV1', {'kind': Required["Literal['world_derivative']"], 'branchId': Required['BranchId'], 'sourceRunId': Required['RunId'], 'source': Required['SourceRef'], 'approvedCueId': Required['CueId'], 'locale': Required['Locale']})

PlayerMediaFundingOriginalQueryV1 = TypedDict('PlayerMediaFundingOriginalQueryV1', {'operationType': Required["Literal['player_media_operation.create']"], 'targetId': Required["Literal['player-media-operations']"], 'ownerScopeHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PlayerMediaFundingRequestV1 = TypedDict('PlayerMediaFundingRequestV1', {'ownerScopeHash': Required['Hash'], 'acceptance': Required['PerformanceQuoteAcceptanceV1'], 'input': Required['PlayerMediaApprovedInputV1']})

PlayerMediaFundingStateBodyV1 = TypedDict('PlayerMediaFundingStateBodyV1', {'admission': Required['PlayerMediaAdmissionV1'], 'controlVersion': Required['Counter'], 'fence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'status': Required["Literal['accepted', 'running', 'prepared', 'reconciling', 'committed', 'aborted']"], 'funding': Required['PerformanceFundingStateV1'], 'terminal': Required['Union[PlayerMediaFundingTerminalV1, None]']})

PlayerMediaFundingStateV1 = TypedDict('PlayerMediaFundingStateV1', {'body': Required['PlayerMediaFundingStateBodyV1'], 'metadata': Required['PerformanceOperationStateMetadataV1']})

PlayerMediaFundingTerminalBodyV1: TypeAlias = 'Union[PlayerMediaCommittedTerminalBodyV1, PerformanceAbortedTerminalBodyV1]'

PlayerMediaFundingTerminalV1 = TypedDict('PlayerMediaFundingTerminalV1', {'body': Required['PlayerMediaFundingTerminalBodyV1'], 'metadata': Required['PerformanceTerminalMetadataV1']})

PlayerMediaGeneratedResultReferenceV1 = TypedDict('PlayerMediaGeneratedResultReferenceV1', {'resultId': Required['PerformanceGeneratedResultIdV1'], 'kind': Required["Literal['media']"], 'source': Required['PerformanceGenerationSourceReferenceV1'], 'contentHash': Required['Hash'], 'canonicalBytes': Required['int']})

PlayerMediaLicensedVoiceOriginV1: TypeAlias = 'Union[ProviderBuiltinVoiceOriginV1, LicensedSampleVoiceOriginV1]'

PlayerMediaOriginalQueryV1 = TypedDict('PlayerMediaOriginalQueryV1', {'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PlayerMediaOriginalReadRequestV1 = TypedDict('PlayerMediaOriginalReadRequestV1', {'runId': Required['RunId'], 'original': Required['PlayerMediaOriginalQueryV1']})

PlayerMediaOriginalV1: TypeAlias = 'Union[TypedDict(\'PlayerMediaOriginalV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]}), TypedDict(\'PlayerMediaOriginalV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'PlayerMediaReceiptV1\'], \'sidecar\': NotRequired[\'PlayerMediaSidecarV1\']})]'

PlayerMediaQuoteRequestV1 = TypedDict('PlayerMediaQuoteRequestV1', {'source': Required['PlayerMediaSourceSelectorV1'], 'modeKey': Required['CustomerPerformanceKeyV1'], 'offerKey': Required['CustomerPerformanceKeyV1'], 'voiceGrantId': Required['str'], 'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'preferenceTag': Required['PerformancePreferenceTagV1'], 'entitlementRevision': Required['Counter'], 'maxDurationMs': Required['int'], 'mimeType': Required["Literal['audio/mpeg', 'audio/wav']"]})

PlayerMediaReceiptV1 = TypedDict('PlayerMediaReceiptV1', {'operationId': Required['str'], 'taskId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'admissionContentHash': Required['Hash'], 'source': Required['PlayerMediaSourceSelectorV1'], 'state': Required["Literal['accepted', 'running', 'reconciling', 'committed', 'aborted']"], 'funding': Required['PerformanceFundingStateV1'], 'acceptedAt': Required['UtcTimestamp']})

PlayerMediaReservationAnchorV1 = TypedDict('PlayerMediaReservationAnchorV1', {'kind': Required["Literal['account_operation']"], 'operationId': Required['PerformanceOwnerOperationId'], 'purpose': Required['PlayerMediaDerivativePurposeV1']})

PlayerMediaResultBodyV1 = TypedDict('PlayerMediaResultBodyV1', {'operationId': Required['PerformanceOwnerOperationId'], 'admissionContentHash': Required['Hash'], 'terminalContentHash': Required['Hash'], 'result': Required['PlayerMediaGeneratedResultReferenceV1'], 'payload': Required['PlayerMediaResultPayloadV1']})

PlayerMediaResultPayloadV1 = TypedDict('PlayerMediaResultPayloadV1', {'kind': Required["Literal['media']"], 'asset': Required['AssetRef'], 'sourceManifest': Required['SourceManifest'], 'licenseProvenanceHash': Required['Hash'], 'mimeType': Required["Literal['audio/mpeg', 'audio/wav']"], 'durationMs': Required['int'], 'byteSize': Required['int'], 'providerCallId': Required['str'], 'requestHash': Required['Hash'], 'voiceGrantId': Required['str'], 'textHash': Required['Hash']})

PlayerMediaRetailTaskV1 = TypedDict('PlayerMediaRetailTaskV1', {'purpose': Required['PlayerMediaDerivativePurposeV1'], 'selection': Required['TypedDict(\'PlayerMediaRetailTaskV1_selection\', {\'capability\': Required["Literal[\'chat_tts\']"], \'modeKey\': Required[\'CustomerPerformanceKeyV1\'], \'offerKey\': Required[\'CustomerPerformanceKeyV1\']})'], 'quantity': Required['Literal[1]'], 'inputHash': Required['Hash'], 'inputCanonicalBytes': Required['int'], 'parameters': Required['PerformanceSpeechParametersV1']})

PlayerMediaRuntimeAuthorizationV1 = TypedDict('PlayerMediaRuntimeAuthorizationV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['dreamecho.player_media.tts_consumption.v1']"], 'audience': Required["Literal['dreamecho-media-runtime']"], 'permission': Required["Literal['player.tts.generate']"], 'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'taskHash': Required['Hash'], 'inputHash': Required['Hash'], 'sourceManifestHash': Required['Hash'], 'configurationHash': Required['Hash'], 'physicalBindingHash': Required['Hash'], 'requestHash': Required['Hash'], 'operationId': Required['str'], 'taskId': Required['str'], 'authorizationId': Required['str'], 'attemptId': Required['str'], 'dispatchId': Required['str'], 'providerCallId': Required['str'], 'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'claimId': Required['str'], 'authorizationRevision': Required['PositiveCounter'], 'controlVersion': Required['PositiveCounter'], 'executionFence': Required['PositiveCounter'], 'authorityGeneration': Required['PositiveCounter'], 'leaseEpoch': Required['PositiveCounter'], 'providerIdempotencyKey': Required['str'], 'providerIdentity': Required['str'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'proof': Required['str'], 'adapterKey': Required["Literal['dreamecho_player_media_tts_v1']"], 'providerModelKey': Required['str'], 'providerProfileKey': Required['CustomerPerformanceKeyV1']})

PlayerMediaRuntimeInputV1 = TypedDict('PlayerMediaRuntimeInputV1', {'kind': Required["Literal['approved_dialogue']"], 'text': Required['str'], 'locale': Required['Locale'], 'source': Required['PlayerMediaSourceSelectorV1'], 'sourceManifest': Required['SourceManifest'], 'task': Required['PlayerMediaRetailTaskV1'], 'voiceKey': Required['str'], 'voiceGrantId': Required['str'], 'licenseProvenanceHash': Required['Hash'], 'mimeType': Required["Literal['audio/mpeg', 'audio/wav']"], 'maxDurationMs': Required['int']})

PlayerMediaRuntimeRequestV1 = TypedDict('PlayerMediaRuntimeRequestV1', {'schemaVersion': Required["Literal['1']"], 'input': Required['PlayerMediaRuntimeInputV1'], 'authorization': Required['PlayerMediaRuntimeAuthorizationV1']})

PlayerMediaRuntimeResultV1 = TypedDict('PlayerMediaRuntimeResultV1', {'schemaVersion': Required["Literal['1']"], 'status': Required["Literal['proposed', 'unknown', 'not_sent']"], 'operationId': Required['str'], 'providerCallId': Required['str'], 'requestHash': Required['Hash'], 'configurationHash': Required['Hash'], 'mimeType': Required["Literal['', 'audio/wav', 'audio/mpeg']"], 'contentHash': Required['str'], 'bodyBase64': Required['str'], 'transport': Required['PlayerMediaTransportObservationV1']})

PlayerMediaSidecarV1 = TypedDict('PlayerMediaSidecarV1', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['str'], 'version': Required['PositiveCounter'], 'source': Required['PlayerMediaSourceSelectorV1'], 'textHash': Required['Hash'], 'voiceGrantId': Required['str'], 'asset': Required['AssetRef'], 'sourceManifest': Required['SourceManifest'], 'licenseProvenanceHash': Required['Hash'], 'terminalContentHash': Required['Hash'], 'createdAt': Required['UtcTimestamp'], 'durationMs': Required['int']})

PlayerMediaSourceSelectorV1 = TypedDict('PlayerMediaSourceSelectorV1', {'sourceRunId': Required['RunId'], 'planId': Required['PlanId'], 'deliveryHash': Required['Hash'], 'dialogueCueId': Required['CueId'], 'speakerCharacterId': Required['CharacterId']})

PlayerMediaTransportObservationV1 = TypedDict('PlayerMediaTransportObservationV1', {'operationId': Required['str'], 'providerCallId': Required['str'], 'requestHash': Required['Hash'], 'state': Required["Literal['complete', 'unknown', 'not_sent']"], 'responseHash': Required['str'], 'responseBytes': Required['int'], 'mimeType': Required["Literal['', 'audio/wav', 'audio/mpeg']"], 'reason': Required['str']})

PlayerMediaVoiceOptionV1 = TypedDict('PlayerMediaVoiceOptionV1', {'voiceGrantId': Required['str'], 'characterId': Required['CharacterId'], 'licenseProvenanceHash': Required['Hash'], 'validUntil': Required['UtcTimestamp']})

PlayerMediaVoiceReviewRequestV1 = TypedDict('PlayerMediaVoiceReviewRequestV1', {'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'voiceGrantId': Required['str'], 'contentGrantId': Required['str'], 'characterId': Required['CharacterId'], 'sourceAssetId': Required['AssetId'], 'sourceAssetVersion': Required['PositiveCounter'], 'providerVoiceKey': Required['str'], 'providerProfileKey': Required['CustomerPerformanceKeyV1'], 'reviewEvidenceHash': Required['Hash'], 'validUntil': Required['UtcTimestamp']})

PlayerMediaVoiceReviewResultV1 = TypedDict('PlayerMediaVoiceReviewResultV1', {'voiceGrantId': Required['str']})

PlayerMediaVoicesV1 = TypedDict('PlayerMediaVoicesV1', {'voices': Required['list[PlayerMediaVoiceOptionV1]']})

PlayerMemoryControlFingerprintInputV1 = TypedDict('PlayerMemoryControlFingerprintInputV1', {'kind': Required["Literal['dreamecho.player.memory_control.v1']"], 'target': Required["TypedDict('PlayerMemoryControlFingerprintInputV1_target', {'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'memoryId': Required['MemoryId']})"], 'request': Required['PlayerMemoryControlRequestV1']})

PlayerMemoryControlOriginalQueryV1 = TypedDict('PlayerMemoryControlOriginalQueryV1', {'schemaVersion': Required["Literal['1']"], 'observerCharacterId': Required['CharacterId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PlayerMemoryControlOriginalResultV1: TypeAlias = 'Union[TypedDict(\'PlayerMemoryControlOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'PlayerMemoryControlReceiptV1\']}), TypedDict(\'PlayerMemoryControlOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

PlayerMemoryControlReceiptV1: TypeAlias = 'Union[TypedDict(\'PlayerMemoryControlReceiptV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'operationId\': Required[\'OperationId\'], \'operationType\': Required["Literal[\'memory.control.v1\']"], \'instanceId\': Required[\'InstanceId\'], \'branchId\': Required[\'BranchId\'], \'memoryId\': Required[\'MemoryId\'], \'observerCharacterId\': Required[\'CharacterId\'], \'kind\': Required["Literal[\'correct\']"], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'previousRevision\': Required[\'PositiveCounter\'], \'revision\': Required[\'PositiveCounter\'], \'replacementMemoryId\': Required[\'MemoryId\'], \'correctionSource\': Required["TypedDict(\'PlayerMemoryControlReceiptV1_oneOf_correctionSource\', {\'sourceId\': Required[\'SourceId\'], \'sourceRevision\': Required[\'Literal[1]\'], \'contentHash\': Required[\'Hash\']})"], \'erasedSourceId\': Required[\'None\'], \'createdAt\': Required[\'UtcTimestamp\']}), TypedDict(\'PlayerMemoryControlReceiptV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'operationId\': Required[\'OperationId\'], \'operationType\': Required["Literal[\'memory.control.v1\']"], \'instanceId\': Required[\'InstanceId\'], \'branchId\': Required[\'BranchId\'], \'memoryId\': Required[\'MemoryId\'], \'observerCharacterId\': Required[\'CharacterId\'], \'kind\': Required["Literal[\'forget\']"], \'idempotencyKey\': Required[\'IdempotencyKey\'], \'requestFingerprint\': Required[\'Hash\'], \'previousRevision\': Required[\'PositiveCounter\'], \'revision\': Required[\'PositiveCounter\'], \'replacementMemoryId\': Required[\'None\'], \'correctionSource\': Required[\'None\'], \'erasedSourceId\': Required[\'SourceId\'], \'createdAt\': Required[\'UtcTimestamp\']})]'

PlayerMemoryControlRequestV1: TypeAlias = 'Union[TypedDict(\'PlayerMemoryControlRequestV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'observerCharacterId\': Required[\'CharacterId\'], \'purpose\': Required["Literal[\'story_generation\', \'character_response\']"], \'kind\': Required["Literal[\'correct\']"], \'correction\': Required[\'MemoryCorrectionRequest\']}), TypedDict(\'PlayerMemoryControlRequestV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'observerCharacterId\': Required[\'CharacterId\'], \'purpose\': Required["Literal[\'story_generation\', \'character_response\']"], \'kind\': Required["Literal[\'forget\']"], \'expectedRevision\': Required[\'PositiveCounter\'], \'erasure\': Required[\'MemoryErasureRequest\']})]'

PlayerMemorySourceQueryV1 = TypedDict('PlayerMemorySourceQueryV1', {'schemaVersion': Required["Literal['1']"], 'observerCharacterId': Required['CharacterId'], 'source': Required['SourceRef']})

PlayerMemorySourceResultV1: TypeAlias = 'Union[TypedDict(\'PlayerMemorySourceResultV1_oneOf\', {\'kind\': Required["Literal[\'available\']"], \'memoryId\': Required[\'MemoryId\'], \'observerCharacterId\': Required[\'CharacterId\'], \'memoryRevision\': Required[\'PositiveCounter\'], \'source\': Required[\'SourceRef\'], \'sourceKind\': Required["Literal[\'message\', \'delivery\', \'memory\']"], \'text\': Required[\'str\'], \'sourceManifest\': Required[\'SourceManifest\'], \'expiresAt\': Required[\'UtcTimestamp\'], \'primarySource\': Required[\'SourceRef\'], \'issuedAt\': Required[\'UtcTimestamp\'], \'purpose\': Required["Literal[\'story_generation\', \'character_response\']"]}), TypedDict(\'PlayerMemorySourceResultV1_oneOf\', {\'kind\': Required["Literal[\'unavailable\']"], \'memoryId\': Required[\'MemoryId\'], \'observerCharacterId\': Required[\'CharacterId\'], \'reason\': Required["Literal[\'not_available\']"]})]'

PlayerPersonaFact = TypedDict('PlayerPersonaFact', {'factId': Required['FactId'], 'subjectKind': Required["Literal['player_persona']"], 'subjectId': Required['PrincipalId'], 'scope': Required['StoryReadScope'], 'facet': Required["Literal['address', 'language', 'response_length', 'input_mode', 'story_pace', 'exploration', 'challenge', 'animation', 'current_goal', 'relationship_impression']"], 'value': Required['ProfileValue'], 'evidenceStatus': Required['EvidenceStatus'], 'sourceRefs': Required['list[SourceRef]'], 'sourceRevision': Required['PositiveCounter'], 'validPeriod': Required['ValidPeriod'], 'recordedAt': Required['UtcTimestamp'], 'purpose': Required['Purpose'], 'visibility': Required['OutputAudience'], 'supportingEvidence': Required['list[EvidenceGroupId]'], 'counterEvidence': Required['list[EvidenceGroupId]'], 'revision': Required['PositiveCounter'], 'deletionEpoch': Required['Counter'], 'lifecycle': Required['Lifecycle'], 'governanceRevision': Required['GovernanceRevision']})

PlayerPersonaView = TypedDict('PlayerPersonaView', {'kind': Required["Literal['player_persona']"], 'profileId': Required['ProfileId'], 'principalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'profileRevision': Required['Counter'], 'facts': Required['list[PlayerPersonaFact]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

PlayerTextActorCallPlanV1 = TypedDict('PlayerTextActorCallPlanV1', {'actorCharacterId': Required['CharacterId'], 'stepId': Required['str'], 'dispatchId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'consumptionOperationId': Required['OperationId'], 'callAttempt': Required['Literal[1]'], 'maxOutputTokens': Required['int'], 'supplierUpperBoundMinor': Required['int']})

PlayerTextDispatchBindingV1 = TypedDict('PlayerTextDispatchBindingV1', {'schemaVersion': Required["Literal['1']"], 'budget': Required['PlayerTextTurnBudgetV1'], 'actorCharacterId': Required['CharacterId'], 'runtimeRequestHash': Required['Hash'], 'factoryRouteHash': Required['Hash'], 'physicalBindingHash': Required['Hash'], 'providerIdentity': Required['str'], 'worldAuthorization': Required["TypedDict('PlayerTextDispatchBindingV1_worldAuthorization', {'authorizationId': Required['str'], 'revision': Required['int'], 'configurationHash': Required['Hash']})"], 'job': Required["TypedDict('PlayerTextDispatchBindingV1_job', {'jobId': Required['JobId'], 'claimId': Required['str'], 'workerId': Required['str'], 'leaseGeneration': Required['int'], 'leaseServiceVersion': Required['int']})"], 'authorizedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

PlayerTextTurnBudgetBodyV1 = TypedDict('PlayerTextTurnBudgetBodyV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['dreamecho.player_text.turn_budget.v1']"], 'scope': Required["TypedDict('PlayerTextTurnBudgetBodyV1_scope', {'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['Region'], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId']})"], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'commitKey': Required['CommitKey'], 'requestFingerprint': Required['Hash'], 'quoteId': Required['str'], 'taskHash': Required['Hash'], 'acceptedRouteHash': Required['Hash'], 'inputSourceId': Required['SourceId'], 'inputHash': Required['Hash'], 'executionFence': Required['int'], 'authorityGeneration': Required['int'], 'acceptedAt': Required['UtcTimestamp'], 'deadlineAt': Required['UtcTimestamp'], 'normalCallLimit': Required['int'], 'totalMaxOutputTokens': Required['int'], 'supplierCurrency': Required['str'], 'totalSupplierUpperBoundMinor': Required['int'], 'actors': Required['list[PlayerTextActorCallPlanV1]']})

PlayerTextTurnBudgetV1 = TypedDict('PlayerTextTurnBudgetV1', {'body': Required['PlayerTextTurnBudgetBodyV1'], 'contentHash': Required['Hash']})

PlaytestAssertion = TypedDict('PlaytestAssertion', {'assertionId': Required['str'], 'status': Required["Literal['pass', 'fail', 'not_run', 'not_applicable']"], 'evidenceHash': NotRequired['Hash'], 'notApplicableRule': NotRequired['str']})

PlaytestContextProjection = TypedDict('PlaytestContextProjection', {'origin': Required['PrivatePlaytestContentOrigin'], 'sourceKind': Required['PrivatePlaytestIngressSourceKind'], 'ingressSource': Required['SourceRef'], 'projection': Required['SupportedPublicPlaytestProjection']})

PlaytestContextProjectionV5 = TypedDict('PlaytestContextProjectionV5', {'viewKind': Required["Literal['current_scene_v5']"], 'origin': Required['PrivatePlaytestContentOrigin'], 'sourceKind': Required['PrivatePlaytestIngressSourceKind'], 'ingressSource': Required['SourceRef'], 'sourceProjectionHash': Required['Hash'], 'currentSceneId': Required['SceneId'], 'currentWorldRevision': Required['Counter'], 'projection': Required['CurrentPublicPlaytestProjectionV5'], 'projectionHash': Required['Hash']})

PlaytestId: TypeAlias = 'str'

PlaytestReport = TypedDict('PlaytestReport', {'spec': Required['PlaytestSpec'], 'executionIdentity': Required['str'], 'assertions': Required['list[PlaytestAssertion]'], 'startedAt': Required['UtcTimestamp'], 'finishedAt': Required['UtcTimestamp'], 'reportHash': Required['Hash']})

PlaytestSpec = TypedDict('PlaytestSpec', {'playtestId': Required['PlaytestId'], 'draftId': Required['DraftId'], 'draftRevision': Required['Counter'], 'contentHash': Required['Hash'], 'sourceManifest': Required['SourceManifest'], 'assetManifestVersion': Required['Hash'], 'effectiveRouteHash': Required['Hash'], 'rulePolicyHash': Required['Hash'], 'clientCapabilities': Required['ClientCapabilities'], 'scenarioIds': Required['list[str]'], 'executionKind': Required["Literal['mock', 'real_model', 'player']"], 'compatibilityRequirementsHash': Required['Hash']})

PortraitActorReadyViewV1 = TypedDict('PortraitActorReadyViewV1', {'characterId': Required['CharacterId'], 'availability': Required["Literal['ready']"], 'outfits': Required['list[PortraitOutfitV1]']})

PortraitActorUnavailableViewV1 = TypedDict('PortraitActorUnavailableViewV1', {'characterId': Required['CharacterId'], 'availability': Required["Literal['unavailable']"]})

PortraitActorV1 = TypedDict('PortraitActorV1', {'characterId': Required['CharacterId'], 'outfits': Required['list[PortraitOutfitV1]']})

PortraitActorViewV1: TypeAlias = 'Union[PortraitActorReadyViewV1, PortraitActorUnavailableViewV1]'

PortraitCapabilitiesV1 = TypedDict('PortraitCapabilitiesV1', {'schemaVersion': Required["Literal['1']"], 'renderers': Required["list[Literal['static_portrait_v1', 'bounded_2d_v1', 'live2d_cubism_v1']]"], 'maxActorCount': Required['int'], 'maxAssetBytes': Required['int'], 'maxDecodedPixels': Required['int'], 'reducedMotion': Required['bool']})

PortraitLeaseRequestV1 = TypedDict('PortraitLeaseRequestV1', {'runId': Required['RunId'], 'planId': Required['PlanId'], 'clientCapabilities': Required['ClientCapabilities'], 'portraitCapabilities': Required['PortraitCapabilitiesV1'], 'characterId': Required['CharacterId'], 'outfitId': Required['AuthoringAssetBindingIdV2'], 'presentationVersion': Required['Hash']})

PortraitOutfitV1 = TypedDict('PortraitOutfitV1', {'outfitId': Required['AuthoringAssetBindingIdV2'], 'resources': Required['list[AssetRef]']})

PortraitPresentationV1 = TypedDict('PortraitPresentationV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['portrait_performance']"], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'planId': Required['PlanId'], 'worldRevision': Required['Counter'], 'contentVersion': Required['Hash'], 'audience': Required['PublicAudience'], 'sourceManifest': Required['SourceManifest'], 'actors': Required['list[PortraitActorV1]'], 'presentationVersion': Required['Hash']})

PortraitReadLeaseV1 = TypedDict('PortraitReadLeaseV1', {'kind': Required["Literal['ready']"], 'runId': Required['RunId'], 'planId': Required['PlanId'], 'assetId': Required['AssetId'], 'assetVersion': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'contentType': Required["Literal['image/png', 'image/jpeg']"], 'totalBytes': Required['int'], 'maxRangeBytes': Required['int'], 'lease': Required['MediaLeaseTokenV1'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int'], 'characterId': Required['CharacterId'], 'outfitId': Required['AuthoringAssetBindingIdV2'], 'originalPresentationVersion': Required['Hash']})

PortraitReadQueryV1 = TypedDict('PortraitReadQueryV1', {'runId': Required['RunId'], 'planId': Required['PlanId'], 'clientCapabilities': Required['ClientCapabilities'], 'portraitCapabilities': Required['PortraitCapabilitiesV1']})

PortraitReadReadyV1 = TypedDict('PortraitReadReadyV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['ready']"], 'runId': Required['RunId'], 'planId': Required['PlanId'], 'originalPresentationVersion': Required['Hash'], 'actors': Required['list[PortraitActorViewV1]'], 'renderer': Required['PortraitRendererV1'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int']})

PortraitReadUnavailableV1 = TypedDict('PortraitReadUnavailableV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['unavailable']"]})

PortraitReadV1: TypeAlias = 'Union[PortraitReadReadyV1, PortraitReadUnavailableV1]'

PortraitRendererV1: TypeAlias = "Literal['static_portrait_v1', 'bounded_2d_v1']"

PositiveCounter: TypeAlias = 'int'

PrepareCommitRequest = TypedDict('PrepareCommitRequest', {'proposal': Required['AgentProposal'], 'expectedControlVersion': Required['Counter']})

PreparedCommit = TypedDict('PreparedCommit', {'commitAttemptId': Required['CommitAttemptId'], 'commitKey': Required['CommitKey'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'proposalDigest': Required['Hash'], 'planRevision': Required['Counter'], 'expectedWorldRevision': Required['Counter'], 'expectedFence': Required['Counter'], 'expectedAuthorityGeneration': Required['Counter'], 'candidateId': Required['CandidateId'], 'candidateContentHash': Required['Hash'], 'sourceManifest': Required['SourceManifest'], 'contextReceiptId': Required['ContextId'], 'state': Required["Literal['prepared', 'committed', 'superseded', 'aborted']"], 'preparedAt': Required['UtcTimestamp']})

PresentationCheckpoint = TypedDict('PresentationCheckpoint', {'checkpointId': Required['CheckpointId'], 'scope': Required['ScopeIdentity'], 'committedEventId': Required['EventId'], 'worldRevision': Required['Counter'], 'presentationSequence': Required['Counter'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision']})

PresentationCue: TypeAlias = 'Union[SceneCue, BackgroundCue, DialogueCue, ExpressionCue, GestureCue, VoiceCue, SoundCue, TransitionCue, CameraCue, InteractionCue, CheckpointCue]'

PresentationIntentProposal = TypedDict('PresentationIntentProposal', {'kind': Required["Literal['presentation_intent']"], 'speakerCharacterId': Required['CharacterId'], 'expression': Required["Literal['neutral', 'smile', 'sad', 'surprised', 'concerned', 'angry']"], 'gesture': Required["Literal['none', 'nod', 'shake_head', 'wave', 'point']"], 'intensity': Required['int']})

PresentationPlan = TypedDict('PresentationPlan', {'planId': Required['PlanId'], 'schemaVersion': Required['SchemaVersion'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'worldRevision': Required['Counter'], 'contentVersion': Required['Hash'], 'audience': Required['OutputAudience'], 'locale': Required['Locale'], 'assetManifestVersion': Required['Hash'], 'assetManifest': Required['AssetManifest'], 'orderedCues': Required['list[PresentationCue]'], 'decisionPoints': Required['list[DecisionPoint]'], 'checkpoints': Required['list[PresentationCheckpoint]'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'compatibilityRequirements': Required['CompatibilityRequirements']})

PresentationReadQuery = TypedDict('PresentationReadQuery', {'runId': Required['RunId'], 'clientCapabilities': Required['ClientCapabilities']})

PresentationReadResult: TypeAlias = 'Union[PresentationReady, PresentationUnavailable, PresentationUpgradeRequired]'

PresentationReady = TypedDict('PresentationReady', {'kind': Required["Literal['ready']"], 'plan': Required['PresentationPlan'], 'admission': Required['CompatibilityAccepted']})

PresentationUnavailable = TypedDict('PresentationUnavailable', {'kind': Required["Literal['unavailable']"], 'runId': Required['RunId'], 'reason': Required["Literal['pending', 'revoked', 'erased']"]})

PresentationUpgradeRequired = TypedDict('PresentationUpgradeRequired', {'kind': Required["Literal['upgrade_required']"], 'runId': Required['RunId'], 'admission': Required['CompatibilityRejected']})

PriceAcceptance: TypeAlias = 'Union[QuoteAcceptance, SpendingAcceptance, FreeAcceptance, PerformancePlayerTurnQuoteAcceptanceV1]'

PrincipalAudience = TypedDict('PrincipalAudience', {'kind': Required["Literal['principal_only']"], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'audienceRevision': Required['Counter']})

PrincipalId: TypeAlias = 'str'

PrincipalReadScope = TypedDict('PrincipalReadScope', {'kind': Required["Literal['principal']"], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'purpose': Required['Purpose'], 'permissions': Required['list[Permission]'], 'governanceRevision': Required['GovernanceRevision']})

PrivateActorContextPack = TypedDict('PrivateActorContextPack', {'role': Required["Literal['actor']"], 'contextId': Required['ContextId'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'readScope': Required['CharacterReadScope'], 'outputAudience': Required['CharacterAudience'], 'worldPerception': Required['WorldPerception'], 'acquisitions': Required['list[KnowledgeAcquisition]'], 'evidenceGroups': Required['list[EvidenceGroup]'], 'memoryRecords': Required['list[Union[MemoryRecord, BranchForkInheritedMemoryV1]]'], 'profileSlice': Required['ProfileSlice'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'delta': Required['ContextDelta'], 'contextReceipt': Required['ContextReceipt'], 'projectionKind': Required["Literal['private']"], 'contentProjection': NotRequired['Union[PlaytestContextProjectionV5, ApprovedExperimentContextProjectionV1, ApprovedExperimentContextProjectionV2]'], 'characterBootstrap': NotRequired['CharacterBootstrapProjectionV1'], 'inheritedSourceLineage': NotRequired['list[BranchForkInheritedSourceV1]']})

PrivatePersonaSourceBodyV1 = TypedDict('PrivatePersonaSourceBodyV1', {'schemaVersion': Required["Literal['1']"], 'contextPack': Required['PersonaLearningPublicActorContextV1'], 'result': Required['RuntimePrivatePersonaResultV1'], 'executionSourceManifest': Required['SourceManifest']})

PrivatePlaytestCompatibilityRequirements = TypedDict('PrivatePlaytestCompatibilityRequirements', {'minReaderProtocol': Required["Literal['1']"], 'presentationSchemaVersion': Required["Literal['1']"], 'requiredCueKinds': Required["list[Literal['scene', 'dialogue', 'expression', 'gesture']]"], 'decisionSemantics': Required["Literal['core_validated_idempotent_v1']"], 'approvedFallbackSemanticIdentity': Required["Literal['sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb']"]})

PrivatePlaytestCompatibilityRequirementsV2 = TypedDict('PrivatePlaytestCompatibilityRequirementsV2', {'minReaderProtocol': Required["Literal['1']"], 'presentationSchemaVersion': Required["Literal['1']"], 'requiredCueKinds': Required["list[Literal['scene', 'dialogue', 'expression', 'gesture', 'interaction']]"], 'decisionSemantics': Required["Literal['core_validated_idempotent_v1']"], 'approvedFallbackSemanticIdentity': Required["Literal['sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb']"]})

PrivatePlaytestCompatibilityRequirementsV5 = TypedDict('PrivatePlaytestCompatibilityRequirementsV5', {'minReaderProtocol': Required["Literal['1']"], 'presentationSchemaVersion': Required["Literal['1']"], 'requiredCueKinds': Required["list[Literal['scene', 'dialogue', 'expression', 'gesture', 'interaction']]"], 'decisionSemantics': Required["Literal['core_validated_idempotent_v1']"], 'approvedFallbackSemanticIdentity': Required["Literal['sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb']"]})

PrivatePlaytestCompilerPolicy: TypeAlias = "Literal['dreamecho.private_playtest.public_projection.v1']"

PrivatePlaytestCompilerPolicyV2: TypeAlias = "Literal['dreamecho.private_playtest.public_projection.v2']"

PrivatePlaytestCompilerPolicyV3: TypeAlias = "Literal['dreamecho.private_playtest.public_projection.v3']"

PrivatePlaytestCompilerPolicyV4: TypeAlias = "Literal['dreamecho.private_playtest.public_projection.v4']"

PrivatePlaytestCompilerPolicyV5: TypeAlias = "Literal['dreamecho.private_playtest.public_projection.v5']"

PrivatePlaytestContentOrigin = TypedDict('PrivatePlaytestContentOrigin', {'kind': Required["Literal['private_playtest_content']"], 'contentOwner': Required['PrivatePlaytestContentOwner'], 'grantId': Required['PrivatePlaytestGrantId'], 'issuedGrantRevision': Required['Literal[1]'], 'version': Required['PrivatePlaytestVersionMetadata']})

PrivatePlaytestContentOwner = TypedDict('PrivatePlaytestContentOwner', {'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['str']})

PrivatePlaytestContentVersionInput = TypedDict('PrivatePlaytestContentVersionInput', {'kind': Required["Literal['dreamecho.private_playtest.content_version.v1']"], 'contentOwner': Required['PrivatePlaytestContentOwner'], 'worldVersionId': Required['PrivatePlaytestWorldVersionId'], 'contentRevision': Required['ContentRevisionMetadata'], 'compilerPolicy': Required['SupportedPrivatePlaytestCompilerPolicy'], 'projectionHash': Required['Hash'], 'castHash': Required['Hash'], 'capabilityHash': Required['Hash']})

PrivatePlaytestDescriptor: TypeAlias = 'Union[PrivatePlaytestDescriptorAvailable, PrivatePlaytestDescriptorUnavailable]'

PrivatePlaytestDescriptorAvailable = TypedDict('PrivatePlaytestDescriptorAvailable', {'kind': Required["Literal['available']"], 'grant': Required['PrivatePlaytestGrantMetadata'], 'grantRevision': Required['Literal[1]'], 'etag': Required['PrivatePlaytestGrantEntityTag'], 'compatibilityRequirements': Required['Union[PrivatePlaytestCompatibilityRequirements, PrivatePlaytestCompatibilityRequirementsV2]']})

PrivatePlaytestDescriptorUnavailable = TypedDict('PrivatePlaytestDescriptorUnavailable', {'kind': Required["Literal['unavailable']"], 'grantId': Required['PrivatePlaytestGrantId']})

PrivatePlaytestDevelopmentOnlyDetails = TypedDict('PrivatePlaytestDevelopmentOnlyDetails', {'reason': Required["Literal['private_playtest_development_only']"]})

PrivatePlaytestEntryAvailable = TypedDict('PrivatePlaytestEntryAvailable', {'kind': Required["Literal['available']"], 'binding': Required['PrivatePlaytestEntryBinding'], 'worldRevision': Required['Counter'], 'projection': Required['SupportedPublicPlaytestProjection'], 'ingressSource': Required['SourceRef'], 'sourceManifest': Required['PrivatePlaytestEntryManifest'], 'watermark': Required['SourceWatermark'], 'readScope': Required['PublicSceneReadScope'], 'outputAudience': Required['PublicAudience'], 'lease': Required['PrivatePlaytestEntryLease'], 'publicChoiceState': NotRequired['PrivatePlaytestPublicChoiceStateV1'], 'publicSceneState': NotRequired['PrivatePlaytestPublicSceneStateV1']})

PrivatePlaytestEntryBinding = TypedDict('PrivatePlaytestEntryBinding', {'kind': Required["Literal['private_playtest']"], 'bindingHash': Required['Hash'], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'origin': Required['PrivatePlaytestContentOrigin'], 'contentVersion': Required['Hash'], 'ingress': Required['PrivatePlaytestIngressSourceIdentity']})

PrivatePlaytestEntryBindingHashInput = TypedDict('PrivatePlaytestEntryBindingHashInput', {'kind': Required["Literal['dreamecho.private_playtest.entry_binding.v1']"], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'origin': Required['PrivatePlaytestContentOrigin'], 'contentVersion': Required['Hash'], 'ingress': Required['PrivatePlaytestIngressSourceIdentity']})

PrivatePlaytestEntryLease = TypedDict('PrivatePlaytestEntryLease', {'kind': Required["Literal['owner_bound']"], 'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'authorizationVersion': Required['PositiveCounter'], 'entryBindingHash': Required['Hash'], 'sourceManifestHash': Required['Hash'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

PrivatePlaytestEntryManifest = TypedDict('PrivatePlaytestEntryManifest', {'manifestHash': Required['Hash'], 'sources': Required['list[SourceRef]'], 'governanceRevision': Required['GovernanceRevision']})

PrivatePlaytestEntryUnavailable = TypedDict('PrivatePlaytestEntryUnavailable', {'kind': Required["Literal['unavailable']"], 'instanceId': Required['InstanceId']})

PrivatePlaytestEtagConflictDetails = TypedDict('PrivatePlaytestEtagConflictDetails', {'reason': Required["Literal['private_playtest_etag_conflict']"]})

PrivatePlaytestGrantAvailability: TypeAlias = 'Union[PrivatePlaytestGrantAvailable, PrivatePlaytestGrantUnavailable]'

PrivatePlaytestGrantAvailable = TypedDict('PrivatePlaytestGrantAvailable', {'availability': Required["Literal['available']"], 'grantRevision': Required['Literal[1]'], 'etag': Required['PrivatePlaytestGrantEntityTag']})

PrivatePlaytestGrantConsumedDetails = TypedDict('PrivatePlaytestGrantConsumedDetails', {'reason': Required["Literal['private_playtest_grant_consumed']"]})

PrivatePlaytestGrantCreateFingerprintInput = TypedDict('PrivatePlaytestGrantCreateFingerprintInput', {'kind': Required["Literal['dreamecho.private_playtest.grant.create.v1']"], 'targetId': Required['PackageId'], 'request': Required['CreatePrivatePlaytestGrantRequest']})

PrivatePlaytestGrantCreationReadQuery = TypedDict('PrivatePlaytestGrantCreationReadQuery', {'operationType': Required["Literal['playtest.grant.create']"], 'targetId': Required['PackageId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PrivatePlaytestGrantCreationReceipt = TypedDict('PrivatePlaytestGrantCreationReceipt', {'operationType': Required["Literal['playtest.grant.create']"], 'targetId': Required['PackageId'], 'operationId': Required['OperationId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'grant': Required['PrivatePlaytestGrantMetadata'], 'grantRevision': Required['Literal[1]'], 'etag': Required['PrivatePlaytestGrantEntityTag'], 'createdAt': Required['UtcTimestamp']})

PrivatePlaytestGrantEntityTag: TypeAlias = 'str'

PrivatePlaytestGrantEtagInput = TypedDict('PrivatePlaytestGrantEtagInput', {'kind': Required["Literal['dreamecho.private_playtest.grant_etag.v1']"], 'grant': Required['PrivatePlaytestGrantMetadata'], 'grantRevision': Required['Literal[1, 2]']})

PrivatePlaytestGrantId: TypeAlias = 'str'

PrivatePlaytestGrantMetadata = TypedDict('PrivatePlaytestGrantMetadata', {'grantId': Required['PrivatePlaytestGrantId'], 'version': Required['PrivatePlaytestVersionMetadata'], 'viewerBindingHash': Required['Hash'], 'createdAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'limits': Required['SupportedPrivatePlaytestLimits']})

PrivatePlaytestGrantOriginalReadQuery: TypeAlias = 'Union[PrivatePlaytestGrantCreationReadQuery, PrivatePlaytestGrantRevocationReadQuery]'

PrivatePlaytestGrantOriginalReadResult: TypeAlias = 'Union[PrivatePlaytestGrantWrite, PrivatePlaytestOriginalNotLocated]'

PrivatePlaytestGrantReceipt: TypeAlias = 'Union[PrivatePlaytestGrantCreationReceipt, PrivatePlaytestGrantRevocationReceipt]'

PrivatePlaytestGrantRevocationReadQuery = TypedDict('PrivatePlaytestGrantRevocationReadQuery', {'operationType': Required["Literal['playtest.grant.revoke']"], 'targetId': Required['PrivatePlaytestGrantId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PrivatePlaytestGrantRevocationReceipt = TypedDict('PrivatePlaytestGrantRevocationReceipt', {'operationType': Required["Literal['playtest.grant.revoke']"], 'targetId': Required['PrivatePlaytestGrantId'], 'operationId': Required['OperationId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'grant': Required['PrivatePlaytestGrantMetadata'], 'etag': Required['PrivatePlaytestGrantEntityTag'], 'createdAt': Required['UtcTimestamp'], 'previousGrantRevision': Required['Literal[1]'], 'grantRevision': Required['Literal[2]'], 'ifMatch': Required['PrivatePlaytestGrantEntityTag']})

PrivatePlaytestGrantRevokeFingerprintInput = TypedDict('PrivatePlaytestGrantRevokeFingerprintInput', {'kind': Required["Literal['dreamecho.private_playtest.grant.revoke.v1']"], 'targetId': Required['PrivatePlaytestGrantId'], 'request': Required['RevokePrivatePlaytestGrantRequest'], 'ifMatch': Required['PrivatePlaytestGrantEntityTag']})

PrivatePlaytestGrantUnavailable = TypedDict('PrivatePlaytestGrantUnavailable', {'availability': Required["Literal['unavailable']"]})

PrivatePlaytestGrantWrite = TypedDict('PrivatePlaytestGrantWrite', {'kind': Required["Literal['located']"], 'receipt': Required['PrivatePlaytestGrantReceipt'], 'availability': Required['PrivatePlaytestGrantAvailability']})

PrivatePlaytestIngress = TypedDict('PrivatePlaytestIngress', {'sourceKind': Required['PrivatePlaytestIngressSourceKind'], 'source': Required['SourceRef'], 'origin': Required['PrivatePlaytestContentOrigin']})

PrivatePlaytestIngressSourceIdentity = TypedDict('PrivatePlaytestIngressSourceIdentity', {'sourceId': Required['SourceId'], 'sourceRevision': Required['Literal[1]'], 'contentHash': Required['Hash']})

PrivatePlaytestIngressSourceKind: TypeAlias = "Literal['content_playtest_projection']"

PrivatePlaytestInitialWorldInstance = TypedDict('PrivatePlaytestInitialWorldInstance', {'instanceId': Required['InstanceId'], 'contentVersion': Required['Hash'], 'rootBranchId': Required['BranchId'], 'revision': Required['Literal[0]'], 'createdAt': Required['UtcTimestamp']})

PrivatePlaytestLimitDetails = TypedDict('PrivatePlaytestLimitDetails', {'reason': Required["Literal['private_playtest_limit']"], 'limit': Required["Literal['world_instances', 'root_branches', 'accepted_turns', 'version_grants', 'ancestor_grants', 'ancestors', 'dag_nodes', 'dag_edges', 'dag_fanout', 'dag_depth']"], 'maximum': Required['PositiveCounter']})

PrivatePlaytestLimits = TypedDict('PrivatePlaytestLimits', {'grantDurationSeconds': Required['Literal[600]'], 'maxWorldInstances': Required['Literal[1]'], 'maxRootBranches': Required['Literal[1]'], 'maxAcceptedTurns': Required['Literal[16]'], 'maxProjectionBytes': Required['Literal[65536]'], 'maxActors': Required['Literal[2]'], 'maxScenes': Required['Literal[1]']})

PrivatePlaytestLimitsV4 = TypedDict('PrivatePlaytestLimitsV4', {'grantDurationSeconds': Required['Literal[600]'], 'maxWorldInstances': Required['Literal[1]'], 'maxRootBranches': Required['Literal[1]'], 'maxAcceptedTurns': Required['Literal[16]'], 'maxProjectionBytes': Required['Literal[65536]'], 'maxActors': Required['Literal[2]'], 'maxScenes': Required['Literal[2]']})

PrivatePlaytestLimitsV5 = TypedDict('PrivatePlaytestLimitsV5', {'grantDurationSeconds': Required['Literal[600]'], 'maxWorldInstances': Required['Literal[1]'], 'maxRootBranches': Required['Literal[1]'], 'maxAcceptedTurns': Required['Literal[16]'], 'maxProjectionBytes': Required['Literal[262144]'], 'maxActors': Required['Literal[10]'], 'maxScenes': Required['Literal[50]']})

PrivatePlaytestOriginalNotLocated = TypedDict('PrivatePlaytestOriginalNotLocated', {'kind': Required["Literal['not_located']"], 'resultIsNoncommitProof': Required['Literal[False]']})

PrivatePlaytestPairingBindingInput = TypedDict('PrivatePlaytestPairingBindingInput', {'kind': Required["Literal['dreamecho.private_playtest.pairing_binding.v1']"], 'tenantId': Required['TenantId'], 'region': Required['str'], 'issuerPrincipalId': Required['PrincipalId'], 'viewerPrincipalId': Required['PrincipalId'], 'pairingConfigurationHash': Required['Hash'], 'coreLogin': Required['str'], 'issuerMembershipId': Required['str'], 'viewerMembershipId': Required['str']})

PrivatePlaytestPublicChoiceStateV1 = TypedDict('PrivatePlaytestPublicChoiceStateV1', {'decisionPointId': Required['DecisionPointId'], 'characterId': Required['CharacterId'], 'metric': Required["Literal['trust']"], 'value': Required['int'], 'metricRevision': Required['int'], 'resolved': Required['bool']})

PrivatePlaytestPublicSceneStateV1 = TypedDict('PrivatePlaytestPublicSceneStateV1', {'sceneId': Required['SceneId'], 'title': Required['str'], 'presentationSceneId': Required['SceneId'], 'worldRevision': Required['Counter']})

PrivatePlaytestUnavailableDetails = TypedDict('PrivatePlaytestUnavailableDetails', {'reason': Required["Literal['private_playtest_unavailable']"]})

PrivatePlaytestUnsupportedContentDetails = TypedDict('PrivatePlaytestUnsupportedContentDetails', {'reason': Required["Literal['private_playtest_unsupported_content']"], 'violation': Required["Literal['scene_count', 'actor_count', 'media', 'initial_knowledge', 'gameplay', 'fallback', 'projection_size', 'locale']"]})

PrivatePlaytestVersionMetadata = TypedDict('PrivatePlaytestVersionMetadata', {'worldVersionId': Required['PrivatePlaytestWorldVersionId'], 'contentRevision': Required['ContentRevisionMetadata'], 'compilerPolicy': Required['SupportedPrivatePlaytestCompilerPolicy'], 'projectionHash': Required['Hash'], 'castHash': Required['Hash'], 'capabilityHash': Required['Hash'], 'contentVersion': Required['Hash']})

PrivatePlaytestViewerBindingHashInput = TypedDict('PrivatePlaytestViewerBindingHashInput', {'kind': Required["Literal['dreamecho.private_playtest.viewer_binding.v1']"], 'pairing': Required['PrivatePlaytestPairingBindingInput'], 'issuerControlRevision': Required['PositiveCounter'], 'viewerControlRevision': Required['PositiveCounter'], 'issuerSessionEpoch': Required['Counter'], 'viewerSessionEpoch': Required['Counter'], 'issuerAuthorizationVersion': Required['PositiveCounter'], 'viewerAuthorizationVersion': Required['PositiveCounter'], 'issuerAuthorityGeneration': Required['PositiveCounter'], 'viewerAuthorityGeneration': Required['PositiveCounter']})

PrivatePlaytestWorldCreateFingerprintInput = TypedDict('PrivatePlaytestWorldCreateFingerprintInput', {'kind': Required["Literal['dreamecho.private_playtest.world.create.v1']"], 'targetId': Required['PrivatePlaytestGrantId'], 'request': Required['CreatePrivatePlaytestWorldRequest']})

PrivatePlaytestWorldCreationReceipt = TypedDict('PrivatePlaytestWorldCreationReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['playtest.world.create']"], 'targetId': Required['PrivatePlaytestGrantId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'instance': Required['PrivatePlaytestInitialWorldInstance'], 'entryBinding': Required['PrivatePlaytestEntryBinding'], 'createdAt': Required['UtcTimestamp']})

PrivatePlaytestWorldLocated = TypedDict('PrivatePlaytestWorldLocated', {'kind': Required["Literal['located']"], 'receipt': Required['PrivatePlaytestWorldCreationReceipt'], 'entryView': Required['WorldEntryView']})

PrivatePlaytestWorldOriginalReadQuery = TypedDict('PrivatePlaytestWorldOriginalReadQuery', {'operationType': Required["Literal['playtest.world.create']"], 'targetId': Required['PrivatePlaytestGrantId'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PrivatePlaytestWorldOriginalReadResult: TypeAlias = 'Union[PrivatePlaytestWorldLocated, PrivatePlaytestOriginalNotLocated]'

PrivatePlaytestWorldVersionId: TypeAlias = 'str'

ProbeCycleId: TypeAlias = 'str'

ProblemDetails = TypedDict('ProblemDetails', {'type': Required['str'], 'title': Required['str'], 'status': Required['Literal[400, 401, 403, 404, 409, 410, 412, 422, 428, 429, 500, 503]'], 'errorCode': Required['ErrorCode'], 'requestId': Required['RequestId'], 'retryable': Required['bool'], 'details': Required['Union[EmptyErrorDetails, RevisionConflictDetails, ValidationErrorDetails, UnknownOutcomeDetails, RetryDetails, ContentDraftSizeDetails, ContentDraftValidationDetails, ContentDraftSuppressionDetails, ContentDraftEtagConflictDetails, ContentDraftRevisionExhaustedDetails, ProfileRevisionConflictDetails, ProfileCounterExhaustedDetails, ProfileStateUnavailableDetails, ProfileFactNotActiveDetails, CharacterAssetInvalidDetails, CharacterCursorInvalidDetails, CharacterAssetArchivedDetails, ContentCursorInvalidDetails, CharacterCatalogExhaustedDetails, PrivatePlaytestUnavailableDetails, PrivatePlaytestUnsupportedContentDetails, PrivatePlaytestLimitDetails, PrivatePlaytestEtagConflictDetails, PrivatePlaytestGrantConsumedDetails, PrivatePlaytestDevelopmentOnlyDetails, PublicationEvidenceRequiredDetailsV1, ApprovedExperimentUnsupportedDetailsV1, ApprovedRoleConsentRequiredDetailsV1]']})

ProductId: TypeAlias = 'str'

ProfileBooleanValue = TypedDict('ProfileBooleanValue', {'kind': Required["Literal['boolean']"], 'value': Required['bool']})

ProfileCandidateProposal = TypedDict('ProfileCandidateProposal', {'kind': Required["Literal['profile_candidate']"], 'fact': Required['ProfileFact']})

ProfileChoiceValue = TypedDict('ProfileChoiceValue', {'kind': Required["Literal['choice']"], 'value': Required["Literal['text', 'voice', 'brief', 'detailed', 'slow', 'balanced', 'fast', 'exploration', 'direct', 'reduced', 'full']"]})

ProfileControlRequest = TypedDict('ProfileControlRequest', {'scope': Required['ProfileControlTarget'], 'facet': Required["Literal['address', 'language', 'response_length', 'input_mode', 'story_pace', 'exploration', 'challenge', 'animation', 'current_goal', 'relationship_impression', 'all']"], 'mode': Required["Literal['forget_conclusion', 'exclude_sources', 'disable_future_learning', 'close_purpose']"], 'sourceIds': Required['list[SourceId]'], 'purpose': Required['Purpose'], 'expectedProfileRevision': Required['Counter']})

ProfileControlResponse = TypedDict('ProfileControlResponse', {'suppression': Required['ProfileSuppression'], 'profileRevision': Required['Counter'], 'governanceRevision': Required['GovernanceRevision']})

ProfileControlTarget: TypeAlias = 'Union[CurrentPrincipalProfileControlTarget, StoryProfileControlTarget, CharacterProfileControlTarget]'

ProfileCorrectionFingerprintInput = TypedDict('ProfileCorrectionFingerprintInput', {'kind': Required["Literal['dreamecho.profile.explicit_preference.correct.v1']"], 'request': Required['ProfileCorrectionRequest']})

ProfileCorrectionReadQuery = TypedDict('ProfileCorrectionReadQuery', {'operationType': Required["Literal['profile.correct']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

ProfileCorrectionReceipt = TypedDict('ProfileCorrectionReceipt', {'operationId': Required['OperationId'], 'operationType': Required["Literal['profile.correct']"], 'targetId': Required["Literal['current-user-preferences']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousProfileRevision': Required['Counter'], 'profileRevision': Required['PositiveCounter'], 'factId': Required['FactId'], 'sourceId': Required['SourceId'], 'sourceRevision': Required['Literal[1]'], 'supersededFactIds': Required['list[FactId]'], 'suppressionIds': Required['list[SuppressionId]'], 'createdAt': Required['UtcTimestamp']})

ProfileCorrectionRequest = TypedDict('ProfileCorrectionRequest', {'factId': Required['FactId'], 'expectedProfileRevision': Required['Counter'], 'replacementValue': Required['ExplicitAddressValue'], 'reason': Required["Literal['inaccurate', 'outdated']"]})

ProfileCorrectionResponse: TypeAlias = 'ProfileCorrectionReceipt'

ProfileCounterExhaustedDetails = TypedDict('ProfileCounterExhaustedDetails', {'reason': Required["Literal['counter_exhausted']"], 'counter': Required["Literal['profileRevision', 'sourceSequence', 'scopeRevision', 'sourceEpoch', 'deletionEpoch', 'suppressionEpoch', 'purposeControlRevision', 'permissionRevision']"], 'maximum': Required['Literal[9007199254740991]']})

ProfileFact: TypeAlias = 'Union[UserPreferenceFact, PlayerPersonaFact, CharacterPerspectiveFact]'

ProfileFactNotActiveDetails = TypedDict('ProfileFactNotActiveDetails', {'reason': Required["Literal['fact_not_active']"]})

ProfileId: TypeAlias = 'str'

ProfileRevisionConflictDetails = TypedDict('ProfileRevisionConflictDetails', {'reason': Required["Literal['profile_revision_conflict']"]})

ProfileSlice = TypedDict('ProfileSlice', {'profileRevision': Required['Counter'], 'readScope': Required['ReadScope'], 'audience': Required['OutputAudience'], 'purpose': Required['Purpose'], 'facts': Required['list[ProfileFact]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'delta': Required['ContextDelta'], 'governanceRevision': Required['GovernanceRevision']})

ProfileStateUnavailableDetails = TypedDict('ProfileStateUnavailableDetails', {'reason': Required["Literal['unmigrated_account', 'governance_not_ready', 'unsupported_view_or_scope']"]})

ProfileSuppression = TypedDict('ProfileSuppression', {'suppressionId': Required['SuppressionId'], 'principalId': Required['PrincipalId'], 'scope': Required['ReadScope'], 'facet': Required["Literal['address', 'language', 'response_length', 'input_mode', 'story_pace', 'exploration', 'challenge', 'animation', 'current_goal', 'relationship_impression', 'all']"], 'mode': Required["Literal['forget_conclusion', 'exclude_sources', 'disable_future_learning', 'close_purpose']"], 'excludedSourceRefs': Required['list[SourceRef]'], 'supersededFactIds': Required['list[FactId]'], 'policyVersion': Required['Hash'], 'effectiveAt': Required['UtcTimestamp'], 'intakeCutoff': Required['SourceWatermark'], 'suppressionEpoch': Required['Counter'], 'governanceRevision': Required['GovernanceRevision'], 'lifecycle': Required["Literal['active', 'released']"]})

ProfileTextValue = TypedDict('ProfileTextValue', {'kind': Required["Literal['text']"], 'text': Required['str']})

ProfileValue: TypeAlias = 'Union[ProfileTextValue, ProfileChoiceValue, ProfileBooleanValue]'

ProfileView: TypeAlias = 'Union[UserPreferenceView, PlayerPersonaView, CharacterPerspectiveView]'

ProfileViewKind: TypeAlias = "Literal['user_preference', 'player_persona', 'character_perspective']"

ProposalAdmission = TypedDict('ProposalAdmission', {'candidateId': Required['CandidateId'], 'proposalDigest': Required['Hash'], 'status': Required["Literal['validated']"], 'preparedCommit': Required['PreparedCommit']})

ProposalItem: TypeAlias = 'Union[DialogueProposal, ActionProposal, MemoryCandidateProposal, ProfileCandidateProposal, PresentationIntentProposal]'

ProviderBillingAuthorCallV1 = TypedDict('ProviderBillingAuthorCallV1', {'schemaVersion': Required['SchemaVersion'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['Region'], 'providerCallId': Required['ProviderCallId'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerIdempotencyKey': Required['str'], 'requestHash': Required['Hash'], 'supplierCurrency': Required['str'], 'supplierUpperBoundMinor': Required['CreditUnits'], 'consumedAt': Required['UtcTimestamp'], 'origin': Required["Literal['author']"], 'operationId': Required['PerformanceOwnerOperationId']})

ProviderBillingAuthoritySnapshotV1 = TypedDict('ProviderBillingAuthoritySnapshotV1', {'AuthorityID': Required['str'], 'Revision': Required['int'], 'ConfigurationHash': Required['Hash'], 'EndpointBindingHash': Required['Hash'], 'Issuer': Required['str'], 'Audience': Required["Literal['dreamecho.core.supplier_cost.v1']"], 'KeyID': Required['str'], 'PublicKeyHash': Required['Hash'], 'SupplierKey': Required['str'], 'BillingAccountKey': Required['str'], 'ProviderIdentity': Required['str'], 'Currency': Required['str'], 'MinorExponent': Required['int'], 'ValidFrom': Required['UtcTimestamp'], 'ValidUntil': Required['UtcTimestamp']})

ProviderBillingBindingV1 = TypedDict('ProviderBillingBindingV1', {'call': Required['ProviderBillingCallV1'], 'supplierKey': Required['str'], 'billingAccountKey': Required['str']})

ProviderBillingBridgeConfigV1 = TypedDict('ProviderBillingBridgeConfigV1', {'authorityId': Required['str'], 'endpoint': Required['str'], 'issuer': Required['str'], 'keyId': Required['str'], 'supplierKey': Required['str'], 'billingAccountKey': Required['str'], 'providerIdentity': Required['str'], 'currency': Required['str'], 'minorExponent': Required['int'], 'credentialReference': Required['str'], 'credentialGeneration': Required['int'], 'publicKey': Required['str'], 'developmentLoopback': Required['bool']})

ProviderBillingCallV1: TypeAlias = 'Union[ProviderBillingWorldCallV1, ProviderBillingAuthorCallV1, ProviderBillingPlayerMediaCallV1, ProviderBillingCapabilityCallV2]'

ProviderBillingCapabilityCallV2 = TypedDict('ProviderBillingCapabilityCallV2', {'schemaVersion': Required['SchemaVersion'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['Region'], 'providerCallId': Required['ProviderCallId'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerIdempotencyKey': Required['str'], 'requestHash': Required['Hash'], 'supplierCurrency': Required['str'], 'supplierUpperBoundMinor': Required['CreditUnits'], 'consumedAt': Required['UtcTimestamp'], 'origin': Required["Literal['capability_execution']"], 'operationId': Required['PerformanceOwnerOperationId'], 'capabilityExecution': Required['CapabilityBillingSourceV2']})

ProviderBillingCommandV1 = TypedDict('ProviderBillingCommandV1', {'commandId': Required['str'], 'call': Required['ProviderBillingCallV1'], 'authority': Required['ProviderBillingAuthoritySnapshotV1'], 'phase': Required["Literal['FETCHING', 'STAGED', 'APPLYING', 'APPLIED', 'FETCH_FAILED']"], 'envelope': Required['Union[str, None]'], 'evidenceHash': Required['Union[Hash, None]'], 'result': Required['Union[ProviderBillingWriteResultV1, None]'], 'createdAt': Required['UtcTimestamp']})

ProviderBillingEnvelopeV1 = TypedDict('ProviderBillingEnvelopeV1', {'schemaVersion': Required['SchemaVersion'], 'evidence': Required['ProviderBillingEvidenceV1'], 'signature': Required['str']})

ProviderBillingEvidenceV1: TypeAlias = 'Union[ProviderBillingPendingEvidenceV1, ProviderBillingFinalEvidenceV1]'

ProviderBillingFinalEvidenceV1 = TypedDict('ProviderBillingFinalEvidenceV1', {'schemaVersion': Required['SchemaVersion'], 'kind': Required["Literal['dreamecho.supplier_cost.lookup.v1']"], 'issuer': Required['str'], 'audience': Required["Literal['dreamecho.core.supplier_cost.v1']"], 'keyId': Required['str'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'binding': Required['ProviderBillingBindingV1'], 'state': Required["Literal['final']"], 'invoice': Required['ProviderBillingInvoiceItemV1']})

ProviderBillingInvoiceItemV1 = TypedDict('ProviderBillingInvoiceItemV1', {'invoiceId': Required['str'], 'itemId': Required['str'], 'documentHash': Required['Hash'], 'currency': Required['str'], 'amountMinor': Required['CreditUnits'], 'minorExponent': Required['int'], 'noFurtherCost': Required['Literal[True]'], 'billedAt': Required['UtcTimestamp']})

ProviderBillingLookupRequestV1 = TypedDict('ProviderBillingLookupRequestV1', {'schemaVersion': Required['SchemaVersion'], 'kind': Required["Literal['dreamecho.supplier_cost.lookup.v1']"], 'audience': Required["Literal['dreamecho.core.supplier_cost.v1']"], 'binding': Required['ProviderBillingBindingV1']})

ProviderBillingPendingEvidenceV1 = TypedDict('ProviderBillingPendingEvidenceV1', {'schemaVersion': Required['SchemaVersion'], 'kind': Required["Literal['dreamecho.supplier_cost.lookup.v1']"], 'issuer': Required['str'], 'audience': Required["Literal['dreamecho.core.supplier_cost.v1']"], 'keyId': Required['str'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'binding': Required['ProviderBillingBindingV1'], 'state': Required["Literal['pending']"]})

ProviderBillingPlayerMediaCallV1 = TypedDict('ProviderBillingPlayerMediaCallV1', {'schemaVersion': Required['SchemaVersion'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['Region'], 'providerCallId': Required['ProviderCallId'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerIdempotencyKey': Required['str'], 'requestHash': Required['Hash'], 'supplierCurrency': Required['str'], 'supplierUpperBoundMinor': Required['CreditUnits'], 'consumedAt': Required['UtcTimestamp'], 'origin': Required["Literal['player_media']"], 'operationId': Required['PerformanceOwnerOperationId']})

ProviderBillingWorldCallV1 = TypedDict('ProviderBillingWorldCallV1', {'schemaVersion': Required['SchemaVersion'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['Region'], 'providerCallId': Required['ProviderCallId'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerIdempotencyKey': Required['str'], 'requestHash': Required['Hash'], 'supplierCurrency': Required['str'], 'supplierUpperBoundMinor': Required['CreditUnits'], 'consumedAt': Required['UtcTimestamp'], 'origin': Required["Literal['world']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'turnId': Required['TurnId'], 'runId': Required['RunId']})

ProviderBillingWriteResultV1 = TypedDict('ProviderBillingWriteResultV1', {'providerCallId': Required['ProviderCallId'], 'evidenceHash': Required['Hash'], 'state': Required["Literal['known', 'reconciling', 'disputed']"], 'replayed': Required['bool']})

ProviderBuiltinVoiceAuthorizationId: TypeAlias = 'str'

ProviderBuiltinVoiceBindingV1 = TypedDict('ProviderBuiltinVoiceBindingV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'requestFingerprint': Required['Hash'], 'voiceGrantId': Required['PerformanceVoiceGrantId'], 'source': Required['PlayerMediaSourceSelectorV1'], 'origin': Required['ProviderBuiltinVoicePublicOriginV1'], 'licenseProvenanceHash': Required['Hash'], 'validUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceCatalogId: TypeAlias = 'str'

ProviderBuiltinVoiceCatalogListV1: TypeAlias = 'list[ProviderBuiltinVoiceCatalogOptionV1]'

ProviderBuiltinVoiceCatalogOptionV1 = TypedDict('ProviderBuiltinVoiceCatalogOptionV1', {'catalogVoiceId': Required['ProviderBuiltinVoiceCatalogId'], 'catalogRevision': Required['Literal[1]'], 'displayName': Required['str'], 'locale': Required['str'], 'origin': Required['ProviderBuiltinVoicePublicOriginV1']})

ProviderBuiltinVoiceCatalogRequestV1 = TypedDict('ProviderBuiltinVoiceCatalogRequestV1', {'schemaVersion': Required["Literal['1']"], 'source': Required['PlayerMediaSourceSelectorV1']})

ProviderBuiltinVoiceCommandV1 = TypedDict('ProviderBuiltinVoiceCommandV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'requestFingerprint': Required['Hash'], 'submissionId': Required['ProviderBuiltinVoiceSubmissionId'], 'state': Required["Literal['pending_review', 'approved', 'rejected', 'withdrawn', 'erasure_requested']"], 'origin': Required['Union[ProviderBuiltinVoiceOriginV1, None]'], 'physicalState': Required["Literal['NOT_REQUESTED', 'PENDING']"], 'createdAt': Required['UtcTimestamp']})

ProviderBuiltinVoiceLifecycleRequestV1 = TypedDict('ProviderBuiltinVoiceLifecycleRequestV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'submissionId': Required['ProviderBuiltinVoiceSubmissionId'], 'licenseOwnerPrincipalId': Required['PrincipalId'], 'action': Required["Literal['withdraw', 'erase']"]})

ProviderBuiltinVoiceListRequestV1 = TypedDict('ProviderBuiltinVoiceListRequestV1', {'schemaVersion': Required["Literal['1']"]})

ProviderBuiltinVoiceOriginV1 = TypedDict('ProviderBuiltinVoiceOriginV1', {'kind': Required["Literal['provider_builtin']"], 'catalogVoiceId': Required['ProviderBuiltinVoiceCatalogId'], 'catalogRevision': Required['Literal[1]'], 'submissionId': Required['ProviderBuiltinVoiceSubmissionId'], 'submissionHash': Required['Hash'], 'licenseOwnerPrincipalId': Required['PrincipalId'], 'reviewerPrincipalId': Required['PrincipalId'], 'reviewId': Required['ProviderBuiltinVoiceReviewId'], 'reviewEvidenceHash': Required['Hash'], 'licenseId': Required['MediaLicenseIdV1'], 'licenseVersion': Required['Hash'], 'licenseTextHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'providerVoiceKey': Required['str'], 'rights': Required['ProviderBuiltinVoiceRightsV1'], 'validUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceOriginalRequestV1 = TypedDict('ProviderBuiltinVoiceOriginalRequestV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'requestFingerprint': Required['Hash']})

ProviderBuiltinVoicePhysicalStatusV1 = TypedDict('ProviderBuiltinVoicePhysicalStatusV1', {'schemaVersion': Required["Literal['1']"], 'submissionId': Required['ProviderBuiltinVoiceSubmissionId'], 'eraseRequested': Required['bool'], 'physicalState': Required["Literal['NOT_REQUESTED', 'PENDING', 'COMPLETE']"], 'targetCount': Required['int'], 'pendingCount': Required['int']})

ProviderBuiltinVoicePublicOriginV1 = TypedDict('ProviderBuiltinVoicePublicOriginV1', {'kind': Required["Literal['provider_builtin']"], 'catalogVoiceId': Required['ProviderBuiltinVoiceCatalogId'], 'catalogRevision': Required['Literal[1]'], 'licenseProvenanceHash': Required['Hash'], 'validUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceReviewBackendListV1: TypeAlias = 'list[ProviderBuiltinVoiceReviewBackendV1]'

ProviderBuiltinVoiceReviewBackendV1 = TypedDict('ProviderBuiltinVoiceReviewBackendV1', {'authorizationId': Required['ProviderBuiltinVoiceAuthorizationId'], 'authorizationRevision': Required['int'], 'providerIdentity': Required['str'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'validUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceReviewId: TypeAlias = 'str'

ProviderBuiltinVoiceReviewRecordV1 = TypedDict('ProviderBuiltinVoiceReviewRecordV1', {'schemaVersion': Required["Literal['1']"], 'submission': Required['ProviderBuiltinVoiceSubmissionRequestV1'], 'licenseOwnerPrincipalId': Required['PrincipalId'], 'submissionHash': Required['Hash'], 'licenseTextHash': Required['Hash'], 'state': Required["Literal['PENDING', 'APPROVED', 'REJECTED', 'WITHDRAWN', 'ERASED']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

ProviderBuiltinVoiceReviewRequestV1: TypeAlias = 'Union[TypedDict(\'ProviderBuiltinVoiceReviewRequestV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'commandId\': Required[\'OperationId\'], \'submissionId\': Required[\'ProviderBuiltinVoiceSubmissionId\'], \'licenseOwnerPrincipalId\': Required[\'PrincipalId\'], \'expectedSubmissionHash\': Required[\'Hash\'], \'decision\': Required["Literal[\'approve\']"], \'authorizationId\': Required[\'ProviderBuiltinVoiceAuthorizationId\'], \'authorizationRevision\': Required[\'int\'], \'reviewNote\': Required[\'str\'], \'validUntil\': Required[\'UtcTimestamp\']}), TypedDict(\'ProviderBuiltinVoiceReviewRequestV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'commandId\': Required[\'OperationId\'], \'submissionId\': Required[\'ProviderBuiltinVoiceSubmissionId\'], \'licenseOwnerPrincipalId\': Required[\'PrincipalId\'], \'expectedSubmissionHash\': Required[\'Hash\'], \'decision\': Required["Literal[\'reject\']"], \'reviewNote\': Required[\'str\'], \'validUntil\': Required[\'UtcTimestamp\']})]'

ProviderBuiltinVoiceReviewerListV1: TypeAlias = 'list[ProviderBuiltinVoiceReviewerV1]'

ProviderBuiltinVoiceReviewerReceiptV1 = TypedDict('ProviderBuiltinVoiceReviewerReceiptV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'requestFingerprint': Required['Hash'], 'reviewer': Required['ProviderBuiltinVoiceReviewerV1']})

ProviderBuiltinVoiceReviewerRegistrationRequestV1 = TypedDict('ProviderBuiltinVoiceReviewerRegistrationRequestV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'label': Required['str'], 'acceptLicenseReview': Required['bool'], 'validUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceReviewerV1 = TypedDict('ProviderBuiltinVoiceReviewerV1', {'reviewerPrincipalId': Required['PrincipalId'], 'label': Required['str'], 'revision': Required['int'], 'validUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceRightsV1 = TypedDict('ProviderBuiltinVoiceRightsV1', {'deriveTTS': Required['Literal[True]'], 'outputPlayback': Required['Literal[True]'], 'tenantWorldDerivative': Required['Literal[True]'], 'revocableOutputs': Required['Literal[True]'], 'voiceClone': Required['Literal[False]']})

ProviderBuiltinVoiceSelectRequestV1 = TypedDict('ProviderBuiltinVoiceSelectRequestV1', {'schemaVersion': Required["Literal['1']"], 'commandId': Required['OperationId'], 'source': Required['PlayerMediaSourceSelectorV1'], 'catalogVoiceId': Required['ProviderBuiltinVoiceCatalogId'], 'catalogRevision': Required['Literal[1]'], 'expectedProvenanceHash': Required['Hash']})

ProviderBuiltinVoiceSourceRequestV1 = TypedDict('ProviderBuiltinVoiceSourceRequestV1', {'schemaVersion': Required["Literal['1']"], 'licenseOwnerPrincipalId': Required['PrincipalId'], 'submissionId': Required['ProviderBuiltinVoiceSubmissionId']})

ProviderBuiltinVoiceSubmissionId: TypeAlias = 'str'

ProviderBuiltinVoiceSubmissionListV1: TypeAlias = 'list[ProviderBuiltinVoiceSubmissionSummaryV1]'

ProviderBuiltinVoiceSubmissionRequestV1 = TypedDict('ProviderBuiltinVoiceSubmissionRequestV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['provider_builtin']"], 'commandId': Required['OperationId'], 'submissionId': Required['ProviderBuiltinVoiceSubmissionId'], 'reviewerPrincipalId': Required['PrincipalId'], 'displayName': Required['str'], 'locale': Required['str'], 'providerName': Required['str'], 'providerVoiceKey': Required['str'], 'providerLicenseKey': Required['str'], 'licenseIssuer': Required['str'], 'licenseText': Required['str'], 'rights': Required['ProviderBuiltinVoiceRightsV1'], 'licenseValidUntil': Required['UtcTimestamp']})

ProviderBuiltinVoiceSubmissionSummaryV1 = TypedDict('ProviderBuiltinVoiceSubmissionSummaryV1', {'submissionId': Required['ProviderBuiltinVoiceSubmissionId'], 'licenseOwnerPrincipalId': Required['PrincipalId'], 'reviewerPrincipalId': Required['PrincipalId'], 'displayName': Required['str'], 'locale': Required['str'], 'submissionHash': Required['Hash'], 'state': Required["Literal['PENDING', 'APPROVED', 'REJECTED', 'WITHDRAWN', 'ERASED']"], 'validUntil': Required['UtcTimestamp']})

ProviderCallId: TypeAlias = 'str'

ProviderUsageReceipt: TypeAlias = 'Union[UnknownProviderUsageReceipt, ReconcilingProviderUsageReceipt, KnownProviderUsageReceipt, FinalProviderUsageReceipt]'

PublicActorContextPack = TypedDict('PublicActorContextPack', {'role': Required["Literal['actor']"], 'contextId': Required['ContextId'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'readScope': Required['CharacterReadScope'], 'outputAudience': Required['PublicAudience'], 'worldPerception': Required['PublicActorWorldPerception'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'delta': Required['PublicContextDelta'], 'contextReceipt': Required['ContextReceipt'], 'projectionKind': Required["Literal['public']"], 'publicEvidenceGroups': Required['list[PublicEvidenceGroup]'], 'presentationPreferences': Required['DirectorPreferences'], 'contentProjection': NotRequired['Union[PlaytestContextProjection, PlaytestContextProjectionV5, ApprovedExperimentContextProjectionV1, ApprovedExperimentContextProjectionV2]'], 'inheritedSourceLineage': NotRequired['list[BranchForkInheritedSourceV1]'], 'relationshipLearning': NotRequired['RuntimeRelationshipLearningDirectiveV1']})

PublicActorWorldPerception = TypedDict('PublicActorWorldPerception', {'scope': Required['ScopeIdentity'], 'sceneId': Required['SceneId'], 'worldRevision': Required['Counter'], 'visibleCharacterIds': Required['list[CharacterId]'], 'visibleItemIds': Required['list[ItemId]'], 'allowedActions': Required["list[Literal['say', 'choose', 'explore', 'use_item']]"], 'observationRefs': Required['list[ObservationId]'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'observerCharacterId': Required['CharacterId']})

PublicAudience = TypedDict('PublicAudience', {'kind': Required["Literal['public_scene']"], 'scope': Required['ScopeIdentity'], 'sceneId': Required['SceneId'], 'participantCharacterIds': Required['list[CharacterId]'], 'audienceRevision': Required['Counter']})

PublicContextDelta = TypedDict('PublicContextDelta', {'fromWatermark': Required['SourceWatermark'], 'toWatermark': Required['SourceWatermark'], 'addedPublicSources': Required['list[SourceRef]'], 'invalidatedSourceIds': Required['list[SourceId]']})

PublicEvidenceGroup = TypedDict('PublicEvidenceGroup', {'groupId': Required['EvidenceGroupId'], 'subjectId': Required['PrincipalId'], 'scope': Required['PublicSceneReadScope'], 'completeness': Required["Literal['complete']"], 'validPeriod': Required['ValidPeriod'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'watermark': Required['SourceWatermark'], 'components': Required['EvidenceComponents']})

PublicPlaytestCharacter = TypedDict('PublicPlaytestCharacter', {'characterId': Required['CharacterId'], 'displayName': Required['str'], 'publicDescription': Required['str']})

PublicPlaytestEntrySceneV4 = TypedDict('PublicPlaytestEntrySceneV4', {'sceneId': Required['SceneId'], 'title': Required['str'], 'authoredChoices': Required['list[ContentChoiceTemplateV1]'], 'authoredChoiceConsequences': Required['list[ContentChoiceConsequencesV1]'], 'authoredSceneTransitions': Required['list[ContentChoiceSceneTransitionsV1]']})

PublicPlaytestOpeningLineV5 = TypedDict('PublicPlaytestOpeningLineV5', {'characterId': Required['CharacterId'], 'action': Required['str'], 'dialogue': Required['str']})

PublicPlaytestOpeningV5 = TypedDict('PublicPlaytestOpeningV5', {'narration': Required['str'], 'lines': Required['list[PublicPlaytestOpeningLineV5]'], 'suggestions': Required['list[str]']})

PublicPlaytestProjection = TypedDict('PublicPlaytestProjection', {'schemaVersion': Required["Literal['1']"], 'compilerPolicy': Required['PrivatePlaytestCompilerPolicy'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestScene'], 'characters': Required['list[PublicPlaytestCharacter]'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirements']})

PublicPlaytestProjectionV2 = TypedDict('PublicPlaytestProjectionV2', {'schemaVersion': Required["Literal['2']"], 'compilerPolicy': Required['PrivatePlaytestCompilerPolicyV2'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestSceneV2'], 'characters': Required['list[PublicPlaytestCharacter]'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV2']})

PublicPlaytestProjectionV3 = TypedDict('PublicPlaytestProjectionV3', {'schemaVersion': Required["Literal['3']"], 'compilerPolicy': Required['PrivatePlaytestCompilerPolicyV3'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestSceneV3'], 'characters': Required['list[PublicPlaytestCharacter]'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV2']})

PublicPlaytestProjectionV4 = TypedDict('PublicPlaytestProjectionV4', {'schemaVersion': Required["Literal['4']"], 'compilerPolicy': Required['PrivatePlaytestCompilerPolicyV4'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestEntrySceneV4'], 'characters': Required['list[PublicPlaytestCharacter]'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV2'], 'nextScene': Required['TypedDict(\'PublicPlaytestProjectionV4_nextScene\', {\'kind\': Required["Literal[\'conditional_preview\']"], \'sceneId\': Required[\'SceneId\'], \'title\': Required[\'str\']})']})

PublicPlaytestProjectionV5 = TypedDict('PublicPlaytestProjectionV5', {'schemaVersion': Required["Literal['5']"], 'compilerPolicy': Required['PrivatePlaytestCompilerPolicyV5'], 'title': Required['str'], 'synopsis': Required['str'], 'scene': Required['PublicPlaytestSceneV5'], 'scenes': Required['list[PublicPlaytestSceneV5]'], 'characters': Required['list[PublicPlaytestCharacter]'], 'worldStory': Required['PublicPlaytestWorldStoryV5'], 'compatibilityRequirements': Required['PrivatePlaytestCompatibilityRequirementsV5']})

PublicPlaytestScene = TypedDict('PublicPlaytestScene', {'sceneId': Required['SceneId'], 'title': Required['str']})

PublicPlaytestSceneV2 = TypedDict('PublicPlaytestSceneV2', {'sceneId': Required['SceneId'], 'title': Required['str'], 'authoredChoices': Required['list[ContentChoiceTemplateV1]']})

PublicPlaytestSceneV3 = TypedDict('PublicPlaytestSceneV3', {'sceneId': Required['SceneId'], 'title': Required['str'], 'authoredChoices': Required['list[ContentChoiceTemplateV1]'], 'authoredChoiceConsequences': Required['list[ContentChoiceConsequencesV1]']})

PublicPlaytestSceneV5 = TypedDict('PublicPlaytestSceneV5', {'sceneId': Required['SceneId'], 'title': Required['str'], 'description': Required['str'], 'characterIds': Required['list[CharacterId]'], 'authoredChoices': Required['list[ContentChoiceTemplateV1]'], 'authoredChoiceConsequences': Required['list[ContentChoiceConsequencesV1]'], 'authoredSceneTransitions': Required['list[ContentChoiceSceneTransitionsV1]']})

PublicPlaytestWorldStoryV5 = TypedDict('PublicPlaytestWorldStoryV5', {'background': Required['str'], 'playerIdentity': Required['str'], 'rules': Required['str'], 'opening': Required['PublicPlaytestOpeningV5'], 'statusDefinitions': Required['list[ContentWorldStatusItemV1]'], 'gameplay': NotRequired['ContentWorldGameplayV1'], 'directorConfiguration': NotRequired['DirectorConfigurationV1']})

PublicSceneReadScope = TypedDict('PublicSceneReadScope', {'kind': Required["Literal['public_scene']"], 'scope': Required['ScopeIdentity'], 'sceneId': Required['SceneId'], 'observerCharacterIds': Required['list[CharacterId]'], 'purpose': Required['Purpose'], 'permissions': Required['list[Permission]'], 'governanceRevision': Required['GovernanceRevision']})

PublicWorldPerception = TypedDict('PublicWorldPerception', {'scope': Required['ScopeIdentity'], 'sceneId': Required['SceneId'], 'worldRevision': Required['Counter'], 'visibleCharacterIds': Required['list[CharacterId]'], 'visibleItemIds': Required['list[ItemId]'], 'allowedActions': Required["list[Literal['say', 'choose', 'explore', 'use_item']]"], 'observationRefs': Required['list[ObservationId]'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision']})

Publication = TypedDict('Publication', {'publicationId': Required['PublicationId'], 'packageId': Required['PackageId'], 'contentVersion': Required['Hash'], 'draftRevision': Required['Counter'], 'publishedAt': Required['UtcTimestamp'], 'sourceManifest': Required['SourceManifest'], 'assetManifestVersion': Required['Hash'], 'compatibilityRequirements': Required['CompatibilityRequirements']})

PublicationEvidenceRequiredDetailsV1 = TypedDict('PublicationEvidenceRequiredDetailsV1', {'reason': Required["Literal['current_exact_validation_and_independent_approval_required']"]})

PublicationId: TypeAlias = 'str'

PublicationRehearsalProbeOriginalQueryV1 = TypedDict('PublicationRehearsalProbeOriginalQueryV1', {'schemaVersion': Required["Literal['1']"], 'submissionId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PublicationRehearsalProbeOriginalResultV1: TypeAlias = 'Union[TypedDict(\'PublicationRehearsalProbeOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'PublicationRehearsalProbeReceiptV1\']}), TypedDict(\'PublicationRehearsalProbeOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

PublicationRehearsalProbeReceiptV1 = TypedDict('PublicationRehearsalProbeReceiptV1', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['publication_ugc.validation.v1']"], 'submissionId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'validation': Required['PublicationUGCValidationV1'], 'createdAt': Required['UtcTimestamp']})

PublicationRehearsalProbeRequestV1 = TypedDict('PublicationRehearsalProbeRequestV1', {'schemaVersion': Required["Literal['1']"], 'submissionId': Required['str'], 'expectedBindingHash': Required['Hash'], 'privateRehearsalGrantId': Required['PrivatePlaytestGrantId'], 'expectedPrivateProjectionHash': Required['Hash']})

PublicationRehearsalProbeRequestV2 = TypedDict('PublicationRehearsalProbeRequestV2', {'schemaVersion': Required["Literal['2']"], 'submissionId': Required['str'], 'expectedBindingHash': Required['Hash'], 'privateRehearsalGrantIds': Required['list[PrivatePlaytestGrantId]'], 'expectedPrivateProjectionHash': Required['Hash']})

PublicationRequest = TypedDict('PublicationRequest', {'expectedDraftRevision': Required['Counter'], 'contentHash': Required['Hash'], 'playtestReportId': Required['PlaytestId'], 'approvalProofHash': Required['Hash'], 'effectiveRouteHash': Required['Hash'], 'assetManifestVersion': Required['Hash'], 'sourceManifestHash': Required['Hash'], 'compatibilityRequirementsHash': Required['Hash']})

PublicationUGCBindingV1 = TypedDict('PublicationUGCBindingV1', {'target': Required['PublicationUGCTargetV1'], 'locale': Required['Locale'], 'sourceManifestHash': Required['Hash'], 'assetManifestHash': Required['Hash'], 'dependencyHash': Required['Hash'], 'projectionHash': Required['Hash'], 'readerVersion': Required["Literal['dreamecho.catalog_preview.v1']"], 'readerHash': Required['Hash'], 'routeHash': Required['Hash'], 'policyHash': Required['Hash'], 'bindingHash': Required['Hash']})

PublicationUGCCharacterPreviewV1 = TypedDict('PublicationUGCCharacterPreviewV1', {'kind': Required["Literal['character']"], 'displayName': Required['str'], 'publicDescription': Required['str'], 'tags': Required['list[str]']})

PublicationUGCCheckV1 = TypedDict('PublicationUGCCheckV1', {'checkId': Required["Literal['schema', 'public_projection', 'source_rights', 'asset_rights', 'dependency_closure', 'reader_compatibility', 'route_binding', 'behavior_rehearsal']"], 'result': Required["Literal['PASS', 'FAIL', 'NOT_RUN']"], 'evidenceHash': Required['Union[Hash, None]']})

PublicationUGCCommandReceiptV1 = TypedDict('PublicationUGCCommandReceiptV1', {'schemaVersion': Required["Literal['1']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['publication_ugc.submit', 'publication_ugc.review', 'publication_ugc.publish', 'publication_ugc.withdraw']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'submissionId': Required['str'], 'submissionRevision': Required['PositiveCounter'], 'publication': Required['Union[PublicationUGCPublicationV1, None]'], 'createdAt': Required['UtcTimestamp']})

PublicationUGCOriginalQueryV1 = TypedDict('PublicationUGCOriginalQueryV1', {'operationType': Required["Literal['publication_ugc.submit', 'publication_ugc.review', 'publication_ugc.publish', 'publication_ugc.withdraw']"], 'targetId': Required['str'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

PublicationUGCOriginalResultV1: TypeAlias = 'Union[TypedDict(\'PublicationUGCOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'receipt\': Required[\'PublicationUGCCommandReceiptV1\']}), TypedDict(\'PublicationUGCOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"], \'resultIsNoncommitProof\': Required[\'Literal[False]\']})]'

PublicationUGCPublicationV1 = TypedDict('PublicationUGCPublicationV1', {'schemaVersion': Required["Literal['1']"], 'publicationId': Required['PublicationId'], 'authorPrincipalId': Required['PrincipalId'], 'submissionId': Required['str'], 'binding': Required['PublicationUGCBindingV1'], 'visibility': Required["Literal['unlisted', 'public']"], 'publicationHash': Required['Hash'], 'publishedAt': Required['UtcTimestamp'], 'publicationUse': Required["Literal['catalog_preview_only']"], 'grantsWorldEntry': Required['Literal[False]']})

PublicationUGCReadViewV1 = TypedDict('PublicationUGCReadViewV1', {'schemaVersion': Required["Literal['1']"], 'publication': Required['PublicationUGCPublicationV1'], 'preview': Required['Union[PublicationUGCCharacterPreviewV1, PublicationUGCWorldPreviewV1]'], 'issuedAt': Required['UtcTimestamp'], 'readableUntil': Required['UtcTimestamp'], 'grantsWorldEntry': Required['Literal[False]']})

PublicationUGCReadinessQueryV1 = TypedDict('PublicationUGCReadinessQueryV1', {'schemaVersion': Required["Literal['1']"], 'target': Required['PublicationUGCTargetV1']})

PublicationUGCReadinessV1 = TypedDict('PublicationUGCReadinessV1', {'schemaVersion': Required["Literal['1']"], 'binding': Required['PublicationUGCBindingV1'], 'validation': Required['PublicationUGCValidationV1'], 'canSubmit': Required['bool'], 'blockers': Required["list[Literal['policy_not_configured', 'validation_not_run', 'validation_failed', 'validation_expired']]"], 'publicationUse': Required["Literal['catalog_preview_only']"], 'grantsWorldEntry': Required['Literal[False]']})

PublicationUGCSubmissionQueryV1 = TypedDict('PublicationUGCSubmissionQueryV1', {'authorPrincipalId': Required['PrincipalId'], 'submissionId': Required['str']})

PublicationUGCSubmissionV1 = TypedDict('PublicationUGCSubmissionV1', {'schemaVersion': Required["Literal['1']"], 'submissionId': Required['str'], 'authorPrincipalId': Required['PrincipalId'], 'revision': Required['PositiveCounter'], 'binding': Required['PublicationUGCBindingV1'], 'visibility': Required["Literal['unlisted', 'public']"], 'status': Required["Literal['pending', 'approved', 'rejected', 'published', 'withdrawn']"], 'validation': Required['PublicationUGCValidationV1'], 'reviewerPrincipalId': Required['Union[PrincipalId, None]'], 'reviewNote': Required['Union[str, None]'], 'publication': Required['Union[PublicationUGCPublicationV1, None]'], 'createdAt': Required['UtcTimestamp'], 'updatedAt': Required['UtcTimestamp'], 'preview': Required['Union[PublicationUGCCharacterPreviewV1, PublicationUGCWorldPreviewV1, None]'], 'bodyIssuedAt': Required['Union[UtcTimestamp, None]'], 'bodyReadableUntil': Required['Union[UtcTimestamp, None]']})

PublicationUGCTargetV1: TypeAlias = 'Union[TypedDict(\'PublicationUGCTargetV1_oneOf\', {\'kind\': Required["Literal[\'world\']"], \'targetId\': Required[\'PackageId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\'], \'etag\': Required[\'EntityTag\']}), TypedDict(\'PublicationUGCTargetV1_oneOf\', {\'kind\': Required["Literal[\'character\']"], \'targetId\': Required[\'CharacterAssetId\'], \'revision\': Required[\'PositiveCounter\'], \'contentHash\': Required[\'Hash\'], \'etag\': Required[\'EntityTag\']})]'

PublicationUGCValidationV1 = TypedDict('PublicationUGCValidationV1', {'status': Required["Literal['PASS', 'FAIL', 'NOT_RUN', 'EXPIRED']"], 'reportId': Required['Union[str, None]'], 'reportHash': Required['Union[Hash, None]'], 'bindingHash': Required['Hash'], 'checks': Required['list[PublicationUGCCheckV1]'], 'executedAt': Required['Union[UtcTimestamp, None]'], 'validUntil': Required['Union[UtcTimestamp, None]']})

PublicationUGCWorldPreviewV1 = TypedDict('PublicationUGCWorldPreviewV1', {'kind': Required["Literal['world']"], 'projection': Required['Union[PublicPlaytestProjection, PublicPlaytestProjectionV2, PublicPlaytestProjectionV3, PublicPlaytestProjectionV4, PublicPlaytestProjectionV5]']})

PublishPublicationUGCRequestV1 = TypedDict('PublishPublicationUGCRequestV1', {'schemaVersion': Required["Literal['1']"], 'submissionId': Required['str'], 'expectedRevision': Required['PositiveCounter'], 'expectedBindingHash': Required['Hash'], 'expectedReportHash': Required['Hash']})

PurchaseOrder = TypedDict('PurchaseOrder', {'orderId': Required['OrderId'], 'productId': Required['ProductId'], 'quoteId': Required['QuoteId'], 'status': Required["Literal['pending', 'provider_confirmed', 'fulfilled', 'cancelled', 'refunded', 'reconciling']"], 'creditUnits': Required['CreditUnits'], 'providerCheckoutReference': NotRequired['str'], 'createdAt': Required['UtcTimestamp']})

Purpose: TypeAlias = "Literal['story_generation', 'character_response', 'profile_personalization', 'memory_consolidation', 'metadata_audit', 'cost_reconciliation', 'export']"

QuoteAcceptance = TypedDict('QuoteAcceptance', {'kind': Required["Literal['quote']"], 'acceptedQuoteId': Required['QuoteId']})

QuoteAction = TypedDict('QuoteAction', {'branchId': Required['BranchId'], 'intent': Required['PlayerIntent'], 'expectedWorldRevision': Required['Counter'], 'privatePlaytestCompilerPolicy': NotRequired['SupportedPrivatePlaytestCompilerPolicy'], 'approvedExperimentCompilerPolicy': NotRequired['Union[ApprovedExperimentCompilerPolicyV1, ApprovedExperimentCompilerPolicyV2]']})

QuoteId: TypeAlias = 'str'

RawProviderUsage = TypedDict('RawProviderUsage', {'inputTokens': Required['Counter'], 'outputTokens': Required['Counter'], 'cachedInputTokens': Required['Counter'], 'audioMilliseconds': Required['Counter'], 'imageCount': Required['Counter']})

ReadPublicationUGCQueryV1 = TypedDict('ReadPublicationUGCQueryV1', {'authorPrincipalId': Required['PrincipalId'], 'publicationId': Required['PublicationId'], 'expectedPublicationHash': Required['Hash']})

ReadScope: TypeAlias = 'Union[PublicSceneReadScope, CharacterReadScope, PrincipalReadScope]'

ReadyPreservedAuthority = TypedDict('ReadyPreservedAuthority', {'clusterIdentity': Required['str'], 'databaseIdentity': Required['str'], 'databaseIncarnation': Required['str'], 'authorityGeneration': Required['Counter'], 'recoveryGeneration': Required['Counter'], 'acceptableWriterIdentity': Required['str'], 'classification': Required["Literal['new_authority_preserved']"], 'preservedScope': Required['AuthorityPreservationScope'], 'priorAuthorityClosedBoundary': Required['Hash'], 'applicableWalRange': Required['str'], 'evidenceSource': Required["Literal['same_authority_lock', 'wal_archive', 'synchronous_replication', 'independent_witness', 'attempt_noncommit_proof']"], 'evidenceHash': Required['Hash'], 'oldWriterIsolated': Required['Literal[True]'], 'proofValidUntil': Required['UtcTimestamp'], 'ready': Required['Literal[True]'], 'governanceReady': Required['Literal[True]']})

ReadySameAuthority = TypedDict('ReadySameAuthority', {'clusterIdentity': Required['str'], 'databaseIdentity': Required['str'], 'databaseIncarnation': Required['str'], 'authorityGeneration': Required['Counter'], 'recoveryGeneration': Required['Counter'], 'acceptableWriterIdentity': Required['str'], 'classification': Required["Literal['same_authority_continuous']"], 'preservedScope': Required['AuthorityPreservationScope'], 'priorAuthorityClosedBoundary': Required['Hash'], 'applicableWalRange': Required['str'], 'evidenceSource': Required["Literal['same_authority_lock', 'wal_archive', 'synchronous_replication', 'independent_witness', 'attempt_noncommit_proof']"], 'evidenceHash': Required['Hash'], 'oldWriterIsolated': Required['Literal[True]'], 'proofValidUntil': Required['UtcTimestamp'], 'ready': Required['Literal[True]'], 'governanceReady': Required['Literal[True]']})

ReceiptId: TypeAlias = 'str'

ReconciliationDecision = TypedDict('ReconciliationDecision', {'decisionId': Required['DecisionId'], 'commitKey': Required['CommitKey'], 'turnId': Required['TurnId'], 'decisionRequestHash': Required['Hash'], 'authorityGeneration': Required['Counter'], 'controlVersion': Required['Counter'], 'priorFence': Required['Counter'], 'newFence': Required['Counter'], 'evidenceKind': Required["Literal['matching_commit_receipt', 'matching_abort_receipt', 'locked_current_authority_noncommit', 'inconsistent_authority']"], 'decision': Required["Literal['known_committed', 'known_aborted', 'abort_original', 'continue_original', 'quarantine']"], 'continuityEvidenceHash': Required['Hash'], 'controlSuccessor': Required['ControlSuccessor'], 'successorDecisionId': NotRequired['DecisionId'], 'budgetVersion': Required['Hash'], 'probeCycleId': Required['ProbeCycleId'], 'decidedAt': Required['UtcTimestamp']})

ReconcilingProviderUsageReceipt = TypedDict('ReconcilingProviderUsageReceipt', {'receiptId': Required['ReceiptId'], 'providerIdentity': Required['str'], 'providerCallId': Required['ProviderCallId'], 'callAttempt': Required['PositiveCounter'], 'dispatchAuthorizationId': Required['DispatchId'], 'providerRequestHash': Required['Hash'], 'billingItemId': Required['str'], 'rawReceiptHash': Required['Hash'], 'priceTableVersion': Required['Hash'], 'costCurrency': Required['str'], 'usageKnown': Required['Literal[False]'], 'noFurtherCost': Required['Literal[False]'], 'status': Required["Literal['reconciling']"], 'disputeStatus': Required["Literal['none', 'open', 'resolved']"], 'responsibilityRetained': Required['Literal[True]'], 'receivedAt': Required['UtcTimestamp'], 'costUpperBound': Required['CreditUnits']})

RecoveryBudgetProfile = TypedDict('RecoveryBudgetProfile', {'budgetVersion': Required['Hash'], 'lockTimeoutMs': Required['int'], 'statementTimeoutMs': Required['int'], 'cycleTimeoutMs': Required['int'], 'maxReadsPerCycle': Required['int'], 'maxAutomaticCycles': Required['int']})

RecoveryByClientMessageQuery = TypedDict('RecoveryByClientMessageQuery', {'kind': Required["Literal['client_message']"], 'clientMessageId': Required['ClientMessageId'], 'operationType': Required["Literal['turn.create']"], 'targetId': Required['BranchId'], 'payloadHash': Required['Hash']})

RecoveryByIdempotencyKeyQuery = TypedDict('RecoveryByIdempotencyKeyQuery', {'kind': Required["Literal['idempotency_key']"], 'originalIdempotencyKey': Required['IdempotencyKey'], 'operationType': Required["Literal['turn.create']"], 'targetId': Required['BranchId'], 'payloadHash': Required['Hash']})

RecoveryByOperationIdQuery = TypedDict('RecoveryByOperationIdQuery', {'kind': Required["Literal['operation_id']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['turn.create']"], 'targetId': Required['BranchId'], 'payloadHash': Required['Hash']})

Region: TypeAlias = 'str'

RelationshipLearningPerformanceModelV1 = TypedDict('RelationshipLearningPerformanceModelV1', {'key': Required['str'], 'capability': Required["Literal['chat_text']"], 'label': Required['PerformanceLabelV1'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'enabled': Required['bool'], 'providerCostUpperBound': Required['CreditUnits'], 'providerCostCurrency': Required['str'], 'maxInputTokens': Required['int'], 'maxOutputTokens': Required['int'], 'requestTimeoutMs': Required['int'], 'relationshipLearningPolicy': Required["Literal['dreamecho.relationship_learning.public_evidence.v1']"]})

RelationshipMemory = TypedDict('RelationshipMemory', {'memoryId': Required['MemoryId'], 'ownerPrincipalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'recordedAt': Required['UtcTimestamp'], 'validPeriod': Required['ValidPeriod'], 'lifecycle': Required['Lifecycle'], 'revision': Required['PositiveCounter'], 'layer': Required["Literal['l5_relationship']"], 'targetPrincipalId': Required['PrincipalId'], 'impression': Required['ApprovedText'], 'basisObservationIds': Required['list[ObservationId]'], 'relationshipRevision': Required['Counter']})

ReplacePerformancePreferencesRequest = TypedDict('ReplacePerformancePreferencesRequest', {'catalogTag': Required['CustomerPerformanceCatalogTagV1'], 'entitlementRevision': Required['Counter'], 'definition': Required['PerformancePreferenceDefinitionV1'], 'ownerScopeHash': Required['Hash']})

RepoPath: TypeAlias = 'str'

RequestAuthoringPerformanceCancellationV1 = TypedDict('RequestAuthoringPerformanceCancellationV1', {'ownerScopeHash': Required['Hash'], 'admissionContentHash': Required['Hash'], 'expectedControlVersion': Required['Counter'], 'reason': Required["Literal['user_requested']"]})

RequestId: TypeAlias = 'str'

ReservationId: TypeAlias = 'str'

ResolveCommitOutcomeRequest = TypedDict('ResolveCommitOutcomeRequest', {'decisionId': Required['DecisionId'], 'original': Required['InspectOriginalCommitRequest'], 'decisionRequestHash': Required['Hash'], 'expectedControlVersion': Required['Counter'], 'requestedAction': Required["Literal['abort_original', 'continue_original']"], 'budgetVersion': Required['Hash'], 'probeCycleId': Required['ProbeCycleId']})

ResolveCommitOutcomeResponse = TypedDict('ResolveCommitOutcomeResponse', {'decision': Required['ReconciliationDecision'], 'currentResult': Required['InspectOriginalCommitResult'], 'replayDisposition': Required["Literal['original', 'superseded_by_valid_successor']"]})

RetailCatalogV1 = TypedDict('RetailCatalogV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['retail_catalog']"], 'products': Required['list[RetailProductV1]'], 'creditPurchasesEnabled': Required['bool']})

RetailCheckoutDeadlineV1 = TypedDict('RetailCheckoutDeadlineV1', {'orderId': Required['str'], 'expiresAt': Required['Union[None, UtcTimestamp]'], 'available': Required['bool']})

RetailCreateRequestV1 = TypedDict('RetailCreateRequestV1', {'schemaVersion': Required["Literal['1']"], 'productKey': Required['str'], 'policyTag': Required['str'], 'benefitsHash': Required['Hash']})

RetailCreditProductV1 = TypedDict('RetailCreditProductV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['credit_topup']"], 'productKey': Required['str'], 'policyTag': Required['str'], 'benefitsHash': Required['Hash'], 'benefits': Required['None'], 'currency': Required['str'], 'amountMinor': Required['str'], 'creditUnits': Required['str'], 'creditSku': Required['RetailCreditSKUv1']})

RetailCreditSKUv1 = TypedDict('RetailCreditSKUv1', {'key': Required['str'], 'revision': Required['int'], 'label': Required["TypedDict('RetailCreditSKUv1_label', {'en': Required['str'], 'zh': Required['str']})"], 'currency': Required['str'], 'amountMinor': Required['str'], 'creditUnits': Required['str'], 'approvalHash': Required['Hash']})

RetailDispatchV1 = TypedDict('RetailDispatchV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['checkout', 'cancel', 'refund']"], 'commandId': Required['str'], 'originalKey': Required['str'], 'binding': Required['RetailPurchaseBindingV1'], 'invoiceId': Required['str'], 'reason': Required["Literal['', 'customer_request', 'fraud', 'provider_correction']"], 'payloadHash': Required['Hash']})

RetailDisplayLeaseHeaderV1: TypeAlias = 'str'

RetailDisplayLeaseV1 = TypedDict('RetailDisplayLeaseV1', {'schemaVersion': Required["Literal['1']"], 'tenantId': Required['TenantId'], 'ownerPrincipalId': Required['PrincipalId'], 'region': Required['str'], 'ownerScopeHash': Required['str'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'maxAgeMs': Required['int'], 'checkouts': Required['list[RetailCheckoutDeadlineV1]']})

RetailEnvelopeV1 = TypedDict('RetailEnvelopeV1', {'payload': Required['RetailEvidenceV1'], 'signature': Required['str']})

RetailEvidenceV1 = TypedDict('RetailEvidenceV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['checkout', 'invoice_paid', 'refund', 'revoked', 'cancelled', 'unpaid']"], 'issuer': Required['str'], 'keyId': Required['str'], 'binding': Required['RetailPurchaseBindingV1'], 'commandId': Required['str'], 'eventId': Required['str'], 'invoiceId': Required['str'], 'subscriptionId': Required['str'], 'originalInvoiceId': Required['str'], 'refundId': Required['str'], 'periodStart': Required["Union[Literal[''], UtcTimestamp]"], 'periodEnd': Required["Union[Literal[''], UtcTimestamp]"], 'amountMinor': Required['str'], 'checkoutUrl': Required['str'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'checkoutExpiresAt': Required["Union[Literal[''], UtcTimestamp]"]})

RetailOrderListV1 = TypedDict('RetailOrderListV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['retail_order_list']"], 'orders': Required['list[RetailOrderV1]']})

RetailOrderV1 = TypedDict('RetailOrderV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['retail_order']"], 'binding': Required['RetailPurchaseBindingV1'], 'state': Required["Literal['CREATED', 'CONSUMED', 'OPEN', 'UNKNOWN', 'PAID', 'REFUNDED', 'REVOKED', 'UNPAID']"], 'revision': Required['int'], 'checkoutUrl': Required['str'], 'cancellation': Required["Literal['none', 'requested', 'cancelled']"], 'lastEvidenceHash': Required["Union[Literal[''], Hash]"], 'creditDebt': Required['str'], 'pendingAction': Required["Literal['', 'checkout', 'cancel', 'refund', 'reconciliation_required']"], 'createdAt': Required['UtcTimestamp']})

RetailPaidEntitlementGrantV1 = TypedDict('RetailPaidEntitlementGrantV1', {'kind': Required["Literal['grant']"], 'periodId': Required['EntitlementPeriodId'], 'targetPrincipalId': Required['PrincipalId'], 'origin': Required["Literal['verified_payment']"], 'validFrom': Required['UtcTimestamp'], 'validUntil': Required['UtcTimestamp'], 'benefits': Required['AccountEntitlementBenefitsV1'], 'benefitsHash': Required['Hash'], 'recordedAt': Required['UtcTimestamp'], 'ownerScopeHash': Required['Hash'], 'payment': Required['RetailPaymentOriginV1'], 'recordedByPrincipalId': Required['PrincipalId'], 'recordedByScopeHash': Required['Hash']})

RetailPaidEntitlementRevocationV1 = TypedDict('RetailPaidEntitlementRevocationV1', {'kind': Required["Literal['revoke']"], 'periodId': Required['EntitlementPeriodId'], 'targetPrincipalId': Required['PrincipalId'], 'effectiveAt': Required['UtcTimestamp'], 'reason': Required["Literal['payment_refund', 'payment_revoked']"], 'recordedAt': Required['UtcTimestamp'], 'ownerScopeHash': Required['Hash'], 'payment': Required['RetailPaymentOriginV1'], 'recordedByPrincipalId': Required['PrincipalId'], 'recordedByScopeHash': Required['Hash']})

RetailPaymentAuthorityV1 = TypedDict('RetailPaymentAuthorityV1', {'authorityId': Required['str'], 'revision': Required['int'], 'configurationHash': Required['Hash'], 'endpointBindingHash': Required['Hash'], 'merchantId': Required['str'], 'merchantAccount': Required['str'], 'issuer': Required['str'], 'keyId': Required['str'], 'publicKeyHash': Required['Hash'], 'currency': Required['str'], 'checkoutOrigin': Required['str']})

RetailPaymentOriginV1 = TypedDict('RetailPaymentOriginV1', {'authorityId': Required['str'], 'orderId': Required['str'], 'invoiceId': Required['str'], 'evidenceHash': Required['Hash']})

RetailProblemV1: TypeAlias = 'ProblemDetails'

RetailProductV1: TypeAlias = 'Union[RetailSubscriptionProductV1, RetailCreditProductV1]'

RetailPurchaseBindingV1 = TypedDict('RetailPurchaseBindingV1', {'schemaVersion': Required["Literal['1']"], 'audience': Required["Literal['dreamecho.core.retail_payment.v1']"], 'tenantId': Required['TenantId'], 'ownerPrincipalId': Required['PrincipalId'], 'ownerScopeHash': Required['Hash'], 'region': Required['str'], 'orderId': Required['str'], 'originalKey': Required['str'], 'providerKey': Required['str'], 'fence': Required['Literal[1]'], 'authority': Required['RetailPaymentAuthorityV1'], 'product': Required['RetailProductV1']})

RetailRefundRequestV1 = TypedDict('RetailRefundRequestV1', {'invoiceId': Required['str'], 'reason': Required["Literal['customer_request', 'fraud', 'provider_correction']"]})

RetailSubscriptionProductV1 = TypedDict('RetailSubscriptionProductV1', {'schemaVersion': Required["Literal['1']"], 'kind': Required["Literal['subscription']"], 'productKey': Required['str'], 'policyTag': Required['str'], 'benefitsHash': Required['Hash'], 'benefits': Required['AccountEntitlementBenefitsV1'], 'currency': Required['str'], 'amountMinor': Required['str'], 'creditUnits': Required["Literal['0']"]})

RetryDetails = TypedDict('RetryDetails', {'retryAfterSeconds': Required['int']})

ReviewPublicationUGCRequestV1 = TypedDict('ReviewPublicationUGCRequestV1', {'schemaVersion': Required["Literal['1']"], 'authorPrincipalId': Required['PrincipalId'], 'submissionId': Required['str'], 'expectedRevision': Required['PositiveCounter'], 'expectedBindingHash': Required['Hash'], 'decision': Required["Literal['approve', 'reject']"], 'reviewNote': Required['str'], 'expectedReportHash': Required['Union[Hash, None]']})

RevisionConflictDetails = TypedDict('RevisionConflictDetails', {'expectedRevision': Required['Counter'], 'currentRevision': Required['Counter']})

RevokeAccountEntitlementRequest = TypedDict('RevokeAccountEntitlementRequest', {'targetPrincipalId': Required['PrincipalId'], 'reason': Required["Literal['support_request', 'fraud', 'operator_correction', 'development_reset']"], 'issuerScopeHash': Required['Hash']})

RevokeApprovedWorldReleaseRequestV2 = TypedDict('RevokeApprovedWorldReleaseRequestV2', {'schemaVersion': Required["Literal['2']"], 'action': Required["Literal['revoke']"], 'publicationId': Required['PublicationId'], 'expectedPublicationHash': Required['Hash'], 'expectedReleaseHash': Required['Hash'], 'reason': Required["Literal['owner_revocation']"]})

RevokePrivatePlaytestGrantRequest = TypedDict('RevokePrivatePlaytestGrantRequest', {'reason': Required["Literal['owner_requested']"]})

RoutingAdmissionRequestV1 = TypedDict('RoutingAdmissionRequestV1', {'schemaVersion': Required["Literal['1']"], 'scope': Required['RoutingOwnerScopeV1'], 'anchor': Required['RoutingOperationAnchorV1'], 'commandIdempotencyKey': Required['IdempotencyKey'], 'frozenSelection': Required['RoutingFrozenSelectionV1'], 'expectedAuthority': Required['RoutingAuthorityWitnessV1'], 'logicalStepId': Required['str'], 'attemptId': Required['RoutingAttemptIdV1'], 'dispatchId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'consumptionOperationId': Required['OperationId'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'budgetKind': Required['RoutingBudgetKindV1'], 'healthLocks': Required['RoutingHealthLockSetV1'], 'priorAttempt': Required['Union[RoutingAttemptV1, None]'], 'priorExecutionEvidence': Required['Union[RoutingExecutionEvidenceReceiptV1, None]']})

RoutingAdmissionResultV1: TypeAlias = 'Union[TypedDict(\'RoutingAdmissionResultV1_oneOf\', {\'knowledge\': Required["Literal[\'committed\']"], \'kind\': Required["Literal[\'located\']"], \'original\': Required[\'RoutingAttemptV1\']}), TypedDict(\'RoutingAdmissionResultV1_oneOf\', {\'knowledge\': Required["Literal[\'known_not_committed\']"], \'kind\': Required["Literal[\'rejected\']"], \'problem\': Required[\'RoutingProblemV1\']}), TypedDict(\'RoutingAdmissionResultV1_oneOf\', {\'knowledge\': Required["Literal[\'unknown\']"], \'kind\': Required["Literal[\'reconciling\']"], \'originalQuery\': Required[\'RoutingAttemptOriginalQueryV1\'], \'code\': Required["Literal[\'DREAMECHO_OPERATION_UNKNOWN_OUTCOME\']"]})]'

RoutingAttemptBindingV1 = TypedDict('RoutingAttemptBindingV1', {'schemaVersion': Required["Literal['1']"], 'scope': Required['RoutingOwnerScopeV1'], 'anchor': Required['RoutingOperationAnchorV1'], 'commandIdempotencyKey': Required['IdempotencyKey'], 'attemptId': Required['RoutingAttemptIdV1'], 'logicalStepId': Required['str'], 'attemptNumber': Required['int'], 'attemptFence': Required['PositiveCounter'], 'dispatchId': Required['RoutingDispatchIdV1'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'consumptionOperationId': Required['OperationId'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'selectedModelKey': Required['str'], 'selectedDeployment': Required['RoutingDeploymentWitnessV1'], 'frozenSelectionHash': Required['Hash'], 'requestFingerprint': Required['Hash'], 'authority': Required['RoutingAuthorityWitnessV1'], 'budgetKind': Required['RoutingBudgetKindV1'], 'effectiveDeadlineAt': Required['UtcTimestamp'], 'retryNotBeforeAt': Required['UtcTimestamp']})

RoutingAttemptBodyV1 = TypedDict('RoutingAttemptBodyV1', {'binding': Required['RoutingAttemptBindingV1'], 'budgetAfterConsume': Required['RoutingBudgetSnapshotV1'], 'probeLease': Required['Union[RoutingProbeLeaseV1, None]'], 'consumedAt': Required['UtcTimestamp']})

RoutingAttemptCurrentV1 = TypedDict('RoutingAttemptCurrentV1', {'original': Required['RoutingAttemptV1'], 'executionObservation': Required['Union[TypedDict(\'RoutingAttemptCurrentV1_executionObservation_oneOf\', {\'kind\': Required["Literal[\'not_observed\']"], \'latestEvidence\': Required[\'None\']}), TypedDict(\'RoutingAttemptCurrentV1_executionObservation_oneOf\', {\'kind\': Required["Literal[\'observed\']"], \'latestEvidence\': Required[\'RoutingExecutionEvidenceReceiptV1\']})]'], 'cost': Required['RoutingProviderCostObservationV1'], 'recoveryState': Required["Literal['awaiting_dispatch_or_evidence', 'fallback_proof_ready', 'output_ready', 'provider_reconciling', 'closed']"], 'latestHealthEventHash': Required['Union[Hash, None]'], 'projectedAt': Required['UtcTimestamp']})

RoutingAttemptIdV1: TypeAlias = 'str'

RoutingAttemptOriginalQueryV1 = TypedDict('RoutingAttemptOriginalQueryV1', {'schemaVersion': Required["Literal['1']"], 'ownerScopeHash': Required['Hash'], 'operationId': Required['str'], 'commandIdempotencyKey': Required['IdempotencyKey'], 'attemptId': Required['RoutingAttemptIdV1'], 'requestFingerprint': Required['Hash']})

RoutingAttemptOriginalResultV1: TypeAlias = 'Union[TypedDict(\'RoutingAttemptOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'not_located\']"]}), TypedDict(\'RoutingAttemptOriginalResultV1_oneOf\', {\'kind\': Required["Literal[\'located\']"], \'original\': Required[\'RoutingAttemptV1\']})]'

RoutingAttemptV1 = TypedDict('RoutingAttemptV1', {'body': Required['RoutingAttemptBodyV1'], 'contentHash': Required['Hash']})

RoutingAuthorCapabilityV1: TypeAlias = "Literal['ugc_text', 'ugc_tags']"

RoutingAuthorityWitnessV1 = TypedDict('RoutingAuthorityWitnessV1', {'workerId': Required['str'], 'assignmentId': Required['str'], 'writerId': Required['str'], 'assignedServiceLogin': Required['str'], 'operationControlVersion': Required['PositiveCounter'], 'operationFence': Required['PositiveCounter'], 'authorityGeneration': Required['PositiveCounter'], 'writerEvidenceHash': Required['Hash']})

RoutingBudgetKindV1: TypeAlias = "Literal['normal', 'extra']"

RoutingBudgetSnapshotV1 = TypedDict('RoutingBudgetSnapshotV1', {'normalLimit': Required['Literal[4]'], 'extraLimit': Required['Literal[1]'], 'normalUsed': Required['int'], 'extraUsed': Required['int'], 'budgetVersion': Required['Hash']})

RoutingCoreZeroSendProofV1 = TypedDict('RoutingCoreZeroSendProofV1', {'kind': Required["Literal['core_zero_send_exclusion']"], 'exclusionId': Required['str'], 'attemptId': Required['RoutingAttemptIdV1'], 'closedAttemptFence': Required['PositiveCounter'], 'nextAttemptFence': Required['PositiveCounter'], 'operationFence': Required['PositiveCounter'], 'authorityGeneration': Required['PositiveCounter'], 'writerEvidenceHash': Required['Hash'], 'exclusionHash': Required['Hash'], 'observedAt': Required['UtcTimestamp']})

RoutingDeploymentIdV1: TypeAlias = 'str'

RoutingDeploymentReferenceV1 = TypedDict('RoutingDeploymentReferenceV1', {'deploymentId': Required['RoutingDeploymentIdV1'], 'revision': Required['PositiveCounter'], 'configurationHash': Required['Hash']})

RoutingDeploymentWitnessV1 = TypedDict('RoutingDeploymentWitnessV1', {'identity': Required['RoutingHealthIdentityV1'], 'deployment': Required['RoutingProviderDeploymentV1'], 'adapterKey': Required['str'], 'adapterVersion': Required['Hash']})

RoutingDispatchIdV1: TypeAlias = 'str'

RoutingExecutionEvidenceBodyV1 = TypedDict('RoutingExecutionEvidenceBodyV1', {'schemaVersion': Required["Literal['1']"], 'attemptId': Required['RoutingAttemptIdV1'], 'attemptContentHash': Required['Hash'], 'providerCallId': Required['RoutingProviderCallIdV1'], 'requestFingerprint': Required['Hash'], 'evidence': Required['RoutingExecutionEvidenceV1'], 'recordedAt': Required['UtcTimestamp']})

RoutingExecutionEvidenceReceiptV1 = TypedDict('RoutingExecutionEvidenceReceiptV1', {'body': Required['RoutingExecutionEvidenceBodyV1'], 'contentHash': Required['Hash']})

RoutingExecutionEvidenceV1: TypeAlias = 'Union[TypedDict(\'RoutingExecutionEvidenceV1_oneOf\', {\'kind\': Required["Literal[\'not_sent\']"], \'outputState\': Required["Literal[\'none\']"], \'proof\': Required[\'RoutingCoreZeroSendProofV1\']}), TypedDict(\'RoutingExecutionEvidenceV1_oneOf\', {\'kind\': Required["Literal[\'rejected_not_executed\']"], \'outputState\': Required["Literal[\'none\']"], \'proof\': Required[\'RoutingProviderReceiptProofV1\']}), TypedDict(\'RoutingExecutionEvidenceV1_oneOf\', {\'kind\': Required["Literal[\'executed\']"], \'outputState\': Required["Literal[\'none\', \'partial\', \'complete\']"], \'proof\': Required[\'RoutingProviderReceiptProofV1\']}), TypedDict(\'RoutingExecutionEvidenceV1_oneOf\', {\'kind\': Required["Literal[\'unknown\']"], \'outputState\': Required["Literal[\'none\', \'partial\', \'unknown\']"], \'proof\': Required[\'Union[RoutingProviderReceiptProofV1, None]\']})]'

RoutingFailureSampleV1 = TypedDict('RoutingFailureSampleV1', {'providerCallId': Required['RoutingProviderCallIdV1'], 'evidenceId': Required['OperationId'], 'firstVerifiedAt': Required['UtcTimestamp'], 'eventId': Required['OperationId'], 'circuitGeneration': Required['PositiveCounter'], 'executionEvidenceHash': Required['Hash']})

RoutingFrozenSelectionV1 = TypedDict('RoutingFrozenSelectionV1', {'schemaVersion': Required["Literal['1']"], 'sourcePolicy': Required['PerformancePolicyVersionReferenceV1'], 'capability': Required['RoutingAuthorCapabilityV1'], 'offerKey': Required['str'], 'modeKey': Required['None'], 'route': Required['PerformanceRouteV1'], 'orderedModels': Required['list[RoutingRouteModelV1]'], 'configurationHash': Required['Hash'], 'originalStartedAt': Required['UtcTimestamp'], 'originalDeadlineAt': Required['UtcTimestamp'], 'inputHash': Required['Hash'], 'contextHash': Required['Hash'], 'contextCanonicalBytes': Required['int'], 'manifestHash': Required['Hash'], 'governedExtraGrantHash': Required['Union[Hash, None]']})

RoutingHealthEventV1 = TypedDict('RoutingHealthEventV1', {'schemaVersion': Required["Literal['1']"], 'identity': Required['RoutingHealthIdentityV1'], 'attemptId': Required['RoutingAttemptIdV1'], 'attemptContentHash': Required['Hash'], 'circuitGeneration': Required['PositiveCounter'], 'probeId': Required['Union[RoutingProbeIdV1, None]'], 'probeFence': Required['Union[PositiveCounter, None]'], 'classification': Required["Literal['provider_success', 'provider_transient_failure', 'provider_transport_timeout', 'provider_outcome_unknown', 'caller_invalid', 'source_denied', 'user_cancelled']"], 'executionEvidenceHash': Required['Hash'], 'observedAt': Required['UtcTimestamp'], 'contentHash': Required['Hash'], 'evidenceId': Required['OperationId'], 'eventId': Required['OperationId'], 'firstVerifiedAt': Required['UtcTimestamp']})

RoutingHealthIdentityV1 = TypedDict('RoutingHealthIdentityV1', {'tenantId': Required['TenantId'], 'region': Required['str'], 'capability': Required['RoutingAuthorCapabilityV1'], 'deploymentId': Required['RoutingDeploymentIdV1']})

RoutingHealthLockSetV1: TypeAlias = 'list[RoutingHealthLockV1]'

RoutingHealthLockV1 = TypedDict('RoutingHealthLockV1', {'identity': Required['RoutingHealthIdentityV1'], 'expectedRevision': Required['PositiveCounter'], 'expectedCircuitGeneration': Required['PositiveCounter']})

RoutingHealthRecordV1: TypeAlias = 'Union[TypedDict(\'RoutingHealthRecordV1_oneOf\', {\'identity\': Required[\'RoutingHealthIdentityV1\'], \'revision\': Required[\'PositiveCounter\'], \'circuitGeneration\': Required[\'PositiveCounter\'], \'evaluatedAt\': Required[\'UtcTimestamp\'], \'failureSamples\': Required[\'list[RoutingFailureSampleV1]\'], \'state\': Required["Literal[\'closed\']"], \'incident\': Required[\'None\'], \'probe\': Required[\'None\']}), TypedDict(\'RoutingHealthRecordV1_oneOf\', {\'identity\': Required[\'RoutingHealthIdentityV1\'], \'revision\': Required[\'PositiveCounter\'], \'circuitGeneration\': Required[\'PositiveCounter\'], \'evaluatedAt\': Required[\'UtcTimestamp\'], \'failureSamples\': Required[\'list[RoutingFailureSampleV1]\'], \'state\': Required["Literal[\'open\']"], \'incident\': Required[\'RoutingOpenIncidentV1\'], \'probe\': Required[\'None\']}), TypedDict(\'RoutingHealthRecordV1_oneOf\', {\'identity\': Required[\'RoutingHealthIdentityV1\'], \'revision\': Required[\'PositiveCounter\'], \'circuitGeneration\': Required[\'PositiveCounter\'], \'evaluatedAt\': Required[\'UtcTimestamp\'], \'failureSamples\': Required[\'list[RoutingFailureSampleV1]\'], \'state\': Required["Literal[\'half_open\']"], \'incident\': Required[\'RoutingOpenIncidentV1\'], \'probe\': Required[\'RoutingProbeLeaseV1\']}), TypedDict(\'RoutingHealthRecordV1_oneOf\', {\'identity\': Required[\'RoutingHealthIdentityV1\'], \'revision\': Required[\'PositiveCounter\'], \'circuitGeneration\': Required[\'PositiveCounter\'], \'evaluatedAt\': Required[\'UtcTimestamp\'], \'failureSamples\': Required[\'list[RoutingFailureSampleV1]\'], \'state\': Required["Literal[\'probe_resolution_pending\']"], \'incident\': Required[\'RoutingOpenIncidentV1\'], \'probe\': Required[\'RoutingProbeLeaseV1\']})]'

RoutingOpenIncidentV1 = TypedDict('RoutingOpenIncidentV1', {'circuitGeneration': Required['PositiveCounter'], 'openedAt': Required['UtcTimestamp'], 'cooldownUntil': Required['UtcTimestamp'], 'triggeringRouteKey': Required['str'], 'triggeringRouteHash': Required['Hash'], 'triggeringPolicyRef': Required['PerformancePolicyVersionReferenceV1'], 'failureThreshold': Required['int'], 'failureWindowSeconds': Required['int'], 'cooldownSeconds': Required['int'], 'triggerEvidenceHash': Required['Hash'], 'sourceGeneration': Required['PositiveCounter'], 'triggerSamples': Required['list[RoutingFailureSampleV1]']})

RoutingOperationAnchorV1 = TypedDict('RoutingOperationAnchorV1', {'kind': Required["Literal['author_performance_operation']"], 'ownerScopeHash': Required['Hash'], 'operationId': Required['str'], 'admissionContentHash': Required['Hash'], 'admissionRequestFingerprint': Required['Hash'], 'inputSource': Required['PerformanceGenerationSourceReferenceV1']})

RoutingOwnerScopeV1 = TypedDict('RoutingOwnerScopeV1', {'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'region': Required['str']})

RoutingProbeIdV1: TypeAlias = 'str'

RoutingProbeLeaseV1 = TypedDict('RoutingProbeLeaseV1', {'probeId': Required['RoutingProbeIdV1'], 'healthIdentity': Required['RoutingHealthIdentityV1'], 'circuitGeneration': Required['PositiveCounter'], 'probeFence': Required['PositiveCounter'], 'attemptId': Required['RoutingAttemptIdV1'], 'claimedAt': Required['UtcTimestamp'], 'leaseUntil': Required['UtcTimestamp']})

RoutingProblemV1 = TypedDict('RoutingProblemV1', {'code': Required["Literal['routing_invalid', 'routing_original_conflict', 'routing_not_configured', 'routing_health_busy', 'routing_budget_exhausted', 'routing_deadline_elapsed', 'routing_fallback_unsafe', 'routing_probe_resolution_pending', 'routing_evidence_conflict', 'routing_source_erased', 'routing_authority_lost']"], 'retryable': Required['Literal[False]'], 'details': Required["TypedDict('RoutingProblemV1_details', {})"]})

RoutingProviderCallIdV1: TypeAlias = 'str'

RoutingProviderCostObservationV1: TypeAlias = 'Union[TypedDict(\'RoutingProviderCostObservationV1_oneOf\', {\'state\': Required["Literal[\'unknown\', \'reconciling\', \'disputed\']"], \'currency\': Required[\'str\'], \'actualUnits\': Required[\'None\'], \'finalityReceiptHash\': Required[\'None\']}), TypedDict(\'RoutingProviderCostObservationV1_oneOf\', {\'state\': Required["Literal[\'known\']"], \'currency\': Required[\'str\'], \'actualUnits\': Required[\'CreditUnits\'], \'finalityReceiptHash\': Required[\'Hash\']})]'

RoutingProviderDeploymentV1 = TypedDict('RoutingProviderDeploymentV1', {'reference': Required['RoutingDeploymentReferenceV1'], 'tenantId': Required['TenantId'], 'region': Required['str'], 'physicalBindingHash': Required['Hash'], 'endpointBindingHash': Required['Hash'], 'authorizationVersion': Required['PositiveCounter'], 'isCurrent': Required['bool'], 'active': Required['bool'], 'deploymentKind': Required["Literal['provider', 'protocol_fixture']"], 'capabilities': Required['list[RoutingAuthorCapabilityV1]'], 'executionLogin': Required['str'], 'runtimeServiceKey': Required['str'], 'runtimeDeploymentKey': Required['str'], 'runtimeDeploymentRevision': Required['PositiveCounter'], 'runtimeAuthenticationKey': Required['str'], 'runtimeAuthenticationKeyVersion': Required['PositiveCounter'], 'workerId': Required['str'], 'writerId': Required['str'], 'authorityIdentityHash': Required['Hash'], 'providerProfileKey': Required['str'], 'providerProfileVersion': Required['PositiveCounter'], 'providerModelKey': Required['str'], 'credentialReferenceKey': Required['str'], 'credentialReferenceGeneration': Required['PositiveCounter'], 'runtimeProtocolKey': Required['str'], 'runtimeProtocolVersion': Required['PositiveCounter'], 'maxInFlight': Required['int'], 'auditOperationId': Required['OperationId'], 'auditHash': Required['Hash']})

RoutingProviderReceiptProofV1 = TypedDict('RoutingProviderReceiptProofV1', {'kind': Required["Literal['provider_original_receipt']"], 'adapterKey': Required['str'], 'adapterVersion': Required['Hash'], 'providerProfileKey': Required['str'], 'providerProfileVersion': Required['PositiveCounter'], 'providerRequestId': Required['str'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'originalRequestHash': Required['Hash'], 'responseHash': Required['Hash'], 'verifiedReceiptHash': Required['Hash'], 'observedAt': Required['UtcTimestamp']})

RoutingReadinessFactV1: TypeAlias = 'Union[TypedDict(\'RoutingReadinessFactV1_oneOf\', {\'available\': Required[\'Literal[False]\'], \'reason\': Required["Literal[\'registry_not_installed\', \'deployment_not_registered\', \'adapter_not_configured\', \'health_not_installed\', \'health_unavailable\', \'attempt_protocol_unavailable\', \'cost_liability_unavailable\', \'writer_unavailable\']"], \'evaluatedAt\': Required[\'UtcTimestamp\']}), TypedDict(\'RoutingReadinessFactV1_oneOf\', {\'available\': Required[\'Literal[True]\'], \'deployment\': Required[\'RoutingDeploymentWitnessV1\'], \'healthRevision\': Required[\'PositiveCounter\'], \'circuitGeneration\': Required[\'PositiveCounter\'], \'configurationHash\': Required[\'Hash\'], \'evaluatedAt\': Required[\'UtcTimestamp\'], \'validUntil\': Required[\'UtcTimestamp\']})]'

RoutingRouteModelV1 = TypedDict('RoutingRouteModelV1', {'model': Required['PerformanceModelV1'], 'deployment': Required['RoutingDeploymentWitnessV1']})

Run: TypeAlias = 'Union[OpenRun, CommittedRun, AbortedRun]'

RunCancelledEvent = TypedDict('RunCancelledEvent', {'eventId': Required['EventId'], 'schemaVersion': Required['SchemaVersion'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'attempt': Required['Counter'], 'sequence': Required['Counter'], 'occurredAt': Required['UtcTimestamp'], 'commitStatus': Required["Literal['known_rolled_back']"], 'eventType': Required["Literal['run.cancelled']"], 'payload': Required['AbortDecisionReceipt']})

RunFailedEvent = TypedDict('RunFailedEvent', {'eventId': Required['EventId'], 'schemaVersion': Required['SchemaVersion'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'attempt': Required['Counter'], 'sequence': Required['Counter'], 'occurredAt': Required['UtcTimestamp'], 'commitStatus': Required["Literal['known_rolled_back']"], 'eventType': Required["Literal['run.failed']"], 'payload': Required['AbortDecisionReceipt']})

RunId: TypeAlias = 'str'

RunProposal: TypeAlias = 'AgentProposal'

RunRecovery = TypedDict('RunRecovery', {'mode': Required["Literal['poll', 'stream', 'inspect_original', 'snapshot_required', 'terminal']"], 'cursor': NotRequired['OpaqueToken'], 'deletionEpoch': Required['Counter'], 'nextSequence': Required['Counter'], 'snapshotRequired': Required['bool']})

RunResult: TypeAlias = 'Union[PendingRunResult, CommittedRunResult, AbortedRunResult]'

RuntimeActorStep = TypedDict('RuntimeActorStep', {'contextPack': Required['ContextPack'], 'currentWorkingIntent': Required['WorkingTurnIntent'], 'executionSourceManifest': Required['SourceManifest'], 'capabilityGrants': Required['list[RuntimeCapabilityGrant]'], 'sentDispatch': Required['SentDispatchAuthorization'], 'expectedWorldRevision': Required['Counter']})

RuntimeCapabilityGrant = TypedDict('RuntimeCapabilityGrant', {'capabilityId': Required['CapabilityId'], 'audience': Required["Literal['dreamecho-agent-runtime']"], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'agentRole': Required["Literal['director', 'actor', 'memory']"], 'action': Required["Literal['context.read', 'proposal.submit', 'dispatch.consume', 'usage.report']"], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'sourceVersion': Required['Hash'], 'budgetVersion': Required['Hash'], 'proof': Required['OpaqueToken']})

RuntimeExecutionProposed = TypedDict('RuntimeExecutionProposed', {'status': Required["Literal['proposed']"], 'proposals': Required['list[AgentProposal]'], 'attemptedProviderCallIds': Required['list[ProviderCallId]'], 'fixtureOnly': Required['bool']})

RuntimeExecutionProviderFailure = TypedDict('RuntimeExecutionProviderFailure', {'status': Required["Literal['provider_failed', 'provider_unknown']"], 'proposals': Required['list[AgentProposal]'], 'attemptedProviderCallIds': Required['list[ProviderCallId]'], 'fixtureOnly': Required['bool'], 'failedStepId': NotRequired['str'], 'errorCode': Required['str']})

RuntimeExecutionRejected = TypedDict('RuntimeExecutionRejected', {'status': Required["Literal['rejected']"], 'proposals': Required['list[AgentProposal]'], 'attemptedProviderCallIds': Required['list[ProviderCallId]'], 'fixtureOnly': Required['bool'], 'failedStepId': NotRequired['str'], 'errorCode': Required['str']})

RuntimeExecutionRequest = TypedDict('RuntimeExecutionRequest', {'schemaVersion': Required['SchemaVersion'], 'steps': Required['list[RuntimeActorStep]']})

RuntimeExecutionResult: TypeAlias = 'Union[RuntimeExecutionProposed, RuntimeExecutionRejected, RuntimeExecutionProviderFailure]'

RuntimeMetricsBucketV1 = TypedDict('RuntimeMetricsBucketV1', {'upperMilliseconds': Required['Union[Literal[5, 25, 100, 250, 1000, 5000, 30000], None]'], 'count': Required['Counter']})

RuntimeMetricsQueryV1 = TypedDict('RuntimeMetricsQueryV1', {'schemaVersion': Required["Literal['1']"]})

RuntimeMetricsSeriesV1 = TypedDict('RuntimeMetricsSeriesV1', {'operationId': Required['str'], 'role': Required["Literal['PLAYER', 'AUTHOR', 'OPERATOR']"], 'completed': Required['Counter'], 'responses2xx': Required['Counter'], 'responses3xx': Required['Counter'], 'responses4xx': Required['Counter'], 'responses5xx': Required['Counter'], 'writtenBytes': Required['Counter'], 'durationMilliseconds': Required['Counter'], 'buckets': Required['list[RuntimeMetricsBucketV1]']})

RuntimeMetricsSnapshotV1: TypeAlias = 'Union[TypedDict(\'RuntimeMetricsSnapshotV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'kind\': Required["Literal[\'runtime_metrics\']"], \'coverage\': Required["Literal[\'authenticated_canonical_json_http_single_process\']"], \'instanceId\': Required[\'Hash\'], \'tenantId\': Required[\'TenantId\'], \'region\': Required[\'Region\'], \'startedAt\': Required[\'UtcTimestamp\'], \'issuedAt\': Required[\'UtcTimestamp\'], \'expiresAt\': Required[\'UtcTimestamp\'], \'availability\': Required["Literal[\'observed\']"], \'countersCapped\': Required[\'bool\'], \'series\': Required[\'list[RuntimeMetricsSeriesV1]\']}), TypedDict(\'RuntimeMetricsSnapshotV1_oneOf\', {\'schemaVersion\': Required["Literal[\'1\']"], \'kind\': Required["Literal[\'runtime_metrics\']"], \'coverage\': Required["Literal[\'authenticated_canonical_json_http_single_process\']"], \'instanceId\': Required[\'Hash\'], \'tenantId\': Required[\'TenantId\'], \'region\': Required[\'Region\'], \'startedAt\': Required[\'UtcTimestamp\'], \'issuedAt\': Required[\'UtcTimestamp\'], \'expiresAt\': Required[\'UtcTimestamp\'], \'availability\': Required["Literal[\'not_observed\']"], \'countersCapped\': Required[\'Literal[False]\'], \'series\': Required[\'list[RuntimeMetricsSeriesV1]\']})]'

RuntimePersonaLearningDirectiveV1 = TypedDict('RuntimePersonaLearningDirectiveV1', {'schemaVersion': Required["Literal['1']"], 'policyVersion': Required["Literal['dreamecho.persona_learning.public_evidence_private_output.v1']"], 'observerCharacterId': Required['CharacterId'], 'subjectId': Required['PrincipalId'], 'outputAudience': Required['CharacterAudience'], 'governanceRevision': Required['GovernanceRevision'], 'allowedFacets': Required["list[Literal['current_goal']]"], 'maxCandidates': Required['Literal[1]']})

RuntimePersonaTextExecutionResultV1 = TypedDict('RuntimePersonaTextExecutionResultV1', {'schemaVersion': Required["Literal['1']"], 'textResult': Required['RuntimeTextExecutionResultV1'], 'privatePersonaResults': Required['list[RuntimePrivatePersonaResultV1]']})

RuntimePrivatePersonaCandidateV1 = TypedDict('RuntimePrivatePersonaCandidateV1', {'kind': Required["Literal['story_persona_candidate']"], 'facet': Required["Literal['current_goal']"], 'value': Required['ProfileTextValue'], 'supportingEvidence': Required['list[EvidenceGroupId]'], 'counterEvidence': Required['list[EvidenceGroupId]'], 'sourceManifest': Required['SourceManifest']})

RuntimePrivatePersonaResultV1 = TypedDict('RuntimePrivatePersonaResultV1', {'schemaVersion': Required["Literal['1']"], 'policyVersion': Required["Literal['dreamecho.persona_learning.public_evidence_private_output.v1']"], 'contextId': Required['ContextId'], 'contextHash': Required['Hash'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'observerCharacterId': Required['CharacterId'], 'subjectId': Required['PrincipalId'], 'outputAudience': Required['CharacterAudience'], 'governanceRevision': Required['GovernanceRevision'], 'candidates': Required['list[RuntimePrivatePersonaCandidateV1]']})

RuntimeRelationshipLearningDirectiveV1 = TypedDict('RuntimeRelationshipLearningDirectiveV1', {'schemaVersion': Required["Literal['1']"], 'policyVersion': Required["Literal['dreamecho.relationship_learning.public_evidence.v1']"], 'observerCharacterId': Required['CharacterId'], 'governanceRevision': Required['GovernanceRevision'], 'allowedLayers': Required["list[Literal['l5_relationship']]"], 'maxCandidates': Required['Literal[1]']})

RuntimeTextExecutionObservationV1 = TypedDict('RuntimeTextExecutionObservationV1', {'schemaVersion': Required["Literal['1']"], 'providerIdentity': Required['str'], 'providerCallId': Required['ProviderCallId'], 'dispatchAuthorizationId': Required['DispatchId'], 'runtimeRequestHash': Required['Hash'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'transport': Required['RuntimeTextTransportObservationV1']})

RuntimeTextExecutionResultV1 = TypedDict('RuntimeTextExecutionResultV1', {'schemaVersion': Required["Literal['1']"], 'result': Required['RuntimeExecutionResult'], 'observations': Required['list[RuntimeTextExecutionObservationV1]']})

RuntimeTextTransportNotSentV1 = TypedDict('RuntimeTextTransportNotSentV1', {'state': Required["Literal['not_sent']"], 'reason': Required["Literal['deadline_elapsed', 'configuration_unavailable', 'request_budget_exceeded', 'local_capacity_unavailable']"], 'providerRequestHash': Required['Union[Hash, None]']})

RuntimeTextTransportObservationV1: TypeAlias = 'Union[RuntimeTextTransportNotSentV1, RuntimeTextTransportResponseV1, RuntimeTextTransportUnknownV1]'

RuntimeTextTransportResponseV1 = TypedDict('RuntimeTextTransportResponseV1', {'state': Required["Literal['response_received']"], 'outputState': Required["Literal['none', 'complete']"], 'providerRequestHash': Required['Hash'], 'providerResponseHash': Required['Hash'], 'httpStatus': Required['int'], 'billingItemId': Required['Union[str, None]'], 'usage': Required['RuntimeTextUsageObservationV1']})

RuntimeTextTransportUnknownV1 = TypedDict('RuntimeTextTransportUnknownV1', {'state': Required["Literal['unknown']"], 'outputState': Required["Literal['unknown', 'partial']"], 'providerRequestHash': Required['Union[Hash, None]'], 'observedResponseBytesHash': Required['Union[Hash, None]'], 'observedResponseBytes': Required['Counter'], 'reason': Required["Literal['transport_error', 'deadline_elapsed', 'response_budget_exceeded', 'invalid_response', 'unverified_rejection']"]})

RuntimeTextUsageAbsentV1 = TypedDict('RuntimeTextUsageAbsentV1', {'kind': Required["Literal['absent']"]})

RuntimeTextUsageObservationV1: TypeAlias = 'Union[RuntimeTextUsageAbsentV1, RuntimeTextUsageReportedV1]'

RuntimeTextUsageReportedV1 = TypedDict('RuntimeTextUsageReportedV1', {'kind': Required["Literal['reported']"], 'inputTokens': Required['Counter'], 'outputTokens': Required['Counter'], 'totalTokens': Required['Counter'], 'cachedInputTokens': Required['Union[Counter, None]']})

SayIntent = TypedDict('SayIntent', {'type': Required["Literal['say']"], 'text': Required['str']})

SceneCue = TypedDict('SceneCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['scene']"], 'sceneId': Required['SceneId']})

SceneId: TypeAlias = 'str'

SchemaVersion: TypeAlias = "Literal['1']"

ScopeIdentity = TypedDict('ScopeIdentity', {'tenantId': Required['TenantId'], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId']})

SemanticMemory = TypedDict('SemanticMemory', {'memoryId': Required['MemoryId'], 'ownerPrincipalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'recordedAt': Required['UtcTimestamp'], 'validPeriod': Required['ValidPeriod'], 'lifecycle': Required['Lifecycle'], 'revision': Required['PositiveCounter'], 'layer': Required["Literal['l4_semantic']"], 'fact': Required['ProfileFact'], 'evidenceGroups': Required['list[EvidenceGroupId]']})

SentDispatchAuthorization = TypedDict('SentDispatchAuthorization', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'stepId': Required['str'], 'planRevision': Required['Counter'], 'callAttempt': Required['PositiveCounter'], 'routeSnapshotHash': Required['Hash'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'budget': Required['CallBudget'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'status': Required["Literal['sent']"], 'authorizedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'sendBoundary': Required['DispatchSendBoundary']})

SessionMemory = TypedDict('SessionMemory', {'memoryId': Required['MemoryId'], 'ownerPrincipalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'recordedAt': Required['UtcTimestamp'], 'validPeriod': Required['ValidPeriod'], 'lifecycle': Required['Lifecycle'], 'revision': Required['PositiveCounter'], 'layer': Required["Literal['l2_session']"], 'sceneId': Required['SceneId'], 'summary': Required['ApprovedText'], 'evidenceGroups': Required['list[EvidenceGroupId]'], 'watermark': Required['SourceWatermark']})

SettlementId: TypeAlias = 'str'

ShortText: TypeAlias = 'str'

SkillDefinition = TypedDict('SkillDefinition', {'skillId': Required['SkillId'], 'version': Required['Hash'], 'responsibility': Required["Literal['director', 'actor', 'continuity', 'memory', 'authoring']"], 'inputSchemaRef': Required['str'], 'outputSchemaRef': Required['str'], 'sourceManifest': Required['SourceManifest'], 'allowedActions': Required["list[Literal['context.read', 'proposal.submit']]"], 'maxDepth': Required['int'], 'deadlineMs': Required['int'], 'budgetOwner': Required["Literal['parent_turn', 'independent_memory_job']"], 'failurePolicy': Required["Literal['reject', 'controlled_fallback']"]})

SkillId: TypeAlias = 'str'

SnapshotRequired = TypedDict('SnapshotRequired', {'kind': Required["Literal['snapshot_required']"], 'runId': Required['RunId'], 'snapshotRequired': Required['Literal[True]'], 'reason': Required["Literal['retention_window_exceeded', 'governance_epoch_changed', 'cursor_expired', 'cursor_scope_changed']"], 'snapshotPath': Required['str']})

SoundCue = TypedDict('SoundCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['sound']"], 'asset': Required['AssetRef'], 'channel': Required["Literal['music', 'effect', 'ambient']"], 'volumePercent': Required['int'], 'loop': Required['bool']})

SourceGrant = TypedDict('SourceGrant', {'grantId': Required['SourceGrantId'], 'source': Required['SourceRef'], 'readScope': Required['ReadScope'], 'permissions': Required['list[Permission]'], 'validPeriod': Required['ValidPeriod'], 'governanceRevision': Required['GovernanceRevision']})

SourceGrantId: TypeAlias = 'str'

SourceId: TypeAlias = 'str'

SourceManifest = TypedDict('SourceManifest', {'manifestHash': Required['Hash'], 'sources': Required['list[SourceRef]'], 'governanceRevision': Required['GovernanceRevision']})

SourceRef = TypedDict('SourceRef', {'sourceId': Required['SourceId'], 'sourceRevision': Required['PositiveCounter'], 'contentHash': Required['Hash'], 'governanceRevision': Required['GovernanceRevision']})

SourceWatermark = TypedDict('SourceWatermark', {'sourceSequence': Required['Counter'], 'profileRevision': Required['Counter'], 'governanceRevision': Required['GovernanceRevision'], 'cutoffAt': Required['UtcTimestamp']})

SpendingAcceptance = TypedDict('SpendingAcceptance', {'kind': Required["Literal['spending_authorization']"], 'spendingAuthorizationId': Required['SpendingAuthorizationId']})

SpendingAuthorizationId: TypeAlias = 'str'

StandardPerformanceModelV1 = TypedDict('StandardPerformanceModelV1', {'key': Required['str'], 'capability': Required['PerformanceCapabilityKey'], 'label': Required['PerformanceLabelV1'], 'providerProfileKey': Required['str'], 'providerModelKey': Required['str'], 'enabled': Required['bool'], 'providerCostUpperBound': Required['CreditUnits'], 'providerCostCurrency': Required['str'], 'maxInputTokens': Required['int'], 'maxOutputTokens': Required['int'], 'requestTimeoutMs': Required['int']})

Static2DSemanticsPolicy = TypedDict('Static2DSemanticsPolicy', {'schemaVersion': Required["Literal['1']"], 'renderer': Required["Literal['static_2d']"], 'readerProtocol': Required["Literal['1']"], 'decisionSemantics': Required["Literal['core_validated_idempotent_v1']"], 'textSemantics': Required["Literal['plain_text_no_markup_v1']"], 'avatarSemantics': Required["Literal['static_avatar_finite_expression_v2']"], 'audioSemantics': Required["Literal['silent_text_equivalent_v1']"], 'cameraSemantics': Required["Literal['no_camera_motion_v1']"], 'decisionAuthority': Required["Literal['core_only_no_replay_v1']"], 'gestureSemantics': Required["Literal['finite_static_caption_v1']"], 'intensitySemantics': Required["Literal['integer_0_100_buckets_0_1_33_34_66_67_100_v1']"], 'stageStateSemantics': Required["Literal['sticky_sequence_scene_reset_v1']"]})

StaticStageExpressionState = TypedDict('StaticStageExpressionState', {'characterId': Required['CharacterId'], 'expression': Required["Literal['neutral', 'smile', 'sad', 'surprised', 'concerned', 'angry']"], 'intensity': Required['int'], 'bucket': Required["Literal['neutral', 'subtle', 'normal', 'strong']"]})

StaticStageGestureState = TypedDict('StaticStageGestureState', {'characterId': Required['CharacterId'], 'gesture': Required["Literal['none', 'nod', 'shake_head', 'wave', 'point']"], 'intensity': Required['int'], 'bucket': Required["Literal['neutral', 'subtle', 'normal', 'strong']"]})

StaticStageGoldenCase = TypedDict('StaticStageGoldenCase', {'name': Required['str'], 'plan': Required['PresentationPlan'], 'samples': Required['list[StaticStageSample]']})

StaticStageGoldenCorpus = TypedDict('StaticStageGoldenCorpus', {'schemaVersion': Required["Literal['1']"], 'cases': Required['list[StaticStageGoldenCase]']})

StaticStageSample = TypedDict('StaticStageSample', {'throughSequence': Required['Counter'], 'expressions': Required['list[StaticStageExpressionState]'], 'gestures': Required['list[StaticStageGestureState]'], 'dialogue': Required['Union[DialogueCue, None]']})

StillReconcilingInspection = TypedDict('StillReconcilingInspection', {'status': Required["Literal['still_reconciling']"], 'turnId': Required['TurnId'], 'commitKey': Required['CommitKey'], 'reason': Required["Literal['receipt_absent', 'authority_unavailable', 'continuity_unproven', 'lock_timeout', 'budget_exhausted', 'decision_unknown']"]})

StoryProfileCommandLocatedV1 = TypedDict('StoryProfileCommandLocatedV1', {'kind': Required["Literal['located']"], 'receipt': Required['StoryProfileCommandReceiptV1']})

StoryProfileCommandNotLocatedV1 = TypedDict('StoryProfileCommandNotLocatedV1', {'kind': Required["Literal['not_located']"], 'resultIsNoncommitProof': Required['Literal[False]']})

StoryProfileCommandOriginalQueryV1 = TypedDict('StoryProfileCommandOriginalQueryV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.story_profile.command.v1']"], 'observerCharacterId': Required['CharacterId'], 'targetBindingHash': Required['Hash'], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash']})

StoryProfileCommandOriginalResultV1: TypeAlias = 'Union[StoryProfileCommandLocatedV1, StoryProfileCommandNotLocatedV1]'

StoryProfileCommandReceiptV1 = TypedDict('StoryProfileCommandReceiptV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.story_profile.command.v1']"], 'operationId': Required['OperationId'], 'operationType': Required["Literal['story_profile.command.v1']"], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'targetBindingHash': Required['Hash'], 'action': Required["Literal['confirm', 'correct', 'relationship_feedback']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'previousAnnotationRevision': Required['Counter'], 'annotationRevision': Required['PositiveCounter'], 'memoryId': Required['MemoryId'], 'factId': Required['Union[FactId, None]'], 'resultKind': Required["Literal['explicit_story_statement', 'relationship_feedback']"], 'statementSource': Required["TypedDict('StoryProfileCommandReceiptV1_statementSource', {'sourceId': Required['SourceId'], 'sourceRevision': Required['PositiveCounter'], 'contentHash': Required['Hash']})"], 'observationId': Required['ObservationId'], 'acquisitionId': Required['AcquisitionId'], 'createdAt': Required['UtcTimestamp']})

StoryProfileCommandRequestV1 = TypedDict('StoryProfileCommandRequestV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.story_profile.command.v1']"], 'observerCharacterId': Required['CharacterId'], 'purpose': Required["Literal['story_generation', 'character_response']"], 'expectedWorldRevision': Required['Counter'], 'target': Required['StoryProfileCommandTargetV1'], 'expectedAnnotationRevision': Required['Counter'], 'action': Required["Literal['confirm', 'correct', 'relationship_feedback']"], 'statement': Required['str']})

StoryProfileCommandTargetQueryV1 = TypedDict('StoryProfileCommandTargetQueryV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.story_profile.command.v1']"], 'observerCharacterId': Required['CharacterId'], 'purpose': Required["Literal['story_generation', 'character_response']"], 'expectedWorldRevision': Required['Counter'], 'target': Required['StoryProfileCommandTargetV1']})

StoryProfileCommandTargetReadyV1 = TypedDict('StoryProfileCommandTargetReadyV1', {'kind': Required["Literal['ready']"], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'targetBindingHash': Required['Hash'], 'annotationRevision': Required['Counter'], 'lease': Required['StoryProfilesReadLeaseV1'], 'target': Required['StoryProfileCommandTargetV1'], 'sourceManifest': Required['SourceManifest']})

StoryProfileCommandTargetV1: TypeAlias = 'Union[StoryProfileSemanticTargetV1, StoryProfileRelationshipTargetV1]'

StoryProfileControlTarget = TypedDict('StoryProfileControlTarget', {'kind': Required["Literal['story']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId']})

StoryProfileRelationshipTargetV1 = TypedDict('StoryProfileRelationshipTargetV1', {'memoryId': Required['MemoryId'], 'memoryRevision': Required['PositiveCounter'], 'originScope': Required['ScopeIdentity'], 'recordHash': Required['Hash'], 'primarySource': Required['SourceRef'], 'layer': Required["Literal['l5_relationship']"], 'relationshipRevision': Required['Counter']})

StoryProfileSemanticTargetV1 = TypedDict('StoryProfileSemanticTargetV1', {'memoryId': Required['MemoryId'], 'memoryRevision': Required['PositiveCounter'], 'originScope': Required['ScopeIdentity'], 'recordHash': Required['Hash'], 'primarySource': Required['SourceRef'], 'layer': Required["Literal['l4_semantic']"], 'factId': Required['FactId'], 'factRevision': Required['PositiveCounter']})

StoryProfilesEvidenceV1: TypeAlias = 'Union[StoryProfilesNativeEvidenceV1, BranchForkInheritedMemoryV1]'

StoryProfilesNativeEvidenceV1 = TypedDict('StoryProfilesNativeEvidenceV1', {'kind': Required["Literal['native_cognition']"], 'memory': Required['SemanticMemory'], 'primarySourceId': Required['SourceId']})

StoryProfilesReadLeaseV1 = TypedDict('StoryProfilesReadLeaseV1', {'kind': Required["Literal['owner_bound']"], 'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'authorizationVersion': Required['PositiveCounter'], 'sourceManifestHash': Required['Hash'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

StoryProfilesReadQueryV1 = TypedDict('StoryProfilesReadQueryV1', {'protocol': Required["Literal['dreamecho.story_profiles.v1']"], 'observerCharacterId': Required['CharacterId']})

StoryProfilesReadResultV1: TypeAlias = 'Union[StoryProfilesReadyV1, StoryProfilesUnavailableV1]'

StoryProfilesReadyV1 = TypedDict('StoryProfilesReadyV1', {'kind': Required["Literal['ready']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'observerCharacterId': Required['CharacterId'], 'snapshot': Required['StoryProfilesSnapshotV1'], 'snapshotHash': Required['Hash'], 'lease': Required['StoryProfilesReadLeaseV1']})

StoryProfilesSnapshotV1 = TypedDict('StoryProfilesSnapshotV1', {'schemaVersion': Required["Literal['1']"], 'protocol': Required["Literal['dreamecho.story_profiles.v1']"], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'worldRevision': Required['Counter'], 'completeness': Required["Literal['complete']"], 'playerPersona': Required['PlayerPersonaView'], 'characterPerspective': Required['CharacterPerspectiveView'], 'evidence': Required['list[StoryProfilesEvidenceV1]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

StoryProfilesUnavailableV1 = TypedDict('StoryProfilesUnavailableV1', {'kind': Required["Literal['unavailable']"], 'instanceId': Required['InstanceId'], 'branchId': Required['BranchId'], 'observerCharacterId': Required['CharacterId'], 'reason': Required["Literal['source_unavailable', 'complete_view_limit', 'observer_unavailable']"]})

StoryReadScope: TypeAlias = 'Union[PublicSceneReadScope, CharacterReadScope]'

StreamCursorBinding = TypedDict('StreamCursorBinding', {'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'runId': Required['RunId'], 'lastSequence': Required['Counter'], 'audienceRevision': Required['Counter'], 'deletionEpoch': Required['Counter'], 'permissionRevision': Required['Counter'], 'expiresAt': Required['UtcTimestamp']})

StreamEgressBounds = TypedDict('StreamEgressBounds', {'kind': Required["Literal['stream_events']"], 'runId': Required['RunId'], 'firstSequence': Required['Counter'], 'lastSequence': Required['Counter'], 'maxEvents': Required['int'], 'maxBytes': Required['int']})

StreamEvent: TypeAlias = 'Union[GenerationProgressEvent, TurnCommittedEvent, RunFailedEvent, RunCancelledEvent, MediaReadyEvent]'

StreamEventBatch = TypedDict('StreamEventBatch', {'kind': Required["Literal['events']"], 'runId': Required['RunId'], 'events': Required['list[StreamEvent]'], 'nextCursor': Required['OpaqueToken'], 'snapshotRequired': Required['Literal[False]']})

StreamFrame: TypeAlias = 'Union[StreamEvent, SnapshotRequired]'

StreamReadResult: TypeAlias = 'Union[StreamEventBatch, SnapshotRequired]'

SubjectBindingEvidence = TypedDict('SubjectBindingEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['subject_binding']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

SubmitPublicationUGCReviewRequestV1 = TypedDict('SubmitPublicationUGCReviewRequestV1', {'schemaVersion': Required["Literal['1']"], 'target': Required['PublicationUGCTargetV1'], 'expectedBindingHash': Required['Hash'], 'visibility': Required["Literal['unlisted', 'public']"], 'rightsDeclaration': Required["Literal['i_have_reviewed_and_hold_publication_rights']"]})

SubscriptionOfferV1 = TypedDict('SubscriptionOfferV1', {'key': Required['str'], 'label': Required['PerformanceLabelV1'], 'enabled': Required['bool'], 'grantedModeKeys': Required['list[ExperienceModeKey]'], 'quotaPolicyKeys': Required['list[str]'], 'price': Required['TypedDict(\'SubscriptionOfferV1_price\', {\'currency\': Required[\'str\'], \'minorUnits\': Required[\'CreditUnits\'], \'billingInterval\': Required["Literal[\'month\']"]})']})

SucceededDispatchAuthorization = TypedDict('SucceededDispatchAuthorization', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'stepId': Required['str'], 'planRevision': Required['Counter'], 'callAttempt': Required['PositiveCounter'], 'routeSnapshotHash': Required['Hash'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'budget': Required['CallBudget'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'status': Required["Literal['succeeded']"], 'authorizedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'sendBoundary': Required['DispatchSendBoundary']})

SupportedPrivatePlaytestCompilerPolicy: TypeAlias = 'Union[PrivatePlaytestCompilerPolicy, PrivatePlaytestCompilerPolicyV2, PrivatePlaytestCompilerPolicyV3, PrivatePlaytestCompilerPolicyV4, PrivatePlaytestCompilerPolicyV5]'

SupportedPrivatePlaytestLimits: TypeAlias = 'Union[PrivatePlaytestLimits, PrivatePlaytestLimitsV4, PrivatePlaytestLimitsV5]'

SupportedPublicPlaytestProjection: TypeAlias = 'Union[PublicPlaytestProjection, PublicPlaytestProjectionV2, PublicPlaytestProjectionV3, PublicPlaytestProjectionV4, PublicPlaytestProjectionV5]'

SuppressionId: TypeAlias = 'str'

TemporalLimitEvidence = TypedDict('TemporalLimitEvidence', {'source': Required['SourceRef'], 'role': Required["Literal['temporal_limit']"], 'text': Required['ApprovedText'], 'eventSequence': Required['Counter']})

TenantId: TypeAlias = 'str'

TimelineBranch = TypedDict('TimelineBranch', {'branchId': Required['BranchId'], 'instanceId': Required['InstanceId'], 'parentBranchId': NotRequired['BranchId'], 'forkEventSequence': Required['Counter'], 'worldRevision': Required['Counter'], 'createdAt': Required['UtcTimestamp']})

TraceParent: TypeAlias = 'str'

TransitionCue = TypedDict('TransitionCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['transition']"], 'transition': Required["Literal['cut', 'fade', 'dissolve']"], 'fallback': Required["Literal['cut']"]})

Turn = TypedDict('Turn', {'turnId': Required['TurnId'], 'runId': Required['RunId'], 'scope': Required['ScopeIdentity'], 'principalId': Required['PrincipalId'], 'clientMessageId': Required['ClientMessageId'], 'inputFingerprint': Required['Hash'], 'commitKey': Required['CommitKey'], 'businessOutcome': Required['BusinessOutcome'], 'acceptedWorldRevision': Required['Counter'], 'acceptedAt': Required['UtcTimestamp'], 'quoteId': NotRequired['QuoteId'], 'reservationId': NotRequired['ReservationId'], 'reservedCredits': Required['CreditUnits']})

TurnAcceptedResponse = TypedDict('TurnAcceptedResponse', {'turnId': Required['TurnId'], 'runId': Required['RunId'], 'status': Required["Literal['accepted']"], 'acceptedWorldRevision': Required['Counter'], 'operationId': Required['OperationId'], 'quoteVersion': NotRequired['QuoteId'], 'reservedCredits': Required['CreditUnits'], 'eventsPath': Required['str']})

TurnCommittedEvent = TypedDict('TurnCommittedEvent', {'eventId': Required['EventId'], 'schemaVersion': Required['SchemaVersion'], 'runId': Required['RunId'], 'turnId': Required['TurnId'], 'attempt': Required['Counter'], 'sequence': Required['Counter'], 'occurredAt': Required['UtcTimestamp'], 'commitStatus': Required["Literal['committed']"], 'eventType': Required["Literal['turn.committed']"], 'payload': Required['CommittedRunResult']})

TurnControl = TypedDict('TurnControl', {'scope': Required['ScopeIdentity'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'commitKey': Required['CommitKey'], 'inputFingerprint': Required['Hash'], 'authorityGeneration': Required['Counter'], 'executionFence': Required['Counter'], 'controlVersion': Required['Counter'], 'businessOutcome': Required['BusinessOutcome'], 'activeCommitAttemptId': NotRequired['CommitAttemptId']})

TurnId: TypeAlias = 'str'

TurnOperationIdentity = TypedDict('TurnOperationIdentity', {'operationId': Required['OperationId'], 'operationType': Required["Literal['turn.create']"], 'idempotencyKey': Required['IdempotencyKey'], 'ownerPrincipalId': Required['PrincipalId'], 'sessionEpoch': Required['Counter'], 'targetId': Required['BranchId'], 'payloadHash': Required['Hash']})

UnavailableAuthority = TypedDict('UnavailableAuthority', {'clusterIdentity': Required['str'], 'databaseIdentity': Required['str'], 'databaseIncarnation': Required['str'], 'authorityGeneration': Required['Counter'], 'recoveryGeneration': Required['Counter'], 'acceptableWriterIdentity': Required['str'], 'classification': Required["Literal['same_authority_continuous', 'new_authority_preserved', 'recovered_history_unproven']"], 'preservedScope': Required['AuthorityPreservationScope'], 'priorAuthorityClosedBoundary': Required['Hash'], 'applicableWalRange': Required['str'], 'evidenceSource': Required["Literal['same_authority_lock', 'wal_archive', 'synchronous_replication', 'independent_witness', 'attempt_noncommit_proof']"], 'evidenceHash': Required['Hash'], 'oldWriterIsolated': Required['bool'], 'proofValidUntil': Required['UtcTimestamp'], 'ready': Required['Literal[False]'], 'governanceReady': Required['bool']})

UninitializedCurrentProfiles = TypedDict('UninitializedCurrentProfiles', {'availability': Required["Literal['not_initialized']"], 'views': Required['list[ExplicitAddressPreferenceView]'], 'profileRevision': Required['Literal[0]'], 'watermark': Required['InitialAccountProfileWatermark'], 'governanceRevision': Required['InitialAccountGovernanceRevision']})

UnknownDispatchAuthorization = TypedDict('UnknownDispatchAuthorization', {'dispatchAuthorizationId': Required['DispatchId'], 'providerCallId': Required['ProviderCallId'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'stepId': Required['str'], 'planRevision': Required['Counter'], 'callAttempt': Required['PositiveCounter'], 'routeSnapshotHash': Required['Hash'], 'requestHash': Required['Hash'], 'providerIdentity': Required['str'], 'providerIdempotencyKey': Required['IdempotencyKey'], 'budget': Required['CallBudget'], 'executionFence': Required['Counter'], 'authorityGeneration': Required['Counter'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'status': Required["Literal['unknown']"], 'authorizedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'sendBoundary': Required['DispatchSendBoundary']})

UnknownOutcomeDetails = TypedDict('UnknownOutcomeDetails', {'operationId': Required['OperationId'], 'turnId': NotRequired['TurnId'], 'runId': NotRequired['RunId'], 'commitKey': NotRequired['CommitKey'], 'recoveryAction': Required["Literal['inspect_original']"]})

UnknownProviderUsageReceipt = TypedDict('UnknownProviderUsageReceipt', {'receiptId': Required['ReceiptId'], 'providerIdentity': Required['str'], 'providerCallId': Required['ProviderCallId'], 'callAttempt': Required['PositiveCounter'], 'dispatchAuthorizationId': Required['DispatchId'], 'providerRequestHash': Required['Hash'], 'billingItemId': Required['str'], 'rawReceiptHash': Required['Hash'], 'priceTableVersion': Required['Hash'], 'costCurrency': Required['str'], 'usageKnown': Required['Literal[False]'], 'noFurtherCost': Required['Literal[False]'], 'status': Required["Literal['unknown']"], 'disputeStatus': Required["Literal['none', 'open', 'resolved']"], 'responsibilityRetained': Required['Literal[True]'], 'receivedAt': Required['UtcTimestamp'], 'costUpperBound': Required['CreditUnits']})

UpdateCharacterAssetRequest = TypedDict('UpdateCharacterAssetRequest', {'definition': Required['CharacterAssetDefinition']})

UpdateContentDraftRequest: TypeAlias = 'CreateContentPackageRequest'

UpdateMemoryLearningSettingsRequest = TypedDict('UpdateMemoryLearningSettingsRequest', {'instanceId': Required['InstanceId'], 'learningEnabled': Required['bool'], 'expectedGovernanceRevision': Required['GovernanceRevision']})

UpdatePerformancePolicyRequest = TypedDict('UpdatePerformancePolicyRequest', {'definition': Required['PerformancePolicyDefinitionV1']})

UsageEventIdV1: TypeAlias = 'str'

UsageEventReceiptV1 = TypedDict('UsageEventReceiptV1', {'schemaVersion': Required["Literal['1']"], 'eventId': Required['UsageEventIdV1'], 'eventType': Required['UsageEventTypeV1'], 'purpose': Required["Literal['operational_analytics']"], 'trust': Required["Literal['client_reported']"], 'requestFingerprint': Required['Hash'], 'recordedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp']})

UsageEventRequestV1 = TypedDict('UsageEventRequestV1', {'schemaVersion': Required["Literal['1']"], 'eventId': Required['UsageEventIdV1'], 'eventType': Required['UsageEventTypeV1'], 'clientOccurredAt': Required['UtcTimestamp']})

UsageEventTypeV1: TypeAlias = "Literal['character_library_opened', 'story_library_opened', 'mode_picker_opened', 'memory_panel_opened', 'quote_reviewed', 'story_presented', 'ugc_editor_opened']"

UsageReportQueryV1 = TypedDict('UsageReportQueryV1', {'schemaVersion': Required["Literal['1']"], 'from': Required['UtcTimestamp'], 'to': Required['UtcTimestamp']})

UsageReportV1 = TypedDict('UsageReportV1', {'schemaVersion': Required["Literal['1']"], 'purpose': Required["Literal['operational_analytics']"], 'from': Required['UtcTimestamp'], 'to': Required['UtcTimestamp'], 'issuedAt': Required['UtcTimestamp'], 'expiresAt': Required['UtcTimestamp'], 'coverage': Required["Literal['backfill_pending', 'live_only', 'complete']"], 'clientTrust': Required["Literal['client_reported']"], 'clientRetentionStartsAt': Required['UtcTimestamp'], 'features': Required["list[TypedDict('UsageReportV1_features_items', {'eventType': Required['UsageEventTypeV1'], 'events': Required['Counter'], 'distinctPlayers': Required['Counter']})]"], 'business': Required["TypedDict('UsageReportV1_business', {'accepted': Required['Counter'], 'committed': Required['Counter'], 'aborted': Required['Counter'], 'reconciling': Required['Counter'], 'open': Required['Counter'], 'distinctPlayers': Required['Counter'], 'p95KnownTerminalMs': Required['Union[int, None]']})"], 'financeAvailability': Required["Literal['not_connected']"]})

UseItemIntent = TypedDict('UseItemIntent', {'type': Required["Literal['use_item']"], 'itemId': Required['ItemId'], 'targetCharacterId': NotRequired['CharacterId']})

UserPreferenceFact = TypedDict('UserPreferenceFact', {'factId': Required['FactId'], 'subjectKind': Required["Literal['real_user']"], 'subjectId': Required['PrincipalId'], 'scope': Required['PrincipalReadScope'], 'facet': Required["Literal['address', 'language', 'response_length', 'input_mode', 'story_pace', 'exploration', 'challenge', 'animation', 'current_goal', 'relationship_impression']"], 'value': Required['ProfileValue'], 'evidenceStatus': Required['EvidenceStatus'], 'sourceRefs': Required['list[SourceRef]'], 'sourceRevision': Required['PositiveCounter'], 'validPeriod': Required['ValidPeriod'], 'recordedAt': Required['UtcTimestamp'], 'purpose': Required['Purpose'], 'visibility': Required['OutputAudience'], 'supportingEvidence': Required['list[EvidenceGroupId]'], 'counterEvidence': Required['list[EvidenceGroupId]'], 'revision': Required['PositiveCounter'], 'deletionEpoch': Required['Counter'], 'lifecycle': Required['Lifecycle'], 'governanceRevision': Required['GovernanceRevision']})

UserPreferenceView = TypedDict('UserPreferenceView', {'kind': Required["Literal['user_preference']"], 'profileId': Required['ProfileId'], 'tenantId': Required['TenantId'], 'principalId': Required['PrincipalId'], 'profileRevision': Required['Counter'], 'facts': Required['list[UserPreferenceFact]'], 'sourceManifest': Required['SourceManifest'], 'watermark': Required['SourceWatermark'], 'governanceRevision': Required['GovernanceRevision']})

UtcTimestamp: TypeAlias = 'str'

ValidPeriod = TypedDict('ValidPeriod', {'startsAt': Required['UtcTimestamp'], 'endsAt': NotRequired['UtcTimestamp']})

ValidationErrorDetails = TypedDict('ValidationErrorDetails', {'violations': Required['list[ValidationErrorItem]']})

ValidationErrorItem = TypedDict('ValidationErrorItem', {'path': Required['str'], 'rule': Required["Literal['required', 'type', 'range', 'enum', 'additional_property', 'union', 'format', 'source_scope', 'complete_evidence']"]})

VoiceCue = TypedDict('VoiceCue', {'cueId': Required['CueId'], 'sequence': Required['Counter'], 'startOffsetMs': Required['int'], 'durationMs': Required['int'], 'type': Required["Literal['voice']"], 'characterId': Required['CharacterId'], 'asset': Required['AssetRef'], 'segmentStartMs': Required['Counter'], 'segmentEndMs': Required['Counter'], 'subtitleCueId': Required['CueId'], 'availability': Required["Literal['pending', 'ready', 'failed']"], 'fallback': Required["Literal['text_only']"]})

Wallet = TypedDict('Wallet', {'walletId': Required['WalletId'], 'creditUnit': Required["Literal['dreamecho_credit']"], 'postedBalance': Required['CreditUnits'], 'availableUnits': Required['CreditUnits'], 'heldUnits': Required['CreditUnits'], 'revision': Required['Counter']})

WalletId: TypeAlias = 'str'

WithdrawPublicationUGCRequestV1 = TypedDict('WithdrawPublicationUGCRequestV1', {'schemaVersion': Required["Literal['1']"], 'publicationId': Required['PublicationId'], 'expectedPublicationHash': Required['Hash'], 'reason': Required['str']})

WorkingMemory = TypedDict('WorkingMemory', {'memoryId': Required['MemoryId'], 'ownerPrincipalId': Required['PrincipalId'], 'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision'], 'recordedAt': Required['UtcTimestamp'], 'validPeriod': Required['ValidPeriod'], 'lifecycle': Required['Lifecycle'], 'revision': Required['PositiveCounter'], 'layer': Required["Literal['l1_working']"], 'runId': Required['RunId'], 'currentIntent': Required['ApprovedText'], 'expiresAt': Required['UtcTimestamp']})

WorkingTurnIntent = TypedDict('WorkingTurnIntent', {'turnId': Required['TurnId'], 'source': Required['SourceRef'], 'intent': Required['PlayerIntent'], 'readScope': Required['ReadScope'], 'outputAudience': Required['OutputAudience']})

WorldCommittedDomainEvent = TypedDict('WorldCommittedDomainEvent', {'eventType': Required["Literal['dreamecho.world.event_committed.v1']"], 'eventId': Required['EventId'], 'schemaVersion': Required['SchemaVersion'], 'scope': Required['ScopeIdentity'], 'turnId': Required['TurnId'], 'runId': Required['RunId'], 'worldRevision': Required['Counter'], 'occurredAt': Required['UtcTimestamp'], 'receipt': Required['CommitReceipt']})

WorldCreationLocated = TypedDict('WorldCreationLocated', {'kind': Required["Literal['located']"], 'idempotencyKey': Required['IdempotencyKey'], 'requestFingerprint': Required['Hash'], 'result': Required['CreateWorldInstanceResponse']})

WorldCreationNotLocated: TypeAlias = 'OriginalReceiptNotLocated'

WorldCreationReadQuery: TypeAlias = 'OriginalRequestReadQuery'

WorldCreationReadResult: TypeAlias = 'Union[WorldCreationLocated, WorldCreationNotLocated]'

WorldEntryView: TypeAlias = 'Union[PrivatePlaytestEntryAvailable, PrivatePlaytestEntryUnavailable]'

WorldInstance = TypedDict('WorldInstance', {'instanceId': Required['InstanceId'], 'contentVersion': Required['Hash'], 'rootBranchId': Required['BranchId'], 'revision': Required['Counter'], 'createdAt': Required['UtcTimestamp']})

WorldOpeningReadQuery = TypedDict('WorldOpeningReadQuery', {'openingProtocol': Required["Literal['dreamecho.initial_opening.v1']"], 'clientCapabilities': Required['ClientCapabilities']})

WorldOpeningReadResult: TypeAlias = 'Union[WorldOpeningReady, WorldOpeningUnavailable, WorldOpeningUpgradeRequired]'

WorldOpeningReady = TypedDict('WorldOpeningReady', {'kind': Required["Literal['ready']"], 'instanceId': Required['InstanceId'], 'currentBranchId': Required['BranchId'], 'currentWorldRevision': Required['Counter'], 'presentationKind': Required["Literal['initial_entry_history']"], 'plan': Required['InitialOpeningPlan'], 'planHash': Required['Hash'], 'admission': Required['CompatibilityAdmission'], 'lease': Required['InitialOpeningReadLease']})

WorldOpeningUnavailable = TypedDict('WorldOpeningUnavailable', {'kind': Required["Literal['unavailable']"], 'instanceId': Required['InstanceId'], 'currentBranchId': Required['BranchId'], 'reason': Required["Literal['not_available']"]})

WorldOpeningUpgradeRequired = TypedDict('WorldOpeningUpgradeRequired', {'kind': Required["Literal['upgrade_required']"], 'instanceId': Required['InstanceId'], 'currentBranchId': Required['BranchId'], 'admission': Required['CompatibilityAdmission']})

WorldPerception = TypedDict('WorldPerception', {'scope': Required['ScopeIdentity'], 'observerCharacterId': Required['CharacterId'], 'sceneId': Required['SceneId'], 'worldRevision': Required['Counter'], 'visibleCharacterIds': Required['list[CharacterId]'], 'visibleItemIds': Required['list[ItemId]'], 'allowedActions': Required["list[Literal['say', 'choose', 'explore', 'use_item']]"], 'observationRefs': Required['list[ObservationId]'], 'sourceManifest': Required['SourceManifest'], 'governanceRevision': Required['GovernanceRevision']})

WorldSourceArchiveAvailableV1 = TypedDict('WorldSourceArchiveAvailableV1', {'availability': Required["Literal['available']"], 'metadata': Required['WorldSourceArchiveMetadataV1'], 'payloadJson': Required['str']})

WorldSourceArchiveErasureRequestV1 = TypedDict('WorldSourceArchiveErasureRequestV1', {'payloadSha256': Required['Hash']})

WorldSourceArchiveErasureV1 = TypedDict('WorldSourceArchiveErasureV1', {'archiveId': Required['str'], 'payloadSha256': Required['Hash'], 'erasureId': Required['ErasureId'], 'erasedAt': Required['UtcTimestamp']})

WorldSourceArchiveInputV1 = TypedDict('WorldSourceArchiveInputV1', {'archiveId': Required['str'], 'format': Required["Literal['jtgo.theater_definition.v1']"], 'payloadJson': Required['str'], 'payloadSha256': Required['Hash'], 'sourceReference': Required['ContentTransferSourceReferenceV1']})

WorldSourceArchiveMetadataV1 = TypedDict('WorldSourceArchiveMetadataV1', {'archiveId': Required['str'], 'format': Required["Literal['jtgo.theater_definition.v1']"], 'payloadSha256': Required['Hash'], 'payloadUtf8Bytes': Required['int'], 'sourceReference': Required['ContentTransferSourceReferenceV1'], 'createdAt': Required['UtcTimestamp']})

WorldSourceArchiveNoneV1 = TypedDict('WorldSourceArchiveNoneV1', {'availability': Required["Literal['none']"]})

WorldSourceArchiveReadQueryV1 = TypedDict('WorldSourceArchiveReadQueryV1', {'draftId': Required['DraftId'], 'revision': Required['PositiveCounter'], 'contentHash': Required['Hash']})

WorldSourceArchiveSnapshotV1: TypeAlias = 'Union[WorldSourceArchiveAvailableV1, WorldSourceArchiveUnavailableV1, WorldSourceArchiveNoneV1]'

WorldSourceArchiveUnavailableV1 = TypedDict('WorldSourceArchiveUnavailableV1', {'availability': Required["Literal['unavailable']"], 'metadata': Required['WorldSourceArchiveMetadataV1'], 'reason': Required["Literal['world_erased', 'source_erased']"], 'unavailableAt': Required['UtcTimestamp']})

DREAMECHO_STATIC_2D_SEMANTIC_IDENTITY = 'sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb'

