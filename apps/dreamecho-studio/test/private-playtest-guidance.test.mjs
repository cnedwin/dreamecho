import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync}from 'node:fs';
import {registerHooks}from 'node:module';
import {fileURLToPath}from 'node:url';
import * as ts from 'typescript';
import {createElement}from 'react';
import {renderToStaticMarkup}from 'react-dom/server';
import {SessionManager}from '../../../packages/dreamecho-client-core/src/index.ts';
import {PrivatePlaytestController}from '../src/private-playtest-controller.ts';
import {privatePlaytestCatalog}from '../src/private-playtest-i18n.ts';
import {translate}from '../src/i18n-core.ts';
const fixture=n=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${n}.json`,import.meta.url),'utf8'));
test('private playtest shows format-specific text-only conditions before granting, without changing selection or calling Core',async()=>{
 const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
 try{const{PrivatePlaytestPanel}=await import('../src/private-playtest-panel.tsx'),{StudioI18nProvider,createStudioLocaleStore}=await import('../src/i18n.tsx');const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'local-render-only'});let requests=0;const controller=new PrivatePlaytestController(session,{createPrivatePlaytestGrant:async()=>{requests++;throw Error('render must not dispatch');}},{enabled:()=>true});controller.select(fixture('PrivatePlaytestGrantMetadata').version.contentRevision);const before=structuredClone(controller.state);
  for(const locale of['en-US','zh-CN'])for(const enabled of[true,false]){const store=createStudioLocaleStore({initialLocale:locale,storage:null}),html=renderToStaticMarkup(createElement(StudioI18nProvider,{store},createElement(PrivatePlaytestPanel,{controller,connected:true,enabled}))),grant=translate(privatePlaytestCatalog,locale,'grant'),title=translate(privatePlaytestCatalog,locale,'conditions_title');assert.ok(html.indexOf(title)>=0&&html.indexOf(title)<html.indexOf(grant),'conditions must precede the grant action');const note=html.match(/<div id="([^"]+)" role="note"/);assert.ok(note);assert.ok(html.includes('aria-describedby="'+note[1]+'"'));for(const key of['conditions_text','conditions_legacy','conditions_story','conditions_budget','conditions_saved','conditions_preserved'])assert.ok(html.includes(translate(privatePlaytestCatalog,locale,key)),key);for(const condition of['2–10','1–50','64 KiB','256 KiB','V5'])assert.ok(html.includes(condition));assert.ok(html.includes(locale==='en-US'?'Text-only':'文字专用'));assert.ok(html.includes(locale==='en-US'?'No configuration is deleted or trimmed automatically':'不会自动删除或裁剪配置'));assert.equal(requests,0);assert.deepEqual(controller.state,before);}
 }finally{hook.deregister();}
});
test('format-dependent rejection guidance keeps early and V5 limits distinct in both languages',()=>{for(const locale of['en-US','zh-CN']){for(const key of['unsupported_scene_count','unsupported_actor_count','unsupported_projection_size']){const text=translate(privatePlaytestCatalog,locale,key);assert.ok(text.includes('V5'));}assert.ok(translate(privatePlaytestCatalog,locale,'unsupported_scene_count').includes('1–50'));assert.ok(translate(privatePlaytestCatalog,locale,'unsupported_actor_count').includes('2–10'));assert.ok(translate(privatePlaytestCatalog,locale,'unsupported_projection_size').includes('256 KiB'));}});
