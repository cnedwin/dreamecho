import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import * as world from '../src/world-authoring.ts';
import {previewDefinition} from '../../../packages/dreamecho-ui/src/preview.ts';
import {translate} from '../src/i18n-core.ts';

const fixture=()=>{const d=structuredClone(previewDefinition),scene=d.scenes[0];d.scenes=Array.from({length:3},(_,index)=>({...structuredClone(scene),sceneId:'de_scene_'+String(index+1).padStart(26,'0'),title:'Scene '+(index+1)+' <script>escaped</script>'}));return d;};
const freeze=value=>{if(value&&typeof value==='object'){Object.freeze(value);for(const child of Object.values(value))freeze(child);}return value;};
async function modules(){const hook=registerHooks({load(url,context,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{return{...await import('../src/world-scenes-panel.tsx').catch(()=>({})),...await import('../src/world-scenes-i18n.ts').catch(()=>({})),...await import('../src/i18n.tsx')};}finally{hook.deregister();}}

test('world scene moves change only the ordered scene array and retain every immutable field and reference',()=>{
 assert.equal(typeof world.moveWorldScene,'function');const d=freeze(fixture()),before=structuredClone(d),ids=d.scenes.map(s=>s.sceneId);
 const up=world.moveWorldScene(d,ids[1],'up');assert.deepEqual(up.scenes.map(s=>s.sceneId),[ids[1],ids[0],ids[2]]);assert.equal(up.scenes[0],d.scenes[1]);assert.equal(up.scenes[1],d.scenes[0]);
 const down=world.moveWorldScene(d,ids[1],'down');assert.deepEqual(down.scenes.map(s=>s.sceneId),[ids[0],ids[2],ids[1]]);
 for(const next of[up,down])for(const key of Object.keys(d).filter(k=>k!=='scenes'))assert.equal(next[key],d[key],key);assert.deepEqual(d,before);assert.equal(world.moveWorldScene(d,ids[0],'up'),d);assert.equal(world.moveWorldScene(d,ids[2],'down'),d);
});

test('world scene removal deletes exactly the selected local scene and keeps the last scene',()=>{
 assert.equal(typeof world.removeWorldScene,'function');const d=freeze(fixture()),before=structuredClone(d),removed=d.scenes[1].sceneId,next=world.removeWorldScene(d,removed);assert.deepEqual(next.scenes,[d.scenes[0],d.scenes[2]]);assert.equal(next.scenes[0],d.scenes[0]);assert.equal(next.scenes[1],d.scenes[2]);for(const key of Object.keys(d).filter(k=>k!=='scenes'))assert.equal(next[key],d[key],key);assert.deepEqual(d,before);
 const last={...d,scenes:[d.scenes[0]]};assert.throws(()=>world.removeWorldScene(last,last.scenes[0].sceneId));assert.equal(last.scenes.length,1);
});

test('world scene transforms reject invalid unknown duplicate and trailing-control identities without mutation',()=>{
 assert.equal(typeof world.moveWorldScene,'function');assert.equal(typeof world.removeWorldScene,'function');const original=fixture();
 for(const d of[original,{...original,scenes:[]},{...original,scenes:[original.scenes[0],original.scenes[0]]},{...original,scenes:original.scenes.map((s,i)=>i===2?{...s,sceneId:s.sceneId+'\n'}:s)}]){
  const before=structuredClone(d);for(const id of['bad','de_scene_99999999999999999999999999',d.scenes[0]?.sceneId]){if(d===original&&id===d.scenes[0].sceneId)continue;assert.throws(()=>world.moveWorldScene(d,id,'up'));assert.throws(()=>world.removeWorldScene(d,id));}assert.deepEqual(d,before);
 }
 assert.throws(()=>world.moveWorldScene(original,original.scenes[0].sceneId,'sideways'));
});

test('world scene deletion confirmation rejects replaced disabled and superseded contexts before any local change',async()=>{
 const m=await modules();assert.equal(typeof m.resolveWorldSceneRemoval,'function');const d=fixture(),context={definition:d,disabled:false},request={context,sceneId:d.scenes[1].sceneId},before=structuredClone(d);
 assert.deepEqual(m.resolveWorldSceneRemoval(request,context).scenes,[d.scenes[0],d.scenes[2]]);
 for(const changed of[{definition:structuredClone(d),disabled:false},{definition:d,disabled:true},{definition:d,disabled:false}])assert.equal(m.resolveWorldSceneRemoval(request,changed),null);
 assert.equal(m.resolveWorldSceneRemoval(null,context),null);assert.deepEqual(d,before);
});

test('world scenes panel renders bilingual native title cast identity count and bounded action controls',async()=>{
 const m=await modules();assert.equal(typeof m.WorldScenesPanel,'function');const d=fixture(),before=structuredClone(d);let changes=0;
 for(const locale of['en-US','zh-CN']){
  const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:locale},createElement(m.WorldScenesPanel,{definition:d,disabled:false,onChange:()=>changes++})));
  for(const scene of d.scenes)assert.ok(html.includes(scene.sceneId));assert.ok(html.includes('Scene 1 &lt;script&gt;escaped&lt;/script&gt;'));assert.ok(!html.includes('<script>'));assert.ok(html.includes('type="checkbox"'));assert.ok(html.includes(locale==='en-US'?'Move up':'上移'));assert.ok(html.includes(locale==='en-US'?'Move down':'下移'));assert.ok(html.includes(locale==='en-US'?'Remove scene':'移除场景'));assert.ok(html.includes(locale==='en-US'?'Decision points':'互动节点'));assert.ok(html.includes('disabled=""'));
 }
 const last={...d,scenes:[d.scenes[0]]};const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:'en-US'},createElement(m.WorldScenesPanel,{definition:last,disabled:false,onChange:()=>changes++})));assert.ok(html.includes('Keep at least one scene.'));assert.match(html,/<button[^>]*disabled=""[^>]*>Remove scene<\/button>/);
 assert.equal(changes,0);assert.deepEqual(d,before);
});

test('world scenes disabled panel disables every authoring control and translations preserve exact source text',async()=>{
 const m=await modules();assert.equal(typeof m.WorldScenesPanel,'function');const d=fixture();const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:'zh-CN'},createElement(m.WorldScenesPanel,{definition:d,disabled:true,onChange:()=>assert.fail('readonly render changed draft')})));assert.ok(html.includes('fieldset disabled=""'));
 assert.ok(m.worldScenesCatalog);for(const [key,entry]of Object.entries(m.worldScenesCatalog)){const params=Object.fromEntries([...entry.en.matchAll(/\{([A-Za-z][A-Za-z0-9_]*)\}/g)].map(match=>[match[1],match[1]==='title'?'用户 <原文>':'2']));for(const locale of['en-US','zh-CN'])assert.equal(typeof translate(m.worldScenesCatalog,locale,key,params),'string');}
 for(const locale of['en-US','zh-CN'])assert.ok(translate(m.worldScenesCatalog,locale,'removeDescription',{title:'用户 <原文>'}).includes('用户 <原文>'));
});
