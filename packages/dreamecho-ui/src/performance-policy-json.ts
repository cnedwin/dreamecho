import {canonicalJson} from './fingerprint.ts';

/** Bounded duplicate-key admission before JSON.parse can discard evidence. */
export function parsePerformancePolicyJson(raw:string):unknown{
  let at=0,nodes=0;const number=/-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/y;
  const fail=():never=>{throw new Error('Invalid DreamEcho policy JSON');};
  const space=()=>{while(at<raw.length&&/[\x20\t\r\n]/.test(raw[at]!))at++;};
  const string=():string=>{if(raw[at++]!=='"')fail();const start=at-1;while(at<raw.length){const ch=raw[at++];if(ch==='"'){const value:unknown=JSON.parse(raw.slice(start,at));if(typeof value!=='string')fail();canonicalJson(value);return value as string;}if(ch==='\\'){if(at>=raw.length)fail();at++;}}return fail();};
  const value=(depth:number):void=>{
    if(++nodes>100000||depth>24)fail();space();const ch=raw[at];
    if(ch==='"'){string();return;}
    if(ch==='{'){at++;space();const names=new Set<string>();if(raw[at]==='}'){at++;return;}while(at<raw.length){space();const name=string();if(names.has(name))fail();names.add(name);space();if(raw[at++]!==':')fail();value(depth+1);space();if(raw[at]==='}'){at++;return;}if(raw[at++]!==',')fail();}fail();}
    else if(ch==='['){at++;space();if(raw[at]===']'){at++;return;}while(at<raw.length){value(depth+1);space();if(raw[at]===']'){at++;return;}if(raw[at++]!==',')fail();}fail();}
    else{for(const literal of ['true','false','null'])if(raw.startsWith(literal,at)){at+=literal.length;return;}number.lastIndex=at;const token=number.exec(raw);if(!token)fail();at=number.lastIndex;}
  };
  value(0);space();if(at!==raw.length)fail();const result:unknown=JSON.parse(raw);canonicalJson(result);return result;
}

/** Cancels excess, stalled and obsolete reads without buffering an unbounded body. */
export async function readPerformancePolicyJson(response:Response,signal:AbortSignal,assertCurrent:()=>void):Promise<unknown>{
  const limit=1048576,declared=response.headers.get('Content-Length');
  if(declared!==null&&/^[0-9]+$/.test(declared)&&BigInt(declared)>BigInt(limit)){void response.body?.cancel().catch(()=>{});throw new Error('DreamEcho policy response exceeds budget');}
  if(!response.body)throw new Error('Missing DreamEcho policy response');
  const reader=response.body.getReader(),chunks:Uint8Array[]=[];let size=0;
  const cancel=()=>{void reader.cancel().catch(()=>{});};signal.addEventListener('abort',cancel,{once:true});
  try{
    while(true){assertCurrent();if(signal.aborted)throw new Error('DreamEcho policy read aborted');const row=await reader.read();assertCurrent();if(signal.aborted)throw new Error('DreamEcho policy read aborted');if(row.done)break;size+=row.value.byteLength;if(size>limit){cancel();throw new Error('DreamEcho policy response exceeds budget');}chunks.push(row.value);}
    const bytes=new Uint8Array(size);let offset=0;for(const chunk of chunks){bytes.set(chunk,offset);offset+=chunk.byteLength;}
    const raw=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(bytes);return parsePerformancePolicyJson(raw);
  }finally{signal.removeEventListener('abort',cancel);cancel();reader.releaseLock();}
}
