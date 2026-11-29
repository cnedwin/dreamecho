import type {StudioCatalog} from './i18n-core.ts';
export const worldCharacterPickerCatalog={
 title:{en:'Choose characters for this world',zh:'为这个世界选择角色'},
 description:{en:'Search your reusable characters, then add one saved version. World cast size is independent of how many characters speak in one turn.',zh:'搜索你的角色库，加入一个已保存的角色版本。世界总角色数与单回合实际发言人数分别控制。'},
 search:{en:'Search names and descriptions',zh:'搜索名称和介绍'},tags:{en:'Tags, separated by commas',zh:'标签，以逗号分隔'},searchButton:{en:'Search library',zh:'搜索角色库'},
 create:{en:'Create or edit a character here',zh:'在这里创建或编辑角色'},
 close:{en:'Collapse character editor',zh:'收起角色编辑器'},
 add:{en:'Add this saved version',zh:'加入这个已保存版本'},already:{en:'This version is already in the world',zh:'此版本已在世界中'},empty:{en:'No matching active characters. Create a character or change the search.',zh:'没有匹配的在用角色，可新建角色或调整搜索。'},
 connect:{en:'Connect an AUTHOR session to search and save reusable characters.',zh:'连接作者会话后可搜索和保存角色。'},
 loading:{en:'Reading the saved character version…',zh:'正在读取已保存的角色版本…'},
 current:{en:'Revision {revision}',zh:'版本 {revision}'},more:{en:'More characters',zh:'更多角色'},failed:{en:'The character could not be added. Check current access and retry explicitly.',zh:'未能加入角色。请检查当前访问状态后明确重试。'},
 source:{en:'Saving the world rechecks the character source. The library and existing running worlds are unchanged.',zh:'保存世界时会重新检查角色来源；角色库与已有运行世界不受本地选择影响。'},
} as const satisfies StudioCatalog;
