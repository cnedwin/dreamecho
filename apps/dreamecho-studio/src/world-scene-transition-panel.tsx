import {useEffect,useRef}from 'react';
import type {ContentDefinition}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {useStudioI18n}from './i18n.tsx';
import {worldSceneTransitionCatalog}from './world-scene-transition-i18n.ts';
import {enableWorldSceneTransition,removeWorldSceneTransition}from './world-scene-transition.ts';
export function WorldSceneTransitionPanel({definition,disabled,onChange}:{definition:ContentDefinition;disabled:boolean;onChange:(next:ContentDefinition)=>void}){
 const{locale,t}=useStudioI18n(worldSceneTransitionCatalog),current=useRef({definition,disabled,onChange}),mounted=useRef(true);current.current={definition,disabled,onChange};const frame=current.current;
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;};},[]);
 const publish=(next:ContentDefinition)=>{if(mounted.current&&current.current===frame&&!disabled&&next!==definition)onChange(next);};
 const entry=definition.scenes.find(s=>s.sceneId===definition.entrySceneId),next=entry?definition.scenes.find(s=>s.sceneId!==entry.sceneId):undefined;
 const eligible=!definition.entrySceneId&&definition.scenes.length===1&&definition.characters.length===2&&definition.scenes[0]?.authoredChoices?.length===1&&definition.scenes[0]?.authoredChoiceConsequences?.length===1;
 return<section className="world-choices"><h4>{t('title')}</h4><p>{t('description')}</p>{entry&&next?<><p>{t('entry')}: <strong>{entry.title}</strong></p><ul>{entry.authoredChoices?.[0]?.options.map(o=><li key={o.optionId}>{o.label} → {next.title}</li>)}</ul><p>{t('removeHint')}</p><button type="button" disabled={disabled} onClick={()=>publish(removeWorldSceneTransition(definition))}>{t('remove')}</button></>:<button type="button" disabled={disabled||!eligible} onClick={()=>{const s=definition.scenes[0];if(s)publish(enableWorldSceneTransition(definition,s.sceneId,locale));}}>{t('enable')}</button>}</section>;
}
