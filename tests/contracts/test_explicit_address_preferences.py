"""Exact wire/JCS policy evidence only; current authority/clock provenance requires PostgreSQL."""
from __future__ import annotations
import ast,copy,hashlib,json
from pathlib import Path
import unittest
import rfc8785
from jsonschema import Draft202012Validator,FormatChecker
from scripts.dreamecho_generate import render_types

ROOT=Path(__file__).resolve().parents[2]
NEW_TYPES=('ExplicitAddressValue','ExplicitAddressReadScope','ExplicitAddressFact','ExplicitAddressPreferenceView',
 'InitialAccountGovernanceRevision','InitialAccountProfileWatermark','UninitializedCurrentProfiles','AvailableCurrentProfiles',
 'ExplicitPreferenceSettingRequest','ExplicitPreferenceSettingReceipt','ProfileCorrectionReceipt','ExplicitPreferenceCommandReceipt',
 'ExplicitPreferenceSettingReadQuery','ProfileCorrectionReadQuery','ExplicitPreferenceCommandReadQuery',
 'ExplicitPreferenceCommandLocated','ExplicitPreferenceCommandNotLocated','ExplicitPreferenceCommandReadResult',
 'ExplicitPreferenceSourceReadQuery','ExplicitPreferenceSourceAvailable','ExplicitPreferenceSourceUnavailable','ExplicitPreferenceSourceReadResult',
 'ExplicitPreferenceSettingFingerprintInput','ProfileCorrectionFingerprintInput','ProfileRevisionConflictDetails','ProfileCounterExhaustedDetails','ProfileStateUnavailableDetails')
