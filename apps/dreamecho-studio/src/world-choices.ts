import type {ContentChoiceTemplateV1,ContentDefinition} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {contentChoiceLabelIssue}from '../../../packages/dreamecho-ui/src/content-choices.ts';
import {validateDraftDefinition}from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import type {PublicChoiceConsequences}from '../../../packages/dreamecho-ui/src/public-choice-consequence.ts';

export type WorldAuthoredChoiceIssue=Readonly<{path:string;code:'invalid_shape'|'invalid_identity'|'duplicate_identity'|'private_choice_scope'|'label_required'|'label_length'|'label_unicode'}>;
const typed=(value:unknown,kind:string):value is string=>typeof value==='string'&&new RegExp('^de_'+kind+'_[0-9a-hjkmnp-tv-z]{26}$(?![\\s\\S])').test(value);
const closed=(value:unknown,fields:readonly string[]):value is Record<string,unknown>=>!!value&&typeof value==='object'&&!Array.isArray(value)&&Object.getPrototypeOf(value)===Object.prototype&&Object.keys(value).length===fields.length&&fields.every(f=>Object.hasOwn(value,f));
function supportedScene(definition:ContentDefinition):boolean {
 if(definition.entrySceneId){try{validateDraftDefinition(definition);return true;}catch{return false;}}
 if(definition.scenes.length!==1||definition.characters.length!==2)return false;
 const ids=definition.characters.map(c=>c.characterId),cast=definition.scenes[0]!.characterIds;
 return ids.every(id=>typed(id,'character'))&&new Set(ids).size===2&&cast.length===2&&new Set(cast).size===2&&cast.every(id=>ids.includes(id))&&definition.scenes[0]!.decisionPoints.length===0;
}
/** Local validity only. These IDs and labels never authorize a runtime choice. */
export function worldAuthoredChoiceIssues(definition:ContentDefinition):WorldAuthoredChoiceIssue[]{
 const issues:WorldAuthoredChoiceIssue[]=[],decisions=new Set<string>(),options=new Set<string>(),sceneIds=new Set<string>();let count=0;
 const add=(path:string,code:WorldAuthoredChoiceIssue['code'])=>issues.push({path,code});
 for(const [si,scene]of definition.scenes.entries()){
  const path=`scenes.${si}`;
  if(!typed(scene.sceneId,'scene'))add(path+'.sceneId','invalid_identity');else if(sceneIds.has(scene.sceneId))add(path+'.sceneId','duplicate_identity');sceneIds.add(scene.sceneId);
  if(!Object.hasOwn(scene,'authoredChoices'))continue;
  const values=scene.authoredChoices;
  if(!Array.isArray(values)||values.length>1){add(path+'.authoredChoices','invalid_shape');continue;}
  for(const [ci,value]of values.entries()){
   count++;const at=`${path}.authoredChoices.${ci}`;
   if(!closed(value,['schemaVersion','decisionPointId','options'])||value.schemaVersion!=='1'||!Array.isArray(value.options)||value.options.length<2||value.options.length>4){add(at,'invalid_shape');continue;}
   if(!typed(value.decisionPointId,'decisionpoint'))add(at+'.decisionPointId','invalid_identity');else if(decisions.has(value.decisionPointId))add(at+'.decisionPointId','duplicate_identity');else decisions.add(value.decisionPointId);
   for(const [oi,option]of value.options.entries()){
    const op=`${at}.options.${oi}`;
    if(!closed(option,['optionId','label'])||typeof option.label!=='string'){add(op,'invalid_shape');continue;}
    if(!typed(option.optionId,'option'))add(op+'.optionId','invalid_identity');else if(options.has(option.optionId))add(op+'.optionId','duplicate_identity');else options.add(option.optionId);
    const issue=contentChoiceLabelIssue(option.label);if(issue)add(op+'.label',issue);
   }
  }
 }
 if(count&&(count!==1||!supportedScene(definition)))add('scenes','private_choice_scope');
 return issues;
}
function location(definition:ContentDefinition,sceneId:string):number {
 const structural=worldAuthoredChoiceIssues(definition).filter(i=>!['label_required','label_length','label_unicode','private_choice_scope'].includes(i.code));
 if(structural.length||!typed(sceneId,'scene'))throw new Error('Invalid local choice identity.');
 const index=definition.scenes.findIndex(s=>s.sceneId===sceneId);if(index<0)throw new Error('Choose an existing scene.');return index;
}
function current(definition:ContentDefinition,sceneId:string):{index:number;choice:ContentChoiceTemplateV1}{
 const index=location(definition,sceneId),choice=definition.scenes[index]!.authoredChoices?.[0];
 if(!choice)throw new Error('Choose an existing authored choice.');return{index,choice};
}
function replace(definition:ContentDefinition,index:number,choice:ContentChoiceTemplateV1):ContentDefinition {
 return{...definition,scenes:definition.scenes.map((s,at)=>{if(at!==index)return s;return{...s,authoredChoices:[choice],...(s.authoredChoiceConsequences?.length?{authoredChoiceConsequences:s.authoredChoiceConsequences.map(c=>({...c,optionEffects:choice.options.map(o=>({optionId:o.optionId,delta:c.optionEffects.find(e=>e.optionId===o.optionId)?.delta??0}))}))}:{}),...(s.authoredSceneTransitions?.length?{authoredSceneTransitions:s.authoredSceneTransitions.map(t=>({...t,optionTargets:choice.options.map(o=>({optionId:o.optionId,targetSceneId:t.optionTargets[0]!.targetSceneId}))}))}:{})};})};
}
export function canAddWorldAuthoredChoice(definition:ContentDefinition,sceneId:string):boolean {
 try{location(definition,sceneId);return supportedScene(definition)&&!definition.scenes.some(s=>(s.authoredChoices?.length??0)>0);}catch{return false;}
}
export function addWorldAuthoredChoice(definition:ContentDefinition,sceneId:string,locale:'en-US'|'zh-CN'='zh-CN'):ContentDefinition {
 const index=location(definition,sceneId);
 if(!canAddWorldAuthoredChoice(definition,sceneId))throw new Error('One scene with two characters and one choice is supported.');
 const next=replace(definition,index,{schemaVersion:'1',decisionPointId:newId('decisionpoint'),options:[1,2].map(n=>({optionId:newId('option'),label:locale==='en-US'?`Option ${n}`:`选项 ${n}`}))});
 return definition.compatibilityRequirements.requiredCueKinds.includes('interaction')?next:{...next,compatibilityRequirements:{...definition.compatibilityRequirements,requiredCueKinds:[...definition.compatibilityRequirements.requiredCueKinds,'interaction']}};
}
/** Preserve incomplete text in the local definition; saving is gated by validity. */
export function setWorldAuthoredChoiceLabel(definition:ContentDefinition,sceneId:string,optionId:string,label:string):ContentDefinition {
 const {index,choice}=current(definition,sceneId);if(typeof label!=='string'||!typed(optionId,'option')||!choice.options.some(o=>o.optionId===optionId))throw new Error('Choose an existing option.');
 if(choice.options.find(o=>o.optionId===optionId)!.label===label)return definition;
 return replace(definition,index,{...choice,options:choice.options.map(o=>o.optionId===optionId?{...o,label}:o)});
}
export function addWorldAuthoredChoiceOption(definition:ContentDefinition,sceneId:string,locale:'en-US'|'zh-CN'='zh-CN'):ContentDefinition {
 const {index,choice}=current(definition,sceneId);if(choice.options.length>=4)throw new Error('Keep two to four options.');
 const number=choice.options.length+1;
 return replace(definition,index,{...choice,options:[...choice.options,{optionId:newId('option'),label:locale==='en-US'?`Option ${number}`:`选项 ${number}`}]});
}
export function removeWorldAuthoredChoiceOption(definition:ContentDefinition,sceneId:string,optionId:string):ContentDefinition {
 const {index,choice}=current(definition,sceneId);if(choice.options.length<=2||!typed(optionId,'option')||!choice.options.some(o=>o.optionId===optionId))throw new Error('Keep two to four existing options.');
 return replace(definition,index,{...choice,options:choice.options.filter(o=>o.optionId!==optionId)});
}
/** Used only by explicit feature/scene removal, never by reading or importing. */
export function clearUnusedWorldChoiceInteractionRequirement(definition:ContentDefinition):ContentDefinition {
 if(definition.scenes.some(scene=>(scene.authoredChoices?.length??0)>0||scene.decisionPoints.length>0)||!definition.compatibilityRequirements.requiredCueKinds.includes('interaction'))return definition;
 // Unsupported/unknown content may require interaction for a different feature.
 try{validateDraftDefinition(definition);}catch{return definition;}
 return {...definition,compatibilityRequirements:{...definition.compatibilityRequirements,requiredCueKinds:definition.compatibilityRequirements.requiredCueKinds.filter(kind=>kind!=='interaction')}};
}
/** Explicit local removal; unrelated absent/empty fields remain byte-significant. */
export function removeWorldAuthoredChoice(definition:ContentDefinition,sceneId:string):ContentDefinition {
 const index=location(definition,sceneId);if(definition.entrySceneId)throw Error('Remove the transition rule first.');if(!definition.scenes[index]!.authoredChoices?.length)return definition;
 const scenes:ContentDefinition['scenes']=definition.scenes.map((scene,at)=>{if(at!==index)return scene;const{authoredChoices:_old,authoredChoiceConsequences:_effects,...rest}=scene as typeof scene&{authoredChoiceConsequences?:readonly PublicChoiceConsequences[]};return rest;});
 return clearUnusedWorldChoiceInteractionRequirement({...definition,scenes});
}
