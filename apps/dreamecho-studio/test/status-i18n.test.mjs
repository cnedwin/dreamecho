import test from 'node:test';import assert from 'node:assert/strict';import fs from 'node:fs';import {createRequire} from 'node:module';
import {localizeStudioStatus,studioStatusCatalog} from '../src/status-i18n.ts';
test('all fixed internal world directory draft session and API messages have explicit bilingual resources',()=>{
 const require=createRequire(new URL('../package.json',import.meta.url)),ts=require('typescript');const messages=new Set(['The action could not be completed.']);
 for(const relative of ['../src/draft-snapshots.ts','../src/content-catalog-controller.ts','../src/session.ts','../../../packages/dreamecho-ui/src/api.ts']){const file=new URL(relative,import.meta.url),tree=ts.createSourceFile(file.pathname,fs.readFileSync(file,'utf8'),ts.ScriptTarget.Latest,true);function add(n){if(!n)return;if(ts.isStringLiteral(n)||ts.isNoSubstitutionTemplateLiteral(n))messages.add(n.text);else if(ts.isConditionalExpression(n)){add(n.whenTrue);add(n.whenFalse);}}function visit(n){if(ts.isPropertyAssignment(n)&&n.name.getText(tree)==='message')add(n.initializer);if(ts.isCallExpression(n)){const name=n.expression.getText(tree);if(name.endsWith('#revision')||name.endsWith('#replace'))add(n.arguments[1]);if(name==='Error')add(n.arguments[0]);}if(ts.isNewExpression(n)){if(n.expression.getText(tree)==='Error')add(n.arguments?.[0]);if(n.expression.getText(tree)==='ApiError')add(n.arguments?.[1]);}ts.forEachChild(n,visit);}visit(tree);}
 for(const message of messages){assert.ok(Object.hasOwn(studioStatusCatalog,message),'missing internal message: '+message);assert.equal(localizeStudioStatus(message,'en-US'),message);assert.notEqual(localizeStudioStatus(message,'zh-CN'),message);}
});
test('world status language changes preserve unknown outcomes and distinguish forbidden access from erasure',()=>{
 const notlocated='Original update is not yet located. This is not proof of rollback and does not permit a new write.';assert.match(localizeStudioStatus(notlocated,'zh-CN'),/不是.*回滚/);assert.match(localizeStudioStatus(notlocated,'zh-CN'),/新.*写/);
 const forbidden=localizeStudioStatus('This session does not have permission for this workspace.','zh-CN');assert.match(forbidden,/权限/);assert.doesNotMatch(forbidden,/擦除|已过期/);
 const erased=localizeStudioStatus('Original update committed and was erased. Only its immutable receipt and revision metadata remain.','zh-CN');assert.match(erased,/已提交/);assert.match(erased,/擦除/);assert.match(erased,/不可变/);
});
test('world status uses only anchored known numeric templates and keeps their original recovery meaning',()=>{
 for(const message of ['Current draft head 1234 loaded for inspection. Local edits and unresolved originals were not replaced.','Historical revision 1234 loaded for inspection. Local edits and unresolved originals were not replaced.','Using revision 1234 as the exact baseline. Saving a new version will require its original strong tag.','Original update committed revision 1234. Later local edits were retained; local cues remain unsaved.']){const zh=localizeStudioStatus(message,'zh-CN');assert.match(zh,/1,234/);assert.doesNotMatch(zh,/loaded for inspection|Using revision|committed revision/);}
 assert.match(localizeStudioStatus('Core rejected the request (403).','zh-CN'),/403/);
});
test('world status composes only explicit known error suffix templates and never echoes arbitrary failures',()=>{
 const base='Core returned an invalid response proof.';
 for(const suffix of [' The original save is unresolved. Inspect its original key; do not send another write.',' Original save remains inspectable; no write was replayed.',' Inspect the original update only; no replacement write is allowed.',' The original update was not replayed.']){const zh=localizeStudioStatus(base+suffix,'zh-CN');assert.match(zh,/原/);assert.doesNotMatch(zh,/Core returned|was not replayed|is unresolved/);}
 for(const locale of ['en-US','zh-CN'])for(const message of ['private user text password=secret','Current draft head 1234 loaded for inspection. Local edits and unresolved originals were not replaced. EXTRA','Core rejected the request (200).']){const text=localizeStudioStatus(message,locale);assert.doesNotMatch(text,/password|EXTRA|\(200\)/);assert.match(text,locale==='zh-CN'?/无法核验/:/could not be verified/);}
 assert.equal(localizeStudioStatus('','zh-CN'),'');
});
