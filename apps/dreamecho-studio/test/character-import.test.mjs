import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {CharacterLibrary} from '../src/character-library.ts';
import {createDreamEchoCharacterBasePresetV1} from '../src/character-preset.ts';
import {jsonFingerprint,characterAssetEntityTag,characterAssetCreateFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {ApiError} from '../../../packages/dreamecho-ui/src/api.ts';

const candidate=()=>{const d=createDreamEchoCharacterBasePresetV1();d.displayName='Imported 雪';d.publicDescription='Local import test';d.profile.apparentAge=0;d.profile.isHuman=false;d.portrayal.relationshipMode='';return d;};
function setup(api={}){const session=new SessionManager();session.switchSession({principalId:'import-author',sessionEpoch:1,accessToken:'private-import-test'});return {session,controller:new CharacterLibrary(session,api,{newKey:()=> 'character_import_original_key'})};}
async function proof(definition,key='saved_import_original'){const metadata={characterAssetId:'de_characterasset_11111111111111111111111111',revision:1,status:'active',contentHash:await jsonFingerprint(definition),createdAt:'2026-10-31T09:00:00Z'};metadata.etag=await characterAssetEntityTag(metadata);return {kind:'located',receipt:{operationId:'de_operation_11111111111111111111111111',operationType:'character.create',targetId:'character-assets',idempotencyKey:key,requestFingerprint:await characterAssetCreateFingerprint({definition}),previousMetadata:null,metadata,createdAt:metadata.createdAt},snapshot:{availability:'available',metadata,definition:structuredClone(definition)}};}

test('explicit import creates an independent local V3 draft and sends no business operation',async()=>{
 let writes=0;const saved=await proof(candidate());const {controller}=setup({getCharacterAssetHead:async()=>({metadata:saved.receipt.metadata,headOperationId:saved.receipt.operationId,snapshot:saved.snapshot}),createCharacterAsset:async()=>{writes++;throw Error('unexpected');},updateCharacterAsset:async()=>{writes++;throw Error('unexpected');}});
 assert.equal(typeof controller.adoptImportedCharacter,'function');assert.equal(typeof controller.importDraftVersion,'number');await controller.open(saved.receipt.metadata.characterAssetId);controller.setFieldDraftInvalid('old-age',true);
 const definition=candidate(),before=structuredClone(saved),selection=controller.selectionVersion,version=controller.importDraftVersion;assert.equal(await controller.adoptImportedCharacter(definition,version),true);definition.displayName='MUTATED';
 assert.equal(controller.state.phase,'local');assert.equal(controller.state.definition.displayName,'Imported 雪');assert.equal(controller.state.definition.profile.isHuman,false);assert.equal(controller.state.definition.portrayal.relationshipMode,'');
 for(const key of ['baseline','snapshot','loaded','original','receipt'])assert.equal(controller.state[key],null,key);assert.equal(controller.hasInvalidDrafts,false);assert.equal(controller.state.dirty,true);assert.ok(controller.importDraftVersion>version);assert.ok(controller.selectionVersion>selection);assert.equal(controller.pick(),null);assert.deepEqual(saved,before);assert.equal(writes,0);
});

test('strict import rejects stale edit versions malformed V3 and legacy values without changing state',async()=>{
 const {controller}=setup();controller.newCharacter();assert.equal(typeof controller.adoptImportedCharacter,'function');const version=controller.importDraftVersion;controller.edit({...controller.state.definition,displayName:'Later edit'});let before=structuredClone(controller.state);assert.equal(await controller.adoptImportedCharacter(candidate(),version),false);assert.deepEqual(controller.state,before);
 const validVersion=controller.importDraftVersion;for(const invalid of [{...candidate(),schemaVersion:'2'},{...candidate(),extra:'unknown'},{...candidate(),displayName:''},{...candidate(),profile:{...candidate().profile,apparentAge:1.5}}]){assert.equal(await controller.adoptImportedCharacter(invalid,validVersion),false);assert.deepEqual(controller.state,before);}
 controller.setFieldDraftInvalid('raw',true);assert.ok(controller.importDraftVersion>validVersion);assert.equal(await controller.adoptImportedCharacter(candidate(),validVersion),false);
});

test('UNKNOWN saving reading disposal and account replacement cannot adopt an imported draft',async()=>{
 let finish;const pending=new Promise(resolve=>finish=resolve);const {controller,session}=setup({createCharacterAsset:async()=>{await pending;throw Error('lost ACK');}});controller.newCharacter();controller.edit(candidate());assert.equal(typeof controller.adoptImportedCharacter,'function');const saving=controller.save();assert.equal(await controller.adoptImportedCharacter(candidate(),controller.importDraftVersion),false);finish();await saving;const original=structuredClone(controller.state.original);assert.equal(controller.state.phase,'unknown');assert.equal(await controller.adoptImportedCharacter(candidate(),controller.importDraftVersion),false);assert.deepEqual(controller.state.original,original);
 session.switchSession({principalId:'replacement',sessionEpoch:2,accessToken:'new'});assert.equal(await controller.adoptImportedCharacter(candidate(),controller.importDraftVersion),false);assert.equal(controller.state.definition,null);
 let readFinish;const readPending=new Promise(resolve=>readFinish=resolve),saved=await proof(candidate()),other=setup({getCharacterAssetHead:async()=>readPending}).controller;const reading=other.open(saved.receipt.metadata.characterAssetId);assert.equal(await other.adoptImportedCharacter(candidate(),other.importDraftVersion),false);readFinish({metadata:saved.receipt.metadata,headOperationId:saved.receipt.operationId,snapshot:saved.snapshot});await reading;other.dispose();assert.equal(await other.adoptImportedCharacter(candidate(),other.importDraftVersion),false);
});

test('observed body retirement invalidates import authorization and rejects exact retired bodies',async()=>{
 const definition=candidate(),saved=await proof(definition);let erased=false;const {controller}=setup({getCharacterAssetHead:async()=>({metadata:saved.receipt.metadata,headOperationId:saved.receipt.operationId,snapshot:erased?{availability:'erased',metadata:saved.receipt.metadata,erasedAt:'2026-10-31T10:00:00Z'}:saved.snapshot})});await controller.open(saved.receipt.metadata.characterAssetId);assert.equal(typeof controller.adoptImportedCharacter,'function');const generation=controller.importRetirementGeneration;erased=true;await controller.open(saved.receipt.metadata.characterAssetId);assert.ok(controller.importRetirementGeneration>generation);assert.equal(await controller.adoptImportedCharacter(definition,controller.importDraftVersion),false);const fresh=candidate();fresh.displayName='Independent body';assert.equal(await controller.adoptImportedCharacter(fresh,controller.importDraftVersion),true);
});

test('asynchronous import hashing rechecks edits selection cancellation and account ownership',async()=>{
 for(const change of ['edit','selection','abort','account']){const {controller,session}=setup();controller.newCharacter();const before=controller.importDraftVersion,abort=new AbortController(),adoption=controller.adoptImportedCharacter(candidate(),before,abort.signal);
  if(change==='edit')controller.edit({...controller.state.definition,displayName:'Intervening draft'});if(change==='selection')controller.newCharacter({discard:controller.captureDiscardBoundary('new')});if(change==='abort')abort.abort();if(change==='account')session.switchSession({principalId:'second-author',sessionEpoch:2,accessToken:'replacement'});
  assert.equal(await adoption,false,change);assert.notEqual(controller.state.definition?.displayName,'Imported 雪',change);
 }
});

async function modules(){const {registerHooks}=await import('node:module'),ts=await import('typescript'),{fileURLToPath}=await import('node:url');const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{return await Promise.all([import('../src/character-import-panel.tsx'),import('../src/i18n.tsx')]);}finally{hook.deregister();}}

test('import flow requires explicit source format exclusion and replacing acknowledgments before local adoption',async()=>{
 const [{CharacterImportSession}]=await modules(),{controller}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setSource('{"basic":{"name":"Original","publicIntro":"Original description"},"unknown":"Keep in report"}');assert.equal(await flow.preview(),false);flow.setFormat('jtgo_rolecontent');await flow.preview();assert.ok(flow.state.preview);assert.equal(flow.state.preview.findings.some(f=>f.disposition==='preserved'||f.disposition==='unsupported'),true);assert.equal(flow.canAdopt,false);flow.acknowledgeExclusions(true);assert.equal(flow.canAdopt,true);controller.newCharacter();assert.equal(flow.canAdopt,false);await flow.preview();flow.acknowledgeExclusions(true);assert.equal(flow.canAdopt,false);flow.acknowledgeReplacement(true);assert.equal(await flow.adopt(),true);assert.equal(controller.state.phase,'local');assert.equal(controller.state.baseline,null);assert.equal(await flow.adopt(),false);flow.dispose();
});

function delayedFile(text,name='local.json'){let finish;const bytes=new TextEncoder().encode(text),promise=new Promise(resolve=>finish=()=>resolve(bytes.buffer));return {file:{name,size:bytes.byteLength,arrayBuffer:()=>promise},finish};}

test('late file reads cannot overwrite a newer paste source format selection or local editor change',async()=>{
 const [{CharacterImportSession}]=await modules();for(const change of ['paste','format','selection','edit']){const {controller}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setFormat('dreamecho');const {file,finish}=delayedFile(JSON.stringify(candidate())),reading=flow.readFile(file);
  if(change==='paste')flow.setSource('NEW literal source');if(change==='format')flow.setFormat('wishhh_flat');if(change==='selection')controller.newCharacter({discard:controller.captureDiscardBoundary('new')});if(change==='edit')controller.edit(candidate());finish();assert.equal(await reading,false,change);assert.equal(flow.state.sourceText,change==='paste'?'NEW literal source':'',change);assert.equal(flow.state.preview,null);assert.equal(flow.state.pending,false);flow.dispose();
 }
});

test('late preview hashing cannot restore a superseded private source or its acknowledgments',async()=>{
 const [{CharacterImportSession}]=await modules();for(const change of ['paste','format','edit','account','dispose']){const {controller,session}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setSource(JSON.stringify(candidate()));flow.setFormat('dreamecho');const previewing=flow.preview();assert.equal(flow.state.pending,true);
  if(change==='paste')flow.setSource('new source');if(change==='format')flow.setFormat('wishhh_flat');if(change==='edit')controller.edit(candidate());if(change==='account')session.switchSession({principalId:'replacement',sessionEpoch:2,accessToken:'next'});if(change==='dispose')flow.dispose();assert.equal(await previewing,false,change);assert.equal(flow.state.preview,null,change);assert.equal(flow.state.pending,false);assert.equal(flow.state.excluded,false);assert.equal(flow.state.replacement,false);if(change==='account'||change==='dispose')assert.equal(flow.state.sourceText,'');flow.dispose();
 }
});

test('adoption is canceled when its source changes or its local panel is disposed during hashing',async()=>{
 const [{CharacterImportSession}]=await modules();for(const change of ['paste','dispose']){const {controller}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setSource(JSON.stringify(candidate()));flow.setFormat('dreamecho');assert.equal(await flow.preview(),true);assert.equal(flow.canAdopt,true);const adopting=flow.adopt();if(change==='paste')flow.setSource('new source');else flow.dispose();assert.equal(await adopting,false,change);assert.equal(controller.state.definition,null,change);assert.equal(controller.state.original,null);flow.dispose();}
});

test('adoption completion cannot restore a private report after a synchronous account switch or disposal listener',async()=>{
 const [{CharacterImportSession}]=await modules();for(const change of ['account','dispose','input']){const {controller,session}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setSource(JSON.stringify(candidate()));flow.setFormat('dreamecho');assert.equal(await flow.preview(),true);const release=controller.subscribe(()=>{if(controller.state.phase!=='local'||controller.state.definition?.displayName!=='Imported 雪')return;release();if(change==='account')session.switchSession({principalId:'next-author',sessionEpoch:2,accessToken:'next'});if(change==='dispose')flow.dispose();if(change==='input')flow.setSource('New private source');});
  assert.equal(await flow.adopt(),false,change);assert.equal(flow.state.preview,null,change);assert.equal(flow.state.adopted,false,change);assert.equal(flow.state.sourceText,change==='input'?'New private source':'',change);flow.dispose();}
});

test('body retirement clears imported source and reports while preserving existing erased-metadata behavior',async()=>{
 const [{CharacterImportSession}]=await modules(),saved=await proof(candidate());let erased=false;const {controller}=setup({getCharacterAssetHead:async()=>({metadata:saved.receipt.metadata,headOperationId:saved.receipt.operationId,snapshot:erased?{availability:'erased',metadata:saved.receipt.metadata,erasedAt:'2026-10-31T10:00:00Z'}:saved.snapshot})});await controller.open(saved.receipt.metadata.characterAssetId);const flow=new CharacterImportSession(controller);flow.connect();flow.setSource(JSON.stringify(candidate()));flow.setFormat('dreamecho');assert.equal(await flow.preview(),true);flow.acknowledgeReplacement(true);assert.equal(flow.canAdopt,true);erased=true;await controller.open(saved.receipt.metadata.characterAssetId);assert.equal(flow.state.sourceText,'');assert.equal(flow.state.preview,null);assert.equal(flow.state.fileName,null);assert.equal(controller.state.loaded.availability,'erased');assert.equal(controller.state.phase,'erased');flow.dispose();
});

test('account replacement disposal and forbidden-body changes clear private sources before late file completion',async()=>{
 const [{CharacterImportSession}]=await modules();for(const change of ['account','dispose','forbidden']){const {controller,session}=setup({getCharacterAssetHead:async()=>{throw new ApiError('forbidden','forbidden',403);}}),flow=new CharacterImportSession(controller);flow.connect();flow.setSource('PRIVATE prior source');flow.setFormat('dreamecho');const {file,finish}=delayedFile(JSON.stringify(candidate()),'PRIVATE filename.json'),reading=flow.readFile(file);
  if(change==='account')session.switchSession({principalId:'next-author',sessionEpoch:2,accessToken:'replacement'});if(change==='dispose')flow.dispose();if(change==='forbidden')await controller.open('de_characterasset_11111111111111111111111111');finish();assert.equal(await reading,false,change);assert.equal(flow.state.sourceText,'',change);assert.equal(flow.state.fileName,null,change);assert.equal(flow.state.preview,null);assert.equal(flow.state.format,'',change);flow.dispose();
 }
});

test('file admission checks byte size before reading and rejects invalid UTF-8 without exposing exception text',async()=>{
 const [{CharacterImportSession}]=await modules(),{controller}=setup(),flow=new CharacterImportSession(controller);flow.connect();let reads=0;assert.equal(await flow.readFile({name:'oversize.json',size:524289,arrayBuffer:async()=>{reads++;throw Error('PRIVATE');}}),false);assert.equal(reads,0);assert.equal(flow.state.error.code,'SOURCE_PREVIEW_BUDGET_EXCEEDED');
 assert.equal(await flow.readFile({name:'invalid.json',size:2,arrayBuffer:async()=>new Uint8Array([0xc0,0xaf]).buffer}),false);assert.equal(flow.state.error.code,'JSON_INVALID_UTF8');
 assert.equal(await flow.readFile({name:'unreadable.json',size:1,arrayBuffer:async()=>{throw Error('<PRIVATE exception>');}}),false);assert.deepEqual(flow.state.error,{code:'IMPORT_FILE_READ_FAILED',pointer:''});flow.dispose();
});

test('paste rejects oversized UTF-16 input without retaining or truncating it while exact-limit input remains inspectable',async()=>{
 const [{CharacterImportSession}]=await modules(),{controller}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setFormat('dreamecho');flow.setSource(JSON.stringify(candidate()));assert.equal(await flow.preview(),true);flow.setSource('x'.repeat(524289));assert.equal(flow.state.sourceText,'');assert.equal(flow.state.preview,null);assert.equal(flow.state.error.code,'SOURCE_PREVIEW_BUDGET_EXCEEDED');assert.equal(flow.canAdopt,false);assert.equal(controller.state.definition,null);const exact='x'.repeat(524288);flow.setSource(exact);assert.equal(flow.state.sourceText,exact);assert.equal(flow.state.error,null);flow.setSource('雪'.repeat(180000));assert.equal(await flow.preview(),false);assert.equal(flow.state.error.code,'SOURCE_PREVIEW_BUDGET_EXCEEDED');assert.equal(controller.state.definition,null);flow.dispose();
});

test('finite import collision diagnostics have explicit bilingual copy while unknown errors stay generic',async()=>{
 const {characterImportCodeKey,characterCatalog}=await import('../src/character-i18n.ts');assert.equal(characterImportCodeKey('LOCAL_KEY_COLLISION'),'import.code.LOCAL_KEY_COLLISION');const copy=characterCatalog[characterImportCodeKey('LOCAL_KEY_COLLISION')];assert.ok(copy.en.length>0);assert.ok(copy.zh.length>0);assert.notEqual(copy.en,copy.zh);assert.equal(characterImportCodeKey('PRIVATE arbitrary exception'),'import.code.IMPORT_PREVIEW_FAILED');
 assert.equal(characterImportCodeKey('REFERENCE_TARGET_MISSING'),'import.code.REFERENCE_TARGET_MISSING');const reference=characterCatalog[characterImportCodeKey('REFERENCE_TARGET_MISSING')];assert.match(reference.en,/opening or material/);assert.match(reference.zh,/开场或素材/);
});

test('original and report downloads use fixed local Blob filenames and release each object URL',async()=>{
 const [{downloadCharacterImportFile,characterImportReport}]=await modules(),created=[],clicked=[],removed=[],revoked=[],priorCreate=URL.createObjectURL,priorRevoke=URL.revokeObjectURL,priorDocument=globalThis.document;
 URL.createObjectURL=blob=>{created.push(blob);return 'blob:local-'+created.length;};URL.revokeObjectURL=url=>revoked.push(url);globalThis.document={createElement:tag=>{assert.equal(tag,'a');return {click(){clicked.push({download:this.download,href:this.href});},remove(){removed.push(true);}};}};
 try{downloadCharacterImportFile('原始 exact\n','original');downloadCharacterImportFile('{"report":true}','report');await new Promise(resolve=>setTimeout(resolve,5));assert.deepEqual(clicked,[{download:'dreamecho-character-import-original.json',href:'blob:local-1'},{download:'dreamecho-character-import-report.json',href:'blob:local-2'}]);assert.equal(await created[0].text(),'原始 exact\n');assert.equal(removed.length,2);assert.deepEqual(revoked,['blob:local-1','blob:local-2']);const report=characterImportReport({sourceText:'do not duplicate',sourceSha256:'sha256:literal',findings:[{raw:'exact'}]});assert.equal(Object.hasOwn(report,'sourceText'),false);assert.equal(report.findings[0].raw,'exact');}
 finally{URL.createObjectURL=priorCreate;URL.revokeObjectURL=priorRevoke;if(priorDocument===undefined)delete globalThis.document;else globalThis.document=priorDocument;}
});

test('native import entry and read-only report render both languages without activating source markup or URLs',async()=>{
 const [{CharacterImportPanel,CharacterImportPreviewReport},{StudioI18nProvider}]=await modules(),{createElement}=await import('react'),{renderToStaticMarkup}=await import('react-dom/server'),{controller}=setup(),literal='<script>alert("private")</script> https://media.invalid/file';const preview={format:'dreamecho',sourceText:literal,sourceByteLength:123,sourceSha256:'sha256:'+'a'.repeat(64),candidate:{...candidate(),displayName:literal},findings:[{pointer:'/unsafe',raw:JSON.stringify(literal),disposition:'preserved',targets:[],code:'UNKNOWN_SOURCE_FIELD'},{pointer:'/invalid',raw:'null',disposition:'error',targets:['/profile/age'],code:'TYPE_MISMATCH'}],generatedDefaults:['/profile/age'],canAdopt:false},before=structuredClone(preview),oldFetch=globalThis.fetch;let requests=0;globalThis.fetch=()=>{requests++;throw Error('No external media');};
 try{const render=locale=>renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement('div',null,createElement(CharacterImportPanel,{controller}),createElement(CharacterImportPreviewReport,{preview}))));const en=render('en-US'),zh=render('zh-CN');for(const text of ['Import character JSON','Choose source format explicitly','Single UTF-8 JSON file','Read-only V3 candidate','Source only','Error'])assert.ok(en.includes(text),text);for(const text of ['导入角色 JSON','请明确选择来源格式','单个 UTF-8 JSON 文件','只读 V3 候选定义','仅保留来源','错误'])assert.ok(zh.includes(text),text);assert.match(en,/type="file"/);assert.match(en,/<textarea/);assert.match(en,/<select/);for(const html of [en,zh]){assert.doesNotMatch(html,/<(?:script|img|audio|video|iframe)\b|\bsrc=|\bhref=/);assert.ok(html.includes('&lt;script&gt;'));assert.ok(html.includes('https://media.invalid/file'));assert.ok(html.includes('/unsafe'));assert.ok(html.includes('sha256:'+'a'.repeat(64)));}assert.deepEqual(preview,before);assert.equal(requests,0);}
 finally{globalThis.fetch=oldFetch;}
});

