import type {ApprovedWorldReleaseStateV2} from '../../dreamecho-sdk-typescript/generated/types.ts';

/** A public locator only. It conveys no authority or session credentials. */
export type ApprovedStoryReference=Readonly<{schemaVersion:'1';authorPrincipalId:string;publicationId:string;publicationHash:string;locale:string}>;
const prefix='#dreamecho-approved-story?';
const keys=['schemaVersion','authorPrincipalId','publicationId','publicationHash','locale'] as const;
const id=(v:unknown,k:string)=>typeof v==='string'&&new RegExp('^de_'+k+'_[0-9a-hjkmnp-tv-z]{26}$').test(v);
function validate(value:unknown):ApprovedStoryReference{
 if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype)throw Error('Invalid approved story reference');
 const v=value as Record<string,unknown>;
 if(Object.keys(v).length!==keys.length||!keys.every(k=>Object.hasOwn(v,k))||v.schemaVersion!=='1'||!id(v.authorPrincipalId,'principal')||!id(v.publicationId,'publication')||typeof v.publicationHash!=='string'||!/^sha256:[0-9a-f]{64}$/.test(v.publicationHash)||typeof v.locale!=='string'||v.locale.length>35||!/^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$/.test(v.locale))throw Error('Invalid approved story reference');
 return {schemaVersion:'1',authorPrincipalId:v.authorPrincipalId as string,publicationId:v.publicationId as string,publicationHash:v.publicationHash,locale:v.locale};
}
export function encodeApprovedStoryFragment(value:unknown):string{const v=validate(value);return prefix+new URLSearchParams(keys.map(k=>[k,v[k]])).toString();}
export function decodeApprovedStoryFragment(fragment:string):ApprovedStoryReference{
 if(typeof fragment!=='string'||!fragment.startsWith(prefix)||fragment.length>1024)throw Error('Invalid approved story fragment');
 const params=new URLSearchParams(fragment.slice(prefix.length));const entries=[...params.entries()];
 if(entries.length!==keys.length||!keys.every((key,index)=>entries[index]?.[0]===key))throw Error('Invalid approved story fragment');
 const value=validate(Object.fromEntries(entries));if(encodeApprovedStoryFragment(value)!==fragment)throw Error('Noncanonical approved story fragment');return value;
}
export function approvedStoryReferenceFromRelease(state:ApprovedWorldReleaseStateV2|null,authorPrincipalId:string):ApprovedStoryReference|null{
 const a=state?.authority,r=state?.release;
 if(!state||state.state!=='active'||!a||!r||r.action!=='grant'||r.authorPrincipalId!==authorPrincipalId||state.publicationId!==r.publicationId||a.publicationHash!==r.publicationHash||a.binding.bindingHash!==r.bindingHash||a.report.status!=='PASS'||a.report.reportHash!==r.reportHash||a.report.bindingHash!==r.bindingHash||a.locale!==r.locale||a.worldVersionId!==r.worldVersionId)return null;
 try{return validate({schemaVersion:'1',authorPrincipalId,publicationId:r.publicationId,publicationHash:r.publicationHash,locale:r.locale});}catch{return null;}
}