AUTHOR_OPS={'createContentPackage','getContentPackage','readContentPackageCreation','publishContentPackage','getContentDraftHead','updateContentDraft','readContentDraftRevision','readContentDraftUpdate','createCharacterAsset','getCharacterAssetHead','updateCharacterAsset','archiveCharacterAsset','readCharacterAssetRevision','readCharacterAssetOriginal','listCharacterAssets','listContentPackages','createPrivatePlaytestGrant','revokePrivatePlaytestGrant','readPrivatePlaytestGrantOriginal','createAuthoringPerformanceRetailQuote','readOriginalAuthoringPerformanceRetailQuote','getAuthoringPerformanceAccountState','createAuthoringPerformanceOperation','readOriginalAuthoringPerformanceOperation','getAuthoringPerformanceOperationState','readOriginalAuthoringPerformanceTerminal','requestAuthoringPerformanceCancellation','readOriginalAuthoringPerformanceCancellation','readAuthoringPerformanceResultBody','getAuthoringPerformanceWallet','getAuthoringPerformanceGenerationReadiness'}
OPERATOR_OPS={'createPerformancePolicy','getCurrentPerformancePolicy','updatePerformancePolicy','readOriginalPerformancePolicyOperation','grantAccountEntitlement','revokeAccountEntitlement','readOriginalAccountEntitlementOperation','getPerformanceAccountIssuerContext'}
AUTHOR_OPS |= {'adoptGeneratedContent', 'readOriginalGeneratedContentAdoption'}
# Later route families have their own author/operator admission in Core's
# media, authoring-asset, provider-voice, retail, publication and V2 handlers.
AUTHOR_OPS |= {
    'readWorldSourceArchive', 'eraseWorldSourceArchive', 'importAuthorizedMedia',
    'readOriginalMediaImport', 'changeMediaLifecycle', 'processMediaErasure',
    'shareMediaForPrivatePlaytest', 'bindMediaPresentationCue', 'getGameplayComponentCatalog',
    'readAuthoringAssetUploadOriginalV2', 'listAuthoringAssetsV2', 'issueAuthoringAssetPreviewLeaseV2',
    'bindAuthoringAssetV2', 'shareAuthoringAssetV2', 'submitAuthoringAssetReviewTicketV2',
    'uploadAuthoringAssetV2', 'readAuthoringAssetPreviewBytesV2', 'headAuthoringAssetPreviewBytesV2',
    'readOriginalMediaLifecycle', 'readOriginalMediaPlaytestShare', 'readMediaErasureStatus',
    'readPublicationUGCReadiness', 'submitPublicationUGCReview', 'readPublicationUGCSubmission',
    'publishPublicationUGC', 'withdrawPublicationUGC', 'readPublicationUGCOriginal',
    'readAuthoringAssetMutationOriginalV2', 'getAuthorCreatorWorkspaceAccess',
    'runPublicationRehearsalProbe', 'readPublicationRehearsalProbeOriginal',
    'listProviderBuiltinVoiceReviewers', 'submitProviderBuiltinVoiceLicense',
    'listProviderBuiltinVoiceSubmissions', 'readProviderBuiltinVoiceAuthorOriginal',
    'changeProviderBuiltinVoiceAuthorLicense', 'readProviderBuiltinVoiceAuthorErasure',
    'changeApprovedWorldReleaseV2', 'readApprovedWorldReleaseOriginalV2', 'getApprovedWorldReleaseStateV2',
    'createAuthorCapabilityQuoteV2', 'imageVideoV2AuthorQuotes', 'imageVideoV2AuthorOperations',
    'imageVideoV2AuthorOriginals', 'imageVideoV2AuthorReadLeases', 'imageVideoV2AuthorResults',
    'imageVideoV2AuthorAdoptions', 'imageVideoV2AuthorAdoptionOriginals', 'imageVideoV2AuthorAdoptionHeads',
    'imageVideoV2AUTHORReadContent', 'readDreamEchoAdoptedVisualV2',
}
OPERATOR_OPS |= {
    'listPlayerInteractions', 'getPlayerInteraction', 'approveMediaLicense', 'revokeMediaLicense',
    'readUsageReport', 'reviewPlayerMediaVoice', 'readAuthoringAssetReviewTicketV2',
    'decideAuthoringAssetReviewV2', 'readFinanceReport', 'readOriginalMediaLicense',
    'reviewPublicationUGCSubmission', 'readAuthoringAssetReviewMutationOriginalV2',
    'getReviewerCreatorWorkspaceAccess', 'readPublicationUGCReviewSubmission', 'readPublicationUGCReviewOriginal',
    'registerProviderBuiltinVoiceReviewer', 'readProviderBuiltinVoiceReviewerOriginal',
    'listProviderBuiltinVoiceReviewQueue', 'readProviderBuiltinVoiceReview', 'listProviderBuiltinVoiceReviewBackends',
    'reviewProviderBuiltinVoiceLicense', 'readProviderBuiltinVoiceReviewOriginal',
    'changeProviderBuiltinVoiceOperatorLicense', 'readProviderBuiltinVoiceOperatorErasure',
    'readFinanceRetailPurchaseV1', 'reconcileFinanceRetailPurchaseV1', 'refundRetailPurchaseV1',
    'forwardVerifiedRetailReceiptV1', 'readRuntimeMetrics', 'readCommunityModerationQueueV1',
    'readCommunitySafetyReportsV1', 'readCommunityModerationItemV1', 'executeCommunityModeratorCommandV1',
    'readOriginalCommunityModeratorCommandV1',
}

