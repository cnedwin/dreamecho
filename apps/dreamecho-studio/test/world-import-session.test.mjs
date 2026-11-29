import test from 'node:test';
import assert from 'node:assert/strict';
import {StudioSession} from '../src/session.ts';
import {newSnapshotDefinition} from '../src/authoring.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {draftEntityTag} from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';

const deferred=()=>{let resolve;return{promise:new Promise(done=>resolve=done),resolve};};
function studio(api={}){const value=new StudioSession({baseUrl:'http://127.0.0.1:8081',fetch:async()=>{throw Error('Import must not use transport');}});value.connect({principalId:'author',sessionEpoch:1,accessToken:'author-token'});Object.assign(value.api,api);return value;}
async function head(definition=newSnapshotDefinition(),revision=2,index=1){const metadata={packageId:'de_package_'+String(index).padStart(26,'0'),draftId:'de_draft_'+String(index).padStart(26,'0'),revision,contentHash:await jsonFingerprint(definition),locale:'en-US'};metadata.etag=await draftEntityTag(metadata);return{metadata,headOperationId:'de_operation_'+String(revision).padStart(26,'0'),snapshot:{availability:'available',metadata,definition:structuredClone(definition)}};}
async function created(request,index=8){const value=await head(request.definition,1,index);value.metadata.locale=request.locale;value.metadata.etag=await draftEntityTag(value.metadata);return{...value.metadata,definition:structuredClone(request.definition),status:'draft',locale:undefined};}
let importModule={};try{importModule=await import('../src/world-import-session.ts');}catch(error){if(error.code!=='ERR_MODULE_NOT_FOUND')throw error;}
const imports=(value,options)=>{assert.equal(typeof importModule.WorldImportSession,'function','Missing guarded local import session');return new importModule.WorldImportSession(value,options);};

test('world import replaces an existing baseline with a new local world whose first save creates a package',async()=>{
 const saved=await head();const calls=[];const value=studio({contentDraftHead:async()=>saved,createPackage:async(request,key)=>{calls.push({kind:'create',request:structuredClone(request),key});const result=await created(request);delete result.locale;return result;},updateContentDraft:async()=>{calls.push({kind:'update'});throw Error('Imported world must not update the old package');}});
 await value.openWorld(saved.metadata.packageId);value.drafts.useLoadedRevision({discard:value.drafts.captureDiscardBoundary('revision')});const old=value.drafts;
 assert.equal(old.state.revision.baseline.packageId,saved.metadata.packageId);
 assert.equal(typeof value.captureWorldImportBoundary,'function');const boundary=value.captureWorldImportBoundary();
 const candidate={...newSnapshotDefinition(),title:'Imported independent world'};
 assert.equal(value.importWorldDefinition(candidate,boundary,{locale:'zh-CN'}),true);
 assert.equal(old.state.phase,'disposed');assert.notEqual(value.drafts,old);assert.equal(value.drafts.state.revision.baseline,null);assert.equal(value.drafts.state.original,null);assert.equal(calls.length,0);
 await value.saveWorld();assert.equal(calls.length,1);assert.equal(calls[0].kind,'create');assert.equal(calls[0].request.locale,'zh-CN');assert.equal(calls[0].request.definition.title,candidate.title);assert.notEqual(value.drafts.state.revision.baseline.packageId,saved.metadata.packageId);value.disconnect();
});

test('world import preview is local and adoption requires explicit discard without retaining the old package baseline',async()=>{
 const value=studio(),controller=imports(value),old=value.drafts;
 controller.setSourceText(JSON.stringify({...newSnapshotDefinition(),title:'Preview then explicitly adopt'}));
 assert.equal(await controller.previewText(),true);assert.equal(controller.state.preview.canAdopt,true);assert.equal(value.drafts,old);
 assert.equal(controller.adopt({locale:'en-US'}),false);assert.equal(controller.state.confirmDiscard,true);assert.equal(value.drafts,old);
 assert.equal(controller.adopt({discardUnsaved:true,locale:'en-US'}),true);assert.equal(value.drafts.state.revision.baseline,null);assert.equal(value.drafts.state.definition.title,'Preview then explicitly adopt');assert.equal(controller.state.sourceText,'');value.disconnect();
});

