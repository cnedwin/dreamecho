import test from 'node:test';
import assert from 'node:assert/strict';
import * as editor from '../src/performance-policy-editor.ts';
const {newPerformancePolicyDefinition,addPerformancePolicyEntry}=editor;

test('learning selection preserves default serialization and removes the other flag',()=>{
 const d=addPerformancePolicyEntry(newPerformancePolicyDefinition(),'models'); const before=JSON.stringify(d);
 assert.equal(editor.performancePolicyLearningMode?.(d.models[0]),'none'); assert.equal(JSON.stringify(editor.setPerformancePolicyLearningMode(d,0,'none')),before);
 const relationship=editor.setPerformancePolicyLearningMode(d,0,'relationship'); assert.equal(relationship.models[0].relationshipLearningPolicy,'dreamecho.relationship_learning.public_evidence.v1');
 const persona=editor.setPerformancePolicyLearningMode(relationship,0,'persona'); assert.equal(persona.models[0].personaLearningPolicy,'dreamecho.persona_learning.public_evidence_private_output.v1'); assert.equal(Object.hasOwn(persona.models[0],'relationshipLearningPolicy'),false); assert.equal(persona.models[0].maxOutputTokens,0);
 assert.equal(editor.performancePolicyLearningMode?.(persona.models[0]),'persona'); assert.equal(JSON.stringify(editor.setPerformancePolicyLearningMode(persona,0,'none')),before);
});
test('learning requirements expose capability and output token errors without altering budgets',()=>{
 let d=addPerformancePolicyEntry(newPerformancePolicyDefinition(),'models'); d=editor.setPerformancePolicyLearningMode(d,0,'relationship'); assert.deepEqual(editor.performancePolicyLearningError(d.models[0]),['output1024']);
 d.models[0].maxOutputTokens=1024; assert.deepEqual(editor.performancePolicyLearningError(d.models[0]),[]); d=editor.setPerformancePolicyLearningMode(d,0,'persona'); assert.deepEqual(editor.performancePolicyLearningError(d.models[0]),['output2048']); d.models[0].capability='embedding'; assert.deepEqual(editor.performancePolicyLearningError(d.models[0]),['capability','output2048']); d.models[0].capability='chat_text'; d.models[0].maxOutputTokens=2048; assert.deepEqual(editor.performancePolicyLearningError(d.models[0]),[]);
});


test('learning selection renders bilingual choices and specific unmet requirements',async()=>{
 const {registerHooks}=await import('node:module'),ts=await import('typescript'),{fileURLToPath}=await import('node:url'),{readFileSync}=await import('node:fs');const hook=registerHooks({load(url,ctx,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return {format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,ctx);}});let fields,i18n;try{[fields,i18n]=await Promise.all([import('../src/performance-policy-fields.tsx'),import('../src/i18n.tsx')]);}finally{hook.deregister();}const {createElement}=await import('react'),{renderToStaticMarkup}=await import('react-dom/server');const d=editor.setPerformancePolicyLearningMode(addPerformancePolicyEntry(newPerformancePolicyDefinition(),'models'),0,'persona');d.models[0].capability='embedding';const render=locale=>renderToStaticMarkup(createElement(i18n.StudioI18nProvider,{initialLocale:locale,storage:null},createElement(fields.PerformancePolicyEntryFields,{definition:d,collection:'models',index:0,disabled:false,onChange(){},onInvalid(){},onRawEdit(){}})));const en=render('en-US'),zh=render('zh-CN');for(const text of ['No learning','Relationship learning','Story persona learning','at least 2048','Chat text capability'])assert.ok(en.includes(text),text);for(const text of ['不启用学习','关系学习','故事人格学习','至少为 2048','对话文本能力'])assert.ok(zh.includes(text),text);assert.match(en,/value="persona" selected/);assert.match(en,/aria-invalid="true"/);
});
