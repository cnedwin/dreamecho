import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { canonicalJson, turnFingerprint } from '../src/fingerprint.ts';
import * as fingerprints from '../src/fingerprint.ts';

test('explicit account setting and correction fingerprints match the canonical Unicode vectors',async()=>{
  const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
  const setting=fixture('ExplicitPreferenceSettingFingerprintInput'),correcting=fixture('ProfileCorrectionFingerprintInput');
  assert.equal(await fingerprints.explicitPreferenceSettingFingerprint(setting.request),fixture('ExplicitPreferenceSettingReceipt').requestFingerprint);assert.equal(await fingerprints.profileCorrectionFingerprint(correcting.request),fixture('ProfileCorrectionReceipt').requestFingerprint);
  assert.notEqual(await fingerprints.explicitPreferenceSettingFingerprint({...setting.request,expectedProfileRevision:1}),fixture('ExplicitPreferenceSettingReceipt').requestFingerprint);assert.notEqual(await fingerprints.profileCorrectionFingerprint({...correcting.request,reason:'inaccurate'}),fixture('ProfileCorrectionReceipt').requestFingerprint);
});

test('private draft fingerprint matches the canonical cross-language contract vector and binds locale',async()=>{
  const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
  const input=fixture('ContentDraftCreateFingerprintInput');const receipt=fixture('ContentDraftCreationReceipt');
  assert.equal(input.kind,'dreamecho.content.package.create.v1');assert.equal(await fingerprints.contentPackageRequestFingerprint(input.request),receipt.requestFingerprint);
  assert.notEqual(await fingerprints.contentPackageRequestFingerprint({...input.request,locale:'ja-JP'}),receipt.requestFingerprint);
});

test('CAS fingerprint and strong tag match the shared contract vector and bind the original precondition',async()=>{
  const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
  const input=fixture('ContentDraftUpdateFingerprintInput');const receipt=fixture('ContentDraftUpdateReceipt');
  assert.equal(await fingerprints.contentDraftUpdateFingerprint(input.packageId,input.ifMatch,input.request),receipt.requestFingerprint);
  assert.notEqual(await fingerprints.contentDraftUpdateFingerprint(input.packageId,receipt.metadata.etag,input.request),receipt.requestFingerprint);
  assert.notEqual(await fingerprints.contentDraftUpdateFingerprint('de_package_'+'4'.repeat(26),input.ifMatch,input.request),receipt.requestFingerprint);
});
test('canonical JSON uses recursive UTF-16 property ordering and ECMAScript number serialization',()=>{
  assert.equal(canonicalJson({z:[3,{b:2,a:1}],a:-0}),'{"a":0,"z":[3,{"a":1,"b":2}]}');
  assert.equal(canonicalJson({a:1e30,b:0.000001,c:4.50}),'{"a":1e+30,"b":0.000001,"c":4.5}');
});
test('ambiguous, non-JSON and malformed Unicode inputs cannot become business fingerprints',()=>{
  for(const input of [undefined,{x:undefined},NaN,Infinity,'\ud800','\udfff',{x:()=>1},[,],new Date()])assert.throws(()=>canonicalJson(input));
});
test('turn fingerprint binds target, intent and every original validated request field',async()=>{
  const request={clientMessageId:'original',expectedWorldRevision:0,priceAcceptance:{kind:'quote',acceptedQuoteId:'quote'},intent:{type:'say',text:' hello '},locale:'en-US'};
  const digest=await turnFingerprint('branch',request);
  assert.match(digest,/^sha256:[a-f0-9]{64}$/);
  assert.notEqual(digest,await turnFingerprint('other-branch',request));
  assert.notEqual(digest,await turnFingerprint('branch',{...request,intent:{type:'say',text:'hello'}}));
  assert.equal(digest,await turnFingerprint('branch',{locale:request.locale,intent:request.intent,priceAcceptance:request.priceAcceptance,expectedWorldRevision:0,clientMessageId:'original'}));
});

test('quote recovery fingerprint binds the complete original quotation request separately from its action',async()=>{
  assert.equal(typeof fingerprints.actionQuoteRequestFingerprint,'function');
  const request={action:{branchId:'branch',intent:{type:'say',text:' 雪 '},expectedWorldRevision:0}};
  const digest=await fingerprints.actionQuoteRequestFingerprint(request);
  assert.equal(digest,await fingerprints.jsonFingerprint({fingerprintVersion:'1',operationType:'quote.create',targetId:'branch',body:request}));
  assert.notEqual(digest,await fingerprints.jsonFingerprint(request.action));
  assert.notEqual(digest,await fingerprints.actionQuoteRequestFingerprint({action:{...request.action,branchId:'another'}}));
  assert.notEqual(digest,await fingerprints.actionQuoteRequestFingerprint({action:{...request.action,expectedWorldRevision:1}}));
  assert.notEqual(digest,await fingerprints.actionQuoteRequestFingerprint({action:{...request.action,intent:{type:'say',text:'雪'}}}));
  assert.equal(digest,await fingerprints.actionQuoteRequestFingerprint({action:{expectedWorldRevision:0,intent:{text:' 雪 ',type:'say'},branchId:'branch'}}));
});
test('forget account preference fingerprint matches the canonical value-free golden vector',async()=>{
  const {explicitPreferenceForgetFingerprint}=await import('../src/fingerprint.ts');const request=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/ExplicitPreferenceForgetRequest.json',import.meta.url),'utf8'));assert.equal(await explicitPreferenceForgetFingerprint(request),'sha256:3317777fce1be0b4d01d851c8e88d6914841f0110d4b4a4af83414979979aecf');for(const changed of [{...request,expectedProfileRevision:3},{...request,factId:'de_fact_'+'4'.repeat(26)}])assert.notEqual(await explicitPreferenceForgetFingerprint(changed),'sha256:3317777fce1be0b4d01d851c8e88d6914841f0110d4b4a4af83414979979aecf');
});
