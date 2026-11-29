import {useEffect,useRef,useState} from 'react';
import {ImageVideoExecutionClient,ImageVideoFailure,type ImageVideoResult} from './image-video-execution.ts';
import type {ImageVideoQuoteV2,ImageVideoQuoteRequestV2,ImageVideoOriginalV2,ImageVideoParametersV2,ImageVideoProcurementConsentV2,PerformanceAuthorInstructionInputV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import './image-video-execution.css';

export type ImageVideoExecutionPanelProps=Readonly<{
 client:ImageVideoExecutionClient|null;
 language:'zh-CN'|'en';
 sourceRevision:string;
 offers:ReadonlyArray<{key:string;label:string;kind:'image'|'video'}>;
 request:(offer:string,parameters:ImageVideoParametersV2,consent:ImageVideoProcurementConsentV2)=>Promise<ImageVideoQuoteRequestV2>;
 authorInput?:PerformanceAuthorInstructionInputV1;
 bindingVersion?:number;
 onAdopted?:(version:number)=>void;
}>;
const copy={
 'zh-CN':{title:'生成图片或短视频',unavailable:'图片与视频服务尚未连接。',offer:'生成方案',select:'选择方案',size:'画面尺寸',seconds:'视频时长',backup:'允许使用本次报价内的备用调用',uncertain:'主调用结果未知时，也允许一次额外备用调用',consent:'备用调用与查询费用包含在已确认的本次总价内，不会再次向你扣费。未知调用会继续核对。',price:'查看本次总价',confirm:'确认本次总价并生成',inspect:'检查原操作',total:'本次总价',diamonds:'钻',primary:'主模型',fallback:'备用模型',calls:'生成调用上限',polls:'查询调用上限',expired:'报价已到期，请重新查看价格。',unknown:'本次提交结果待确认。请检查原操作。',waiting:'原操作正在处理。',notLocated:'暂未找到原操作；继续核对原件，不重新购买。',committed:'原操作已完成。',aborted:'原操作已终止。',error:'当前来源、权限或生成服务不可用。',working:'处理中…'},
 en:{title:'Generate an image or short video',unavailable:'Image and video services are not connected.',offer:'Generation option',select:'Select an option',size:'Dimensions',seconds:'Video duration',backup:'Allow backup calls within this quote',uncertain:'Allow one extra backup call if the primary outcome is unknown',consent:'Backup calls and status queries are included in the confirmed total. They will not charge you again. Unknown calls remain under reconciliation.',price:'Review total price',confirm:'Confirm total and generate',inspect:'Inspect original operation',total:'Total price',diamonds:'diamonds',primary:'Primary model',fallback:'Backup models',calls:'Maximum generation calls',polls:'Maximum status queries',expired:'This quote expired. Review a new price.',unknown:'The submission outcome is unknown. Inspect the original operation.',waiting:'The original operation is processing.',notLocated:'The original is not yet located. Keep checking it without purchasing again.',committed:'The original operation is complete.',aborted:'The original operation ended.',error:'The source, permission, or generation service is currently unavailable.',working:'Working…'},
};
export function ImageVideoExecutionPanel({client,language,sourceRevision,offers,request,authorInput,bindingVersion,onAdopted}:ImageVideoExecutionPanelProps){
 const text=copy[language],epoch=useRef(0),[offer,setOffer]=useState(''),[size,setSize]=useState('512x512'),[duration,setDuration]=useState(4000),[backup,setBackup]=useState(false),[uncertain,setUncertain]=useState(false),[quote,setQuote]=useState<ImageVideoQuoteV2|null>(null),[original,setOriginal]=useState<ImageVideoOriginalV2|null>(null),[busy,setBusy]=useState(false),[message,setMessage]=useState(''),[remaining,setRemaining]=useState(0);
 const [result,setResult]=useState<ImageVideoResult|null>(null),[preview,setPreview]=useState<{url:string;mimeType:string;expiresAt:string}|null>(null);
 const [currentBindingVersion,setCurrentBindingVersion]=useState<number|null>(bindingVersion??null);
 const mediaText=language==='zh-CN'?{preview:'预览生成结果',adopt:'采用到当前已保存内容',adopted:'已采用到当前已保存内容。'}:{preview:'Preview generated media',adopt:'Use in the current saved content',adopted:'Added to the current saved content.'};
 useEffect(()=>{if(!preview||!client)return;const timer=setTimeout(()=>{client.releasePreview(preview.url);setPreview(null);},Math.max(1,Date.parse(preview.expiresAt)-Date.now()));return()=>{clearTimeout(timer);client.releasePreview(preview.url);};},[preview,client]);
 useEffect(()=>{epoch.current++;setQuote(null);setOriginal(null);setResult(null);setPreview(null);setCurrentBindingVersion(bindingVersion??null);setOffer('');setMessage('');setBusy(false);const clear=()=>{epoch.current++;setQuote(null);setOriginal(null);setResult(null);setPreview(null);setCurrentBindingVersion(bindingVersion??null);setMessage('');setBusy(false);};const release=client?.subscribeCleared(clear);return()=>{epoch.current++;release?.();};},[client,sourceRevision]);
 useEffect(()=>{if(!quote){setRemaining(0);return;}const update=()=>setRemaining(Math.max(0,Date.parse(quote.expiresAt)-Date.now()));update();const timer=setInterval(update,250);return()=>clearInterval(timer);},[quote]);
 if(!client||offers.length===0&&!client.pending)return <section className="image-video-execution" aria-label={text.title}><h3>{text.title}</h3><p role="status">{text.unavailable}</p></section>;
 const selected=offers.find(o=>o.key===offer),pending=client.pending;
 const closeOriginal=()=>{try{client.closeOriginal();epoch.current++;setOriginal(null);setResult(null);setPreview(null);setQuote(null);setMessage('');}catch{setMessage(text.unknown);}};
 const change=()=>{setQuote(null);setMessage('');};
 const run=async(action:'quote'|'confirm'|'inspect'|'preview'|'adopt')=>{if(busy)return;const version=epoch.current;setBusy(true);try{
  if(action==='preview'){const next=await client.result();if(version!==epoch.current)return;setResult(next);if(client.role==='AUTHOR'){const current=await client.bindingVersion();if(version!==epoch.current)return;setCurrentBindingVersion(current);}const view=await client.preview(next);if(version!==epoch.current){client.releasePreview(view.url);return;}setPreview(view);setMessage('');}
  else if(action==='adopt'){if(!result||currentBindingVersion===null)return;const receipt=client.adoptionPending?await client.inspectAdoption():await client.adopt(result,currentBindingVersion);if(version!==epoch.current)return;if(!receipt){setMessage(text.notLocated);return;}setCurrentBindingVersion(receipt.bindingVersion);onAdopted?.(receipt.bindingVersion);setMessage(mediaText.adopted);}
  else if(action==='quote'){if(!selected)return;const [width,height]=size.split('x').map(Number);if(width===undefined||height===undefined||!Number.isSafeInteger(width)||!Number.isSafeInteger(height)||width<1||height<1)throw Error('Invalid DreamEcho media dimensions');const parameters:ImageVideoParametersV2=selected.kind==='image'?{kind:'image',width,height}:{kind:'video',width,height,durationMs:duration,framesPerSecond:24,mimeType:'video/mp4'};
   const consent:ImageVideoProcurementConsentV2={allowBackup:backup,allowUncertainPrimaryBackup:backup&&uncertain,maxGenerationCalls:backup?2:1,maxReadOnlyPollCalls:selected.kind==='video'?16:0};const q=await request(offer,parameters,consent);if(version!==epoch.current)return;const value=await client.quote(q);if(version!==epoch.current)return;setQuote(value);setMessage('');
  }else{const value=action==='confirm'?await client.confirm(authorInput):await client.inspect();if(version!==epoch.current)return;setQuote(null);setOriginal(value);setMessage(value.kind==='not_located'?text.notLocated:value.receipt.state==='committed'?text.committed:value.receipt.state==='aborted'?text.aborted:text.waiting);}
 }catch(e){if(version===epoch.current){setQuote(null);setMessage(client.pending||e instanceof ImageVideoFailure&&e.code==='DREAMECHO_OPERATION_UNKNOWN_OUTCOME'?text.unknown:text.error);}}finally{if(version===epoch.current)setBusy(false);}};
 return <section className="image-video-execution" aria-label={text.title} aria-busy={busy}><h3>{text.title}</h3>
  {pending?<button type="button" disabled={busy} onClick={()=>void run('inspect')}>{text.inspect}</button>:<div className="image-video-controls">
   <label>{text.offer}<select value={offer} disabled={busy} onChange={e=>{setOffer(e.target.value);change();}}><option value="">{text.select}</option>{offers.map(o=><option key={o.key} value={o.key}>{o.label}</option>)}</select></label>
   <label>{text.size}<select value={size} disabled={busy} onChange={e=>{setSize(e.target.value);change();}}><option value="512x512">512 × 512</option><option value="512x704">512 × 704</option><option value="704x512">704 × 512</option></select></label>
   {selected?.kind==='video'&&<label>{text.seconds}<select value={duration} disabled={busy} onChange={e=>{setDuration(Number(e.target.value));change();}}><option value={4000}>4 s</option><option value={8000}>8 s</option></select></label>}
   <label className="image-video-consent"><input type="checkbox" checked={backup} disabled={busy} onChange={e=>{setBackup(e.target.checked);if(!e.target.checked)setUncertain(false);change();}}/>{text.backup}</label>
   {backup&&<label className="image-video-consent"><input type="checkbox" checked={uncertain} disabled={busy} onChange={e=>{setUncertain(e.target.checked);change();}}/>{text.uncertain}</label>}
   <p>{text.consent}</p><button type="button" disabled={busy||!selected} onClick={()=>void run('quote')}>{busy?text.working:text.price}</button>
   {quote&&<div className="image-video-price"><strong>{text.total}: {quote.procurementPlan.userChargeUnits} {text.diamonds}</strong><dl><dt>{text.primary}</dt><dd>{quote.procurementPlan.models[0]?.providerModelKey}</dd><dt>{text.fallback}</dt><dd>{quote.procurementPlan.models.slice(1).map(m=>m.providerModelKey).join(', ')||'—'}</dd><dt>{text.calls}</dt><dd>{quote.procurementPlan.pool.normalCallLimit+quote.procurementPlan.pool.extraCallLimit}</dd><dt>{text.polls}</dt><dd>{quote.procurementPlan.pool.readOnlyPollCallLimit}</dd></dl>{remaining===0?<p>{text.expired}</p>:<button type="button" disabled={busy} onClick={()=>void run('confirm')}>{text.confirm}</button>}</div>}
  </div>}
  {client.role==='PLAYER'&&original?.kind==='located'&&['committed','aborted'].includes(original.receipt.state)&&<button type="button" disabled={busy} onClick={closeOriginal}>{language==='zh-CN'?'关闭已完成任务':'Close completed operation'}</button>}
  {original?.kind==='located'&&original.receipt.state==='committed'&&<button type="button" disabled={busy} onClick={()=>void run('preview')}>{mediaText.preview}</button>}
  {preview&&(preview.mimeType.startsWith('image/')?<img src={preview.url} alt={mediaText.preview}/>:<video src={preview.url} controls preload="metadata" playsInline/>)}
  {result&&client.role==='AUTHOR'&&currentBindingVersion!==null&&<button type="button" disabled={busy} onClick={()=>void run('adopt')}>{client.adoptionPending?text.inspect:mediaText.adopt}</button>}
  {message&&<p role="status">{message}</p>}
 </section>;
}
