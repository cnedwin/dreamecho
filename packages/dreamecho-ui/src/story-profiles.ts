import type {GovernanceRevision,SemanticMemory,SourceManifest,SourceRef,StoryProfilesReadResultV1,StoryProfilesReadyV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {SessionBinding} from '../../dreamecho-client-core/src/index.ts';
import {canonicalJson,jsonFingerprint} from './fingerprint.ts';
import {frozenPlaytest,validatePrivateManifest} from './private-playtest.ts';

export const storyProfilesProtocol='dreamecho.story_profiles.v1' as const;
export type StoryProfilesTarget=Readonly<{instanceId:string;branchId:string;observerCharacterId:string;worldRevision:number;tenantId?:string}>;
type Json=Record<string,any>;
const clocks=['scopeRevision','sourceEpoch','deletionEpoch','suppressionEpoch','purposeControlRevision','permissionRevision'] as const;
const same=(a:unknown,b:unknown)=>canonicalJson(a)===canonicalJson(b);
function check(v:unknown):asserts v{if(!v)throw Error('Invalid story profile evidence');}
function closed(v:unknown,keys:readonly string[],optional:readonly string[]=[]):Json{check(v&&typeof v==='object'&&!Array.isArray(v)&&Object.getPrototypeOf(v)===Object.prototype);const o=v as Json;check(keys.every(k=>Object.hasOwn(o,k))&&Object.keys(o).every(k=>keys.includes(k)||optional.includes(k)));return o;}
const typed=(v:unknown,k:string):v is string=>typeof v==='string'&&new RegExp(`^de_${k}_[0-9a-hjkmnp-tv-z]{26}$`).test(v);
const count=(v:unknown,min=0):v is number=>Number.isSafeInteger(v)&&Number(v)>=min;
const hash=(v:unknown):v is string=>typeof v==='string'&&/^sha256:[0-9a-f]{64}$/.test(v);
function instant(v:unknown):number{check(typeof v==='string');const m=/^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?Z$/.exec(v);check(m);const n=Date.parse(m[1]+'Z');check(Number.isFinite(n)&&new Date(n).toISOString().slice(0,19)===m[1]);return Date.parse(v);}
function gov(v:unknown):GovernanceRevision{const g=closed(v,clocks);check(clocks.every(k=>count(g[k])));return g as GovernanceRevision;}
function sourceRef(v:unknown):SourceRef{const ref=closed(v,['sourceId','sourceRevision','contentHash','governanceRevision']);check(typed(ref.sourceId,'source')&&count(ref.sourceRevision,1)&&hash(ref.contentHash));gov(ref.governanceRevision);return ref as SourceRef;}
function identity(v:unknown):Json{const s=closed(v,['tenantId','instanceId','branchId']);check(typed(s.tenantId,'tenant')&&typed(s.instanceId,'instance')&&typed(s.branchId,'branch'));return s;}
function worldScope(v:unknown,t:StoryProfilesTarget):void{const s=identity(v);check(s.instanceId===t.instanceId&&s.branchId===t.branchId&&(!t.tenantId||s.tenantId===t.tenantId));}
function period(v:unknown,issuedAt:string,expiresAt:string):void{const p=closed(v,['startsAt'],['endsAt']);check(instant(p.startsAt)<=instant(issuedAt));if(Object.hasOwn(p,'endsAt'))check(instant(p.endsAt)>=instant(expiresAt));}
function ids(v:unknown,kind:string,lo:number,hi:number):void{check(Array.isArray(v)&&v.length>=lo&&v.length<=hi&&new Set(v).size===v.length&&v.every(id=>typed(id,kind)));}
function watermark(v:unknown,g:GovernanceRevision):void{const w=closed(v,['sourceSequence','profileRevision','governanceRevision','cutoffAt']);check(count(w.sourceSequence)&&count(w.profileRevision)&&same(gov(w.governanceRevision),g));instant(w.cutoffAt);}
function union(manifests:readonly SourceManifest[]):SourceRef[]{const refs=new Map<string,SourceRef>();for(const m of manifests)for(const ref of m.sources){const old=refs.get(ref.sourceId);check(!old||same(old,ref));refs.set(ref.sourceId,ref);}return [...refs.values()].sort((a,b)=>a.sourceId<b.sourceId?-1:1);}

export function storyProfilesTarget(v:StoryProfilesTarget):StoryProfilesTarget{closed(v,['instanceId','branchId','observerCharacterId','worldRevision'],['tenantId']);check(typed(v.instanceId,'instance')&&typed(v.branchId,'branch')&&typed(v.observerCharacterId,'character')&&count(v.worldRevision)&&(!v.tenantId||typed(v.tenantId,'tenant')));return frozenPlaytest(v);}
/** Fractional timestamps are checked before conversion so >30s cannot round down. */
export function storyProfilesLeaseMs(v:{issuedAt:string;expiresAt:string}):number{const ns=(text:string)=>{instant(text);const m=/^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?Z$/.exec(text)!;return BigInt(Date.parse(m[1]+'Z'))*1000000n+BigInt((m[2]??'').padEnd(9,'0'));};const duration=ns(v.expiresAt)-ns(v.issuedAt);check(duration>0n&&duration<=30000000000n);return Number(duration/1000000n);}

export async function decodeStoryProfiles(value:unknown,target:StoryProfilesTarget,binding:SessionBinding):Promise<StoryProfilesReadResultV1>{
 const t=storyProfilesTarget(target),r=frozenPlaytest(value)as StoryProfilesReadResultV1;
 check(r&&r.instanceId===t.instanceId&&r.branchId===t.branchId&&r.observerCharacterId===t.observerCharacterId);
 if(r.kind==='unavailable'){closed(r,['kind','instanceId','branchId','observerCharacterId','reason']);check(['source_unavailable','complete_view_limit','observer_unavailable'].includes(r.reason));return r;}
 closed(r,['kind','instanceId','branchId','observerCharacterId','snapshot','snapshotHash','lease']);check(r.kind==='ready'&&hash(r.snapshotHash));
 const s=r.snapshot,l=r.lease;closed(s,['schemaVersion','protocol','scope','observerCharacterId','worldRevision','completeness','playerPersona','characterPerspective','evidence','sourceManifest','watermark','governanceRevision']);
 check(s.schemaVersion==='1'&&s.protocol===storyProfilesProtocol&&s.completeness==='complete'&&s.observerCharacterId===t.observerCharacterId&&s.worldRevision===t.worldRevision);worldScope(s.scope,t);
 const g=gov(s.governanceRevision);watermark(s.watermark,g);const manifest=await validatePrivateManifest(s.sourceManifest);check(same(manifest.governanceRevision,g));
 closed(l,['kind','principalId','sessionEpoch','authorizationVersion','sourceManifestHash','issuedAt','expiresAt']);storyProfilesLeaseMs(l);check(l.kind==='owner_bound'&&l.principalId===binding.principalId&&l.sessionEpoch===binding.sessionEpoch&&count(l.authorizationVersion,1)&&l.sourceManifestHash===manifest.manifestHash&&instant(s.watermark.cutoffAt)<=instant(l.issuedAt));
 check(Array.isArray(s.evidence)&&s.evidence.length<=64);
 const memories:SemanticMemory[]=[],factIds=new Set<string>(),memoryIds=new Set<string>();
 for(const wrapper of s.evidence){
  const inherited=wrapper.kind==='inherited_cognition';
  closed(wrapper,inherited?['kind','memory','originScope','inheritedVia','originalRecordHash','primarySourceId','evidenceStatus']:['kind','memory','primarySourceId']);check(inherited||wrapper.kind==='native_cognition');
  const m=wrapper.memory;check(m.layer==='l4_semantic');closed(m,['memoryId','ownerPrincipalId','scope','observerCharacterId','sourceManifest','governanceRevision','recordedAt','validPeriod','lifecycle','revision','layer','fact','evidenceGroups']);
  check(typed(m.memoryId,'memory')&&m.ownerPrincipalId===binding.principalId&&m.observerCharacterId===t.observerCharacterId&&m.lifecycle==='active'&&count(m.revision,1)&&same(gov(m.governanceRevision),g));instant(m.recordedAt);period(m.validPeriod,l.issuedAt,l.expiresAt);ids(m.evidenceGroups,'evidencegroup',1,32);
  if(inherited){
   const origin=identity(wrapper.originScope);check(same(m.scope,origin)&&origin.tenantId===s.scope.tenantId&&origin.instanceId===t.instanceId&&origin.branchId!==t.branchId&&hash(wrapper.originalRecordHash)&&['claimed','confirmed','inferred','believed','disputed'].includes(wrapper.evidenceStatus));
   check(Array.isArray(wrapper.inheritedVia)&&wrapper.inheritedVia.length>=1&&wrapper.inheritedVia.length<=16);let previous=origin.branchId;const branches=new Set<string>([previous]);
   for(const edge of wrapper.inheritedVia){closed(edge,['fromBranchId','toBranchId','forkAtEventSequence','snapshotHash','snapshotCapturedAt']);check(edge.fromBranchId===previous&&typed(edge.toBranchId,'branch')&&!branches.has(edge.toBranchId)&&count(edge.forkAtEventSequence)&&hash(edge.snapshotHash));instant(edge.snapshotCapturedAt);branches.add(edge.toBranchId);previous=edge.toBranchId;}check(previous===t.branchId);
  }else worldScope(m.scope,t);
  const key=canonicalJson(m.scope)+'/'+m.memoryId;check(!memoryIds.has(key));memoryIds.add(key);
  const mm=await validatePrivateManifest(m.sourceManifest);check(mm.sources.length>=1&&same(mm.governanceRevision,g)&&typed(wrapper.primarySourceId,'source')&&mm.sources.some(ref=>ref.sourceId===wrapper.primarySourceId));
  const f=m.fact;check(f.subjectKind==='player_persona'||f.subjectKind==='character_perspective');closed(f,['factId','subjectKind','subjectId','scope','facet','value','evidenceStatus','sourceRefs','sourceRevision','validPeriod','recordedAt','purpose','visibility','supportingEvidence','counterEvidence','revision','deletionEpoch','lifecycle','governanceRevision',...(f.subjectKind==='character_perspective'?['observerCharacterId']:[])]);
  check(typed(f.factId,'fact')&&!factIds.has(f.factId)&&f.subjectId===binding.principalId&&f.lifecycle==='active'&&count(f.revision,1)&&count(f.sourceRevision,1)&&count(f.deletionEpoch)&&same(gov(f.governanceRevision),g)&&['unknown','explicit','confirmed','observed','inferred','conflicted','expired','revoked'].includes(f.evidenceStatus)&&['story_generation','character_response'].includes(f.purpose));factIds.add(f.factId);instant(f.recordedAt);period(f.validPeriod,l.issuedAt,l.expiresAt);
  check(['address','language','response_length','input_mode','story_pace','exploration','challenge','animation','current_goal','relationship_impression'].includes(f.facet));const v=f.value;if(v.kind==='text'){closed(v,['kind','text']);check(typeof v.text==='string'&&[...v.text].length>=1&&[...v.text].length<=512);}else if(v.kind==='boolean'){closed(v,['kind','value']);check(typeof v.value==='boolean');}else{closed(v,['kind','value']);check(v.kind==='choice'&&['text','voice','brief','detailed','slow','balanced','fast','exploration','direct','reduced','full'].includes(v.value));}
  closed(f.scope,['kind','scope','sceneId','observerCharacterId','purpose','permissions','governanceRevision']);worldScope(f.scope.scope,t);check(f.scope.kind==='character'&&f.scope.observerCharacterId===t.observerCharacterId&&typed(f.scope.sceneId,'scene')&&f.scope.purpose===f.purpose&&same(f.scope.permissions,['metadata.read','generation.use','private_body.read'])&&same(f.scope.governanceRevision,g));if(f.subjectKind==='character_perspective')check(f.observerCharacterId===t.observerCharacterId);
  closed(f.visibility,['kind','scope','principalId','observerCharacterId','audienceRevision']);worldScope(f.visibility.scope,t);check(f.visibility.kind==='private_character'&&f.visibility.principalId===binding.principalId&&f.visibility.observerCharacterId===t.observerCharacterId&&f.visibility.audienceRevision===s.worldRevision);
  check(Array.isArray(f.sourceRefs)&&f.sourceRefs.length>=1&&f.sourceRefs.length<=32);const factRefs:SourceRef[]=f.sourceRefs.map((ref:unknown)=>sourceRef(ref));check(new Set(factRefs.map(ref=>ref.sourceId)).size===factRefs.length);for(const ref of factRefs)check(mm.sources.some(actual=>same(actual,ref)));ids(f.supportingEvidence,'evidencegroup',0,32);ids(f.counterEvidence,'evidencegroup',0,32);memories.push(m as SemanticMemory);
 }
 check(same(union(memories.map(m=>m.sourceManifest)),manifest.sources));
 for(const [view,kind] of [[s.playerPersona,'player_persona'],[s.characterPerspective,'character_perspective']] as const){
  closed(view,['kind','profileId','principalId','scope','profileRevision','facts','sourceManifest','watermark','governanceRevision',...(kind==='character_perspective'?['observerCharacterId']:[])]);worldScope(view.scope,t);check(view.kind===kind&&typed(view.profileId,'profile')&&view.principalId===binding.principalId&&view.profileRevision===s.watermark.profileRevision&&same(view.watermark,s.watermark)&&same(view.governanceRevision,g));if(kind==='character_perspective')check('observerCharacterId'in view&&view.observerCharacterId===t.observerCharacterId);
  const records=memories.filter(m=>m.fact.subjectKind===kind);check(same(view.facts,records.map(m=>m.fact)));const vm=await validatePrivateManifest(view.sourceManifest);check(same(vm.governanceRevision,g)&&same(vm.sources,union(records.map(m=>m.sourceManifest))));
 }
 check(s.playerPersona.profileId!==s.characterPerspective.profileId&&await jsonFingerprint(s)===r.snapshotHash);return r;
}
export type ApprovedStoryProfiles=StoryProfilesReadyV1;
