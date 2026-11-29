import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
const loader=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return {format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
const [{WorldCharacterPicker},{StudioI18nProvider}]=await Promise.all([import('../src/world-character-picker.tsx'),import('../src/i18n.tsx')]);loader.deregister();
test('world picker does not show another view’s stale search results before its own search',()=>{
 const state={phase:'idle',searching:false,query:{search:'other',tags:[],status:'active',limit:16,cursor:null},page:{items:[{displayName:'Unrelated result',publicDescription:'',tags:[],metadata:{characterAssetId:'id',revision:1,contentHash:'hash',status:'active'}}],nextCursor:'cursor'}};
 const controller={state,subscribe:()=>()=>{}};
 const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:'en-US',storage:null},createElement(WorldCharacterPicker,{controller,definition:{characters:[]},connected:true,disabled:false,editorOpen:false,onSelect:async()=>{},onCreate:()=>{}})));
 assert.doesNotMatch(html,/Unrelated result|More characters/);
});
