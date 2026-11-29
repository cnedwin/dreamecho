import type {StudioCatalog}from './i18n-core.ts';
export const worldSceneTransitionCatalog={
 title:{en:"Public scene transition",zh:"公开场景转移"},
 description:{en:"Each displayed option moves once to the same next public scene. Both characters remain present. A model cannot choose or change this rule.",zh:"每个已列选项都只转移一次至同一个下一公开场景，两名角色始终在场。模型不能决定或修改此规则。"},
 entry:{en:"Opening scene",zh:"入场场景"},
 enable:{en:"Add a second public scene",zh:"添加第二个公开场景"},
 remove:{en:"Remove the transition rule",zh:"移除场景转移规则"},
 removeHint:{en:"Removing this rule keeps both scenes in the draft. Remove the unused scene explicitly before a single-scene playtest.",zh:"移除规则会保留两个场景的草稿。若要单场景试玩，请再明确移除不使用的场景。"},
}as const satisfies StudioCatalog;