test('world import file and preview completions cannot cross editor, owner or same-owner token changes',async t=>{
 await t.test('editing while a file is read prevents parser dispatch',async()=>{const value=studio(),gate=deferred();let parses=0;const controller=imports(value,{preview:async()=>{parses++;throw Error('Stale file must not reach parser');}});const bytes=new TextEncoder().encode(JSON.stringify(newSnapshotDefinition()));const pending=controller.readFile({name:'world.json',size:bytes.length,arrayBuffer:()=>gate.promise});value.drafts.edit({...newSnapshotDefinition(),title:'Keep later edit'});gate.resolve(bytes.buffer);assert.equal(await pending,false);assert.equal(parses,0);assert.equal(controller.state.preview,null);assert.equal(value.drafts.state.definition.title,'Keep later edit');controller.dispose();value.disconnect();});
 await t.test('late preview is cleared on account switch',async()=>{const value=studio(),gate=deferred();const controller=imports(value,{preview:()=>gate.promise});controller.setSourceText('private import source');const pending=controller.previewText();value.connect({principalId:'different',sessionEpoch:2,accessToken:'other-token'});gate.resolve({format:'dreamecho',sourceText:'private import source',sourceByteLength:21,sourceSha256:'sha256:'+'a'.repeat(64),candidate:newSnapshotDefinition(),findings:[],canAdopt:true});assert.equal(await pending,false);assert.equal(controller.state.sourceText,'');assert.equal(controller.state.preview,null);assert.equal(controller.state.phase,'disposed');});
 await t.test('same owner token replacement clears input immediately',()=>{const value=studio(),controller=imports(value);controller.setSourceText('private import source');value.session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'new-token'});assert.equal(controller.state.sourceText,'');assert.equal(controller.state.phase,'disposed');value.disconnect();});
 await t.test('oversized file is rejected without reading or truncating it',async()=>{const value=studio(),controller=imports(value);let reads=0;assert.equal(await controller.readFile({name:'large.json',size:524289,arrayBuffer:async()=>{reads++;return new ArrayBuffer(0);}}),false);assert.equal(reads,0);assert.equal(controller.state.code,'SOURCE_PREVIEW_BUDGET_EXCEEDED');assert.equal(controller.state.preview,null);controller.dispose();value.disconnect();});
});

test('world import blocks invalid fields and refuses a reentrant successor-owner adoption',()=>{
 const value=studio();value.drafts.setFieldDraftInvalid('cast',true,value.drafts.selectionVersion);assert.equal(value.captureWorldImportBoundary(),null);value.drafts.setFieldDraftInvalid('cast',false,value.drafts.selectionVersion);
 const old=value.drafts,boundary=value.captureWorldImportBoundary();let replaced=false;old.subscribe(()=>{if(old.state.phase==='disposed'&&!replaced){replaced=true;value.connect({principalId:'successor',sessionEpoch:2,accessToken:'successor-token'});}});
 assert.equal(value.importWorldDefinition({...newSnapshotDefinition(),title:'Do not carry this across owners'},boundary,{discardUnsaved:true}),false);assert.equal(value.session.capture().principalId,'successor');assert.notEqual(value.drafts.state.definition.title,'Do not carry this across owners');value.disconnect();
});

test('world draft notifications never select old saved metadata after a synchronous owner change',async()=>{
 const saved=await head();const value=studio({contentDraftHead:async()=>saved});await value.openWorld(saved.metadata.packageId);value.drafts.useLoadedRevision({discard:value.drafts.captureDiscardBoundary('revision')});const old=value.drafts;let switched=false;
 value.synopsisGeneration.subscribe(()=>{if(!switched){switched=true;value.connect({principalId:'successor',sessionEpoch:2,accessToken:'successor-token'});}});
 old.edit({...old.state.definition,title:'Old owner private title'});
 assert.equal(switched,true);assert.equal(value.session.capture().principalId,'successor');assert.equal(old.state.phase,'disposed');assert.equal(value.playtest.state.selected,null);assert.equal(value.drafts.state.revision.baseline,null);value.disconnect();
});

test('world import rejects late file bytes and does not revive disposed state during budget notifications',async()=>{
 const value=studio(),gate=deferred(),controller=imports(value);const bytes=new TextEncoder().encode(JSON.stringify(newSnapshotDefinition()));const reading=controller.readFile({name:'private.json',size:bytes.length,arrayBuffer:()=>gate.promise});value.disconnect();gate.resolve(bytes.buffer);assert.equal(await reading,false);assert.ok(bytes.every(byte=>byte===0));assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.preview,null);
 const other=studio(),next=imports(other);next.subscribe(()=>{if(next.state.phase!=='disposed')next.dispose();});next.setSourceText('x'.repeat(524289));assert.equal(next.state.phase,'disposed');assert.equal(next.state.sourceText,'');other.disconnect();
});

