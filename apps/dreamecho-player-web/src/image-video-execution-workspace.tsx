import {useEffect,useState} from 'react';
import type {ImageVideoExecutionClient} from '../../../packages/dreamecho-ui/src/image-video-execution.ts';
import {initializeImageVideoWorkspace} from './image-video-workspace-initialization.ts';
import {PlayerImageVideoPanel} from './image-video-execution-panel.tsx';
import {PlayerImageVideoAccountRecovery} from './image-video-account-recovery.tsx';
import type {CustomerPerformanceAccountStateV1,ImageVideoPlayerSourceV2,ExperienceModeKey} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';

type View={client:ImageVideoExecutionClient;account:CustomerPerformanceAccountStateV1;source:ImageVideoPlayerSourceV2|null};
export function PlayerImageVideoWorkspace({runtime,state,enabled,suppressed,playbackEpoch,allowCreate=true}:{runtime:PlayerRuntime;state:PlayerState;enabled:boolean;suppressed:boolean;playbackEpoch:number;allowCreate?:boolean}){
 const [view,setView]=useState<View|null>(null),[mode,setMode]=useState<ExperienceModeKey|''>(''),[pending,setPending]=useState(false),[unavailable,setUnavailable]=useState(false),[retry,setRetry]=useState(0);
 const plan=state.plan,cue=state.playback?.dialogue,connected=state.mode==='connected';
 useEffect(()=>{let live=true,client:ImageVideoExecutionClient|undefined,release:(()=>void)|undefined;setView(null);setMode('');setPending(false);setUnavailable(false);
  if(!enabled||!connected||suppressed)return;
  void(async()=>{let binding;try{
   binding=runtime.session.capture();
   const result=await initializeImageVideoWorkspace(runtime,plan,cue,allowCreate,()=>live);
   if(!result)return;
   if(!result.current()){result.client.dispose();return;}
   const {account,source,client:current}=result;client=current;
   release=current.subscribePending(()=>{if(live)setPending(current.pending);});setPending(current.pending);
   const selected=account.body.preferences.definition.selectedModeKey;setMode(selected&&account.body.activeModeKeys.includes(selected)?selected:'');setView({client:current,account,source});
  }catch{if(live){if(!binding)setUnavailable(true);else try{runtime.session.assertCurrent(binding);setUnavailable(true);}catch{}}}})();
  return()=>{live=false;release?.();client?.dispose();};
 },[runtime,connected,enabled,plan,cue?.cueId,playbackEpoch,suppressed,state.sessionGeneration,allowCreate,retry]);
 if(!enabled||!connected||suppressed)return null;
 if(unavailable)return <section className="image-video-execution"><p role="status">暂时无法读取原任务记录，请稍后重试。为避免重复消费，当前不能重新生成。 / Original operation recovery is unavailable. Try again later before purchasing again.</p><button type="button" onClick={()=>{setUnavailable(false);setRetry(n=>n+1);}}>重试读取原任务 / Retry original recovery</button></section>;
 if(!view)return null;
 const catalog=view.account.body.catalog.definition;
 const offers=catalog.kind==='configured'?catalog.offers.filter(o=>(o.capability==='story_image'||o.capability==='story_video')&&(o.requiredModeKeys.length===0||o.requiredModeKeys.some(k=>view.account.body.activeModeKeys.includes(k)))):[];
 return <section aria-label="图片与视频任务 / Image and video operations">
  <PlayerImageVideoAccountRecovery client={view.client} pending={pending}/>
  {pending&&<p role="status">已保留先前的原任务，刷新或切换页面不会重新购买。 / Your original operation is retained. Refreshing or navigating does not purchase again.</p>}
  {view.source&&<label>演出模式 / Experience mode<select value={mode} disabled={pending} onChange={e=>setMode(e.target.value as ExperienceModeKey|'')}><option value="">选择已启用模式 / Select a mode</option>{view.account.body.activeModeKeys.map(k=><option key={k} value={k}>{k==='quick_chat'?'轻松聊天 / Quick chat':k==='deep_story'?'深入故事 / Deep story':'心灵共鸣 / Soul Mate'}</option>)}</select></label>}
  <PlayerImageVideoPanel client={pending||view.source&&mode?view.client:null} language="zh-CN" sourceRevision={`${plan?.planId??'original'}:${cue?.cueId??'original'}:${mode}`} offers={offers.map(o=>({key:o.key,label:o.label.zh,kind:o.capability==='story_image'?'image':'video'}))} request={async(offer,parameters,procurement)=>{if(!view.source||!mode||!allowCreate)throw Error('A current committed source and mode are required');const selected=offers.find(o=>o.key===offer);if(!selected||(selected.capability!=='story_image'&&selected.capability!=='story_video'))throw Error('Offer unavailable');return {schemaVersion:'2',source:view.source,capability:selected.capability,modeKey:mode,offerKey:offer,catalogTag:view.account.body.catalog.etag,preferenceTag:view.account.body.preferences.metadata.etag,entitlementRevision:view.account.body.entitlementRevision,parameters,procurement};}}/>
 </section>;
}