def digest(value):return 'sha256:'+hashlib.sha256(rfc8785.dumps(value)).hexdigest()
def zero():return dict.fromkeys(('scopeRevision','sourceEpoch','deletionEpoch','suppressionEpoch','purposeControlRevision','permissionRevision'),0)
def fixture():
    tenant='de_tenant_'+'0'*26;owner='de_principal_'+'0'*26;fact='de_fact_'+'0'*26;source='de_source_'+'0'*26
    text='小雨🌙';request={'facet':'address','value':{'kind':'text','text':text},'expectedProfileRevision':0}
    gov={**zero(),'scopeRevision':1,'sourceEpoch':1};recorded='2026-10-31T02:00:00Z'
    source_ref={'sourceId':source,'sourceRevision':1,'contentHash':'sha256:'+hashlib.sha256(text.encode('utf-8')).hexdigest(),'governanceRevision':gov}
    receipt={'operationId':'de_operation_'+'0'*26,'operationType':'profile.preference.set','targetId':'current-user-preferences',
      'idempotencyKey':'address_setting_key_0001','requestFingerprint':digest({'kind':'dreamecho.profile.explicit_preference.set.v1','request':request}),
      'previousProfileRevision':0,'profileRevision':1,'factId':fact,'sourceId':source,'sourceRevision':1,'supersededFactIds':[],'suppressionIds':[],'createdAt':recorded}
    watermark={'sourceSequence':1,'profileRevision':1,'governanceRevision':gov,'cutoffAt':recorded}
    scope={'kind':'principal','tenantId':tenant,'principalId':owner,'purpose':'profile_personalization','permissions':['metadata.read','private_body.read'],'governanceRevision':gov}
    address={'factId':fact,'subjectKind':'real_user','subjectId':owner,'scope':scope,'facet':'address','value':request['value'],'evidenceStatus':'explicit',
      'sourceRefs':[source_ref],'sourceRevision':1,'validPeriod':{'startsAt':recorded},'recordedAt':recorded,'purpose':'profile_personalization',
      'visibility':{'kind':'principal_only','tenantId':tenant,'principalId':owner,'audienceRevision':0},'supportingEvidence':[],'counterEvidence':[],
      'revision':1,'deletionEpoch':0,'lifecycle':'active','governanceRevision':gov}
    manifest={'sources':[source_ref],'governanceRevision':gov};manifest={'manifestHash':digest(manifest),**manifest}
    view={'kind':'user_preference','profileId':'de_profile_'+'0'*26,'tenantId':tenant,'principalId':owner,'profileRevision':1,'facts':[address],'sourceManifest':manifest,'watermark':watermark,'governanceRevision':gov}
    current={'availability':'available','views':[view],'profileRevision':1,'watermark':watermark,'governanceRevision':gov}
    initial={'availability':'not_initialized','views':[],'profileRevision':0,'watermark':{'sourceSequence':0,'profileRevision':0,'governanceRevision':zero(),'cutoffAt':recorded},'governanceRevision':zero()}
    available={'kind':'available','factId':fact,'source':source_ref,'sourceKind':'explicit_setting','recordedAt':recorded,'facet':'address','value':request['value']}
    unavailable={'kind':'unavailable','reason':'not_available','factId':fact,'sourceId':source}
    correction={'factId':fact,'expectedProfileRevision':1,'replacementValue':{'kind':'text','text':'Edwin'},'reason':'outdated'}
    correction_receipt={**receipt,'operationId':'de_operation_'+'1'*26,'operationType':'profile.correct','idempotencyKey':'address_correction_key_0001',
      'requestFingerprint':digest({'kind':'dreamecho.profile.explicit_preference.correct.v1','request':correction}),'previousProfileRevision':1,'profileRevision':2,
      'factId':'de_fact_'+'1'*26,'sourceId':'de_source_'+'1'*26,'supersededFactIds':[fact],'suppressionIds':['de_suppression_'+'0'*26],'createdAt':'2026-10-31T02:01:00Z'}
    return request,receipt,correction,correction_receipt,current,initial,available,unavailable

