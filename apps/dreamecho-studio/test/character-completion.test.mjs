import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';
import {createDreamEchoCharacterBasePresetV1,applyJTGOCharacterProfileV4} from '../src/character-preset.ts';
import {previewDreamEchoCharacterImport} from '../src/character-import-preview.ts';
import {beginCharacterImportWorking,editCharacterImportWorking,exportCharacterImportWorking,resumeCharacterImportWorking} from '../src/character-import-working.ts';
import {exportJTGOCharacterContent} from '../src/character-jtgo-export.ts';
import {CharacterLibrary} from '../src/character-library.ts';
const loader=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return {format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
const [{CharacterImportSession},{CharacterLibraryPanel},{StudioI18nProvider}]=await Promise.all([import('../src/character-import-panel.tsx'),import('../src/character-library-panel.tsx'),import('../src/i18n.tsx')]);loader.deregister();
const source='{"basic":{"name":"Mira","publicIntro":"A guide","age":50000,"gender":"female","genreTags":'+JSON.stringify(Array.from({length:20},(_,i)=>'题材'+i))+',"personalityTags":["Calm"],"visibility":"private","usageMode":"single"},"image":{"catalogImageModelId":9223372036854775807},"vendorExtra":{"serial":900719925474099312345},"management":{"managerAdminId":"999"}}';
const card=()=>{const d=applyJTGOCharacterProfileV4(createDreamEchoCharacterBasePresetV1());d.displayName='Mira';d.publicDescription='A guide';return d;};
function setup(){const session=new SessionManager();session.switchSession({principalId:'role-completion-author',sessionEpoch:1,accessToken:'local-test'});return {session,controller:new CharacterLibrary(session,{})};}

test('JTGO profile V4 is an explicit capacity upgrade and preserves old card limits',()=>{
 const d=card();d.profile.age=50000;d.profile.genreTags=Array.from({length:20},(_,i)=>'题材'+i);d.profile.personalityTags=['界'.repeat(100)];assert.deepEqual(validateCharacterAssetDefinition(d),d);
 const old={...structuredClone(d),schemaVersion:'3'};assert.throws(()=>validateCharacterAssetDefinition(old));const root=structuredClone(d);root.tags=['界'.repeat(41)];assert.throws(()=>validateCharacterAssetDefinition(root));
 const {controller}=setup();controller.newCharacter();assert.equal(controller.state.definition.schemaVersion,'3');controller.enableJTGOProfile();assert.equal(controller.state.definition.schemaVersion,'4');assert.equal(controller.state.original,null);controller.dispose();
});
test('JTGO source capacity is selected explicitly without dropping ordered profile tags',async()=>{
 const old=await previewDreamEchoCharacterImport(source,'jtgo_rolecontent'),expanded=await previewDreamEchoCharacterImport(source,'jtgo_rolecontent','4');assert.equal(old.canAdopt,false);assert.equal(expanded.canAdopt,true);assert.equal(expanded.candidate.schemaVersion,'4');assert.equal(expanded.candidate.profile.age,50000);assert.deepEqual(expanded.candidate.profile.genreTags,Array.from({length:20},(_,i)=>'题材'+i));assert.ok(expanded.findings.some(f=>f.pointer==='/vendorExtra/serial'&&f.raw==='900719925474099312345'));
});
test('local corrections and resumed working files retain original and untouched number tokens',async()=>{
 const original='{ "basic": {"name":"Mira", "age":50000}, "number":900719925474099312345 }',working=editCharacterImportWorking(beginCharacterImportWorking(original),'/basic/name','"Edited"');assert.equal(working.originalText,original);assert.equal(working.text,original.replace('"Mira"','"Edited"'));const encoded=await exportCharacterImportWorking(working,'jtgo_rolecontent','4'),resumed=await resumeCharacterImportWorking(encoded);assert.deepEqual(resumed.working,working);assert.equal(resumed.profileVersion,'4');const changed=JSON.parse(encoded);changed.edits[0].beforeRaw='"Wrong"';await assert.rejects(()=>resumeCharacterImportWorking(JSON.stringify(changed)));
});
test('native RoleContent roundtrip preserves unchanged source and changes only the edited native field',async()=>{
 const preview=await previewDreamEchoCharacterImport(source,'jtgo_rolecontent','4'),binding={format:'jtgo_rolecontent',originalText:source,workingText:source,baseline:preview.candidate};
 const unchanged=await exportJTGOCharacterContent(preview.candidate,'update_content',binding);assert.equal(unchanged.roundtripSourceJSON,source);assert.match(unchanged.nativeContentJSON,/9223372036854775807/);assert.doesNotMatch(unchanged.nativeContentJSON,/vendorExtra|management/);assert.equal(unchanged.report.targetFileImporter,'UNVERIFIED');assert.equal(unchanged.report.sourceOriginal,source);
 const edited=structuredClone(preview.candidate);edited.displayName='New name';const result=await exportJTGOCharacterContent(edited,'update_content',binding);assert.equal(result.roundtripSourceJSON,source.replace('"Mira"','"New name"'));assert.equal(JSON.parse(result.nativeContentJSON).basic.name,'New name');assert.match(result.roundtripSourceJSON,/900719925474099312345/);assert.ok(result.report.diagnostics.some(d=>d.path==='/management/managerAdminId'&&d.code==='TARGET_REBIND_REQUIRED'));assert.equal(Object.hasOwn(JSON.parse(result.nativeContentJSON),'roleId'),false);
 const rows='{"basic":{"name":"Mira","publicIntro":"Guide"},"lorebook":[ {"keyword":"Topic", "content":"Original", "unknown":900719925474099312345} ]}',rowPreview=await previewDreamEchoCharacterImport(rows,'jtgo_rolecontent','4'),rowEdit=structuredClone(rowPreview.candidate);rowEdit.knowledge.entries[0].content='Edited';const rowExport=await exportJTGOCharacterContent(rowEdit,'update_content',{format:'jtgo_rolecontent',originalText:rows,workingText:rows,baseline:rowPreview.candidate});assert.equal(rowExport.roundtripSourceJSON,null);assert.equal(rowExport.nativeContentJSON,null);assert.equal(rowExport.report.sourceOriginal,rows);assert.ok(rowExport.report.diagnostics.some(d=>d.path==='/lorebook'&&d.code==='SOURCE_ROW_CHANGES_UNSAFE'&&d.blocking));
 const voiceSource='{"basic":{"name":"Mira","publicIntro":"Guide"},"voice":{"source":"official","provider":"provider","voiceKey":"old_voice"}}',voicePreview=await previewDreamEchoCharacterImport(voiceSource,'jtgo_rolecontent','4'),voiceEdit=structuredClone(voicePreview.candidate);voiceEdit.media.voice.binding=null;const voiceExport=await exportJTGOCharacterContent(voiceEdit,'update_content',{format:'jtgo_rolecontent',originalText:voiceSource,workingText:voiceSource,baseline:voicePreview.candidate});assert.deepEqual(JSON.parse(voiceExport.nativeContentJSON).voice,{source:'',provider:'',voiceKey:''});
 const clone=card();clone.media.materials.push({key:'source_audio',kind:'audio',label:'',locator:{kind:'https_url',url:'https://media.invalid/voice.wav'}});clone.media.voice.binding={kind:'clone_material',materialKey:'source_audio',label:''};const cloneExport=await exportJTGOCharacterContent(clone,'create_content');assert.equal(JSON.parse(cloneExport.nativeContentJSON).voice.cloneSourceUrl,'https://media.invalid/voice.wav');
});
test('import edit and export remain local and clear on account replacement',async()=>{
 const {session,controller}=setup(),flow=new CharacterImportSession(controller);flow.connect();flow.setSource(source);flow.setFormat('jtgo_rolecontent');assert.equal(await flow.preview(),true);flow.acknowledgeExclusions(true);assert.equal(await flow.adopt(),true);controller.edit({...controller.state.definition,displayName:'Editor edit'});assert.equal(await flow.prepareJTGOExport('create_content'),true);assert.equal(JSON.parse(flow.state.exportResult.nativeContentJSON).basic.name,'Editor edit');assert.equal(flow.state.exportResult.report.sourceOriginal,source);assert.equal(controller.state.original,null);session.switchSession({principalId:'other',sessionEpoch:2,accessToken:'replacement'});assert.equal(flow.state.sourceText,'');assert.equal(flow.state.exportResult,null);assert.equal(controller.state.definition,null);flow.dispose();
});
test('desktop role editor renders bilingual capacity working-file and native-export controls without changing drafts',async()=>{
 const {createElement}=await import('react'),{renderToStaticMarkup}=await import('react-dom/server'),{controller}=setup();controller.newCharacter();controller.edit(card());const before=structuredClone(controller.state);
 for(const [locale,labels]of [['en-US',['JTGO content export','Local source corrections','Add tag filter']],['zh-CN',['JTGO角色内容导出','本地源数据修订','添加标签筛选']]]){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement(CharacterLibraryPanel,{controller,connected:false})));for(const label of labels)if(!label.includes('corrections')&&!label.includes('修订'))assert.ok(html.includes(label),label);assert.doesNotMatch(html,/<(?:audio|video|iframe|img)\b/);}
 assert.deepEqual(controller.state,before);controller.dispose();
});

