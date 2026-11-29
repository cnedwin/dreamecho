import {useEffect,useRef,useState} from 'react';
import type * as Wire from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {ProviderBuiltinVoiceClient} from '../../../packages/dreamecho-client-core/src/media-builtin-voices.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {newId} from '../../../packages/dreamecho-ui/src/api.ts';
import type {PlayerRuntime} from './runtime.ts';

/** Binding a reviewed voice is metadata only. Existing TTS quote, explicit
 * confirmation and the single wallet remain the only generation path. */
export function ProviderBuiltinVoicePicker({runtime,source,disabled,onBound}:{runtime:PlayerRuntime;source:Wire.PlayerMediaSourceSelectorV1;disabled:boolean;onBound:(grant:string)=>Promise<void>}){
 const [client,setClient]=useState<ProviderBuiltinVoiceClient|null>(null),ref=useRef<ProviderBuiltinVoiceClient|null>(null),[options,setOptions]=useState<Wire.ProviderBuiltinVoiceCatalogListV1>([]),[selected,setSelected]=useState(''),[busy,setBusy]=useState(false),[message,setMessage]=useState('');
 useEffect(()=>{const c=new ProviderBuiltinVoiceClient(runtime.session,runtime.network,jsonFingerprint,JSON.stringify(source));ref.current=c;setClient(c);setOptions([]);setSelected('');setMessage('');setBusy(false);return()=>{if(ref.current===c)ref.current=null;c.dispose();};},[runtime,source]);
 const current=(c:ProviderBuiltinVoiceClient)=>{try{c.assertCurrent();return ref.current===c;}catch{return false;}};
 async function run(action:(c:ProviderBuiltinVoiceClient)=>Promise<void>){const c=client;if(!c||busy||disabled)return;setBusy(true);try{await action(c);}catch{if(current(c))setMessage(c.originalOnly?'选用结果待确认，请检查原选用。':'内置音色暂不可用，文字仍可继续。');}finally{if(current(c))setBusy(false);}}
 async function bind(c:ProviderBuiltinVoiceClient){const o=options.find(v=>v.catalogVoiceId===selected);if(!o||Date.parse(o.origin.validUntil)<=Date.now())return;const b=await c.select({schemaVersion:'1',commandId:newId('operation'),source,catalogVoiceId:o.catalogVoiceId,catalogRevision:o.catalogRevision,expectedProvenanceHash:o.origin.licenseProvenanceHash});if(current(c)){await onBound(b.voiceGrantId);if(current(c))setMessage('已选用该许可音色。查看价格并确认后才会生成语音。');}}
 return <details><summary>选用已独立审核的内置音色</summary>{client?.originalOnly?<button disabled={busy||disabled} onClick={()=>void run(async c=>{const result=await c.recover();if('voiceGrantId'in result&&current(c))await onBound(result.voiceGrantId);})}>检查原选用结果</button>:<><button disabled={busy||disabled} onClick={()=>void run(async c=>{const list=await c.catalog(source);if(current(c))setOptions(list);})}>读取本句可用音色</button><select aria-label="内置授权音色" disabled={busy||disabled} value={selected} onChange={e=>setSelected(e.target.value)}><option value="">选择音色</option>{options.map(o=><option key={o.catalogVoiceId} value={o.catalogVoiceId}>{o.displayName} · {o.locale}</option>)}</select><button disabled={busy||disabled||!selected} onClick={()=>void run(bind)}>选用此音色</button></>}{message&&<p role="status">{message}</p>}</details>;
}
