import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {previewDreamEchoCharacterImport} from '../src/character-import-preview.ts';
const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
const [{CharacterImportPreviewReport},{StudioI18nProvider}]=await Promise.all([import('../src/character-import-panel.tsx'),import('../src/i18n.tsx')]);hook.deregister();
test('UGC unmapped media identifiers show honest actionable guidance in Chinese and English',async()=>{
 const source=JSON.stringify({basic:{name:'M',publicIntro:'D'},image:{mainAssetId:'old_image',liveAssetId:'old_video'},voice:{clonedVoiceId:'old_voice',openingAudioAssetId:'old_audio'}});const p=await previewDreamEchoCharacterImport(source,'wishhh_ugc');assert.ok(p.findings.some(f=>f.pointer==='/image/mainAssetId'&&f.disposition==='preserved'));
 for(const [locale,expected]of [['en-US',['Private material library','portrait','motion','voice_sample','not automatically authorized']],['zh-CN',['私有素材库','portrait','motion','voice_sample','不会自动获得授权']]]){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement(CharacterImportPreviewReport,{preview:p})));for(const text of expected)assert.ok(html.includes(text),text);}
});
test('empty UGC media IDs do not trigger re-selection guidance',async()=>{
 const p=await previewDreamEchoCharacterImport(JSON.stringify({basic:{name:'M',publicIntro:'D'},image:{mainAssetId:'',liveAssetId:''},voice:{clonedVoiceId:'',openingAudioAssetId:''}}),'wishhh_ugc');const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:'en-US',storage:null},createElement(CharacterImportPreviewReport,{preview:p})));assert.doesNotMatch(html,/not automatically authorized/);
});
