import {useEffect,useLayoutEffect,useMemo,useRef,useSyncExternalStore} from 'react';
import {InitialOpeningHttp} from '../../../packages/dreamecho-ui/src/opening.ts';
import {webCapabilities} from '../../../packages/dreamecho-ui/src/preview.ts';
import {staticCharacterStage} from '../../../packages/dreamecho-presentation/src/stage.ts';
import {InitialOpeningController} from './opener.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';
import './opener.css';

export function InitialOpeningPanel({runtime,state,locale='en-US'}:{runtime:PlayerRuntime;state:PlayerState;locale?:'en-US'|'zh-CN'}){
  const zh=locale==='zh-CN';
  const controller=useMemo(()=>new InitialOpeningController(runtime.session,new InitialOpeningHttp(runtime.session,runtime.network)),[runtime,state.sessionGeneration]);
  const mount=useRef<{controller:InitialOpeningController}|null>(null);
  useEffect(()=>{const owner={controller};mount.current=owner;return()=>queueMicrotask(()=>{if(mount.current===owner||mount.current?.controller!==controller)controller.dispose();});},[controller]);
  const receipt=state.privatePlaytest?.receipt,entry=state.privatePlaytest?.entry;
  const target=state.mode==='connected'&&state.world&&receipt&&entry&&entry.projection.schemaVersion==='5'?{instanceId:state.world.instanceId,branchId:runtime.activeBranchId!,receipt,entry}:null;
  useLayoutEffect(()=>{const locale=target?.receipt.entryBinding.origin.version.contentRevision.locale;controller.bind(target,locale?{...webCapabilities(),locale}:undefined);},[controller,target?.instanceId,target?.branchId,target?.receipt.operationId,target?.entry.lease.issuedAt,target?.entry.lease.expiresAt,target?.entry.sourceManifest.manifestHash]);
  const opening=useSyncExternalStore(controller.subscribe,()=>controller.state);
  if(!receipt||receipt.entryBinding.origin.version.compilerPolicy!=='dreamecho.private_playtest.public_projection.v5'||state.mode!=='connected')return null;
  const plan=opening.plan,playback=opening.playback,projection=opening.entry?.projection;
  const cast=plan&&projection?plan.audience.participantCharacterIds.map(id=>projection.characters.find(c=>c.characterId===id)).filter(c=>c!==undefined):[];
  const text=playback?.text,speaker=text?.type==='dialogue'?text.speakerCharacterId:text?.type==='action'?text.characterId:null,speakerName=cast.find(c=>c.characterId===speaker)?.displayName;
  const visible=opening.phase==='ready'&&plan&&playback&&projection;
  return <section className="opening-player" aria-label={zh?'故事开场':'Story opening'}>
    <div className="opening-heading"><div><strong>{zh?'故事开场':'Story opening'}</strong><small>{zh?'回看初始场景，当前故事进度保持不变。':'Return to the first scene while your current story progress stays saved.'}</small></div><span>{visible?(zh?'初始场景':'INITIAL SCENE'):(zh?'等待阅读权限':'ACCESS REQUIRED')}</span></div>
    {visible?<>
      <h3>{projection.scene.title}</h3>
      <div className="opening-cast" aria-label={zh?'开场演员':'Opening cast'}>{cast.map(actor=>{const direction=staticCharacterStage(playback.expressions[actor.characterId],playback.gestures[actor.characterId]);return <div className={`opening-actor${speaker===actor.characterId?' opening-actor-speaking':''}`} key={actor.characterId}><span className="opening-avatar" aria-hidden="true">{[...actor.displayName][0]??'◇'}</span><strong>{actor.displayName}</strong><small>{direction.expressionBucket==='neutral'?(zh?'平静':'Neutral'):direction.expressionLabel}{direction.gestureLabel?' · '+direction.gestureLabel:''}</small></div>;})}</div>
      <div className={`opening-copy opening-copy-${text?.type??'scene'}`} aria-live="polite"><strong>{text?.type==='narration'?(zh?'旁白':'NARRATION'):speakerName??(zh?'开场':'OPENING')}</strong><p>{text?.approvedText??(zh?'此世界没有保存开场台词。':'No opening narration or dialogue was saved for this world.')}</p></div>
      <div className="opening-controls"><button disabled={playback.ended||opening.reading} onClick={()=>controller.advance()}>{zh?'下一句':'Next'}</button><button disabled={playback.ended||opening.reading} onClick={()=>controller.skip()}>{zh?'跳至结尾':'Skip to end'}</button><button disabled={opening.reading} onClick={()=>void controller.replay()}>{zh?'重播开场':'Replay opening'}</button></div>
    </>:<div className="opening-access" role="status"><p>{opening.phase==='loading'||opening.reading?(zh?'正在读取已保存的开场…':'Loading the saved opening…'):zh?'刷新故事访问权限后，可继续阅读开场。':'Refresh story access to continue reading the opening.'}</p><button disabled={!target||opening.reading} onClick={()=>void controller.refresh()}>{zh?'继续阅读开场':'Continue opening'}</button></div>}
  </section>;
}
