import {canonicalJson} from './fingerprint.ts';
import {validateV5PublicProjection,publicWorldPolicyV5} from './public-playtest-v5.ts';
import {validateContentAuthoredChoices} from './content-choices.ts';
import {publicConsequencePolicy,validatePublicChoiceConsequences} from './public-choice-consequence.ts';
import {publicSceneTransitionPolicy,validatePublicSceneTransitions} from './public-scene-transition.ts';
type Json=Record<string,any>;
function check(v:unknown):asserts v{if(!v)throw Error('Unsupported catalog preview projection');}
function closed(v:unknown,keys:string[]):Json{check(v&&typeof v==='object'&&!Array.isArray(v)&&Object.getPrototypeOf(v)===Object.prototype);const o=v as Json;check(Object.keys(o).length===keys.length&&keys.every(k=>Object.hasOwn(o,k)));return o;}
const text=(v:unknown,max:number)=>typeof v==='string'&&[...v].length>0&&[...v].length<=max;
const id=(v:unknown,k:string)=>typeof v==='string'&&new RegExp('^de_'+k+'_[0-9a-hjkmnp-tv-z]{26}$').test(v);
/** Pure display reader. It imports no private grant, account or draft controller. */
export function validatePublicationUGCPreview(value:unknown):void{
 const o=value as Json;
 if(o?.kind==='character'){const c=closed(o,['kind','displayName','publicDescription','tags']);check(text(c.displayName,128)&&text(c.publicDescription,4096)&&Array.isArray(c.tags)&&c.tags.length<=64&&c.tags.every((x:unknown)=>text(x,64)));return;}
 const wrapper=closed(o,['kind','projection']);check(wrapper.kind==='world');const raw=wrapper.projection;
 if(raw?.compilerPolicy===publicWorldPolicyV5){validateV5PublicProjection(raw);return;}
 const base='dreamecho.private_playtest.public_projection.v1',v2='dreamecho.private_playtest.public_projection.v2',v4=raw?.compilerPolicy===publicSceneTransitionPolicy,consequence=v4||raw?.compilerPolicy===publicConsequencePolicy;
 const p=closed(raw,['schemaVersion','compilerPolicy','title','synopsis','scene','characters','compatibilityRequirements',...(v4?['nextScene']:[])]);
 check([base,v2,publicConsequencePolicy,publicSceneTransitionPolicy].includes(p.compilerPolicy)&&p.schemaVersion===(v4?'4':consequence?'3':p.compilerPolicy===v2?'2':'1')&&text(p.title,256)&&text(p.synopsis,8192)&&new TextEncoder().encode(canonicalJson(p)).byteLength<=65536);
 const requirements={minReaderProtocol:'1',presentationSchemaVersion:'1',requiredCueKinds:['scene','dialogue','expression','gesture',...(p.compilerPolicy===base?[]:['interaction'])],decisionSemantics:'core_validated_idempotent_v1',approvedFallbackSemanticIdentity:'sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb'};
 check(canonicalJson(requirements)===canonicalJson(p.compatibilityRequirements));
 const scene=closed(p.scene,['sceneId','title',...(p.compilerPolicy!==base?['authoredChoices']:[]),...(consequence?['authoredChoiceConsequences']:[]),...(v4?['authoredSceneTransitions']:[])]);check(id(scene.sceneId,'scene')&&text(scene.title,256)&&Array.isArray(p.characters)&&p.characters.length===2);
 let last='';for(const item of p.characters){const c=closed(item,['characterId','displayName','publicDescription']);check(id(c.characterId,'character')&&c.characterId>last&&text(c.displayName,128)&&text(c.publicDescription,4096));last=c.characterId;}
 if(p.compilerPolicy!==base)check(validateContentAuthoredChoices(scene.authoredChoices).length===1);
 if(consequence)check(validatePublicChoiceConsequences(scene.authoredChoiceConsequences,scene.authoredChoices,p.characters.map((c:Json)=>c.characterId)).length===1);
 if(v4){const next=closed(p.nextScene,['kind','sceneId','title']);check(next.kind==='conditional_preview'&&id(next.sceneId,'scene')&&text(next.title,256));validatePublicSceneTransitions(scene.authoredSceneTransitions,scene.authoredChoices,scene.sceneId,next.sceneId);}
}
