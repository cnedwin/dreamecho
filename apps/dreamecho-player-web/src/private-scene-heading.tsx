import type {PrivatePlaytestEntryAvailable} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';

/** The current World scene and the scene of a committed presentation may differ.
 * The caller supplies only its active, decoded display entry; expiry supplies null. */
export function PrivateSceneHeading({entry,emptyTitle}:{entry:PrivatePlaytestEntryAvailable|null;emptyTitle:string}){
  let title=entry?.projection.scene.title??emptyTitle;
  if(entry?.projection.compilerPolicy==='dreamecho.private_playtest.public_projection.v4'){
    const projection=entry.projection,id=entry.publicSceneState?.presentationSceneId;
    title=id===projection.scene.sceneId?projection.scene.title:
      id===projection.nextScene.sceneId?projection.nextScene.title:emptyTitle;
  }
  if(entry?.projection.compilerPolicy==='dreamecho.private_playtest.public_projection.v5')title=entry.publicSceneState?.title??emptyTitle;
  return <h1>{title}</h1>;
}
