import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {playtestPlayerText,playtestPlayerCatalog} from '../src/private-playtest-i18n.ts';
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
let module;
async function panel(){if(module)return module;const hook=registerHooks({load(url,context,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx')&&url.includes('/dreamecho-player-web/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{module=await import('../src/private-playtest-panel.tsx');return module;}finally{hook.deregister();}}
function state(){const d=fixture('PrivatePlaytestDescriptorAvailable'),located=fixture('PrivatePlaytestWorldLocated');return{busy:false,world:{...located.receipt.instance,revision:1},run:{result:{kind:'committed',bodyAvailability:'available'}},playback:{},privatePlaytest:{phase:'opened',grantId:d.grant.grantId,descriptor:d,original:fixture('PrivatePlaytestWorldOriginalReadQuery'),receipt:located.receipt,entry:located.entryView,reading:false,notice:'opened'}};}
async function render(value,locale='en-US'){const {PrivatePlaytestEntryPanel}=await panel();let calls=0;const runtime={inspectPrivatePlaytestOriginal:()=>calls++,enterWorld:()=>calls++,refreshPrivatePlaytestDescriptor:()=>calls++,refreshPrivatePlaytestEntry:()=>calls++};const before=structuredClone(value);const html=renderToStaticMarkup(createElement(PrivatePlaytestEntryPanel,{runtime,state:value,enabled:true,locale,setLocale:()=>calls++}));assert.deepEqual(value,before);assert.equal(calls,0);return html;}

test('private playtest keeps explicit version hash and Enter before the first opening',async()=>{
 const value=state();value.world=null;value.run=null;value.playback=null;Object.assign(value.privatePlaytest,{phase:'ready',receipt:null,original:null,entry:null,notice:'ready'});for(const locale of['en-US','zh-CN']){const html=await render(value,locale);assert.ok(html.includes(playtestPlayerText(locale,'open')));assert.ok(html.includes(value.privatePlaytest.descriptor.grant.version.contentRevision.contentHash));assert.ok(html.includes(playtestPlayerText(locale,'version')));assert.ok(!html.includes('private-playtest-details'));}
});

test('entered private playtest defaults technical metadata and original references into closed details',async()=>{
 const value=state();for(const locale of['en-US','zh-CN']){const html=await render(value,locale),start=html.indexOf('class="private-playtest-details"');assert.ok(start>0,'entered view has technical details');const compact=html.slice(0,start);assert.ok(!compact.includes(value.privatePlaytest.grantId));assert.ok(!compact.includes(value.privatePlaytest.descriptor.grant.version.contentRevision.contentHash));assert.ok(!compact.includes(value.privatePlaytest.receipt.instance.instanceId));assert.ok(!compact.includes(value.privatePlaytest.original.requestFingerprint));assert.ok(compact.includes(playtestPlayerText(locale,'version')));assert.ok(compact.includes(playtestPlayerText(locale,'revision')));assert.ok(compact.includes(playtestPlayerText(locale,'accessReady')));assert.match(html,/<details class="private-playtest-details">/);assert.ok(html.includes(playtestPlayerText(locale,'details')));for(const text of[value.privatePlaytest.grantId,value.privatePlaytest.descriptor.grant.version.contentRevision.contentHash,value.privatePlaytest.receipt.instance.instanceId,value.privatePlaytest.original.requestFingerprint])assert.ok(html.includes(text));}
});

test('private playtest never folds unknown rejected or unavailable status and keeps original inspection actionable',async()=>{
 for(const notice of['unknown','not_located','rejected','unavailable']){const value=state();value.privatePlaytest.notice=notice;if(notice==='unknown')value.privatePlaytest.phase='unknown';const html=await render(value,'zh-CN'),details=html.indexOf('class="private-playtest-details"');assert.ok(details>0);assert.ok(html.slice(0,details).includes(playtestPlayerText('zh-CN',notice)));if(['unknown','not_located'].includes(notice))assert.ok(html.slice(0,details).includes(playtestPlayerText('zh-CN','inspect')));}
});

test('expired committed private playtest points to outer readonly Continue while a world with no turn keeps visible access refresh',async()=>{
 assert.ok(playtestPlayerCatalog.expiredContinue);const value=state();Object.assign(value.privatePlaytest,{entry:null,notice:'expired'});value.playback=null;for(const locale of['en-US','zh-CN']){const html=await render(value,locale),compact=html.slice(0,html.indexOf('class="private-playtest-details"'));assert.ok(compact.includes(playtestPlayerText(locale,'expiredContinue')));assert.ok(!compact.includes(playtestPlayerText(locale,'refresh')));assert.ok(!html.includes(playtestPlayerText(locale,'open')));}
 value.run=null;const html=await render(value),compact=html.slice(0,html.indexOf('class="private-playtest-details"'));assert.ok(compact.includes(playtestPlayerText('en-US','refresh')));
});

test('entered private playtest preserves immutable version and escaped copied proof when descriptor becomes unavailable',async()=>{
 const value=state(),version=value.privatePlaytest.receipt.entryBinding.origin.version.contentRevision;value.privatePlaytest.descriptor={kind:'unavailable',grantId:value.privatePlaytest.grantId};value.privatePlaytest.notice='unavailable';value.privatePlaytest.original.idempotencyKey='<script>literal reference</script>';const html=await render(value),details=html.indexOf('class="private-playtest-details"'),compact=html.slice(0,details);assert.ok(details>0);assert.ok(compact.includes('Granted revision '+version.revision));assert.ok(compact.includes(version.locale));assert.ok(html.includes('&lt;script&gt;literal reference&lt;/script&gt;'));assert.ok(!html.includes('<script>'));
});

test('compact private playtest bilingual resources retain exact original references and do not change controller data',async()=>{
 for(const entry of Object.values(playtestPlayerCatalog)){assert.ok(entry.en);assert.ok(entry.zh);}const value=state(),original=structuredClone(value.privatePlaytest.original);const en=await render(value,'en-US'),zh=await render(value,'zh-CN');assert.ok(en.includes('Playtest details'));assert.ok(zh.includes('试演详情'));assert.ok(en.includes('type="'));assert.ok(zh.includes('value="zh-CN" selected=""'));assert.deepEqual(value.privatePlaytest.original,original);
});
