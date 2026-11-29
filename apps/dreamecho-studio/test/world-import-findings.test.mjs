import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {translate} from '../src/i18n-core.ts';
async function modules(){const hook=registerHooks({load(url,context,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{return{...await import('../src/world-import-findings.tsx').catch(()=>({})),...await import('../src/world-import-findings-i18n.ts').catch(()=>({})),...await import('../src/i18n.tsx')};}finally{hook.deregister();}}
const findings=(n=45)=>Array.from({length:n},(_,index)=>({pointer:'/field/'+index,raw:JSON.stringify('原文'+index),disposition:index<30?'mapped':index<40?'unsupported':'error',targets:index<30?['/field/'+index]:[],code:index<30?'FIELD_MAPPED':index<40?'UNKNOWN_SOURCE_FIELD':'TARGET_CONSTRAINT'}));

test('world import findings counts every status and pages without losing rows or changing source evidence',async()=>{
 const m=await modules();assert.equal(typeof m.worldImportFindingPage,'function');const rows=findings(),before=structuredClone(rows),all=[0,1,2].flatMap(page=>m.worldImportFindingPage(rows,'all',page).rows);assert.deepEqual(all,rows);assert.deepEqual(rows,before);
 const first=m.worldImportFindingPage(rows,'all',0);assert.deepEqual(first.counts,{total:45,mapped:30,unsupported:10,error:5});assert.equal(first.rows.length,20);assert.equal(first.pageCount,3);assert.equal(first.start,1);assert.equal(first.end,20);assert.equal(m.worldImportFindingPage(rows,'all',999).pageIndex,2);assert.equal(m.worldImportFindingPage(rows,'all',-1).pageIndex,0);
 const problems=m.worldImportFindingPage(rows,'problems',0);assert.equal(problems.filteredCount,15);assert.deepEqual(problems.rows,rows.slice(30));assert.equal(problems.pageCount,1);assert.equal(problems.rows[0],rows[30]);
 const bounded=findings(512);assert.deepEqual(Array.from({length:26},(_,page)=>m.worldImportFindingPage(bounded,'all',page).rows).flat(),bounded);assert.equal(m.worldImportFindingPage(bounded,'all',25).rows.length,12);assert.equal(m.worldImportFindingPage(bounded,'all',25).end,512);
});

test('world import findings renders complete escaped raw pointer targets and code without links or HTML execution',async()=>{
 const m=await modules();assert.equal(typeof m.WorldImportFindings,'function');const pointer='/长字段🌌/'+('x~/'.repeat(100)),raw='{"url":"https://example.invalid/private","html":"<script>private()</script>"}\n'+('原文'.repeat(500)),target='/source/'+('a'.repeat(200)),row={pointer,raw,disposition:'unsupported',targets:[target,''],code:'UNKNOWN_SOURCE_FIELD'},before=structuredClone(row);
 for(const locale of['en-US','zh-CN']){const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:locale},createElement(m.WorldImportFindings,{findings:[row]})));assert.ok(html.includes(pointer));assert.ok(html.includes(target));assert.ok(html.includes('UNKNOWN_SOURCE_FIELD'));assert.ok(html.includes('https://example.invalid/private'));assert.ok(html.includes('&lt;script&gt;private()&lt;/script&gt;'));assert.ok(html.includes('原文'.repeat(500)));assert.ok(!html.includes('<script>'));assert.ok(!html.includes('<a '));assert.ok(html.includes(locale==='en-US'?'Document root':'文档根节点'));}
 assert.deepEqual(row,before);
});

test('world import findings shows native filter and page controls and the complete first page',async()=>{
 const m=await modules();assert.equal(typeof m.WorldImportFindings,'function');const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:'en-US'},createElement(m.WorldImportFindings,{findings:findings()})));assert.ok(html.includes('aria-pressed="true"'));assert.ok(html.includes('Problems'));assert.ok(html.includes('Page 1 of 3'));assert.ok(html.includes('Showing 1–20 of 45'));assert.ok(html.includes('/field/19'));assert.ok(!html.includes('/field/20'));assert.match(html,/<button[^>]*disabled=""[^>]*>Previous page<\/button>/);assert.ok(html.includes('Next page'));assert.ok(html.includes('aria-label="Finding pages"'));
});

test('world import findings has literal empty and oversized states with no silently truncated report',async()=>{
 const m=await modules();assert.equal(typeof m.worldImportFindingPage,'function');const empty=m.worldImportFindingPage([],'problems',99);assert.deepEqual(empty.counts,{total:0,mapped:0,unsupported:0,error:0});assert.equal(empty.rows.length,0);assert.equal(empty.start,0);assert.equal(empty.end,0);
 const oversized=findings(513),result=m.worldImportFindingPage(oversized,'all',0);assert.equal(result.exceeded,true);assert.equal(result.counts.total,513);assert.equal(result.rows.length,0);
 for(const locale of['en-US','zh-CN']){const render=rows=>renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:locale},createElement(m.WorldImportFindings,{findings:rows})));assert.ok(render([]).includes(locale==='en-US'?'No findings.':'没有诊断项。'));assert.ok(render(oversized).includes('512'));assert.ok(!render(oversized).includes('/field/0'));}
});

test('world import findings localizes every known finite code and keeps unknown code identity separate',async()=>{
 const m=await modules();assert.ok(m.worldImportFindingsCatalog);assert.equal(typeof m.worldImportFindingCodeText,'function');for(const [key,entry]of Object.entries(m.worldImportFindingsCatalog)){const params=Object.fromEntries([...entry.en.matchAll(/\{([A-Za-z][A-Za-z0-9_]*)\}/g)].map(match=>[match[1],1]));for(const locale of['en-US','zh-CN'])assert.equal(typeof translate(m.worldImportFindingsCatalog,locale,key,params),'string');}
 for(const locale of['en-US','zh-CN'])for(const code of['FIELD_MAPPED','UNKNOWN_SOURCE_FIELD','TYPE_MISMATCH','TYPE_NULL_UNSUPPORTED','TARGET_CONSTRAINT','INTEGER_TOKEN_REQUIRED','INTEGER_RANGE','TARGET_VALIDATION_FAILED','FORMAT_AMBIGUOUS','PRIVATE_SLICE_UNSUPPORTED']){const label=m.worldImportFindingCodeText(locale,code);assert.ok(label);assert.notEqual(label,code);}assert.equal(m.worldImportFindingCodeText('zh-CN',null),'无诊断码');assert.equal(m.worldImportFindingCodeText('en-US','FUTURE_CODE'),'Additional diagnostic');
});
