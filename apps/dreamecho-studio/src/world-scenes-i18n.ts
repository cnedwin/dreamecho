import type {StudioCatalog} from './i18n-core.ts';

export const worldScenesCatalog={
 title:{en:'Scenes & interactions',zh:'场景与互动'},
 introduction:{en:'Edit the local scene order, titles and cast.',zh:'编辑本地草稿的场景顺序、标题和登场角色。'},
 add:{en:'Add scene',zh:'添加场景'},
 sceneTitle:{en:'Scene {number} title',zh:'场景 {number} 标题'},
 present:{en:'Present in this scene',zh:'本场景登场角色'},
 sceneId:{en:'Scene ID',zh:'场景 ID'},
 decisionPoints:{en:'Decision points',zh:'互动节点'},
 moveUp:{en:'Move up',zh:'上移'},
 moveDown:{en:'Move down',zh:'下移'},
 moveUpLabel:{en:'Move scene {number} up: {title}',zh:'上移场景 {number}：{title}'},
 moveDownLabel:{en:'Move scene {number} down: {title}',zh:'下移场景 {number}：{title}'},
 remove:{en:'Remove scene',zh:'移除场景'},
 removeLabel:{en:'Remove scene {number}: {title}',zh:'移除场景 {number}：{title}'},
 lastScene:{en:'Keep at least one scene.',zh:'至少保留一个场景。'},
 removeTitle:{en:'Remove this local scene?',zh:'移除这个本地场景？'},
 removeDescription:{en:'Remove “{title}” from this local draft. Library characters, previous saves and running worlds are unchanged.',zh:'从当前本地草稿移除“{title}”。角色库、先前保存的版本和运行中的世界均不受影响。'},
 confirmRemove:{en:'Remove local scene',zh:'确认移除本地场景'},
 cancel:{en:'Keep scene',zh:'保留场景'},
} as const satisfies StudioCatalog;
