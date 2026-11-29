import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {characterBaseFields,characterCardFields} from '../src/character-card-editor.ts';

async function characterCopy(){const module=await import('../src/character-i18n.ts').catch(()=>null);assert.ok(module,'character labels and status need an explicit bilingual catalog');return module;}

test('character bilingual catalog covers every visible field and exact enum value without editing authored data',async()=>{
 const copy=await characterCopy();const {translate}=await import('../src/i18n-core.ts');const fixture=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CharacterAssetDefinitionV2.json',import.meta.url),'utf8'));const before=JSON.stringify(fixture);let labels=0;
 function check(field){for(const locale of ['en-US','zh-CN']){const value=translate(copy.characterCatalog,locale,field.label);assert.ok(value.length>0);if(locale==='zh-CN')assert.match(value,/[\u3400-\u9fff]/,field.label);}labels++;
  if(field.kind==='object')Object.values(field.fields).forEach(check);else if(field.kind==='array')check(field.item);else if(field.kind==='union'){for(const [kind,fields]of Object.entries(field.variants)){for(const locale of ['en-US','zh-CN'])assert.ok(translate(copy.characterCatalog,locale,copy.characterOptionKey(kind)));Object.values(fields).forEach(check);}}else if(field.kind==='select')for(const option of field.options)for(const locale of ['en-US','zh-CN'])assert.ok(translate(copy.characterCatalog,locale,copy.characterOptionKey(option)));
 }
 Object.values(characterBaseFields).forEach(check);Object.values(characterCardFields).forEach(check);assert.ok(labels>100);assert.equal(JSON.stringify(fixture),before);
 assert.equal(translate(copy.characterCatalog,'zh-CN','Display name'),'显示名称');assert.equal(copy.characterOptionKey('character.create'),'option.character.create');
 assert.throws(()=>copy.characterOptionKey('not_a_wire_option'));
});

test('character status localization preserves unresolved semantics and hides unknown backend text',async()=>{
 const {localizeCharacterStatus}=await characterCopy();const source='The original character operation is unresolved. Inspect its receipt; no new write will be sent.';const zh=localizeCharacterStatus(source,'zh-CN');assert.match(zh,/未决|未知/);assert.match(zh,/原操作/);assert.doesNotMatch(zh,/success|成功/);
 assert.equal(localizeCharacterStatus(source,'en-US'),source);
 const unsafe='internal provider details PRIVATE_TEST_BODY DREAMECHO_TEST_FAILURE';for(const locale of ['en-US','zh-CN']){const safe=localizeCharacterStatus(unsafe,locale);assert.doesNotMatch(safe,/PRIVATE_TEST_BODY|internal provider details/);assert.match(safe,/DREAMECHO_TEST_FAILURE/);assert.match(safe,locale==='zh-CN'?/无法核验/:/could not be verified/);assert.doesNotMatch(safe,locale==='zh-CN'?/未能完成|失败|已成功/:/completed|failed|succeeded/);}
 const unverified=localizeCharacterStatus('Original receipt could not be verified. PRIVATE_TEST_BODY','zh-CN');assert.match(unverified,/回执/);assert.doesNotMatch(unverified,/PRIVATE_TEST_BODY/);
});


async function loadCharacterForms(){
 const {registerHooks}=await import('node:module');const ts=await import('typescript');const {fileURLToPath}=await import('node:url');
 const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
 try{return await Promise.all([import('../src/i18n.tsx'),...['profile','private','media','creation'].map(name=>import('../src/character-card-'+name+'-form.tsx')),import('../src/character-library-panel.tsx')]);}finally{hook.deregister();}
}

test('all character forms render both languages while preserving exact inputs prompts URLs and option values',async()=>{
 const modules=await loadCharacterForms();const {StudioI18nProvider}=modules[0];assert.equal(typeof StudioI18nProvider,'function');const {createElement}=await import('react');const {renderToStaticMarkup}=await import('react-dom/server');const definition=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CharacterAssetDefinitionV2.json',import.meta.url),'utf8'));definition.displayName='Literal 雪 Name';definition.creation.image.prompt='Do not translate this author prompt: {literal}';const before=JSON.stringify(definition);let calls=0;
 const components=[modules[1].CharacterCardProfileForm,modules[2].CharacterCardPrivateForm,modules[3].CharacterCardMediaForm,modules[4].CharacterCardCreationForm];
 const render=locale=>renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale},createElement('div',null,...components.map((Component,i)=>createElement(Component,{key:i,definition,disabled:false,onChange(){calls++;},onInvalid(){calls++;},onRawEdit(){calls++;}})))));
 const en=render('en-US'),zh=render('zh-CN');for(const text of ['Display name','Private portrayal and knowledge','Media and voice declarations','Image specification'])assert.ok(en.includes(text),text);for(const text of ['显示名称','私有人设与知识声明','媒体与声音声明','图像创作规格'])assert.ok(zh.includes(text),text);
 const values=html=>[...html.matchAll(/\bvalue="([^"]*)"/g)].map(m=>m[1]);const textareas=html=>[...html.matchAll(/<textarea[^>]*>([\s\S]*?)<\/textarea>/g)].map(m=>m[1]);assert.deepEqual(values(zh),values(en));assert.deepEqual(textareas(zh),textareas(en));assert.equal(JSON.stringify(definition),before);assert.equal(calls,0);assert.doesNotMatch(zh,/<(?:img|video|audio)\b|\bsrc=|\bhref=/);
});


test('character library panel translates UNKNOWN and original recovery without changing requests or session state',async()=>{
 const modules=await loadCharacterForms();const {StudioI18nProvider}=modules[0],{CharacterLibraryPanel}=modules[5];const {createElement}=await import('react');const {renderToStaticMarkup}=await import('react-dom/server');const {SessionManager}=await import('../../../packages/dreamecho-client-core/src/index.ts');const {CharacterLibrary}=await import('../src/character-library.ts');
 const session=new SessionManager();session.switchSession({principalId:'bilingual-author',sessionEpoch:1,accessToken:'fixture-token'});let writes=0;const controller=new CharacterLibrary(session,{createCharacterAsset:async()=>{writes++;throw Error('lost ACK');}},{newKey:()=> 'bilingual_character_original'});controller.newCharacter();controller.edit(JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CharacterAssetDefinitionV2.json',import.meta.url),'utf8')));await controller.save();assert.equal(controller.state.phase,'unknown');const before=JSON.stringify(controller.state);
 const {createStudioLocaleStore}=await import('../src/i18n-core.ts');const store=createStudioLocaleStore({initialLocale:'en-US',storage:null});
 const render=locale=>{store.setLocale(locale);return renderToStaticMarkup(createElement(StudioI18nProvider,{store},createElement(CharacterLibraryPanel,{controller,connected:true})));};
 let en,zh;assert.doesNotThrow(()=>{en=render('en-US');zh=render('zh-CN');},'the actual panel must support deterministic bilingual rendering');
 for(const text of ['Character library','Inspect original character operation','Outcome unknown'])assert.ok(en.includes(text),text);for(const text of ['角色库','查询角色原操作','结果未知'])assert.ok(zh.includes(text),text);
 assert.ok(zh.includes(controller.state.original.idempotencyKey));assert.ok(zh.includes(controller.state.original.requestFingerprint));assert.doesNotMatch(zh,/The original character operation is unresolved/);assert.equal(JSON.stringify(controller.state),before);assert.equal(writes,1);assert.equal(session.capture().principalId,'bilingual-author');
});
