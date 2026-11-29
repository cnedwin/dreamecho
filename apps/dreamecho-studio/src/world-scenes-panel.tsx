import {SavedVisualPreview} from './saved-visual-preview.tsx';
import type {StudioSession} from './session.ts';
import{WorldStoryChoicesPanel}from './world-story-choices-panel.tsx';
import{storySceneRemovalBlocked,storyCastRemovalBlocked}from './world-story-editing.ts';
import {useEffect,useId,useRef,useState} from 'react';
import type {ContentDefinition} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {useStudioI18n} from './i18n.tsx';
import {worldScenesCatalog} from './world-scenes-i18n.ts';
import {addWorldScene,moveWorldScene,removeWorldScene} from './world-authoring.ts';
import './world-scenes.css';
import {WorldChoicesPanel}from './world-choices-panel.tsx';

type Props={studio?:StudioSession;connected?:boolean;definition:ContentDefinition;disabled:boolean;onChange:(next:ContentDefinition)=>void};
type RemovalContext=Readonly<{definition:ContentDefinition;disabled:boolean}>;
type RemovalRequest=Readonly<{context:RemovalContext;sceneId:string}>;

/** A confirmation belongs to one render context; even an A->B->A return needs a new review. */
export function resolveWorldSceneRemoval(request:RemovalRequest|null,current:RemovalContext):ContentDefinition|null {
 if(!request||request.context!==current||current.disabled)return null;
 try{return removeWorldScene(current.definition,request.sceneId);}catch{return null;}
}

export function WorldScenesPanel({definition,disabled,onChange,studio,connected}:Props){
 const {t,locale,formatNumber}=useStudioI18n(worldScenesCatalog),id=useId();
 const context=useRef<RemovalContext>({definition,disabled});
 if(context.current.definition!==definition||context.current.disabled!==disabled)context.current={definition,disabled};
 const current=context.current,latest=useRef(onChange);latest.current=onChange;
 const mounted=useRef(true),pending=useRef<RemovalRequest|null>(null);
 const [removal,setRemoval]=useState<RemovalRequest|null>(null);
 useEffect(()=>{pending.current=null;setRemoval(null);},[current]);
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;pending.current=null;};},[]);
 const publish=(next:ContentDefinition)=>{if(mounted.current&&context.current===current&&!current.disabled&&next!==definition)latest.current(next);};
 const displayed=removal?.context===current&&!disabled?removal:null;
 let validOrder=definition.scenes.length>0;
 try{if(validOrder)moveWorldScene(definition,definition.scenes[0]!.sceneId,'up');}catch{validOrder=false;}
 return <section className="world-scenes"><div className="card-title"><span className="section-number">03</span><div><h2>{t('title')}</h2><p>{t('introduction')}</p></div></div>
  <fieldset disabled={disabled} className="world-scenes-fields"><button type="button" disabled={disabled||(!!definition.entrySceneId&&!definition.worldAuthoring)||definition.scenes.length>=128} onClick={()=>publish(addWorldScene(definition,locale))}>{t('add')}</button>
   {definition.scenes.map((scene,index)=><section key={scene.sceneId} className="world-scene-entry" aria-labelledby={`${id}-${scene.sceneId}-title`}>
    <label id={`${id}-${scene.sceneId}-title`} htmlFor={`${id}-${scene.sceneId}-input`}>{t('sceneTitle',{number:index+1})}</label>
    <input id={`${id}-${scene.sceneId}-input`} value={scene.title} maxLength={256} onChange={event=>publish({...definition,scenes:definition.scenes.map((value,at)=>at===index?{...value,title:event.target.value}:value)})}/>
    <p className="world-scene-caption">{t('present')}</p><div className="world-scene-cast">{definition.characters.map(character=><label key={character.characterId}><input type="checkbox" disabled={disabled||(!!definition.entrySceneId&&!definition.worldAuthoring)||(!!definition.worldAuthoring&&scene.characterIds.includes(character.characterId)&&storyCastRemovalBlocked(definition,scene.sceneId,character.characterId))} checked={scene.characterIds.includes(character.characterId)} onChange={event=>publish({...definition,scenes:definition.scenes.map((value,at)=>at===index?{...value,characterIds:event.target.checked?(value.characterIds.includes(character.characterId)?value.characterIds:[...value.characterIds,character.characterId]):value.characterIds.filter(id=>id!==character.characterId)}:value)})}/><span>{character.displayName}</span></label>)}</div>
    {studio&&<SavedVisualPreview studio={studio} connected={connected===true} active={!disabled} kind="world" sceneId={scene.sceneId}/>}
    <div className="world-scene-facts"><span>{t('sceneId')}</span><code>{scene.sceneId}</code><span>{t('decisionPoints')}: {formatNumber(scene.decisionPoints.length+(scene.authoredChoices?.length??0))}</span></div>
    <div className="world-scenes-actions"><button type="button" disabled={disabled||!validOrder||index===0} aria-label={t('moveUpLabel',{number:index+1,title:scene.title})} onClick={()=>publish(moveWorldScene(definition,scene.sceneId,'up'))}>{t('moveUp')}</button><button type="button" disabled={disabled||!validOrder||index===definition.scenes.length-1} aria-label={t('moveDownLabel',{number:index+1,title:scene.title})} onClick={()=>publish(moveWorldScene(definition,scene.sceneId,'down'))}>{t('moveDown')}</button><button type="button" className="world-scene-remove" disabled={disabled||(!!definition.entrySceneId&&!definition.worldAuthoring)||storySceneRemovalBlocked(definition,scene.sceneId)||!validOrder||definition.scenes.length<=1} aria-label={t('removeLabel',{number:index+1,title:scene.title})} onClick={()=>{if(!mounted.current||context.current!==current||disabled||definition.scenes.length<=1)return;const request={context:current,sceneId:scene.sceneId};pending.current=request;setRemoval(request);}}>{t('remove')}</button></div>
    {definition.scenes.length<=1&&<p className="world-scene-caption">{t('lastScene')}</p>}
    {displayed?.sceneId===scene.sceneId&&<section className="world-scene-confirm" role="group" aria-labelledby={`${id}-remove-title`}><h3 id={`${id}-remove-title`}>{t('removeTitle')}</h3><p>{t('removeDescription',{title:scene.title})}</p><div className="world-scenes-actions"><button type="button" className="world-scene-remove" onClick={()=>{if(pending.current!==displayed)return;const next=resolveWorldSceneRemoval(displayed,context.current);pending.current=null;setRemoval(null);if(next)publish(next);}}>{t('confirmRemove')}</button><button type="button" onClick={()=>{pending.current=null;setRemoval(null);}}>{t('cancel')}</button></div></section>}
   </section>)}
  </fieldset>{definition.worldAuthoring?<WorldStoryChoicesPanel definition={definition} disabled={disabled} onChange={onChange}/>:<WorldChoicesPanel definition={definition} disabled={disabled} onChange={onChange}/>}
 </section>;
}
