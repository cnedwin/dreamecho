import type {PrivatePlaytestEntryAvailable}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {publicSceneTransitionPolicy,validatePublicSceneState}from '../../../packages/dreamecho-ui/src/public-scene-transition.ts';
import {publicWorldPolicyV5,validateV5PublicSceneState} from '../../../packages/dreamecho-ui/src/public-playtest-v5.ts';
import type {PrivatePlaytestUiLocale}from './private-playtest-i18n.ts';
/** Displays committed current state, independently of a historical plan replay. */
export function PublicSceneStatePanel({entry,locale,now=Date.now()}:{entry:PrivatePlaytestEntryAvailable|null;locale:PrivatePlaytestUiLocale;now?:number}){
 if(!entry||![publicSceneTransitionPolicy,publicWorldPolicyV5].includes(entry.projection.compilerPolicy)||now<Date.parse(entry.lease.issuedAt)||now>=Date.parse(entry.lease.expiresAt))return null;
 let state;try{state=entry.projection.compilerPolicy===publicWorldPolicyV5?validateV5PublicSceneState(entry.publicSceneState,entry.projection,entry.worldRevision):validatePublicSceneState(entry.publicSceneState,entry.projection,entry.worldRevision,entry.publicChoiceState);}catch{return null;}
 return<p className="public-scene-state"><span>{locale==='zh-CN'?'当前场景':'Current scene'}</span> · <strong>{state.title}</strong></p>;
}
