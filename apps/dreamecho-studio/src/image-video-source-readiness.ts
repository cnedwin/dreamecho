import type {DraftSnapshots} from './draft-snapshots.ts';
import type {CharacterLibraryState} from './character-library.ts';
type Args={kind:'world'|'character';world:DraftSnapshots['state'];character:CharacterLibraryState|null;archived:boolean;sceneId:string;motion:boolean;locale:string;generation:number};
export function visualSourceReadiness({kind,world,character,archived,sceneId,motion,locale,generation}:Args){
 const wm=world.revision.baseline,cm=character?.baseline,chosen=world.definition?.scenes.find(s=>s.sceneId===sceneId)??world.definition?.scenes[0];
 const ready=kind==='world'?wm!==null&&!world.revision.dirty&&!world.reading&&!world.revision.reading&&world.invalidFieldDraftCount===0&&!['saving','unknown','saved_erased','suppressed','disposed'].includes(world.phase)&&!['saving','unknown','erased','suppressed','disposed','conflict'].includes(world.revision.phase)&&!!chosen:!!character&&cm!=null&&!character.dirty&&!character.reading&&!archived&&!['saving','unknown','erased','disposed','conflict'].includes(character.phase);
 const revision=ready?(kind==='world'?`${wm?.packageId}:${wm?.revision}:${wm?.contentHash}:${chosen?.sceneId}`:`${cm?.characterAssetId}:${cm?.revision}:${cm?.contentHash}`):'';
 const identity=ready?JSON.stringify([generation,kind,revision,motion,locale]):'';
 return {ready,identity,revision};
}
export function currentVisualView<T extends {identity:string}>(view:T|null,connected:boolean,source:{ready:boolean;identity:string}):T|null{return connected&&source.ready&&view?.identity===source.identity?view:null;}