test('JTGO unset video duration survives local export, import and re-export without accepting invalid durations',async()=>{
 const original=card();original.creation.motion.durationSeconds=null;
 const exported=await exportJTGOCharacterContent(original,'create_content');assert.equal(JSON.parse(exported.nativeContentJSON).image.videoDurationSeconds,0);
 const preview=await previewDreamEchoCharacterImport(exported.nativeContentJSON,'jtgo_rolecontent','4');assert.equal(preview.canAdopt,true);assert.equal(preview.candidate.creation.motion.durationSeconds,null);
 const saved=JSON.parse(JSON.stringify(preview.candidate));validateCharacterAssetDefinition(saved);
 const again=await exportJTGOCharacterContent(saved,'update_content',{format:'jtgo_rolecontent',originalText:exported.nativeContentJSON,workingText:exported.nativeContentJSON,baseline:preview.candidate});assert.equal(again.roundtripSourceJSON,exported.nativeContentJSON);assert.equal(JSON.parse(again.nativeContentJSON).image.videoDurationSeconds,0);
 for(const raw of ['-1','31','0.0000000000000000000000000000000000000001']){const source='{"basic":{"name":"Mira","publicIntro":"Guide"},"image":{"videoDurationSeconds":'+raw+'}}';const p=await previewDreamEchoCharacterImport(source,'jtgo_rolecontent','4');assert.equal(p.canAdopt,false,raw);assert.equal(p.findings.find(f=>f.pointer==='/image/videoDurationSeconds').disposition,'error',raw);}
 const valid=await previewDreamEchoCharacterImport('{"basic":{"name":"Mira","publicIntro":"Guide"},"image":{"videoDurationSeconds":6}}','jtgo_rolecontent','4');assert.equal(valid.canAdopt,true);assert.equal(valid.candidate.creation.motion.durationSeconds,6);
});
