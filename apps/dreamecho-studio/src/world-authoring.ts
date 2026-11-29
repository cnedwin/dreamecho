import {storyCharacterRemovalBlocked,storySceneRemovalBlocked}from './world-story-editing.ts';
import {newSnapshotDefinition} from './authoring.ts';
import type {CharacterAssetAvailable,CharacterAssetSnapshot,ContentDefinition} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {clearUnusedWorldChoiceInteractionRequirement}from './world-choices.ts';

/** Pure editor transforms. Core separately authorizes every immutable source. */
export function adoptLibraryCharacter(definition:ContentDefinition,asset:CharacterAssetSnapshot,characterId=newId('character')):ContentDefinition{
 if(asset.availability!=='available'||asset.metadata.status!=='active')throw new Error('Choose an available active role version.');
 if(definition.characters.length>=64||definition.characters.some(c=>c.characterId===characterId))throw new Error('Choose a new world character slot.');
 const reference={characterId,characterAssetId:asset.metadata.characterAssetId,revision:asset.metadata.revision,contentHash:asset.metadata.contentHash};
 return {...definition,characters:[...definition.characters,{characterId,displayName:asset.definition.displayName,publicDescription:asset.definition.publicDescription,initialKnowledgeSources:[]}],characterReferences:[...(definition.characterReferences??[]),reference]};
}
export function removeWorldCharacter(definition:ContentDefinition,characterId:string):ContentDefinition{
 if(storyCharacterRemovalBlocked(definition,characterId))throw Error('Remove dependent opening lines, media and registered rules first.');
 const references=definition.characterReferences?.filter(r=>r.characterId!==characterId);
 const {characterReferences:_old,...body}=definition;
 return {...body,characters:definition.characters.filter(c=>c.characterId!==characterId),scenes:definition.scenes.map(scene=>({...scene,characterIds:scene.characterIds.filter(id=>id!==characterId)})),...(references?.length?{characterReferences:references}:{}),...(definition.worldAuthoring?.source?{worldAuthoring:{...definition.worldAuthoring,source:{...definition.worldAuthoring.source,castBindings:definition.worldAuthoring.source.castBindings.filter(b=>b.characterId!==characterId)}}}:{})};
}
export function addWorldCharacter(definition:ContentDefinition,locale:'en-US'|'zh-CN'='zh-CN'):ContentDefinition{
 if(definition.characters.length>=64)throw new Error('A world can contain at most 64 characters.');
 return {...definition,characters:[...definition.characters,{characterId:newId('character'),displayName:locale==='en-US'?'New character':'新角色',publicDescription:locale==='en-US'?'Enter a public character description.':'请填写角色的公开介绍。',initialKnowledgeSources:[]}]};
}
export function addWorldScene(definition:ContentDefinition,locale:'en-US'|'zh-CN'='zh-CN'):ContentDefinition{
 if(definition.scenes.length>=128)throw new Error('A world can contain at most 128 scenes.');
 return {...definition,scenes:[...definition.scenes,{sceneId:newId('scene'),title:locale==='en-US'?'New scene':'新场景',characterIds:[],decisionPoints:[]}]};
}
export function selectedLibraryVersion(definition:ContentDefinition,asset:CharacterAssetAvailable):string|undefined{
 return definition.characterReferences?.find(r=>r.characterAssetId===asset.metadata.characterAssetId&&r.revision===asset.metadata.revision&&r.contentHash===asset.metadata.contentHash)?.characterId;
}

export function emptyWorldDefinition(locale:'en-US'|'zh-CN'='zh-CN'):ContentDefinition{const d=newSnapshotDefinition();return {...d,title:locale==='en-US'?'Untitled world':'未命名世界',synopsis:'',characters:[],scenes:[{sceneId:newId('scene'),title:locale==='en-US'?'Opening':'开场',characterIds:[],decisionPoints:[]}],compatibilityRequirements:{...d.compatibilityRequirements,requiredCueKinds:['scene','dialogue','expression','gesture']}};}

