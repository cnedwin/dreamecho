import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {createRequire} from 'node:module';
import {pathToFileURL} from 'node:url';
import {translate,createStudioLocaleStore,formatStudioNumber,formatStudioDate,applyStudioDocumentLocale,studioLocaleStorageKey} from '../src/i18n-core.ts';

const catalog=Object.freeze({save:{en:'Save world',zh:'保存世界'},count:{en:'{count} characters · {id}',zh:'{count} 个角色 · {id}'},literal:{en:'Use {{key}}',zh:'使用 {{key}}'}});
function storage(initial){const values=new Map(Object.entries(initial??{})),writes=[];return {values,writes,getItem:key=>values.get(key)??null,setItem:(key,value)=>{writes.push([key,value]);values.set(key,value);}};}

test('studio locale preference has explicit precedence and never repairs unrelated storage',()=>{
 const saved=storage({[studioLocaleStorageKey]:'zh-CN',unrelated:'unchanged'});
 assert.equal(createStudioLocaleStore({storage:saved}).getSnapshot(),'zh-CN');
 assert.equal(createStudioLocaleStore({initialLocale:'en-US',storage:saved}).getSnapshot(),'en-US');
 assert.equal(createStudioLocaleStore({storage:storage({[studioLocaleStorageKey]:'bad'})}).getSnapshot(),'en-US');
 assert.equal(createStudioLocaleStore({storage:null}).getServerSnapshot(),'en-US');
 assert.deepEqual(saved.writes,[]);assert.equal(saved.values.get('unrelated'),'unchanged');
});

test('studio locale changes notify subscribers without replacing their store and persist only a locale',()=>{
 const saved=storage({unrelated:'keep'}),store=createStudioLocaleStore({initialLocale:'en-US',storage:saved});let notifications=0;const off=store.subscribe(()=>notifications++);
 store.setLocale('zh-CN');assert.equal(store.getSnapshot(),'zh-CN');assert.equal(store.getServerSnapshot(),'zh-CN');assert.equal(notifications,1);store.setLocale('zh-CN');assert.equal(notifications,1);off();store.setLocale('en-US');assert.equal(notifications,1);
 assert.ok(saved.writes.every(([key,value])=>key===studioLocaleStorageKey&&['en-US','zh-CN'].includes(value)));assert.equal(saved.values.get('unrelated'),'keep');
 assert.throws(()=>store.setLocale('fr-FR'));assert.equal(store.getSnapshot(),'en-US');
});

test('unavailable browser preference storage does not stop an explicit language switch',()=>{
 const store=createStudioLocaleStore({storage:{getItem(){throw Error('denied');},setItem(){throw Error('denied');}}});assert.equal(store.getSnapshot(),'en-US');assert.doesNotThrow(()=>store.setLocale('zh-CN'));assert.equal(store.getSnapshot(),'zh-CN');
});

test('studio translation preserves string parameters and formats only explicit numeric values',()=>{
 const params=Object.freeze({count:1200,id:'00001200 / 用户原文 Save world'});
 assert.equal(translate(catalog,'en-US','save'),'Save world');assert.equal(translate(catalog,'zh-CN','save'),'保存世界');
 assert.equal(translate(catalog,'en-US','count',params),'1,200 characters · 00001200 / 用户原文 Save world');assert.equal(translate(catalog,'zh-CN','count',params),'1,200 个角色 · 00001200 / 用户原文 Save world');assert.equal(translate(catalog,'zh-CN','literal'),'使用 {key}');
 assert.equal(params.id,'00001200 / 用户原文 Save world');
});

test('studio missing translations and mismatched template parameters fail explicitly',()=>{
 for(const call of [()=>translate(catalog,'en-US','missing'),()=>translate(catalog,'en-US','count'),()=>translate(catalog,'en-US','save',{unused:'private'}),()=>translate(catalog,'en-US','count',{count:Infinity,id:'unchanged'}),()=>translate({bad:{en:'{a}',zh:'{b}'}},'zh-CN','bad',{b:1}),()=>translate(catalog,'fr-FR','save')])assert.throws(call);
});

test('studio Intl formatters reject invalid values and use explicit UTC dates',()=>{
 assert.equal(formatStudioNumber('en-US',1234.5),'1,234.5');assert.equal(formatStudioNumber('zh-CN',1234.5),'1,234.5');assert.throws(()=>formatStudioNumber('en-US',NaN));
 const instant='2026-10-31T12:34:56Z',en=formatStudioDate('en-US',instant),zh=formatStudioDate('zh-CN',instant);assert.match(en,/2026/);assert.match(zh,/2026/);assert.match(en,/UTC/);assert.notEqual(en,zh);assert.throws(()=>formatStudioDate('en-US','not a date'));assert.throws(()=>formatStudioDate('zh-CN',new Date(NaN)));
});

test('studio document metadata follows locale without changing other document data',()=>{
 const document={documentElement:{lang:'',marker:'unchanged'},title:'',body:{textContent:'User authored Save world'}};applyStudioDocumentLocale(document,'zh-CN');assert.equal(document.documentElement.lang,'zh-CN');assert.equal(document.title,'DreamEcho 创作工作台');assert.equal(document.documentElement.marker,'unchanged');assert.equal(document.body.textContent,'User authored Save world');applyStudioDocumentLocale(document,'en-US');assert.equal(document.title,'DreamEcho Studio');
});

test('studio provider renders both locales on the server while keeping authored text and IDs literal',async()=>{
 const require=createRequire(new URL('../package.json',import.meta.url)),ts=require('typescript'),React=require('react'),{renderToStaticMarkup}=require('react-dom/server');
 const source=new URL('../src/i18n.tsx',import.meta.url);let code=ts.transpileModule(fs.readFileSync(source,'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText;
 code=code.replace(/from\s+(["'])([^"']+)\1/g,(all,quote,name)=>`from ${quote}${name.startsWith('.')?new URL(name,source).href:pathToFileURL(require.resolve(name)).href}${quote}`);
 const {StudioI18nProvider,useStudioI18n}=await import('data:text/javascript;base64,'+Buffer.from(code).toString('base64'));
 function Page(){const {t,locale}=useStudioI18n(catalog);return React.createElement('section',{'data-locale':locale},React.createElement('button',null,t('save')),React.createElement('p',null,'User original Save world 中文'),React.createElement('code',null,'de_package_00000000000000000000000001'));}
 for(const [locale,label]of [['en-US','Save world'],['zh-CN','保存世界']]){const html=renderToStaticMarkup(React.createElement(StudioI18nProvider,{initialLocale:locale,storage:null},React.createElement(Page)));assert.match(html,new RegExp(label));assert.match(html,/User original Save world 中文/);assert.match(html,/de_package_00000000000000000000000001/);assert.match(html,new RegExp(`data-locale="${locale}"`));}
 assert.throws(()=>renderToStaticMarkup(React.createElement(Page)),/StudioI18nProvider/);
});