registerHooks({load(url,context,next){const path=new URL(url).pathname;if(path.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(path.endsWith('.tsx'))return{format:'module',source:ts.transpileModule(readFileSync(new URL(url),'utf8'),{compilerOptions:{jsx:ts.JsxEmit.ReactJSX,module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}}).outputText,shortCircuit:true};return next(url,context);}});
test('world import panel has complete bilingual copy, escaped preview text and explicit local-only adoption',async()=>{
 const {WorldImportPanel}=await import('../src/world-import-panel.tsx');const {StudioI18nProvider}=await import('../src/i18n.tsx');const {worldImportCatalog}=await import('../src/world-import-i18n.ts');
 for(const entry of Object.values(worldImportCatalog)){assert.ok(entry.en);assert.ok(entry.zh);}
 const value=studio(),controller=imports(value);controller.setSourceText(JSON.stringify({...newSnapshotDefinition(),title:'<script>private text</script>'}));await controller.previewText();controller.adopt();assert.equal(controller.state.confirmDiscard,true);
 const render=locale=>renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement(WorldImportPanel,{studio:value,controller})));
 const en=render('en-US'),zh=render('zh-CN');
 assert.match(en,/Import a text world draft/);assert.match(en,/Use as a new local world/);assert.match(en,/Discard unsaved edits and use this world/);assert.match(en,/does not update the old saved world/);
 assert.match(zh,/导入文字世界草稿/);assert.match(zh,/采用为新的本地世界/);assert.match(zh,/舍弃未保存编辑并采用该世界/);assert.match(zh,/不会更新旧世界版本/);
 assert.doesNotMatch(en,/<script[ >]/);assert.match(en,/&lt;script&gt;private text&lt;\/script&gt;/);assert.match(en,/524|512 KiB/);
 for(const markup of [en,zh]){const summary=markup.indexOf('class="world-import-preview"'),adopt=markup.indexOf('class="world-import-adopt"'),confirmation=markup.indexOf('class="world-import-confirm"'),findings=markup.indexOf('class="world-import-findings"');assert.ok(summary>=0&&summary<adopt&&adopt<confirmation&&confirmation<findings,'Mobile adoption and dirty confirmation precede the complete diagnostics');}
 controller.dispose();value.disconnect();
});

test('world import requires dirty confirmation and rejects stale edit, token, reading and unknown boundaries',async t=>{
 await t.test('explicit discard and opaque boundary',()=>{const value=studio(),old=value.drafts,boundary=value.captureWorldImportBoundary(),candidate=newSnapshotDefinition();assert.equal(value.importWorldDefinition(candidate,boundary),false);assert.equal(value.drafts,old);assert.equal(value.importWorldDefinition(candidate,{...boundary},{discardUnsaved:true}),false);assert.equal(value.importWorldDefinition(candidate,boundary,{discardUnsaved:true}),true);value.disconnect();});
 await t.test('edit and same-owner token replacement',()=>{const value=studio();let boundary=value.captureWorldImportBoundary();value.drafts.edit({...newSnapshotDefinition(),title:'Keep this edit'});assert.equal(value.importWorldDefinition(newSnapshotDefinition(),boundary,{discardUnsaved:true}),false);boundary=value.captureWorldImportBoundary();value.session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'replacement-token'});assert.equal(value.importWorldDefinition(newSnapshotDefinition(),boundary,{discardUnsaved:true}),false);value.disconnect();});
 await t.test('unknown creation cannot be discarded',async()=>{const value=studio({createPackage:async()=>{throw Error('Lost acknowledgement');}});const boundary=value.captureWorldImportBoundary();await value.saveWorld();assert.equal(value.drafts.state.phase,'unknown');assert.equal(value.captureWorldImportBoundary(),null);assert.equal(value.importWorldDefinition(newSnapshotDefinition(),boundary,{discardUnsaved:true}),false);value.disconnect();});
 await t.test('reading blocks even after its read completes',async()=>{const gate=deferred(),saved=await head();const value=studio({contentDraftHead:async()=>{await gate.promise;return saved;}});const boundary=value.captureWorldImportBoundary(),reading=value.openWorld(saved.metadata.packageId);assert.equal(value.captureWorldImportBoundary(),null);assert.equal(value.importWorldDefinition(newSnapshotDefinition(),boundary,{discardUnsaved:true}),false);gate.resolve();await reading;assert.equal(value.importWorldDefinition(newSnapshotDefinition(),boundary,{discardUnsaved:true}),false);value.disconnect();});
});
