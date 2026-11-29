import type {ContentDefinition} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validateDirectorConfiguration} from './director-definition.ts';
import {validateContentWorldGameplay} from './content-world-gameplay.ts';
import {canonicalJson} from './fingerprint.ts';
import {validateContentAuthoredChoices} from './content-choices.ts';
import {validatePublicChoiceConsequences} from './public-choice-consequence.ts';
type Json=Record<string,any>;
export const publicWorldPolicyV5='dreamecho.private_playtest.public_projection.v5';
const fallback='sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb';
function check(v:unknown):asserts v{if(!v)throw Error('Invalid V5 public world projection');}
function closed(v:unknown,keys:readonly string[]):Json{check(v&&typeof v==='object'&&!Array.isArray(v)&&Object.getPrototypeOf(v)===Object.prototype&&Object.keys(v).length===keys.length&&keys.every(k=>Object.hasOwn(v,k)));return v as Json;}
const text=(v:unknown,min:number,max:number)=>typeof v==='string'&&[...v].length>=min&&[...v].length<=max;
const typed=(v:unknown,k:string):v is string=>typeof v==='string'&&new RegExp(`^de_${k}_[0-9a-hjkmnp-tv-z]{26}$`).test(v);
const unique=(v:unknown[])=>new Set(v).size===v.length;
const counter=(v:unknown):v is number=>Number.isSafeInteger(v)&&Number(v)>=0;
export function validV5Requirements(value:unknown):boolean{
 const r=closed(value,['minReaderProtocol','presentationSchemaVersion','requiredCueKinds','decisionSemantics','approvedFallbackSemanticIdentity']),k=r.requiredCueKinds;
 check(r.minReaderProtocol==='1'&&r.presentationSchemaVersion==='1'&&r.decisionSemantics==='core_validated_idempotent_v1'&&r.approvedFallbackSemanticIdentity===fallback&&Array.isArray(k)&&k.length>=2&&k.length<=5&&unique(k)&&k.includes('scene')&&k.includes('dialogue')&&k.every(v=>['scene','dialogue','expression','gesture','interaction'].includes(v)));return true;
}
export function validateV5PublicProjection(value:unknown):Json{
 const p=closed(value,['schemaVersion','compilerPolicy','title','synopsis','scene','scenes','characters','worldStory','compatibilityRequirements']);
 check(p.schemaVersion==='5'&&p.compilerPolicy===publicWorldPolicyV5&&text(p.title,1,256)&&text(p.synopsis,1,8192)&&new TextEncoder().encode(canonicalJson(p)).byteLength<=262144);validV5Requirements(p.compatibilityRequirements);
 check(Array.isArray(p.characters)&&p.characters.length>=2&&p.characters.length<=10);const cast:string[]=[];
 for(const raw of p.characters){const c=closed(raw,['characterId','displayName','publicDescription']);check(typed(c.characterId,'character')&&text(c.displayName,1,128)&&text(c.publicDescription,1,4096));cast.push(c.characterId);}check(unique(cast));
 check(Array.isArray(p.scenes)&&p.scenes.length>=1&&p.scenes.length<=50);const sceneIds:string[]=[];
 for(const raw of p.scenes){const s=closed(raw,['sceneId','title','description','characterIds','authoredChoices','authoredChoiceConsequences','authoredSceneTransitions']);check(typed(s.sceneId,'scene')&&text(s.title,1,256)&&text(s.description,0,6000)&&Array.isArray(s.characterIds)&&s.characterIds.length>=1&&s.characterIds.length<=32&&unique(s.characterIds)&&s.characterIds.every((id:unknown)=>cast.includes(String(id))));sceneIds.push(s.sceneId);validateContentAuthoredChoices(s.authoredChoices);validatePublicChoiceConsequences(s.authoredChoiceConsequences,s.authoredChoices,cast);}
 check(unique(sceneIds));check(p.scenes.some((s:Json)=>s.sceneId===p.scene?.sceneId&&canonicalJson(s)===canonicalJson(p.scene)));
 for(const s of p.scenes){check(Array.isArray(s.authoredSceneTransitions)&&s.authoredSceneTransitions.length<=1);for(const raw of s.authoredSceneTransitions){const t=closed(raw,['schemaVersion','decisionPointId','optionTargets']),template=s.authoredChoices[0];check(t.schemaVersion==='1'&&template&&t.decisionPointId===template.decisionPointId&&Array.isArray(t.optionTargets)&&t.optionTargets.length===template.options.length);for(const[n,rawTarget]of t.optionTargets.entries()){const target=closed(rawTarget,['optionId','targetSceneId']);check(target.optionId===template.options[n].optionId&&sceneIds.includes(target.targetSceneId));}}}
 const storyFields=['background','playerIdentity','rules','opening','statusDefinitions'];if(p.worldStory&&typeof p.worldStory==='object'&&Object.hasOwn(p.worldStory,'gameplay'))storyFields.push('gameplay');if(p.worldStory&&typeof p.worldStory==='object'&&Object.hasOwn(p.worldStory,'directorConfiguration'))storyFields.push('directorConfiguration');const w=closed(p.worldStory,storyFields);if(Object.hasOwn(w,'gameplay'))validateContentWorldGameplay(w.gameplay,p as unknown as ContentDefinition);if(Object.hasOwn(w,'directorConfiguration'))validateDirectorConfiguration(w.directorConfiguration,new Set(sceneIds));check(text(w.background,0,30000)&&text(w.playerIdentity,0,4000)&&text(w.rules,0,20000));const o=closed(w.opening,['narration','lines','suggestions']);check(text(o.narration,0,1500)&&Array.isArray(o.lines)&&o.lines.length<=64&&Array.isArray(o.suggestions)&&o.suggestions.length<=16&&o.suggestions.every((s:unknown)=>text(s,1,1000)));for(const raw of o.lines){const line=closed(raw,['characterId','action','dialogue']);check(cast.includes(line.characterId)&&text(line.action,0,600)&&text(line.dialogue,0,2000));}
 check(Array.isArray(w.statusDefinitions)&&w.statusDefinitions.length<=12);const statusIds:string[]=[];for(const raw of w.statusDefinitions){const s=closed(raw,['id','name','kind','minimum','maximum','initialValue','unit','rule']);check(typeof s.id==='string'&&/^[a-z][a-z0-9_-]{0,39}$/.test(s.id)&&text(s.name,1,40)&&['number','text'].includes(s.kind)&&Number.isSafeInteger(s.minimum)&&Math.abs(s.minimum)<=1_000_000&&Number.isSafeInteger(s.maximum)&&Math.abs(s.maximum)<=1_000_000&&s.minimum<=s.maximum&&text(s.initialValue,0,120)&&text(s.unit,0,12)&&text(s.rule,0,1000));statusIds.push(s.id);}check(unique(statusIds));return p;
}
/** Arrival and historical presentation are separate actual World metadata. */
export function validateV5PublicSceneState(value:unknown,projection:Json,revision:number):Json{
 const s=closed(value,['sceneId','title','presentationSceneId','worldRevision']);check(counter(revision)&&s.worldRevision===revision&&typed(s.sceneId,'scene')&&typed(s.presentationSceneId,'scene'));const current=projection.scenes.find((x:Json)=>x.sceneId===s.sceneId),historical=projection.scenes.find((x:Json)=>x.sceneId===s.presentationSceneId);check(current&&historical&&s.title===current.title);return s;
}
