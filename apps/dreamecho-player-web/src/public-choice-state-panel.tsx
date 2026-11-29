import type {PrivatePlaytestEntryAvailable}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {publicConsequencePolicy,validatePublicChoiceState}from '../../../packages/dreamecho-ui/src/public-choice-consequence.ts';
import {publicSceneTransitionPolicy}from '../../../packages/dreamecho-ui/src/public-scene-transition.ts';
import type {PrivatePlaytestUiLocale}from './private-playtest-i18n.ts';
/** The caller supplies the strict SDK's current entry, under its original lease. */
export function PublicChoiceStatePanel({entry,locale,now=Date.now()}:{entry:PrivatePlaytestEntryAvailable|null;locale:PrivatePlaytestUiLocale;now?:number}){
 if(!entry||now<Date.parse(entry.lease.issuedAt)||now>=Date.parse(entry.lease.expiresAt)||![publicConsequencePolicy,publicSceneTransitionPolicy].includes(entry.projection.compilerPolicy))return null;
 const raw=entry as PrivatePlaytestEntryAvailable&{publicChoiceState?:unknown};let state;try{state=validatePublicChoiceState(raw.publicChoiceState,entry.projection.scene,entry.projection.characters.map(c=>c.characterId));}catch{return null;}
 const zh=locale==='zh-CN',actor=entry.projection.characters.find(c=>c.characterId===state.characterId),delta=state.value-50;
 return<section className="public-choice-state" aria-label={zh?'公开选择后果':'Public choice consequence'}><strong>{actor?.displayName} · {zh?'故事信任':'Story trust'}</strong><meter min={0} max={100} value={state.value} aria-label={zh?'故事信任':'Story trust'}/><span>{state.resolved?`50 → ${state.value} (${delta>0?'+':''}${delta})`:`${state.value} /100`}</span><small>{state.resolved?(zh?'所选公开规则已生效一次':'Selected public rule applied once'):(zh?'由选择决定的公开游戏数值':'A public game meter governed by your choice')}</small></section>;
}
