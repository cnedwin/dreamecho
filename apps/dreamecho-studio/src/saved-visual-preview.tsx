import {useEffect,useRef,useState,useSyncExternalStore} from 'react';
import {ImageVideoExecutionClient} from '../../../packages/dreamecho-ui/src/image-video-execution.ts';
import type {ImageVideoAdoptionHeadQueryV2} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type {StudioSession} from './session.ts';
import {useStudioLocale} from './i18n.tsx';
import {visualSourceReadiness} from './image-video-source-readiness.ts';

type Props={studio:StudioSession;connected:boolean;active:boolean;kind:'world'|'character';sceneId?:string};
export function SavedVisualPreview({studio,connected,active,kind,sceneId=''}:Props){
 const {locale}=useStudioLocale(),zh=locale==='zh-CN';
 const world=useSyncExternalStore(studio.drafts.subscribe,()=>studio.drafts.state),character=useSyncExternalStore(studio.library.subscribe,()=>studio.library.state);
 const source=visualSourceReadiness({kind,world,character,archived:studio.library.archived,sceneId,motion:false,locale:locale+':'+studio.drafts.sourceLocale,generation:studio.state.generation});
 const ready=active&&connected&&source.ready&&(kind!=='character'||!studio.library.hasInvalidDrafts)&&(kind!=='world'||world.definition?.scenes.some(s=>s.sceneId===sceneId));
 const [display,setDisplay]=useState<{url:string;mimeType:string;identity:string}|null>(null),[status,setStatus]=useState('');
 const latest=useRef({ready,identity:source.identity});latest.current={ready,identity:source.identity};
 const current=useRef<{client:ImageVideoExecutionClient|null;serial:number;timer:ReturnType<typeof setTimeout>|null}>({client:null,serial:0,timer:null});
 const clear=()=>{const c=current.current;c.serial++;if(c.timer)clearTimeout(c.timer);c.timer=null;c.client?.dispose();c.client=null;};
 useEffect(()=>{setDisplay(null);setStatus('');return()=>clear();},[studio,ready,source.identity,sceneId,active,connected,locale]);
 async function load(){
  clear();setDisplay(null);setStatus(zh?'正在加载…':'Loading…');const frame=current.current.serial;
  try{const account=await studio.api.getAuthoringPerformanceAccountState();if(current.current.serial!==frame||!latest.current.ready||latest.current.identity!==source.identity)return;
   const wm=world.revision.baseline,cm=character.baseline;
   const query:ImageVideoAdoptionHeadQueryV2=kind==='world'&&wm?{schemaVersion:'2',target:{kind:'world',id:wm.packageId,revision:wm.revision,contentHash:wm.contentHash,sceneId},slot:'background'}:{schemaVersion:'2',target:{kind:'character',id:cm!.characterAssetId,revision:cm!.revision,contentHash:cm!.contentHash},slot:'portrait'};
   const client=new ImageVideoExecutionClient(studio.session,studio.api.network,'AUTHOR',account.body.ownerScopeHash);current.current.client=client;client.subscribeCleared(()=>{if(current.current.serial===frame){setDisplay(null);setStatus(zh?'连接已结束。':'Connection ended.');}});
   const result=await client.adoptedPreview(query);if(current.current.serial!==frame||!latest.current.ready||latest.current.identity!==source.identity){client.dispose();return;}if(!result){setStatus(zh?'尚未采用画面。':'No adopted image.');return;}
   if(!result.mimeType.startsWith('image/')){client.dispose();throw Error('Expected image');}
   setDisplay({...result,identity:source.identity});setStatus('');current.current.timer=setTimeout(()=>{if(current.current.serial===frame){clear();setDisplay(null);setStatus(zh?'画面已过期，请重新加载。':'Image expired; load it again.');}},Math.max(0,Date.parse(result.expiresAt)-Date.now()));
  }catch{if(current.current.serial===frame){clear();setDisplay(null);setStatus(zh?'无法加载已采用画面。':'Unable to load adopted image.');}}
 }
 return <div className="identity-note"><button type="button" disabled={!ready} onClick={()=>void load()}>{zh?'加载已采用图片':'Load adopted image'}</button>{!ready&&<p>{zh?'请连接并打开未修改的已保存版本。':'Connect and open a clean saved revision.'}</p>}{status&&<p role="status">{status}</p>}{ready&&display?.identity===source.identity&&display.mimeType.startsWith('image/')&&<img src={display.url} alt={zh?'已采用图片':'Adopted image'} style={{display:'block',maxWidth:'100%',maxHeight:320}}/>}</div>;
}
