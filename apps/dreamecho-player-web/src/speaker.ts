import { actorIds } from '../../../packages/dreamecho-ui/src/preview.ts';
import {approvedPresentationAudience,approvedPresentationProjection,type ApprovedExperimentEntryData} from '../../../packages/dreamecho-ui/src/approved-experiment-v2.ts';
import type { OutputAudience,PrivatePlaytestEntryAvailable } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {samePrivateAudience} from '../../../packages/dreamecho-ui/src/private-playtest.ts';
export type VerifiedStoryDisplayContext=Readonly<{kind:'approved_experiment';entry:ApprovedExperimentEntryData;expiresAt:number;now?:()=>number}|{kind:'private_unavailable'}|{kind:'private_playtest';entry:PrivatePlaytestEntryAvailable;expiresAt:number;now?:()=>number}>;

export type SpeakerPresentation=Readonly<{name:string;label:string;initial:string;subtitle:string;art:'mira'|'elias'|null}>;

/** Display metadata comes only from the admitted public roster and exact local
 * fixture identities. This helper never changes dialogue, IDs or decisions. */
export function presentSpeaker(speakerId:string|undefined,audience:OutputAudience|undefined,context?:VerifiedStoryDisplayContext):SpeakerPresentation|null {
  if(!speakerId)return null;
  if(context){
    if((context.kind==='private_playtest'||context.kind==='approved_experiment')&&(context.now??Date.now)()<Math.min(context.expiresAt,Date.parse(context.entry.lease.expiresAt))&&audience&&samePrivateAudience(audience,context.kind==='approved_experiment'?approvedPresentationAudience(context.entry):context.entry.outputAudience)){
      const actor=(context.kind==='approved_experiment'?approvedPresentationProjection(context.entry):context.entry.projection).characters.find(c=>c.characterId===speakerId);
      if(actor)return {name:actor.displayName,label:actor.displayName,initial:[...actor.displayName][0]??'◇',subtitle:'STORY CHARACTER',art:null};
    }
    return {name:'Character',label:'CHARACTER',initial:'◇',subtitle:'STORY CHARACTER',art:null};
  }
  const position=audience?.kind==='public_scene'?audience.participantCharacterIds.indexOf(speakerId)??-1:-1;
  if(position>=0){
    if(speakerId===actorIds.mira)return {name:'Mira',label:'MIRA',initial:'M',subtitle:'THE ARCHIVIST',art:'mira'};
    if(speakerId===actorIds.elias)return {name:'Elias',label:'ELIAS',initial:'E',subtitle:'THE LIGHTKEEPER',art:'elias'};
    const name=`Character ${position+1}`;
    return {name,label:name,initial:'◇',subtitle:'STORY CHARACTER',art:null};
  }
  return {name:'Character',label:'CHARACTER',initial:'◇',subtitle:'STORY CHARACTER',art:null};
}
