import type {ContentDefinition}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {newId}from '../../../packages/dreamecho-ui/src/api.ts';
import {validateDraftDefinition}from '../../../packages/dreamecho-ui/src/content-drafts.ts';
/** Explicitly add one public destination; no existing scene order or source is rewritten. */
export function enableWorldSceneTransition(d:ContentDefinition,sceneId:string,locale:'en-US'|'zh-CN'='zh-CN'):ContentDefinition{
 validateDraftDefinition(d);const s=d.scenes.find(s=>s.sceneId===sceneId);
 if(Object.hasOwn(d,'entrySceneId')||d.scenes.length!==1||d.characters.length!==2||!s||s.characterIds.length!==2||s.authoredChoices?.length!==1||s.authoredChoiceConsequences?.length!==1)throw Error('One public choice and its declared consequence are required first.');
 const next={sceneId:newId('scene'),title:locale==='zh-CN'?'下一处公开场景':'Next public scene',characterIds:[...s.characterIds],decisionPoints:[]};
 const result={...d,entrySceneId:s.sceneId,scenes:[{...s,authoredSceneTransitions:[{schemaVersion:'1' as const,decisionPointId:s.authoredChoices[0]!.decisionPointId,optionTargets:s.authoredChoices[0]!.options.map(o=>({optionId:o.optionId,targetSceneId:next.sceneId}))}]},next]};
 validateDraftDefinition(result);return result;
}
/** Explicit feature removal retains both authored scenes for further editing. */
export function removeWorldSceneTransition(d:ContentDefinition):ContentDefinition{
 const{entrySceneId:_old,...base}=d;if(!Object.hasOwn(d,'entrySceneId')&&!d.scenes.some(s=>Object.hasOwn(s,'authoredSceneTransitions')))return d;
 return {...base,scenes:d.scenes.map(s=>{const{authoredSceneTransitions:_old,...rest}=s;return rest;})};
}
