import type {CharacterAssetMetadata,ContentDefinition}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type {StudioSession}from './session.ts';
import {adoptLibraryCharacter,selectedLibraryVersion}from './world-authoring.ts';

/** Explicit choice only. A catalog summary never grants body/reference authority. */
export async function selectWorldLibraryCharacter(studio:StudioSession,metadata:CharacterAssetMetadata):Promise<Readonly<{definition:ContentDefinition;characterId:string;alreadyPresent:boolean}>|null>{
 const boundary=studio.captureWorldImportBoundary(),current=studio.drafts.state.definition;
 if(!boundary||!current||metadata.status!=='active')return null;
 let binding;try{binding=studio.session.capture();}catch{return null;}
 const head=await studio.api.getCharacterAssetHead(metadata.characterAssetId);
 studio.session.assertCurrent(binding);
 if(!studio.worldImportBoundaryCurrent(boundary)||head.metadata.status!=='active'||head.snapshot.availability!=='available')return null;
 const selected=await studio.api.readCharacterAssetRevision({characterAssetId:metadata.characterAssetId,revision:metadata.revision});
 studio.session.assertCurrent(binding);
 if(!studio.worldImportBoundaryCurrent(boundary)||selected.availability!=='available'||selected.metadata.status!=='active'||selected.metadata.characterAssetId!==metadata.characterAssetId||selected.metadata.revision!==metadata.revision||selected.metadata.contentHash!==metadata.contentHash)return null;
 const existing=selectedLibraryVersion(current,selected);
 if(existing)return {definition:current,characterId:existing,alreadyPresent:true};
 const definition=adoptLibraryCharacter(current,selected);
 return {definition,characterId:definition.characters[definition.characters.length-1]!.characterId,alreadyPresent:false};
}
