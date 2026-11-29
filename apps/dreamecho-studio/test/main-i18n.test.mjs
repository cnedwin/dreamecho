import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {mainCatalog,mainText,localizeMainStatus} from '../src/main-i18n.ts';
import {translate} from '../src/i18n-core.ts';
import {newWorldCasting} from '../src/world-authoring.ts';
async function modules(){const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&(url.includes('/dreamecho-studio/src/')||url.includes('/dreamecho-ui/src/')))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{return{...await import('../src/i18n.tsx'),...await import('../src/studio-language-switcher.tsx'),...await import('../src/world-casting-form.tsx'),...await import('../src/workspace-status.tsx').catch(()=>({})),...await import('../../../packages/dreamecho-ui/src/components.tsx')};}finally{hook.deregister();}}
test('Studio main language resources preserve exact IDs and distinguish workflow semantics',()=>{
 assert.equal(mainText('en-US','保存世界版本'),'Save world version');assert.equal(mainText('zh-CN','UNKNOWN ORIGINAL SAVE'),'原始保存结果未知');assert.equal(mainText('zh-CN','COMMITTED · ERASED'),'已提交 · 正文已删除');assert.equal(mainText('en-US','世界内角色设定'),'World-specific character settings');
 const id='de_package_00000000000000000000000000';assert.equal(mainText('zh-CN','Saved package {id}, revision {revision}',{id,revision:2}),'已保存内容包 '+id+'，版本 2');assert.throws(()=>mainText('zh-CN','not a built-in interface key'));
 for(const [key,entry]of Object.entries(mainCatalog)){const names=[...entry.en.matchAll(/[{]([A-Za-z][A-Za-z0-9_]*)[}]/g)].map(m=>m[1]);const params=Object.fromEntries(names.map(n=>[n,n==='id'?'de_character_00000000000000000000000000':n==='dirty'?'':1]));for(const locale of ['en-US','zh-CN'])assert.equal(typeof translate(mainCatalog,locale,key,params),'string');}
 assert.equal(localizeMainStatus('Scene references an unknown character: de_character_00000000000000000000000000.','zh-CN'),'场景引用了未知角色：de_character_00000000000000000000000000。');
});
test('Studio language switcher renders both supported choices and localized accessible name',async()=>{const {StudioI18nProvider,StudioLanguageSwitcher}=await modules();for(const locale of ['en-US','zh-CN']){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale},createElement(StudioLanguageSwitcher)));assert.ok(html.includes('aria-label="'+(locale==='zh-CN'?'界面语言':'Interface language')+'"'));assert.ok(html.includes('value="'+locale+'" selected=""'));assert.ok(html.includes('English'));assert.ok(html.includes('简体中文'));}});
test('World private editor renders full bilingual labels without translating or changing author data',async()=>{const {StudioI18nProvider,WorldCastingForm}=await modules();const value={...newWorldCasting(),identity:'User authored 世界原文',secret:'Do not translate: literal secret',initialRelationship:{favorability:-3,summary:'Original relationship'}};const before=structuredClone(value);let calls=0;for(const locale of ['en-US','zh-CN']){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale},createElement(WorldCastingForm,{value,disabled:false,onChange:()=>calls++,onInvalid:()=>calls++})));for(const literal of [value.identity,value.secret,value.initialRelationship.summary])assert.ok(html.includes(literal));assert.ok(html.includes(locale==='zh-CN'?'世界内角色设定 · 仅作者':'World-specific settings · Author only'));assert.ok(html.includes(locale==='zh-CN'?'该角色的秘密':'Character secret'));assert.ok(html.includes('value="-3"'));}assert.deepEqual(value,before);assert.equal(calls,0);});

test('the character library omits world draft status while returning to a world preserves its exact context',async()=>{
 const {WorkspaceStatus}=await modules();assert.equal(typeof WorkspaceStatus,'function');const draft={title:'The Last Lightkeeper',sourceLocale:'en-US',characters:2,scenes:1,dirty:true},before=structuredClone(draft);let statusRenders=0;
 function WorldFacts(){statusRenders++;return createElement('span',{'data-source-locale':draft.sourceLocale},draft.title+' · '+draft.characters+' characters · '+draft.scenes+' scene');}
 const render=workspace=>renderToStaticMarkup(createElement(WorkspaceStatus,{workspace},createElement(WorldFacts)));
 assert.equal(render('Character Library'),'');assert.equal(statusRenders,0,'world facts must not masquerade as library state');for(const workspace of ['Authoring','Worlds','Presentation']){const html=render(workspace);assert.match(html,/class="workspace-status"/);assert.ok(html.includes('The Last Lightkeeper'));assert.ok(html.includes('data-source-locale="en-US"'));}assert.deepEqual(draft,before);assert.equal(render('Character Library'),'');assert.deepEqual(draft,before);
});
