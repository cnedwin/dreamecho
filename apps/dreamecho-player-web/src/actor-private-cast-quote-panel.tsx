import {useEffect,useId,useRef,useState} from 'react';
import {actorPrivateCastQuoteCurrent,type ActorPrivateCastQuoteReview,type ActorPrivateCastAcceptance} from './actor-private-cast-quote.ts';
import './actor-private-cast-quote.css';

type Phase='ready'|'submitting'|'unknown'|'accepted';
type Props=Readonly<{review:ActorPrivateCastQuoteReview|null;locale:string;currentInstanceId:string;currentBranchId:string;currentInputHash:string;
 actorLabels:Readonly<Record<string,string>>;modelLabels:Readonly<Record<string,string>>;phase:Phase;disabled?:boolean;
 // Host uses its existing session-owned original journal BEFORE submitting the
 // captured CreateTurnRequest. It must retain the same key on unknown outcomes.
 onAccept:(identity:string,acceptance:ActorPrivateCastAcceptance)=>Promise<void>;onInspectOriginal:(identity:string)=>Promise<void>;
}>;
export function ActorPrivateCastQuotePanel(p:Props){
 const zh=p.locale.toLowerCase().startsWith('zh'),heading=useId(),identity=p.review?.identity??'';
 const current=useRef(identity);current.current=identity;
 const submitted=useRef(new Set<string>()),inspecting=useRef(new Set<string>());
 const [local,setLocal]=useState<Record<string,Phase>>({}),[checked,setChecked]=useState<Record<string,boolean>>({}),[,tick]=useState(0);
 useEffect(()=>{if(!p.review)return;const timer=setTimeout(()=>tick(n=>n+1),Math.max(1,Math.min(120001,Date.parse(p.review.expiresAt)-Date.now()+1)));return()=>clearTimeout(timer);},[identity,p.review]);
 const review=p.review,phase=p.phase==='ready'?(local[identity]??'ready'):p.phase;
 const live=Boolean(review&&actorPrivateCastQuoteCurrent(review)&&review.instanceId===p.currentInstanceId&&review.branchId===p.currentBranchId&&review.inputHash===p.currentInputHash);
 const labels=Boolean(review&&review.actors.every(a=>p.actorLabels[a.actorCharacterId]?.trim()&&a.stages.every(s=>p.modelLabels[s.modelKey]?.trim())));
 const canAccept=live&&labels&&phase==='ready'&&!p.disabled&&checked[identity]===true;
 async function accept(){if(!canAccept||!review||!actorPrivateCastQuoteCurrent(review)||current.current!==identity||submitted.current.has(identity))return;submitted.current.add(identity);setLocal(s=>({...s,[identity]:'submitting'}));try{await p.onAccept(identity,review.acceptance);setLocal(s=>({...s,[identity]:'accepted'}));}catch{setLocal(s=>({...s,[identity]:'unknown'}));}}
 async function inspect(){if(!review||phase!=='unknown'||p.disabled||inspecting.current.has(identity))return;inspecting.current.add(identity);setLocal(s=>({...s,[identity]:'submitting'}));try{await p.onInspectOriginal(identity);}catch{/* The original remains unknown; host retains its same operation key. */}finally{inspecting.current.delete(identity);setLocal(s=>({...s,[identity]:'unknown'}));}}
 return <section className="actor-cast-quote" aria-labelledby={heading}><h3 id={heading}>{zh?'确认角色互动方案':'Review the character interaction'}</h3>
  {!review?<p role="status">{zh?'完整角色方案暂不可用。':'The complete character plan is unavailable.'}</p>:<>
   <p className="actor-cast-price"><strong>{review.chargeUnits} {zh?'钻石':'diamonds'}</strong><span>{zh?'本次互动总价':'Total for this interaction'}</span></p>
   <p>{zh?`共 ${review.actors.length} 位角色，每位角色分别进行一次私人规划和一次公开表达，共 ${review.normalCallLimit} 次模型调用。`:`${review.actors.length} characters, each with one private planning call and one public expression call: ${review.normalCallLimit} model calls in total.`}</p>
   <ul className="actor-cast-members">{review.actors.map(a=><li key={a.actorCharacterId}><strong>{p.actorLabels[a.actorCharacterId]||(zh?'角色信息待确认':'Character details unavailable')}</strong><dl>{a.stages.map(s=><div key={s.stage}><dt>{s.stage==='private_planner'?(zh?'私人规划模型':'Private planning model'):(zh?'公开表达模型':'Public expression model')}</dt><dd>{p.modelLabels[s.modelKey]||(zh?'模型信息待确认':'Model details unavailable')}</dd></div>)}</dl><p>{zh?'已分别授权角色私人读取和规划；公开表达仅使用明确允许的表达方式。':'Private reading and planning have separate grants. Public expression uses explicitly permitted guidance only.'}</p></li>)}</ul>
   <details><summary>{zh?'查看调用费用安排':'View provider cost allocation'}</summary><p>{zh?`供应商费用上限：${review.supplierPoolMinor} ${review.supplierCurrency} 最小货币单位；另有 ${review.extraSupplierPoolMinor} 最小货币单位的额外供应商预算。`:`Provider allowance: ${review.supplierPoolMinor} ${review.supplierCurrency} minor units, plus a separate ${review.extraSupplierPoolMinor} minor-unit allowance.`}</p><p>{zh?`额外调用上限 ${review.extraCallLimit} 次。目前不会自动追加调用，也不会追加本次用户费用。`:`Up to ${review.extraCallLimit} extra calls are budgeted. Extra calls are currently unavailable; no additional user charge is authorized.`}</p></details>
   {phase==='ready'&&<label className="actor-cast-confirm"><input type="checkbox" checked={checked[identity]===true} disabled={!live||!labels||p.disabled} onChange={e=>setChecked(s=>({...s,[identity]:e.target.checked}))}/>{zh?'我确认以上全部角色、模型、许可与本次总价。':'I confirm the full cast, models, permissions, and total price above.'}</label>}
   <div className="actor-cast-actions"><button type="button" disabled={!canAccept} onClick={()=>void accept()}>{phase==='submitting'?(zh?'正在确认…':'Confirming…'):phase==='accepted'?(zh?'已提交':'Submitted'):(zh?'确认并开始':'Confirm and start')}</button>{phase==='unknown'&&<button type="button" disabled={p.disabled} onClick={()=>void inspect()}>{zh?'查看原操作结果':'Check the original operation'}</button>}</div>
   <p role="status">{phase==='unknown'?(zh?'原操作结果尚未确认，请查看原操作；不要再次购买。':'The original outcome is unconfirmed. Check that operation without buying again.'):!live?(zh?'此报价已过期或与当前互动不一致。':'This quote expired or no longer matches the current interaction.'):!labels?(zh?'角色或模型信息不完整，暂不能确认。':'Character or model details are incomplete.'):''}</p>
  </>}
 </section>;
}
