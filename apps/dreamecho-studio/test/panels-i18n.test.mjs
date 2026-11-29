import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {DraftSnapshots} from '../src/draft-snapshots.ts';

const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const loaded={};
async function modules(which='both'){
 const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
 try{Object.assign(loaded,await import('../src/i18n.tsx'));if(which!=='directory')Object.assign(loaded,await import('../src/revision-panel.tsx'));if(which!=='revision')Object.assign(loaded,await import('../src/world-directory-panel.tsx'));return loaded;}finally{hook.deregister();}
}
const unescape=s=>s.replace(/&(amp|lt|gt|quot|#x27|#x[0-9a-f]+|#[0-9]+);/gi,(match,name)=>({amp:'&',lt:'<',gt:'>',quot:'"','#x27':"'"}[name]??(name.startsWith('#x')?String.fromCodePoint(parseInt(name.slice(2),16)):name.startsWith('#')?String.fromCodePoint(Number(name.slice(1))):match)));
const plain=s=>unescape(s.replace(/<[^>]*>/g,'')).replace(/\s+/g,' ').trim();
const buttons=html=>[...html.matchAll(/<button\b([^>]*)>([\s\S]*?)<\/button>/g)].map(m=>({label:plain(m[2]),disabled:/\bdisabled(?:\s|=|$)/.test(m[1])}));
const paragraphs=html=>[...html.matchAll(/<p\b([^>]*)>([\s\S]*?)<\/p>/g)].map(m=>plain(m[2]));
const headText=html=>plain(/<h2\b[^>]*>([\s\S]*?)<\/h2>/.exec(html)?.[1]??'');
const sectionLabel=html=>unescape(/<section\b[^>]*aria-label="([^"]*)"/.exec(html)?.[1]??'');
const codes=html=>[...html.matchAll(/<code\b[^>]*>([\s\S]*?)<\/code>/g)].map(m=>plain(m[1]));
const statusText=html=>[...html.matchAll(/<p\b[^>]*role="status"[^>]*>([\s\S]*?)<\/p>/g)].map(m=>plain(m[1]));
function draftSetup(){const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'component-only-token'});return new DraftSnapshots(session,{},fixture('ContentDraftPackage').definition);}
function directoryController(){const item={metadata:fixture('ContentRevisionMetadata'),title:'作者原文 World <unchanged>',updatedAt:'2026-10-31T10:00:00Z'};const state={phase:'ready',query:{limit:16,cursor:null},opening:false,message:'Choose a world to read its current draft.',page:{items:[item],watermark:7,nextCursor:'opaque_cursor_preserved'}};return{state,subscribe:()=>()=>{},refresh:()=>{throw Error('Rendering must not refresh')},nextPage:()=>{throw Error('Rendering must not page')},open:()=>{throw Error('Rendering must not open')},canOpen:()=>state.phase==='ready'&&!state.opening};}
async function render(Component,props,locale){const {StudioI18nProvider}=loaded;return renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale},createElement(Component,props)));}

test('draft revision controls render complete bilingual actions while preserving unknown admission and original identities',async()=>{
 const {DraftRevisionPanel}=await modules('revision'),controller=draftSetup(),head=fixture('ContentDraftHead'),original=fixture('ContentDraftUpdateReadQuery');
 const state={...controller.state,revision:{...controller.state.revision,phase:'unknown',baseline:head.metadata,loaded:head.snapshot,original,receipt:fixture('ContentDraftUpdateReceipt'),snapshot:null}};
 const en=await render(DraftRevisionPanel,{controller,state,connected:true},'en-US'),zh=await render(DraftRevisionPanel,{controller,state,connected:true},'zh-CN');
 assert.equal(headText(en),'Working draft revisions');assert.equal(headText(zh),'工作草稿版本');assert.equal(sectionLabel(en),'Private draft revisions');assert.equal(sectionLabel(zh),'私有草稿版本');
 assert.deepEqual(buttons(en),[{label:'Load current draft',disabled:false},{label:'Read historical revision',disabled:false},{label:'Use loaded revision as baseline',disabled:true},{label:'Save this package as a new version',disabled:true},{label:'Inspect original update',disabled:false},{label:'Inspect reference without updating',disabled:true}]);
 assert.deepEqual(buttons(zh),[{label:'加载当前草稿',disabled:false},{label:'读取历史版本',disabled:false},{label:'采用已加载版本作为基线',disabled:true},{label:'为此内容包保存新版本',disabled:true},{label:'核验原更新操作',disabled:false},{label:'仅核验引用，不执行更新',disabled:true}]);
 assert.deepEqual(codes(en),codes(zh));for(const value of [head.metadata.packageId,head.metadata.etag,original.idempotencyKey,original.requestFingerprint])assert.ok(codes(en).includes(value),'machine identity must remain rendered');
 assert.ok(paragraphs(zh).some(text=>text==='本地文本保持不变，直到你明确采用此基线。'));
});

