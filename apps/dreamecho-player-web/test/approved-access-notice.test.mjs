import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
let Notice;
async function render(patch={}){
 if(!Notice){const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-player-web/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{Notice=(await import('../src/approved-access-notice.tsx')).ApprovedAccessNotice;}finally{hook.deregister();}}
 let calls=0;const html=renderToStaticMarkup(createElement(Notice,{opened:true,hasAccess:false,busy:false,locale:'en-US',onRefresh:()=>calls++,...patch}));assert.equal(calls,0,'render must never renew access, enter a world or dispatch a turn');return html;
}
test('expired approved access offers only a read renewal in both languages',async()=>{for(const locale of ['en-US','zh-CN']){const html=await render({locale});assert.match(html,/role="status"/);assert.equal((html.match(/<button/g)||[]).length,1);assert.ok(html.includes(locale==='en-US'?'Refresh story access':'刷新故事访问权'));assert.ok(!html.includes('disabled=""'));}});
test('in-flight renewal disables the duplicate read',async()=>{assert.match(await render({busy:true}),/<button[^>]*disabled=""/);});
test('active access, unopened and pending worlds have no renewal notice',async()=>{for(const patch of [{hasAccess:true},{opened:false}])assert.equal(await render(patch),'');});
