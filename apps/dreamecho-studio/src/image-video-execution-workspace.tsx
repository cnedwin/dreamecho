import {useEffect,useMemo,useState,useSyncExternalStore} from 'react';
import {ImageVideoExecutionClient} from '../../../packages/dreamecho-ui/src/image-video-execution.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {StudioImageVideoPanel} from './image-video-execution-panel.tsx';
import {visualSourceReadiness,currentVisualView} from './image-video-source-readiness.ts';
import {useStudioLocale} from './i18n.tsx';
import type {StudioSession} from './session.ts';
import type {CustomerPerformanceAccountStateV1,ImageVideoCreatorSelectorV2,PerformanceAuthorInstructionInputV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';

export function StudioImageVideoWorkspace({studio,connected,visible=true}:{studio:StudioSession;connected:boolean;visible?:boolean}){
 const {locale}=useStudioLocale(),zh=locale==='zh-CN';
 const world=useSyncExternalStore(studio.drafts.subscribe,()=>studio.drafts.state),character=useSyncExternalStore(studio.library.subscribe,()=>studio.library.state);
 const [kind,setKind]=useState<'world'|'character'>('world'),[scene,setScene]=useState(''),[instruction,setInstruction]=useState(''),[motion,setMotion]=useState(false);
 const [view,setView]=useState<{client:ImageVideoExecutionClient;account:CustomerPerformanceAccountStateV1;creator:ImageVideoCreatorSelectorV2;identity:string}|null>(null);
 const wm=world.revision.baseline,cm=character.baseline,chosen=world.definition?.scenes.find(s=>s.sceneId===scene)??world.definition?.scenes[0];
 const source=visualSourceReadiness({kind,world,character,archived:studio.library.archived,sceneId:scene,motion,locale:locale+":"+studio.drafts.sourceLocale,generation:studio.state.generation});
 const {ready,revision,identity}=source;
 const currentView=currentVisualView(view,connected,source);
 useEffect(()=>{let live=true,client:ImageVideoExecutionClient|undefined;setView(null);
  if(!connected||!ready)return;
  void(async()=>{try{const account=await studio.api.getAuthoringPerformanceAccountState();if(!live)return;
   const common={editorDraftKey:newId('idempotency'),editGeneration:0};
   const creator:ImageVideoCreatorSelectorV2=kind==='world'&&wm&&chosen?{editor:{kind:'world_draft',packageId:wm.packageId,revision:wm.revision,contentHash:wm.contentHash,...common},target:{kind:'world',id:wm.packageId,revision:wm.revision,contentHash:wm.contentHash,sceneId:chosen.sceneId},slot:motion?'motion':'background',locale:studio.drafts.sourceLocale}:{editor:{kind:'character_asset',characterAssetId:cm!.characterAssetId,revision:cm!.revision,contentHash:cm!.contentHash,...common},target:{kind:'character',id:cm!.characterAssetId,revision:cm!.revision,contentHash:cm!.contentHash},slot:motion?'motion':'portrait',locale:locale};
   client=new ImageVideoExecutionClient(studio.session,studio.api.network,'AUTHOR',account.body.ownerScopeHash);setView({client,account,creator,identity});
  }catch{/* The panel states unavailable; no quote, purchase or retry occurs. */}})();return()=>{live=false;client?.dispose();};
 },[studio,connected,studio.state.generation,identity,kind,motion,locale,ready]);
 const input=useMemo<PerformanceAuthorInstructionInputV1>(()=>({kind:'author_instruction',instruction,referenceSources:[]}),[instruction]);
 const catalog=currentView?.account.body.catalog.definition;
 const offers=catalog?.kind==='configured'?catalog.offers.filter(o=>(motion?o.capability==='ugc_video':o.capability==='ugc_image')&&(o.requiredModeKeys.length===0||o.requiredModeKeys.some(k=>currentView?.account.body.activeModeKeys.includes(k)))):[];
 const locked=view?.client.pending===true;
 return <section className="image-video-creator" hidden={!visible} style={visible?undefined:{display:'none'}}><h3>{zh?'为已保存内容生成画面':'Generate visuals for saved content'}</h3>
  <label>{zh?'采用目标':'Saved target'}<select disabled={locked} value={kind} onChange={e=>setKind(e.target.value as 'world'|'character')}><option value="world">{zh?'当前世界场景':'Current world scene'}</option><option value="character">{zh?'当前角色库版本':'Current library character'}</option></select></label>
  {kind==='world'&&<label>{zh?'场景':'Scene'}<select value={chosen?.sceneId??''} disabled={locked} onChange={e=>setScene(e.target.value)}>{world.definition?.scenes.map(s=><option key={s.sceneId} value={s.sceneId}>{s.title}</option>)}</select></label>}
  <label><input type="checkbox" checked={motion} disabled={locked} onChange={e=>setMotion(e.target.checked)}/>{zh?'生成短视频':'Generate a short video'}</label>
  <label>{zh?'画面要求':'Visual instructions'}<textarea value={instruction} maxLength={12000} rows={4} disabled={locked} onChange={e=>setInstruction(e.target.value)}/></label>
  {!ready&&<p role="status">{zh?'请先保存并打开当前内容版本。':'Save and open the current content revision first.'}</p>}
  <StudioImageVideoPanel client={instruction.trim()?currentView?.client??null:null} language={zh?'zh-CN':'en'} sourceRevision={`${revision}:${motion}:${instruction}`} offers={offers.map(o=>({key:o.key,label:o.label[zh?'zh':'en'],kind:motion?'video':'image'}))} authorInput={input} request={async(offer,parameters,procurement)=>{if(!currentView||!ready||!instruction.trim())throw Error('Saved source required');const selected=offers.find(o=>o.key===offer);if(!selected||(selected.capability!=='ugc_image'&&selected.capability!=='ugc_video'))throw Error('Offer unavailable');return {schemaVersion:'2',source:{kind:'author_creator',creator:currentView.creator},capability:selected.capability,modeKey:null,offerKey:offer,catalogTag:currentView.account.body.catalog.etag,preferenceTag:currentView.account.body.preferences.metadata.etag,entitlementRevision:currentView.account.body.entitlementRevision,inputHash:await jsonFingerprint(input),inputCanonicalBytes:new TextEncoder().encode(canonicalJson(input)).length,parameters,procurement};}}/>
 </section>;
}
