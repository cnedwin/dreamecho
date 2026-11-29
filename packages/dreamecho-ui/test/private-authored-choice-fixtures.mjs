import {readFileSync}from 'node:fs';
import {jsonFingerprint}from '../src/fingerprint.ts';
import {makePreview}from '../src/preview.ts';
const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
const corpus=()=>JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json',import.meta.url),'utf8'));
const v2='dreamecho.private_playtest.public_projection.v2',clock=Date.parse('2026-10-31T00:00:01Z');
export async function authoredChoiceEntry(){
 const e=fixture('PrivatePlaytestEntryAvailable'),c=corpus();e.projection=c.expectedProjectionV2;
 const version=e.binding.origin.version;Object.assign(version,{compilerPolicy:v2,projectionHash:await jsonFingerprint(e.projection),castHash:await jsonFingerprint(e.projection.characters),capabilityHash:await jsonFingerprint(e.projection.compatibilityRequirements)});
 version.contentVersion=await jsonFingerprint({kind:'dreamecho.private_playtest.content_version.v1',contentOwner:e.binding.origin.contentOwner,worldVersionId:version.worldVersionId,contentRevision:version.contentRevision,compilerPolicy:version.compilerPolicy,projectionHash:version.projectionHash,castHash:version.castHash,capabilityHash:version.capabilityHash});
 e.binding.contentVersion=version.contentVersion;e.binding.ingress.contentHash=version.projectionHash;e.ingressSource.contentHash=version.projectionHash;
 e.binding.bindingHash=await jsonFingerprint({kind:'dreamecho.private_playtest.entry_binding.v1',scope:e.binding.scope,principalId:e.binding.principalId,origin:e.binding.origin,contentVersion:e.binding.contentVersion,ingress:e.binding.ingress});
 e.sourceManifest.sources=[structuredClone(e.ingressSource)];e.sourceManifest.manifestHash=await jsonFingerprint({sources:e.sourceManifest.sources,governanceRevision:e.sourceManifest.governanceRevision});e.lease.entryBindingHash=e.binding.bindingHash;e.lease.sourceManifestHash=e.sourceManifest.manifestHash;e.outputAudience.audienceRevision=e.worldRevision;
 const grant=fixture('PrivatePlaytestGrantMetadata');grant.version=structuredClone(version);grant.grantId=e.binding.origin.grantId;
 return{entry:e,grant,context:{principalId:e.binding.principalId,sessionEpoch:e.lease.sessionEpoch,instanceId:e.binding.scope.instanceId,grant,now:clock}};
}
export async function authoredChoicePlan(){
 const{entry,grant,context}=await authoredChoiceEntry(),{plan,admission}=makePreview(),template=entry.projection.scene.authoredChoices[0];
 Object.assign(plan,{contentVersion:entry.binding.contentVersion,worldRevision:entry.worldRevision,audience:{...entry.outputAudience,audienceRevision:entry.worldRevision-1},locale:entry.binding.origin.version.contentRevision.locale,compatibilityRequirements:entry.projection.compatibilityRequirements,sourceManifest:structuredClone(entry.sourceManifest),governanceRevision:structuredClone(entry.sourceManifest.governanceRevision),decisionPoints:[{decisionPointId:template.decisionPointId,expectedWorldRevision:entry.worldRevision,state:'available',validUntil:grant.expiresAt,submissionRule:'core_validated_idempotent',options:template.options.map(o=>({...o,intent:{type:'choose',decisionPointId:template.decisionPointId,optionId:o.optionId}}))}]});
 plan.orderedCues=[{cueId:'de_cue_'+'1'.repeat(26),sequence:0,startOffsetMs:0,durationMs:1,type:'dialogue',speakerCharacterId:entry.projection.characters[0].characterId,approvedText:'Welcome',observationId:'de_observation_'+'1'.repeat(26),audience:plan.audience},{cueId:'de_cue_'+'2'.repeat(26),sequence:1,startOffsetMs:1,durationMs:1,type:'interaction',interactionId:template.decisionPointId,allowedIntentTypes:['choose'],submitToCore:true}];admission.expiresAt='2026-10-31T00:00:14Z';return{entry,grant,context,plan,admission};
}

