import {useId,useRef,useState} from 'react';
import {useStudioI18n} from './i18n.tsx';
import {actorPrivatePlannerCatalog} from './actor-private-planner-i18n.ts';
import {actorPublicInstructionCodes,actorPrivateConfigurationValid,actorPrivateConfigurationRequest} from './actor-private-planner.ts';
import type {ActorPrivateConfiguration,ActorPrivateConfigurationRequest,ActorPrivateConfigurationReceipt} from './actor-private-planner.ts';
import './actor-private-planner.css';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';

type Props=Readonly<{
 actorId:string;releaseHash:string;value:ActorPrivateConfiguration|null;available:boolean;disabled?:boolean;saved?:boolean;
 models:readonly Readonly<{key:string;label:string;available:boolean}>[];
 onChange:(value:ActorPrivateConfiguration)=>void;
 onSave:(request:ActorPrivateConfigurationRequest)=>Promise<ActorPrivateConfigurationReceipt>;
 onInspectOriginal?:(releaseHash:string,actorId:string)=>Promise<ActorPrivateConfigurationReceipt|null>;
 onSaved:(receipt:ActorPrivateConfigurationReceipt)=>void;
}>;

export function ActorPrivatePlannerPanel(p:Props){
 const {t}=useStudioI18n(actorPrivatePlannerCatalog),heading=useId();
 const identity=p.releaseHash+':'+p.actorId;
 const current=useRef(identity);current.current=identity;
 const [pending,setPending]=useState<Record<string,'saving'|'unknown'|'saved'>>({});
 const state=pending[identity]??null;
 const validIdentity=p.value?.characterId===p.actorId;
 const locked=Boolean(p.disabled||p.saved||state||!p.available||!validIdentity);
 const publish=(patch:Partial<ActorPrivateConfiguration>)=>{if(!locked&&p.value&&current.current===identity)p.onChange({...p.value,...patch});};
 const save=async()=>{
  if(locked||!p.value||!actorPrivateConfigurationValid(p.value))return;
  const request=actorPrivateConfigurationRequest(p.releaseHash,p.value);setPending(s=>({...s,[identity]:'saving'}));
  try{const receipt=await p.onSave(request);
   if(receipt.state!=='saved'||receipt.releaseHash!==p.releaseHash||canonicalJson(receipt.configuration)!==canonicalJson(request.configuration))throw new Error('DREAMECHO_ACTOR_PRIVATE_SCOPE_MISMATCH');
   setPending(s=>({...s,[identity]:'saved'}));if(current.current===identity)p.onSaved(receipt);
  }catch{setPending(s=>({...s,[identity]:'unknown'}));}
 };
 const inspect=async()=>{if(!p.onInspectOriginal||state!=='unknown')return;setPending(s=>({...s,[identity]:'saving'}));try{const receipt=await p.onInspectOriginal(p.releaseHash,p.actorId);if(!receipt||receipt.releaseHash!==p.releaseHash||receipt.configuration.characterId!==p.actorId)throw Error('original_unconfirmed');setPending(s=>({...s,[identity]:'saved'}));if(current.current===identity)p.onSaved(receipt);}catch{setPending(s=>({...s,[identity]:'unknown'}));}};
 return <section className="actor-private-planner" aria-labelledby={heading}>
  <h2 id={heading}>{t('title')}</h2><p>{t('intro')}</p>
  {!p.available||!p.value||!validIdentity?<p role="status">{t('unavailable')}</p>:<>
   <fieldset disabled={locked}><label>{t('mode')}<select value={p.value.mode} onChange={e=>publish({mode:e.target.value as ActorPrivateConfiguration['mode']})}><option value="disabled">{t('disabled')}</option><option value="private_then_public">{t('enabled')}</option></select></label>
    <div className="actor-private-models">{(['privateModelKey','publicModelKey']as const).map((field,index)=><label key={field}>{t(index===0?'privateModel':'publicModel')}<select value={p.value![field]} onChange={e=>publish({[field]:e.target.value})}><option value="">{t('choose')}</option>{p.models.map(m=><option key={m.key} value={m.key} disabled={!m.available}>{m.label}</option>)}</select></label>)}</div>
    <label className="actor-private-check"><input type="checkbox" checked={p.value.privateReadConsent} onChange={e=>publish({privateReadConsent:e.target.checked,...(!e.target.checked?{privatePlanningConsent:false}:{})})}/>{t('read')}</label>
    <label className="actor-private-check"><input type="checkbox" disabled={!p.value.privateReadConsent} checked={p.value.privatePlanningConsent} onChange={e=>publish({privatePlanningConsent:e.target.checked})}/>{t('plan')}</label>
    <h3>{t('disclosure')}</h3><p>{t('disclosureNote')}</p>
    {actorPublicInstructionCodes.map(code=><label className="actor-private-check" key={code}><input type="checkbox" checked={p.value!.publicInstructionDisclosure.includes(code)} onChange={e=>publish({publicInstructionDisclosure:e.target.checked?[...p.value!.publicInstructionDisclosure,code]:p.value!.publicInstructionDisclosure.filter(x=>x!==code)})}/>{t(code)}</label>)}
    <label className="actor-private-check"><input type="checkbox" checked={p.value.allowPublicOnly} disabled/>{t('fallback')}</label>
   </fieldset><p>{t('costs')}</p>
   {!actorPrivateConfigurationValid(p.value)&&<p role="status">{t('invalid')}</p>}
   <button type="button" disabled={locked||!actorPrivateConfigurationValid(p.value)} onClick={()=>void save()}>{t(state==='saving'?'saving':'save')}</button>
   {(p.saved||state==='saved')&&<p role="status">{t('saved')}</p>}{state==='unknown'&&<><p role="status">{t('unknown')}</p>{p.onInspectOriginal&&<button type="button" onClick={()=>void inspect()}>{t('inspect')}</button>}</>}
  </>}
 </section>;
}
