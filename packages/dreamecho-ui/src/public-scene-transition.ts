import type {ContentDefinition,ContentChoiceSceneTransitionsV1,PrivatePlaytestPublicSceneStateV1}from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validateContentAuthoredChoices}from './content-choices.ts';
import {validatePublicChoiceConsequences,validatePublicChoiceState}from './public-choice-consequence.ts';
export const publicSceneTransitionPolicy='dreamecho.private_playtest.public_projection.v4';
type Json=Record<string,any>;
function invalid():never{throw Error('Invalid public scene transition');}
const typed=(v:unknown,k:string):v is string=>typeof v==='string'&&new RegExp('^de_'+k+'_[0-9a-hjkmnp-tv-z]{26}$(?![\\s\\S])').test(v);
function closed(v:unknown,keys:readonly string[]):Json{if(!v||typeof v!=='object'||Array.isArray(v)||Object.getPrototypeOf(v)!==Object.prototype||Object.keys(v).length!==keys.length||keys.some(k=>!Object.hasOwn(v,k)))invalid();return v as Json;}
/** Pure source checks. No mutation, implicit target, or runtime write authority. */
export function validatePublicSceneTransitions(value:unknown,choices:unknown,entryId:string,nextId:string):readonly ContentChoiceSceneTransitionsV1[]{
 if(!typed(entryId,'scene')||!typed(nextId,'scene')||entryId===nextId||!Array.isArray(value)||value.length!==1)invalid();
 const templates=validateContentAuthoredChoices(choices);if(templates.length!==1)invalid();const t=templates[0]!,d=closed(value[0],['schemaVersion','decisionPointId','optionTargets']);
 if(d.schemaVersion!=='1'||d.decisionPointId!==t.decisionPointId||!Array.isArray(d.optionTargets)||d.optionTargets.length!==t.options.length)invalid();
 for(const[at,raw]of d.optionTargets.entries()){const target=closed(raw,['optionId','targetSceneId']);if(target.optionId!==t.options[at]!.optionId||target.targetSceneId!==nextId)invalid();}
 return value as ContentChoiceSceneTransitionsV1[];
}
export function validatePublicSceneGraph(value:ContentDefinition):void{
 const d=value as ContentDefinition&Json,hasEntry=Object.hasOwn(d,'entrySceneId'),hasTransitions=d.scenes.some((s:Json)=>Object.hasOwn(s,'authoredSceneTransitions')&&(!Array.isArray(s.authoredSceneTransitions)||s.authoredSceneTransitions.length>0));
 if(!hasEntry&&!hasTransitions)return;
 if(!hasEntry||!typed(d.entrySceneId,'scene')||d.scenes.length!==2||d.characters.length!==2)invalid();
 const ids=d.characters.map((c:Json)=>c.characterId);if(new Set(ids).size!==2||ids.some((id:unknown)=>!typed(id,'character')))invalid();
 const entry=d.scenes.find((s:Json)=>s.sceneId===d.entrySceneId),next=d.scenes.find((s:Json)=>s.sceneId!==d.entrySceneId);if(!entry||!next||!typed(next.sceneId,'scene'))invalid();
 for(const s of d.scenes)if(s.characterIds.length!==2||new Set(s.characterIds).size!==2||s.characterIds.some((id:string)=>!ids.includes(id))||s.decisionPoints.length)invalid();
 if(validatePublicChoiceConsequences(entry.authoredChoiceConsequences,entry.authoredChoices,ids).length!==1||next.authoredChoices?.length||next.authoredChoiceConsequences?.length||next.authoredSceneTransitions?.length)invalid();
 validatePublicSceneTransitions(entry.authoredSceneTransitions,entry.authoredChoices,entry.sceneId,next.sceneId);
}
/** Current state is separate from the frozen entry catalog and the last turn's audience. */
export function validatePublicSceneState(value:unknown,projection:Json,worldRevision:number,choiceState:unknown):PrivatePlaytestPublicSceneStateV1{
 const p=projection,s=closed(value,['sceneId','title','presentationSceneId','worldRevision']),state=validatePublicChoiceState(choiceState,p.scene,p.characters.map((c:Json)=>c.characterId));
 const current=state.resolved?p.nextScene:p.scene;
 if(s.sceneId!==current.sceneId||s.title!==current.title||s.worldRevision!==worldRevision||!Number.isSafeInteger(worldRevision)||worldRevision<0||!typed(s.sceneId,'scene')||!typed(s.presentationSceneId,'scene')||(!state.resolved&&s.presentationSceneId!==p.scene.sceneId)||(state.resolved&&![p.scene.sceneId,p.nextScene.sceneId].includes(s.presentationSceneId)))invalid();
 return value as PrivatePlaytestPublicSceneStateV1;
}
