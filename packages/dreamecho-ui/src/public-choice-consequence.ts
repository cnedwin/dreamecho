import type {ContentChoiceConsequenceOptionV1,ContentChoiceConsequencesV1,PrivatePlaytestPublicChoiceStateV1}from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validateContentAuthoredChoices}from './content-choices.ts';
export const publicConsequencePolicy='dreamecho.private_playtest.public_projection.v3';
export type PublicChoiceConsequenceOption=Readonly<ContentChoiceConsequenceOptionV1>;
export type PublicChoiceConsequences=Readonly<ContentChoiceConsequencesV1>;
export type PublicChoiceState=Readonly<PrivatePlaytestPublicChoiceStateV1>;
type Json=Record<string,unknown>;
function invalid():never{throw Error('Invalid public choice consequence');}
function closed(value:unknown,fields:readonly string[]):Json{if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype||Object.keys(value).length!==fields.length||fields.some(f=>!Object.hasOwn(value,f)))invalid();return value as Json;}
const integer=(value:unknown,min:number,max:number):value is number=>typeof value==='number'&&Number.isSafeInteger(value)&&value>=min&&value<=max;
/** Exact immutable author binding only. Success never authorizes a World write. */
export function validatePublicChoiceConsequences(value:unknown,choices:unknown,characters:readonly unknown[]):readonly PublicChoiceConsequences[]{
 if(!Array.isArray(value)||value.length>1)invalid();if(!value.length)return value;
 const templates=validateContentAuthoredChoices(choices);if(templates.length!==1)invalid();const template=templates[0]!;
 const c=closed(value[0],['schemaVersion','decisionPointId','characterId','metric','initialValue','minimum','maximum','optionEffects']);
 if(c.schemaVersion!=='1'||c.decisionPointId!==template.decisionPointId||typeof c.characterId!=='string'||!/^de_character_[0-9a-hjkmnp-tv-z]{26}$(?![\s\S])/.test(c.characterId)||!characters.includes(c.characterId)||c.metric!=='trust'||c.initialValue!==50||c.minimum!==0||c.maximum!==100||!Array.isArray(c.optionEffects)||c.optionEffects.length!==template.options.length)invalid();
 for(const[at,raw]of c.optionEffects.entries()){const e=closed(raw,['optionId','delta']);if(e.optionId!==template.options[at]!.optionId||!integer(e.delta,-10,10))invalid();}
 return value as unknown as readonly PublicChoiceConsequences[];
}
/** Current read joins the one explicitly declared game meter, not private metrics. */
export function validatePublicChoiceState(value:unknown,scene:Readonly<Record<string,any>>,characters:readonly string[]):PublicChoiceState{
 const cs=validatePublicChoiceConsequences(scene.authoredChoiceConsequences,scene.authoredChoices,characters);if(cs.length!==1)invalid();const c=cs[0]!;
 const s=closed(value,['decisionPointId','characterId','metric','value','metricRevision','resolved']);
 if(s.decisionPointId!==c.decisionPointId||s.characterId!==c.characterId||s.metric!=='trust'||!integer(s.value,0,100)||!integer(s.metricRevision,0,1)||typeof s.resolved!=='boolean')invalid();
 if(!s.resolved&&(s.value!==50||s.metricRevision!==0)||s.resolved&&(s.metricRevision!==(s.value===50?0:1)||!c.optionEffects.some(e=>50+e.delta===s.value)))invalid();
 return value as PublicChoiceState;
}
