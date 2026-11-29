import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
let panel;
async function render(initialFragment,state={mode:'connected',busy:false,world:null,privatePlaytest:null,approvedExperiment:null}){
 if(!panel){const hook=registerHooks({load(url,context,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx')&&url.includes('/dreamecho-player-web/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{panel=(await import('../src/approved-experiment-panel.tsx')).ApprovedExperimentPanel;}finally{hook.deregister();}}
 let calls=0;const runtime={selectApprovedExperiment:()=>calls++,enterApprovedExperiment:()=>calls++};const before=structuredClone(state);const html=renderToStaticMarkup(createElement(panel,{runtime,state,initialFragment}));assert.equal(calls,0,'a link must never enter or buy automatically');assert.deepEqual(state,before);return html;
}
const author='de_principal_'+'1'.repeat(26),publication='de_publication_'+'2'.repeat(26),hash='sha256:'+'a'.repeat(64);
const fragment='#dreamecho-approved-story?'+new URLSearchParams({schemaVersion:'1',authorPrincipalId:author,publicationId:publication,publicationHash:hash,locale:'en-US'}).toString();
test('published reference prefills the exact entry without invoking Core',async()=>{const html=await render(fragment);for(const value of [author,publication,hash,'en-US'])assert.ok(html.includes('value="'+value+'"'));assert.ok(html.includes('检查当前批准并入场'));});
test('invalid or credential-bearing publication links remain empty and never echo extra data',async()=>{for(const value of [fragment+'&accessToken=DO_NOT_SHOW_SECRET',fragment+'&schemaVersion=1',fragment.replace('schemaVersion=1','schemaVersion=2')]){const html=await render(value);assert.ok(!html.includes(author));assert.ok(!html.includes('DO_NOT_SHOW_SECRET'));assert.ok(html.includes('试玩链接无效'));}});
test('a private world does not adopt a new public entry from the URL',async()=>{const html=await render(fragment,{mode:'connected',busy:false,world:{instanceId:'existing'},privatePlaytest:{},approvedExperiment:null});assert.ok(!html.includes(author));assert.ok(!html.includes('value="'+publication+'"'));});
test('a pending original entry remains the recovery target when a link is present',async()=>{const original={schemaVersion:'1',idempotencyKey:'pending_original_key_01'};const html=await render(fragment,{mode:'connected',busy:false,world:null,privatePlaytest:null,approvedExperiment:{phase:'unknown',reading:false,receipt:null,entry:null,original}});assert.ok(html.includes('pending_original_key_01'));assert.ok(!html.includes('value="'+publication+'"'));assert.ok(html.includes('读取原结果'));});
test('a disconnected player can review a reference but cannot enter',async()=>{const html=await render(fragment,{mode:'preview',busy:false,world:null,privatePlaytest:null,approvedExperiment:null});assert.ok(html.includes('value="'+publication+'"'));assert.match(html,/<button[^>]*disabled=""[^>]*>检查当前批准并入场/);});
