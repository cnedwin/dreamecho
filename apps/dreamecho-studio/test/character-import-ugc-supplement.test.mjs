import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {CharacterLibrary} from '../src/character-library.ts';
const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
const [{CharacterImportSession,CharacterImportPreviewReport,characterImportReport},{StudioI18nProvider}]=await Promise.all([import('../src/character-import-panel.tsx'),import('../src/i18n.tsx')]);hook.deregister();
test('Wishhh UGC author-supplied description is reviewable and never changes or impersonates source',async()=>{
 const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'local'});const controller=new CharacterLibrary(session,{}),flow=new CharacterImportSession(controller);flow.connect();const source='{"basic":{"name":"Mira"},"persona":{"dialogueExamples":[{"user":"Hi","role":"Hello"}]}}';flow.setFormat('wishhh_ugc');flow.setSource(source);assert.equal(await flow.preview(),true);assert.equal(flow.canAdopt,false);
 assert.equal(typeof flow.setSupplementDescription,'function');flow.setSupplementDescription('  User-authored intro\n');assert.equal(await flow.preview(),true);const preview=flow.state.preview;assert.equal(preview.canAdopt,true);assert.equal(preview.candidate.publicDescription,'  User-authored intro\n');assert.equal(preview.sourceText,source);assert.deepEqual(characterImportReport(preview).authorSupplements,[{target:'/publicDescription',value:'  User-authored intro\n',origin:'author_supplied'}]);assert.ok(!preview.generatedDefaults.includes('/publicDescription'));assert.equal(flow.state.sourceText,source);assert.equal(await flow.adopt(),true);assert.equal(controller.state.definition.publicDescription,'  User-authored intro\n');session.switchSession({principalId:'other',sessionEpoch:2,accessToken:'next'});assert.equal(flow.state.supplementDescription,'');flow.dispose();
});
test('supplement cannot override explicit source description or bypass source/length validation',async()=>{
 const {previewDreamEchoCharacterImport}=await import('../src/character-import-preview.ts');const source='{"basic":{"name":"Mira","publicIntro":"Original"}}';const p=await previewDreamEchoCharacterImport(source,'wishhh_ugc','4','Other');assert.equal(p.canAdopt,false);assert.ok(p.findings.some(f=>f.code==='ALIAS_CONFLICT'));const missing='{"basic":{"name":"Mira"}}';const long=await previewDreamEchoCharacterImport(missing,'wishhh_ugc','4','界'.repeat(4001));assert.equal(long.canAdopt,false);
});
test('both languages visibly identify the addition as author supplied',async()=>{
 const {createElement}=await import('react'),{renderToStaticMarkup}=await import('react-dom/server'),{previewDreamEchoCharacterImport}=await import('../src/character-import-preview.ts');const p=await previewDreamEchoCharacterImport('{"basic":{"name":"Mira"}}','wishhh_ugc','4','Own intro');
 for(const [locale,marker]of [['en-US','Author-supplied addition to the candidate'],['zh-CN','作者补充到候选角色的内容']]){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement(CharacterImportPreviewReport,{preview:p})));assert.ok(html.includes(marker));assert.ok(html.includes('Own intro'));}
});