class ExplicitAddressContractTests(unittest.TestCase):
    def setUp(self):
        self.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'));self.api=json.loads((ROOT/'contracts/openapi/public.openapi.json').read_text('utf-8'))
    def validator(self,name):
        self.assertTrue(name in self.schema['$defs'],'missing explicit address contract: '+name)
        return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.schema['$defs']},format_checker=FormatChecker())
    def test_types_are_exact_and_codegen_can_express_all_unions(self):
        for name in NEW_TYPES:self.validator(name)
        Draft202012Validator.check_schema(self.schema);_,py=render_types(self.schema);ast.parse(py)
    def test_address_unicode_length_c0_del_and_whitespace_policy(self):
        v=self.validator('ExplicitAddressValue')
        for text in ('小雨🌙','😀'*80,'  Edwin  '):self.assertTrue(v.is_valid({'kind':'text','text':text}))
        for text in ('','😀'*81,'a\x00b','a\x1fb','a\x7fb','Edwin\n',' ','\u0085\u00a0\u1680\u2007\u2028\u202f\u205f\u3000'):
            self.assertFalse(v.is_valid({'kind':'text','text':text}))
        policy=self.schema['$defs']['ExplicitAddressValue']['x-dreamecho-address-policy'];self.assertTrue(policy['rejectUnpairedSurrogates']);self.assertEqual(policy['maxUtf8Bytes'],320);self.assertEqual(policy['normalization'],'none');self.assertFalse(policy['trim'])
    def test_uninitialized_is_true_empty_with_zero_persisted_clocks_only(self):
        *_,current,initial,_,_=fixture();v=self.validator('CurrentProfiles')
        self.assertTrue(v.is_valid(initial));self.assertTrue(v.is_valid(current))
        for bad in ({**initial,'profileRevision':1},{**initial,'views':current['views']},{**current,'views':[]}):self.assertFalse(v.is_valid(bad))
        changed=copy.deepcopy(initial);changed['watermark']['sourceSequence']=1;self.assertFalse(v.is_valid(changed))
    def test_current_fact_never_claims_actor_scope_inference_or_generation(self):
        current=fixture()[4];v=self.validator('CurrentProfiles')
        for mutate in (lambda f:f.update(facet='language'),lambda f:f.update(evidenceStatus='inferred'),lambda f:f.update(purpose='character_response'),lambda f:f['scope'].update(permissions=['generation.use','private_body.read']),lambda f:f['visibility'].update(kind='public_scene')):
            bad=copy.deepcopy(current);mutate(bad['views'][0]['facts'][0]);self.assertFalse(v.is_valid(bad))
    def test_commands_do_not_accept_owner_story_or_ambiguous_revision(self):
        request,_,correction,*_=fixture()
        for name,value in [('ExplicitPreferenceSettingRequest',request),('ProfileCorrectionRequest',correction)]:
            v=self.validator(name);self.assertTrue(v.is_valid(value))
            for field in ('tenantId','principalId','region','purpose','evidenceStatus','sourceId','instanceId','branchId','expectedRevision'):self.assertFalse(v.is_valid({**value,field:'caller'}))
        self.assertFalse(self.validator('ExplicitPreferenceSettingRequest').is_valid({**request,'facet':'animation'}))
    def test_permanent_receipts_are_metadata_only_and_operation_specific(self):
        _,setting,_,correction,*_=fixture();v=self.validator('ExplicitPreferenceCommandReceipt')
        self.assertTrue(v.is_valid(setting));self.assertTrue(v.is_valid(correction))
        for value in (setting,correction):
            for field in ('value','fact','profile','sourceBody','text'):self.assertFalse(v.is_valid({**value,field:'old private value'}))
        self.assertFalse(v.is_valid({**setting,'operationType':'turn.create'}))
        self.assertFalse(self.validator('ProfileCorrectionReceipt').is_valid({**correction,'supersededFactIds':[]}))
        self.assertFalse(self.validator('ProfileCorrectionReceipt').is_valid({**correction,'suppressionIds':['de_operation_'+'0'*26]}))
    def test_original_query_is_discriminated_and_absence_is_never_noncommit_proof(self):
        _,receipt,*_=fixture();query={k:receipt[k] for k in ('operationType','idempotencyKey','requestFingerprint')}
        self.assertTrue(self.validator('ExplicitPreferenceCommandReadQuery').is_valid(query))
        self.assertFalse(self.validator('ExplicitPreferenceCommandReadQuery').is_valid({**query,'operationType':'turn.create'}))
        v=self.validator('ExplicitPreferenceCommandReadResult');self.assertTrue(v.is_valid({'kind':'located','receipt':receipt}));self.assertTrue(v.is_valid({'kind':'not_located','resultIsNoncommitProof':False}));self.assertFalse(v.is_valid({'kind':'not_located','resultIsNoncommitProof':True}))
        self.assertFalse(v.is_valid({'kind':'located','receipt':receipt,'value':'latest value'}))
    def test_source_availability_is_closed_and_hashes_raw_utf8(self):
        *_,available,unavailable=fixture();v=self.validator('ExplicitPreferenceSourceReadResult')
        self.assertTrue(v.is_valid(available));self.assertTrue(v.is_valid(unavailable))
        for field in ('value','source','recordedAt','body'):self.assertFalse(v.is_valid({**unavailable,field:available.get(field,'private')}))
        self.assertNotEqual(available['source']['contentHash'],digest(available['value']['text']))
        self.assertEqual(available['source']['contentHash'],'sha256:'+hashlib.sha256(available['value']['text'].encode()).hexdigest())
    def test_fingerprint_inputs_exclude_key_and_include_complete_cas_request(self):
        setting,sr,correction,cr,*_=fixture()
        for name,kind,request,receipt in [('ExplicitPreferenceSettingFingerprintInput','dreamecho.profile.explicit_preference.set.v1',setting,sr),('ProfileCorrectionFingerprintInput','dreamecho.profile.explicit_preference.correct.v1',correction,cr)]:
            value={'kind':kind,'request':request};v=self.validator(name);self.assertTrue(v.is_valid(value));self.assertEqual(digest(value),receipt['requestFingerprint'])
            for field in ('idempotencyKey','principalId','region','operationId'):self.assertFalse(v.is_valid({**value,field:'caller'}))
            changed=copy.deepcopy(value);changed['request']['expectedProfileRevision']+=1;self.assertNotEqual(digest(changed),receipt['requestFingerprint'])
    def test_every_public_operation_has_canonical_role_and_new_reads_are_nonmutating(self):
        found=set()
        for path,methods in self.api['paths'].items():
            for op in methods.values():
                self.assertIn(op.get('x-dreamecho-required-role'),('PLAYER','AUTHOR','OPERATOR'),op['operationId']);self.assertEqual(op['x-dreamecho-required-role'],'OPERATOR' if op['operationId'] in OPERATOR_OPS else 'AUTHOR' if op['operationId'] in AUTHOR_OPS else 'PLAYER')
                found.add(op['operationId'])
        for path,operation in [('/api/dreamecho/v1/explicit-preference-command-read-queries','readExplicitPreferenceCommand'),('/api/dreamecho/v1/explicit-preference-source-read-queries','readExplicitPreferenceSource')]:
            self.assertTrue(path in self.api['paths'],'missing profile route: '+path);op=self.api['paths'][path]['post'];self.assertEqual(op['operationId'],operation);self.assertTrue(op['x-dreamecho-read-only']);self.assertTrue(op['x-dreamecho-nonmutating']);self.assertFalse(any(p['name']=='Idempotency-Key' for p in op['parameters']))
        self.assertIn('setExplicitPreference',found);self.assertIn('correctProfile',found);self.assertTrue(OPERATOR_OPS <= found);self.assertTrue(AUTHOR_OPS <= found);self.assertFalse(OPERATOR_OPS & AUTHOR_OPS)
    def test_profile_finite_errors_do_not_echo_private_values(self):
        for code in ('DREAMECHO_PROFILE_REVISION_CONFLICT','DREAMECHO_PROFILE_COUNTER_EXHAUSTED','DREAMECHO_PROFILE_STATE_UNAVAILABLE'):self.assertIn(code,self.schema['$defs']['ErrorCode']['enum'])
        self.assertTrue(self.validator('ProfileRevisionConflictDetails').is_valid({'reason':'profile_revision_conflict'}))
        self.assertTrue(self.validator('ProfileCounterExhaustedDetails').is_valid({'reason':'counter_exhausted','counter':'profileRevision','maximum':9007199254740991}))
        self.assertFalse(self.validator('ProfileStateUnavailableDetails').is_valid({'reason':'unmigrated_account','text':'private'}))

    def test_raw_unicode_policy_corpus_uses_real_ijson_and_schema_admission(self):
        corpus=json.loads((ROOT/'contracts/examples/policies/ExplicitAddressValuePolicy.json').read_text('utf-8'))
        validator=self.validator('ExplicitAddressValue')
        self.assertEqual(corpus['policy'],self.schema['$defs']['ExplicitAddressValue']['x-dreamecho-address-policy'])
        for case in corpus['cases']:
            with self.subTest(case=case['name']):
                try:
                    text=json.loads(bytes.fromhex(case['valueJsonUtf8Hex']).decode('utf-8'))
                    rfc8785.dumps(text)  # Rejects lone surrogates instead of replacement-encoding.
                    admitted=validator.is_valid({'kind':'text','text':text})
                except (UnicodeError,ValueError,rfc8785.CanonicalizationError):
                    admitted=False
                self.assertEqual(admitted,case['valid'])

    def test_shared_source_and_setting_golden_hashes_have_distinct_exact_bytes(self):
        request,receipt,*_,available,_=fixture()
        self.assertEqual(receipt['requestFingerprint'],'sha256:c7ac2d5ee85c0ec7bcbf8073acb12d06964ced20e9f1967011159382afa7e121')
        self.assertEqual(available['source']['contentHash'],'sha256:7f446faa6f75a3350131c564fc61879b21b2802789248b83921471402ba92eca')
        changed=copy.deepcopy(request);changed['value']['text']=' '+changed['value']['text']+' '
        self.assertNotEqual(digest({'kind':'dreamecho.profile.explicit_preference.set.v1','request':changed}),receipt['requestFingerprint'])

if __name__=='__main__':unittest.main()
