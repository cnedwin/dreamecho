import type {ContentPackageList,ContentPackageListQuery} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {canonicalJson} from './fingerprint.ts';
import {decodeRevisionMetadata} from './content-revisions.ts';
type Json=Record<string,unknown>;
function invalid():never{throw Error('Invalid private world directory response');}
function closed(value:unknown,fields:readonly string[]):Json{if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype)invalid();const v=value as Json;if(Object.keys(v).length!==fields.length||fields.some(f=>!Object.hasOwn(v,f)))invalid();return v;}
function timestamp(v:unknown):v is string{return typeof v==='string'&&/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$/.test(v)&&Number.isFinite(Date.parse(v))&&new Date(v).toISOString().slice(0,19)===v.slice(0,19);}
export async function decodeContentPackageList(value:unknown,query?:ContentPackageListQuery):Promise<ContentPackageList>{
 const raw=canonicalJson(value);if(new TextEncoder().encode(raw).byteLength>1048576)invalid();value=JSON.parse(raw);if(query)query=structuredClone(query);
 const page=closed(value,['items','watermark','nextCursor']);if(!Array.isArray(page.items)||page.items.length>32||(query&&page.items.length>query.limit)||typeof page.watermark!=='number'||!Number.isSafeInteger(page.watermark)||page.watermark<0||(page.nextCursor!==null&&(typeof page.nextCursor!=='string'||!/^[A-Za-z0-9_-]{32,2048}$/.test(page.nextCursor))))invalid();
 const seen=new Set<string>(),items=[];for(const raw of page.items){const item=closed(raw,['metadata','title','updatedAt']),metadata=await decodeRevisionMetadata(item.metadata);if(typeof item.title!=='string'||[...item.title].length<1||[...item.title].length>256||!timestamp(item.updatedAt)||seen.has(metadata.packageId))invalid();seen.add(metadata.packageId);items.push({metadata,title:item.title,updatedAt:item.updatedAt});}
 return structuredClone({items,watermark:page.watermark,nextCursor:page.nextCursor}) as ContentPackageList;
}