/** An explicit local preset; never injected when decoding an existing world. */
export function newWorldCasting():import('../../../packages/dreamecho-sdk-typescript/generated/types.ts').CharacterCastingV1 {
 return {schemaVersion:'1',displayColor:null,identity:'',motivation:'',relationships:'',secret:'',knownFactsDeclaration:'',initialRelationship:{favorability:0,summary:''}};
}
export function withWorldCharacterCasting(definition:ContentDefinition,characterId:string,casting:import('../../../packages/dreamecho-sdk-typescript/generated/types.ts').CharacterCastingV1|undefined):ContentDefinition {
 if(!definition.characters.some(c=>c.characterId===characterId))throw new Error('Choose an existing world character slot.');
 return {...definition,characters:definition.characters.map(c=>{if(c.characterId!==characterId)return c;const {casting:_old,...base}=c;return {...base,...(casting===undefined?{}:{casting:structuredClone(casting)})};})};
}

/** Raw numeric text remains a UI draft until it is a bounded integer. */
export function parseWorldRelationshipDraft(raw:string):number|null {
 if(raw.length>8||! /^-?(0|[1-9][0-9]{0,2})$/.test(raw))return null;
 const value=Number(raw);return Number.isSafeInteger(value)&&value>=-100&&value<=100?value:null;
}

function worldSceneIndex(definition:ContentDefinition,sceneId:string):number {
 const pattern=/^de_scene_[0-9a-hjkmnp-tv-z]{26}$(?![\s\S])/;
 const ids=new Set<string>();
 for(const scene of definition.scenes){if(typeof scene.sceneId!=='string'||!pattern.test(scene.sceneId)||ids.has(scene.sceneId))throw new Error('Scene IDs must be valid and unique.');ids.add(scene.sceneId);}
 if(typeof sceneId!=='string'||!pattern.test(sceneId)||!ids.has(sceneId))throw new Error('Choose an existing scene.');
 return definition.scenes.findIndex(scene=>scene.sceneId===sceneId);
}

/** Only local scene order changes; source, character and decision identities stay exact. */
export function moveWorldScene(definition:ContentDefinition,sceneId:string,direction:'up'|'down'):ContentDefinition {
 if(direction!=='up'&&direction!=='down')throw new Error('Choose up or down.');
 const index=worldSceneIndex(definition,sceneId),target=index+(direction==='up'?-1:1);
 if(target<0||target>=definition.scenes.length)return definition;
 const scenes=[...definition.scenes];[scenes[index],scenes[target]]=[scenes[target]!,scenes[index]!];
 // V5 uses the first scene only when no entry is declared. Reordering the
 // catalog must preserve that existing story entry, not silently choose a new one.
 const implicitEntry=definition.worldAuthoring&&definition.entrySceneId===undefined?definition.scenes[0]!.sceneId:undefined;
 return {...definition,scenes,...(implicitEntry!==undefined&&scenes[0]!.sceneId!==implicitEntry?{entrySceneId:implicitEntry}:{})};
}

/** Explicit removal affects one local scene, never library/saved/running world state. */
export function removeWorldScene(definition:ContentDefinition,sceneId:string):ContentDefinition {
 const index=worldSceneIndex(definition,sceneId);
 if(definition.entrySceneId&&!definition.worldAuthoring)throw Error('Remove the transition rule before removing either bound scene.');
 if(storySceneRemovalBlocked(definition,sceneId))throw Error('Choose another entry scene and remove incoming transitions, media, hotspots and option rules first.');
 if(definition.scenes.length<=1)throw new Error('Keep at least one scene.');
 const a=definition.worldAuthoring;
 const next={...definition,scenes:definition.scenes.filter((_scene,at)=>at!==index),...(a?{worldAuthoring:{...a,locationDetails:a.locationDetails.filter(x=>x.sceneId!==sceneId),...(a.source?{source:{...a.source,sceneBindings:a.source.sceneBindings.filter(x=>x.sceneId!==sceneId)}}:{})}}:{})};
 return definition.scenes[index]!.authoredChoices?.length?clearUnusedWorldChoiceInteractionRequirement(next):next;
}
