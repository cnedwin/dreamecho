import type {ContentTransferEnvelopeV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';

export type ContentTransferPayloadFormat=ContentTransferEnvelopeV1['payloadFormat'];
export type ContentTransferAdapter=(payloadJson:string)=>void;
export type ContentTransferAdapters=Readonly<Partial<Record<ContentTransferPayloadFormat,ContentTransferAdapter>>>;
export type ContentTransferInput=Omit<ContentTransferEnvelopeV1,'format'|'schemaVersion'|'payloadSha256'>;
export const contentTransferLimits=Object.freeze({rawBytes:8388608,payloadBytes:4194304,originalBytes:2097152,depth:64,nodes:200000,arrayItems:4096,pathScalars:1024});
export class ContentTransferError extends Error{readonly code:'TRANSFER_INVALID'|'TRANSFER_BUDGET'|'TRANSFER_HASH_MISMATCH'|'TRANSFER_ADAPTER_REQUIRED';constructor(code:ContentTransferError['code']){super(code);this.code=code;this.name='ContentTransferError';}}
function fail(code:ContentTransferError['code']='TRANSFER_INVALID'):never{throw new ContentTransferError(code);}
function byteLength(text:string):number{let bytes=0;for(let i=0;i<text.length;i++){const code=text.charCodeAt(i);if(code>=0xd800&&code<=0xdbff){const low=text.charCodeAt(++i);if(!(low>=0xdc00&&low<=0xdfff))fail();bytes+=4;}else if(code>=0xdc00&&code<=0xdfff)fail();else bytes+=code<=127?1:code<=2047?2:3;}return bytes;}
function text(value:unknown,minimum:number,maximum:number):value is string{return typeof value==='string'&&[...value].length>=minimum&&[...value].length<=maximum&&byteLength(value)>=0;}
function closed(value:unknown,required:readonly string[],optional:readonly string[]=[]):value is Record<string,unknown>{return value!==null&&typeof value==='object'&&!Array.isArray(value)&&required.every(k=>Object.hasOwn(value,k))&&Object.keys(value).every(k=>required.includes(k)||optional.includes(k));}
async function hash(raw:string):Promise<string>{return 'sha256:'+Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(raw)))).map(v=>v.toString(16).padStart(2,'0')).join('');}
export type ContentTransferJsonNode=Readonly<{pointer:string;start:number;end:number;kind:'object'|'array'|'string'|'number'|'boolean'|'null';numberToken:string|null}>;
export type ContentTransferJsonDocument=Readonly<{text:string;byteLength:number;value:unknown;nodes:readonly ContentTransferJsonNode[]}>;
/** Validate grammar and record lexical spans; parsed numeric values are never native-ID authority. */
export function parseContentTransferPayloadJson(raw:string,maximumBytes:number=contentTransferLimits.payloadBytes):ContentTransferJsonDocument{
 const bytes=byteLength(raw);if(raw.length>maximumBytes||bytes>maximumBytes)fail('TRANSFER_BUDGET');let offset=0,nodeCount=0;const nodes:ContentTransferJsonNode[]=[];const number=/-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/y;
 const space=()=>{while(offset<raw.length&&/[\x20\t\r\n]/.test(raw[offset]!))offset++;};
 const string=():string=>{if(raw[offset++]!=='"')fail();const start=offset-1;while(offset<raw.length){const char=raw[offset++];if(char==='"'){let value:unknown;try{value=JSON.parse(raw.slice(start,offset));}catch{fail();}if(typeof value!=='string')fail();byteLength(value);return value;}if(char==='\\'){if(offset>=raw.length)fail();offset++;}}return fail();};
 const value=(depth:number,pointer:string):void=>{
  if(++nodeCount>contentTransferLimits.nodes||[...pointer].length>contentTransferLimits.pathScalars)fail('TRANSFER_BUDGET');space();const start=offset,char=raw[offset];
  const finish=(kind:ContentTransferJsonNode['kind'],numberToken:string|null=null)=>{nodes.push(Object.freeze({pointer,start,end:offset,kind,numberToken}));};
  if(char==='"'){string();finish('string');return;}
  if(char==='{'||char==='['){if(depth+1>contentTransferLimits.depth)fail('TRANSFER_BUDGET');offset++;space();const close=char==='{'?'}':']';if(raw[offset]===close){offset++;finish(char==='{'?'object':'array');return;}const keys=new Set<string>();let items=0;
   while(offset<raw.length){space();let segment:string;if(char==='{'){const key=string();if(keys.has(key))fail();keys.add(key);segment=key.replaceAll('~','~0').replaceAll('/','~1');space();if(raw[offset++]!==':')fail();}else{if(++items>contentTransferLimits.arrayItems)fail('TRANSFER_BUDGET');segment=String(items-1);}value(depth+1,pointer+'/'+segment);space();if(raw[offset]===close){offset++;finish(char==='{'?'object':'array');return;}if(raw[offset++]!==',')fail();}fail();}
  for(const literal of ['true','false','null'])if(raw.startsWith(literal,offset)){offset+=literal.length;finish(literal==='null'?'null':'boolean');return;}
  number.lastIndex=offset;const token=number.exec(raw);if(!token)fail();offset=number.lastIndex;finish('number',token[0]);
 };
 value(0,'');space();if(offset!==raw.length)fail();try{return Object.freeze({text:raw,byteLength:bytes,value:JSON.parse(raw) as unknown,nodes:Object.freeze(nodes)});}catch{return fail();}
}
export function parseContentTransferPayloadJSON(raw:string,maximumBytes:number=contentTransferLimits.payloadBytes):unknown{return parseContentTransferPayloadJson(raw,maximumBytes).value;}
function validateShape(value:unknown):asserts value is ContentTransferEnvelopeV1{
 if(!closed(value,['format','schemaVersion','kind','originPlatform','payloadFormat','payloadJson','payloadSha256','sourceReference','sidecar'])||value.format!=='dreamecho.content-transfer'||value.schemaVersion!=='1'||!['jtgo','dreamecho'].includes(value.originPlatform as string)||!['character','world'].includes(value.kind as string))fail();
 const pairs:Record<string,string>={'jtgo.role_content.v1':'character','dreamecho.character_definition':'character','jtgo.theater_definition.v1':'world','dreamecho.world_definition':'world'};
 if(typeof value.payloadFormat!=='string'||pairs[value.payloadFormat]!==value.kind||!text(value.payloadJson,1,contentTransferLimits.payloadBytes)||byteLength(value.payloadJson)>contentTransferLimits.payloadBytes||typeof value.payloadSha256!=='string'||!/^sha256:[0-9a-f]{64}$/.test(value.payloadSha256))fail();
 const ref=value.sourceReference;if(!closed(ref,['sourceId','sourceRevision'])||[ref.sourceId,ref.sourceRevision].some(v=>v!==null&&!text(v,1,256)))fail();
 const sidecar=value.sidecar;if(!closed(sidecar,['preservedFields','diagnostics','referenceBindings'],['originalPayloadJson']))fail();
 if(Object.hasOwn(sidecar,'originalPayloadJson')&&(!text(sidecar.originalPayloadJson,1,contentTransferLimits.originalBytes)||byteLength(sidecar.originalPayloadJson)>contentTransferLimits.originalBytes))fail('TRANSFER_BUDGET');
 for(const field of ['preservedFields','diagnostics','referenceBindings'])if(!Array.isArray(sidecar[field])||sidecar[field].length>contentTransferLimits.arrayItems)fail('TRANSFER_BUDGET');
 for(const row of sidecar.preservedFields as unknown[]){if(!closed(row,['path','rawJson'])||!text(row.path,0,1024)||!text(row.rawJson,1,contentTransferLimits.payloadBytes))fail();parseContentTransferPayloadJSON(row.rawJson);}
 for(const row of sidecar.diagnostics as unknown[]){if(!closed(row,['severity','code','path','message'])||!['info','warning','error'].includes(row.severity as string)||typeof row.code!=='string'||!/^[A-Z][A-Z0-9_]{0,79}$/.test(row.code)||!text(row.path,0,1024)||!text(row.message,1,4000))fail();}
 for(const row of sidecar.referenceBindings as unknown[]){if(!closed(row,['kind','sourceKey','targetKey'])||!['character','scene','asset'].includes(row.kind as string)||!text(row.sourceKey,1,256)||!text(row.targetKey,1,256))fail();}
}
export async function parseContentTransfer(source:string|Uint8Array,adapters:ContentTransferAdapters):Promise<ContentTransferEnvelopeV1>{
 if(source.length>contentTransferLimits.rawBytes)fail('TRANSFER_BUDGET');let raw:string;try{raw=typeof source==='string'?source:new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(source);}catch{return fail();}
 const value=parseContentTransferPayloadJSON(raw,contentTransferLimits.rawBytes);validateShape(value);if(await hash(value.payloadJson)!==value.payloadSha256)fail('TRANSFER_HASH_MISMATCH');
 parseContentTransferPayloadJSON(value.payloadJson);const adapter=adapters[value.payloadFormat];if(typeof adapter!=='function')fail('TRANSFER_ADAPTER_REQUIRED');adapter(value.payloadJson);
 return value;
}
export async function createContentTransfer(input:ContentTransferInput,adapters:ContentTransferAdapters):Promise<ContentTransferEnvelopeV1>{const value={...structuredClone(input),format:'dreamecho.content-transfer',schemaVersion:'1',payloadSha256:await hash(input.payloadJson)};return parseContentTransfer(JSON.stringify(value),adapters);}
export function serializeContentTransfer(value:ContentTransferEnvelopeV1):string{validateShape(value);const raw=JSON.stringify(value,null,2);if(byteLength(raw)>contentTransferLimits.rawBytes)fail('TRANSFER_BUDGET');return raw;}
