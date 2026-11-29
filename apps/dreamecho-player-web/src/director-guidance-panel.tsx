import {useEffect,useLayoutEffect,useMemo,useRef,useSyncExternalStore} from 'react';
import type {PlayerIntent} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {DirectorGuidanceHttp} from '../../../packages/dreamecho-ui/src/director-method-http.ts';
import {webCapabilities} from '../../../packages/dreamecho-ui/src/preview.ts';
import {staticCharacterStage} from '../../../packages/dreamecho-presentation/src/stage.ts';
import {DirectorGuidanceController} from './director-guidance.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';
import './director-guidance.css';

export function DirectorGuidancePanel({runtime,state,locale='en-US',disabled,onIntent}:{runtime:PlayerRuntime;state:PlayerState;locale?:'en-US'|'zh-CN';disabled:boolean;onIntent:(intent:PlayerIntent)=>void}){
 const zh=locale==='zh-CN',controller=useMemo(()=>new DirectorGuidanceController(runtime.session,new DirectorGuidanceHttp(runtime.session,runtime.network)),[runtime,state.sessionGeneration]),mount=useRef<{controller:DirectorGuidanceController}|null>(null);
 useEffect(()=>{const owner={controller};mount.current=owner;return()=>queueMicrotask(()=>{if(mount.current===owner||mount.current?.controller!==controller)controller.dispose();});},[controller]);
 const entry=state.privatePlaytest?.entry,source=entry?.projection,configuration=source?.schemaVersion==='5'?source.worldStory.directorConfiguration:undefined;
 const target=state.mode==='connected'&&state.world&&entry&&configuration&&runtime.activeBranchId?{instanceId:state.world.instanceId,branchId:runtime.activeBranchId,worldRevision:runtime.activeWorldRevision,entry}:null;
 useLayoutEffect(()=>{const locale=target?.entry.binding.origin.version.contentRevision.locale;controller.bind(target,locale?{...webCapabilities(),locale}:undefined);},[controller,target?.instanceId,target?.branchId,target?.worldRevision,target?.entry.lease.issuedAt,target?.entry.sourceManifest.manifestHash]);
 const guidance=useSyncExternalStore(controller.subscribe,()=>controller.state);if(!configuration||state.mode!=='connected')return null;const value=guidance.value,input=value?.plan.publicInput;
 const validIntent=(intent:PlayerIntent)=>{if(!value||controller.state.value!==value||runtime.activeBranchId!==value.branchId||runtime.activeWorldRevision!==value.worldRevision||runtime.state.privatePlaytest?.entry!==entry||disabled)return;onIntent(intent);};
 return <section className="director-guidance" aria-label={zh?'剧情建议':'Story guidance'}><div className="director-guidance-heading"><strong>{zh?'剧情建议':'Story guidance'}</strong><button type="button" disabled={!target||guidance.reading} onClick={()=>void controller.refresh()}>{guidance.reading?(zh?'读取中…':'Reading…'):(zh?'刷新建议':'Refresh guidance')}</button></div><small>{zh?'选择建议后，按现有流程确认操作。手动选择仍可使用。':'Choose a suggestion to review the action. Manual choices remain available.'}</small>
 {value&&input?<div className="director-guidance-list">{value.plan.proposal.candidates.map((candidate,index)=>{
  if(candidate.kind==='existing_intent'){const slot=input.availableIntents.find(s=>s.slotId===candidate.slotId);return slot?<button key={index} type="button" disabled={disabled||guidance.reading} onClick={()=>validIntent(slot.intent)}>{slot.label}<span>↗</span></button>:null;}
  if(candidate.kind==='configured_prompt'){const prompt=input.configuredPrompts.find(p=>p.promptId===candidate.promptId);return prompt?<article key={index}><small>{zh?'剧情可能性提示':'POSSIBLE STORY PROMPT'}</small><strong>{prompt.title}</strong><p>{prompt.message}</p></article>:null;}
  const actor=input.characters.find(c=>c.characterId===candidate.characterId),stage=staticCharacterStage({expression:candidate.expression,intensity:candidate.intensity},{gesture:candidate.gesture,intensity:candidate.intensity});return <article key={index}><small>{zh?'公开舞台焦点建议':'PUBLIC STAGE FOCUS'}</small><strong>{actor?.displayName??(zh?'角色':'Character')}</strong><p>{stage.expressionLabel}{stage.gestureLabel?' · '+stage.gestureLabel:''}</p></article>;
 })}</div>:<p role="status">{guidance.reading?(zh?'读取当前场景的公开建议…':'Reading guidance for the current public scene…'):configuration.method.mode==='requires_model_dispatch'?(zh?'独立模型导演尚未启用，可继续手动操作。':'A separately funded model Director is not enabled. Manual actions remain available.'):zh?'当前建议不可用，刷新故事访问权限后可重试。':'Guidance is currently unavailable. Refresh story access to try again.'}</p>}
 </section>;
}
