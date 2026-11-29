import type { CreateActionQuoteRequest,CreateContentPackageRequest,CreateTurnRequest,CreateWorldInstanceRequest } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { ExplicitPreferenceSettingRequest, ProfileCorrectionRequest, ExplicitPreferenceForgetRequest } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { CreateCharacterAssetRequest, UpdateCharacterAssetRequest, ArchiveCharacterAssetRequest, CharacterAssetMetadata } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {CreatePrivatePlaytestGrantRequest,RevokePrivatePlaytestGrantRequest,CreatePrivatePlaytestWorldRequest,PrivatePlaytestGrantMetadata} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {CreatePerformancePolicyRequest,UpdatePerformancePolicyRequest,PerformancePolicyMetadataV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
/** RFC 8785 serialization for closed, validated JSON values; invalid I-JSON fails closed. */
export function canonicalJson(value:unknown):string {
  const seen=new Set<object>();
  function string(value:string):string{
    for(let i=0;i<value.length;i++){const code=value.charCodeAt(i);if(code>=0xd800&&code<=0xdbff){const low=value.charCodeAt(++i);if(!(low>=0xdc00&&low<=0xdfff))throw new Error('Lone surrogate');}else if(code>=0xdc00&&code<=0xdfff)throw new Error('Lone surrogate');}
    return JSON.stringify(value);
  }
  function visit(item:unknown):string{
    if(item===null)return 'null';
    if(typeof item==='string')return string(item);
    if(typeof item==='boolean')return item?'true':'false';
    if(typeof item==='number'){if(!Number.isFinite(item))throw new Error('Nonfinite JSON number');return JSON.stringify(item);}
    if(typeof item!=='object')throw new Error('Unsupported JSON value');
    if(seen.has(item))throw new Error('Circular JSON');seen.add(item);
    try{
      if(Array.isArray(item)){const values:string[]=[];for(let i=0;i<item.length;i++){if(!Object.hasOwn(item,i))throw new Error('Sparse array');values.push(visit(item[i]));}return `[${values.join(',')}]`;}
      if(Object.getPrototypeOf(item)!==Object.prototype&&Object.getPrototypeOf(item)!==null)throw new Error('Non-plain JSON object');
      return `{${Object.keys(item).sort().map(key=>`${string(key)}:${visit((item as Record<string,unknown>)[key])}`).join(',')}}`;
    }finally{seen.delete(item);}
  }
  return visit(value);
}
export async function jsonFingerprint(value:unknown):Promise<string>{const bytes=new TextEncoder().encode(canonicalJson(value));const digest=await crypto.subtle.digest('SHA-256',bytes);return `sha256:${Array.from(new Uint8Array(digest),byte=>byte.toString(16).padStart(2,'0')).join('')}`;}
export function turnFingerprint(branchId:string,request:CreateTurnRequest):Promise<string>{return jsonFingerprint({fingerprintVersion:'1',operationType:'turn.create',targetId:branchId,body:request});}
export function worldCreationFingerprint(request:CreateWorldInstanceRequest):Promise<string>{return jsonFingerprint({fingerprintVersion:'1',operationType:'world.create',targetId:'world-instances',body:request});}
export function actionQuoteRequestFingerprint(request:CreateActionQuoteRequest):Promise<string>{return jsonFingerprint({fingerprintVersion:'1',operationType:'quote.create',targetId:request.action.branchId,body:request});}
export function contentPackageRequestFingerprint(request:CreateContentPackageRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.content.package.create.v1',request});}
export function contentDraftUpdateFingerprint(packageId:string,ifMatch:string,request:CreateContentPackageRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.content.package.update.v1',packageId,ifMatch,request});}
export function explicitPreferenceSettingFingerprint(request: ExplicitPreferenceSettingRequest): Promise<string> { return jsonFingerprint({ kind: 'dreamecho.profile.explicit_preference.set.v1', request }); }
export function profileCorrectionFingerprint(request: ProfileCorrectionRequest): Promise<string> { return jsonFingerprint({ kind: 'dreamecho.profile.explicit_preference.correct.v1', request }); }
export function explicitPreferenceForgetFingerprint(request: ExplicitPreferenceForgetRequest): Promise<string> { return jsonFingerprint({ kind: 'dreamecho.profile.explicit_preference.forget.v1', request }); }
export function characterAssetCreateFingerprint(request:CreateCharacterAssetRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.content.character_asset.create.v1',request});}
export function characterAssetUpdateFingerprint(characterAssetId:string,ifMatch:string,request:UpdateCharacterAssetRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.content.character_asset.update.v1',characterAssetId,ifMatch,request});}
export function characterAssetArchiveFingerprint(characterAssetId:string,ifMatch:string,request:ArchiveCharacterAssetRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.content.character_asset.archive.v1',characterAssetId,ifMatch,request});}
export function privatePlaytestGrantCreateFingerprint(targetId:string,request:CreatePrivatePlaytestGrantRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.private_playtest.grant.create.v1',targetId,request});}
export function privatePlaytestGrantRevokeFingerprint(targetId:string,ifMatch:string,request:RevokePrivatePlaytestGrantRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.private_playtest.grant.revoke.v1',targetId,request,ifMatch});}
export function privatePlaytestWorldCreateFingerprint(targetId:string,request:CreatePrivatePlaytestWorldRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.private_playtest.world.create.v1',targetId,request});}
export async function privatePlaytestGrantEntityTag(grant:PrivatePlaytestGrantMetadata,grantRevision:1|2):Promise<string>{const digest=await jsonFingerprint({kind:'dreamecho.private_playtest.grant_etag.v1',grant,grantRevision});const bytes=digest.slice(7).match(/../g)!.map(value=>Number.parseInt(value,16));return `"de-playtest-${btoa(String.fromCharCode(...bytes)).replaceAll('+','-').replaceAll('/','_').replace(/=+$/,'')}"`;}
export async function characterAssetEntityTag(metadata:Pick<CharacterAssetMetadata,'characterAssetId'|'revision'|'contentHash'|'status'>):Promise<string>{
  const digest=await jsonFingerprint({kind:'dreamecho.content.character_asset_etag.v1',characterAssetId:metadata.characterAssetId,revision:metadata.revision,contentHash:metadata.contentHash,status:metadata.status});
  const bytes=digest.slice(7).match(/../g)!.map(value=>Number.parseInt(value,16));
  return `"de-character-${btoa(String.fromCharCode(...bytes)).replaceAll('+','-').replaceAll('/','_').replace(/=+$/,'')}"`;
}
export function performancePolicyCreateFingerprint(request:CreatePerformancePolicyRequest):Promise<string>{return jsonFingerprint({kind:'dreamecho.operations.performance_policy.create.v1',request});}
export function performancePolicyUpdateFingerprint(policyId:string,ifMatch:string,request:UpdatePerformancePolicyRequest):Promise<string>{return jsonFingerprint({ifMatch,kind:'dreamecho.operations.performance_policy.update.v1',policyId,request});}
export async function performancePolicyEntityTag(metadata:Pick<PerformancePolicyMetadataV1,'policyId'|'revision'|'contentHash'>):Promise<string>{const digest=await jsonFingerprint({policyId:metadata.policyId,revision:metadata.revision,contentHash:metadata.contentHash});return '"dreamecho-performance-policy-'+digest.slice(7)+'"';}