test('world directory renders bilingual private boundaries and exact author titles without new reads',async()=>{
 const {WorldDirectoryPanel}=await modules('directory'),controller=directoryController(),before=structuredClone(controller.state);let opens=0;
 const props={controller,connected:true,onOpen:()=>{opens++;}};
 const en=await render(WorldDirectoryPanel,props,'en-US'),zh=await render(WorldDirectoryPanel,props,'zh-CN');
 assert.equal(headText(en),'World directory');assert.equal(headText(zh),'世界目录');assert.equal(sectionLabel(en),'Private world directory');assert.equal(sectionLabel(zh),'私有世界目录');
 assert.deepEqual(buttons(en),[{label:'Refresh saved worlds',disabled:false},{label:'Read current world draft',disabled:false},{label:'Next world page',disabled:false}]);
 assert.deepEqual(buttons(zh),[{label:'刷新已保存世界',disabled:false},{label:'读取当前世界草稿',disabled:false},{label:'下一页世界',disabled:false}]);
 const h3=html=>plain(/<h3\b[^>]*>([\s\S]*?)<\/h3>/.exec(html)[1]);assert.equal(h3(en),before.page.items[0].title);assert.equal(h3(zh),before.page.items[0].title);assert.deepEqual(controller.state,before);assert.equal(opens,0);
 const {localizeStudioStatus,studioStatusCatalog}=await import('../src/status-i18n.ts');assert.ok(Object.hasOwn(studioStatusCatalog,before.message));const localized=localizeStudioStatus(before.message,'zh-CN');assert.notEqual(localized,before.message);assert.deepEqual(statusText(en),[before.message]);assert.deepEqual(statusText(zh),[localized]);
});

test('both panel languages preserve disconnected disabled controls and private access guidance',async()=>{
 const {DraftRevisionPanel,WorldDirectoryPanel}=await modules(),draft=draftSetup(),directory=directoryController();
 for(const locale of ['en-US','zh-CN']){
  const rev=await render(DraftRevisionPanel,{controller:draft,state:draft.state,connected:false},locale);assert.ok(buttons(rev).every(x=>x.disabled));
  const worlds=await render(WorldDirectoryPanel,{controller:directory,connected:false,onOpen:()=>{throw Error('No open')}},locale);assert.ok(buttons(worlds).every(x=>x.disabled));
  assert.ok(paragraphs(worlds).some(x=>x===(locale==='zh-CN'?'连接作者会话后才能读取你的世界。本地草稿须由 Core 确认保存后才会出现在目录中。':'Connect an author session to read your worlds. Local drafts do not appear until a save is confirmed by Core.')));
 }
});

test('revision conflict exhaustion and erased-body displays remain explicit in both languages',async()=>{
 const {DraftRevisionPanel}=await modules('revision'),controller=draftSetup(),head=fixture('ContentDraftHead');
 const messages={conflict:{'en-US':'Another edit changed the package. Your local text and original baseline were preserved. Load and explicitly use a revision before saving again.','zh-CN':'其他编辑已改变内容包。你的本地文本和原始基线已保留。再次保存前，请加载并明确采用一个版本。'},exhausted:{'en-US':'This package reached its revision limit. Existing revisions remain readable.','zh-CN':'此内容包已达到版本数量上限，已有版本仍可读取。'}};
 for(const phase of ['conflict','exhausted'])for(const locale of ['en-US','zh-CN']){
  const state={...controller.state,revision:{...controller.state.revision,phase,baseline:head.metadata,dirty:true,loaded:{availability:'erased',metadata:head.metadata,erasedAt:'2026-10-31T10:00:00Z',erasureScope:'logical_revision'}}};
  const html=await render(DraftRevisionPanel,{controller,state,connected:true},locale);assert.ok(paragraphs(html).includes(messages[phase][locale]));
  const save=buttons(html).find(b=>b.label===(locale==='zh-CN'?'为此内容包保存新版本':'Save this package as a new version'));assert.equal(save.disabled,true);
  assert.ok(paragraphs(html).some(p=>p===(locale==='zh-CN'?`已加载版本 ${head.metadata.revision} · 正文已擦除`:`Loaded revision ${head.metadata.revision} · erased`)));
 }
});

test('directory empty and in-flight display are bilingual without changing opening guards or timestamps',async()=>{
 const {WorldDirectoryPanel}=await modules('directory'),controller=directoryController();controller.state.opening=true;
 for(const locale of ['en-US','zh-CN']){const html=await render(WorldDirectoryPanel,{controller,connected:true,onOpen(){}},locale);assert.ok(buttons(html).every(b=>b.disabled));assert.ok(paragraphs(html).includes(locale==='zh-CN'?'正在读取所选世界。在你明确替换之前，本地修改会继续保留。':'Reading the selected world. Your local edits will stay until you explicitly replace them.'));const time=/<time datetime="([^"]+)"/i.exec(html);assert.equal(time?.[1],'2026-10-31T10:00:00Z');}
 controller.state.opening=false;controller.state.page.items=[];controller.state.message='No available worlds on this page.';
 for(const locale of ['en-US','zh-CN']){const html=await render(WorldDirectoryPanel,{controller,connected:true,onOpen(){}},locale);assert.ok(paragraphs(html).includes(locale==='zh-CN'?'本页没有可用世界。':'No available worlds on this page.'));assert.equal([...html.matchAll(/<article\b/g)].length,0);}
});
