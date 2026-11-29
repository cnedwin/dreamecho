import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
const [{CharacterImportAdoptButton},{StudioI18nProvider}]=await Promise.all([import('../src/character-import-panel.tsx'),import('../src/i18n.tsx')]);hook.deregister();
test('adoption button labels the actual candidate version in both languages',()=>{
 assert.equal(typeof CharacterImportAdoptButton,'function');for(const [locale,lead] of [['en-US','Adopt as new local V'],['zh-CN','采用为全新本地 V']])for(const version of ['3','4','5']){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement(CharacterImportAdoptButton,{candidate:{schemaVersion:version},disabled:false,onAdopt(){}})));assert.ok(html.includes(lead+version),html);}
 for(const locale of ['en-US','zh-CN']){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale,storage:null},createElement(CharacterImportAdoptButton,{candidate:null,disabled:true,onAdopt(){}})));assert.match(html,/disabled/);assert.doesNotMatch(html,/V[345]/);}
});
