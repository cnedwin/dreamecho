import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {canonicalJson,jsonFingerprint} from '../src/fingerprint.ts';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi,ApiError} from '../src/api.ts';

let codec={};
try{codec=await import('../src/performance-quotes.ts');}
catch(error){if(error.code!=='ERR_MODULE_NOT_FOUND'||!error.message.includes('performance-quotes.ts'))throw error;}
function fn(name){assert.equal(typeof codec[name],'function','Missing performance quote boundary: '+name);return codec[name];}
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const quoted=suffix=>fixture('PerformanceRetailQuoteWriteResultV1'+suffix);
const request=suffix=>fixture('CreatePerformanceRetailQuoteRequest'+suffix);
const query=suffix=>fixture('PerformanceRetailQuoteOriginalReadQueryV1'+suffix);
const role=suffix=>suffix==='AuthorZero'?'AUTHOR':'PLAYER';
const encoder=new TextEncoder();
const principal='de_principal_'+'1'.repeat(26);
function session(owner=principal){const value=new SessionManager();value.switchSession({principalId:owner,sessionEpoch:0,accessToken:'quote-test-token'});return value;}
function reply(value,status=200,headers={}){return new Response(canonicalJson(value),{status,headers:{'Content-Type':'application/json','Cache-Control':'no-store',...headers}});}
function method(api,name){assert.equal(typeof api[name],'function','Missing quote API method '+name);return api[name].bind(api);}
function proof(suffix){return {...query(suffix),request:request(suffix)};}
async function cohere(value){
  const {quote,receipt}=value,terms=quote.terms,price=terms.price;
  terms.entitlement.supportHash=await jsonFingerprint(terms.entitlement.supportingPeriods);
  price.priceVersion=await jsonFingerprint({kind:'dreamecho.commerce.performance.retail_price.v1',creditUnit:'dreamecho_credit',displayUnit:'diamond',creditUnitsPerDisplayUnit:'1',selection:terms.task.selection,quantity:1,retailBaseUnits:price.retailBaseUnits});
  const quota=terms.quota;quota.quotaVersion=await jsonFingerprint({evaluatedAt:quota.evaluatedAt,windows:quota.windows,freeBasisVersion:quota.freeBasisVersion});
  quote.metadata.contentHash=await jsonFingerprint(terms);
  const metadata=quote.metadata;metadata.etag='"dreamecho-performance-quote-'+(await jsonFingerprint({quoteId:metadata.quoteId,contentHash:metadata.contentHash,issuedAt:metadata.issuedAt,expiresAt:metadata.expiresAt})).slice(7)+'"';
  receipt.quoteContentHash=metadata.contentHash;receipt.quoteId=metadata.quoteId;receipt.ownerScopeHash=terms.ownerScopeHash;
  const rebuilt={ownerScopeHash:terms.ownerScopeHash,catalogTag:terms.catalogTag,preferenceTag:terms.preferenceTag,entitlementRevision:terms.entitlement.entitlementRevision,task:terms.task};
  receipt.requestFingerprint=await jsonFingerprint({kind:'dreamecho.commerce.'+receipt.operationType+'.v1',request:rebuilt});
  return value;
}

test('performance quote canonical free paid and author zero originals verify every public hash without mutation',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const suffix of ['','Paid','AuthorZero']){
    const value=quoted(suffix),expected=structuredClone(value);
    assert.deepEqual(await decode(value,proof(suffix)),expected);
    assert.deepEqual(await fn('decodePerformanceRetailQuote')(value.quote,{ownerScopeHash:value.receipt.ownerScopeHash,role:role(suffix)}),value.quote);
    const fingerprint=fn(suffix==='AuthorZero'?'authoringPerformanceRetailQuoteCreateFingerprint':'performanceRetailQuoteCreateFingerprint');
    assert.equal(await fingerprint(request(suffix)),value.receipt.requestFingerprint);
    const output=await decode(value,query(suffix));output.quote.terms.price.chargeUnits='7';assert.deepEqual(value,expected);
  }
  assert.equal(quoted('Paid').quote.terms.price.chargeUnits,'999999999999999999');
});

test('performance quote request validates all nine capability parameter and actual role purpose combinations',()=>{
  const validate=fn('validatePerformanceRetailQuoteRequest');
  const index=JSON.parse(readFileSync(new URL('../../../contracts/examples/index.json',import.meta.url),'utf8'));
  const cases=index.cases.filter(item=>item.schema==='#/$defs/PerformanceRetailTaskV1'&&item.valid);
  assert.equal(new Set(cases.map(item=>fixture(item.name).selection.capability)).size,9);
  for(const item of cases){const body=request('');body.task=fixture(item.name);const purpose=body.task.purpose.kind==='account_generation'?'AUTHOR':'PLAYER';assert.deepEqual(validate(body,purpose),body);assert.throws(()=>validate(body,purpose==='AUTHOR'?'PLAYER':'AUTHOR'));}
  for(const locale of ['en','de','zh-Hans-CN','es-419']){const body=request('');body.task.purpose.locale=locale;assert.deepEqual(validate(body,'PLAYER'),body);}
  for(const mutate of [v=>v.task.parameters={kind:'image',width:512,height:512},v=>v.task.quantity=2,v=>v.task.selection.modeKey=null,v=>v.task.selection.capability='director_text']){const body=request('');mutate(body);assert.throws(()=>validate(body,'PLAYER'));}
});

test('performance quote closed requests and queries reject omissions unknown fields and cross family targets',()=>{
  const validate=fn('validatePerformanceRetailQuoteRequest'),original=fn('validatePerformanceRetailQuoteOriginalQuery');
  for(const suffix of ['','AuthorZero']){
    const body=request(suffix);for(const key of Object.keys(body)){const invalid=structuredClone(body);delete invalid[key];assert.throws(()=>validate(invalid,role(suffix)));}
    assert.throws(()=>validate({...body,providerOptions:{}},role(suffix)));
    const frame=query(suffix);assert.deepEqual(original(frame,role(suffix)),frame);
    for(const key of Object.keys(frame)){const invalid=structuredClone(frame);delete invalid[key];assert.throws(()=>original(invalid,role(suffix)));}
    assert.throws(()=>original({...frame,request:{}},role(suffix)));
    assert.throws(()=>original(frame,role(suffix)==='PLAYER'?'AUTHOR':'PLAYER'));
  }
});

test('performance quote rejects exact decimal and retail classification mismatches even with coherent hashes',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const mutate of [v=>v.quote.terms.price.retailBaseUnits='1\n',v=>v.quote.terms.price.retailBaseUnits='1000000000000000000',v=>v.quote.terms.price.chargeUnits=0,v=>v.quote.terms.price.chargeUnits='9',v=>v.quote.terms.price.creditUnit='USD',v=>v.quote.terms.price.creditUnitsPerDisplayUnit='2']){const body=quoted('');mutate(body);await assert.rejects(()=>decode(body));}
  for(const [suffix,mutate] of [['Paid',v=>v.quote.terms.price.chargeUnits='0'],['AuthorZero',v=>v.quote.terms.price.chargeKind='free_allowance'],['',v=>v.quote.terms.price.chargeKind='retail_zero']]){const body=quoted(suffix);mutate(body);await cohere(body);await assert.rejects(()=>decode(body));}
});

test('performance quote checks two quota windows hard capacity one whole free candidate and zero price no free usage',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const mutate of [v=>v.quote.terms.quota.windows.reverse(),v=>v.quote.terms.quota.windows[1]=v.quote.terms.quota.windows[0],v=>v.quote.terms.quota.windows[0].hardRemaining=0,v=>v.quote.terms.quota.windows[0].freeRemaining=0,v=>v.quote.terms.quota.freeBasisVersion=null,v=>v.quote.terms.quota.windows.forEach(w=>w.freeRemaining=null)]){const body=quoted('');mutate(body);await cohere(body);await assert.rejects(()=>decode(body));}
  const free=quoted('');free.quote.terms.quota.windows[1].freeRemaining=null;await cohere(free);assert.deepEqual(await decode(free),free);
  const paid=quoted('Paid');paid.quote.terms.quota.freeBasisVersion='sha256:'+'a'.repeat(64);paid.quote.terms.quota.windows[0].freeRemaining=0;await cohere(paid);assert.deepEqual(await decode(paid),paid);
  paid.quote.terms.quota.windows[0].freeRemaining=1;await cohere(paid);await assert.rejects(()=>decode(paid));
  const zero=quoted('AuthorZero');zero.quote.terms.quota.freeBasisVersion='sha256:'+'a'.repeat(64);await cohere(zero);await assert.rejects(()=>decode(zero));
});

test('performance quote exact nanosecond expiry and UTC calendar windows never round or cross review deadline',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const mutate of [v=>v.quote.metadata.expiresAt=v.quote.metadata.issuedAt,v=>v.quote.metadata.expiresAt='2026-10-31T12:02:00.000000001Z',v=>v.quote.terms.quota.windows[0].endsAt='2026-11-01T00:00:00.000000001Z',v=>v.quote.terms.quota.evaluatedAt='2026-10-31T12:00:00.000000001Z']){const body=quoted('');mutate(body);await cohere(body);await assert.rejects(()=>decode(body));}
  const mixed=quoted('');mixed.quote.metadata.issuedAt='2026-10-31T12:00:00.123Z';mixed.quote.terms.quota.evaluatedAt='2026-10-31T12:00:00.123000000Z';mixed.quote.metadata.expiresAt='2026-10-31T12:02:00.123Z';await cohere(mixed);assert.deepEqual(await decode(mixed),mixed);
  mixed.quote.metadata.expiresAt='2026-10-31T12:02:00.123000001Z';await cohere(mixed);await assert.rejects(()=>decode(mixed));
});

test('performance quote sanitized support witnesses are bounded active exact and cover every required mode',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const mutate of [v=>v.quote.terms.entitlement.supportingPeriods=[],v=>v.quote.terms.entitlement.supportingPeriods.push(v.quote.terms.entitlement.supportingPeriods[0]),v=>v.quote.terms.entitlement.supportingPeriods[0].benefitsAvailable=false,v=>v.quote.terms.entitlement.supportingPeriods[0].state='scheduled',v=>v.quote.terms.entitlement.supportingPeriods[0].grantedModeKeys=['soul_mate'],v=>v.quote.terms.entitlement.requiredModeKeys=[],v=>v.quote.terms.entitlement.validUntil=null,v=>v.quote.terms.entitlement.supportingPeriods[0].issuerPrincipalId=principal]){const body=quoted('');mutate(body);await cohere(body);await assert.rejects(()=>decode(body));}
});

test('performance quote original reconstructs fingerprint instead of trusting a matching forged caller query',async()=>{
  const decode=fn('decodePerformanceRetailQuoteOriginal');
  for(const suffix of ['','Paid','AuthorZero']){
    const body=quoted(suffix),frame=query(suffix);assert.deepEqual(await decode(body,frame,role(suffix)),body);
    body.receipt.requestFingerprint='sha256:'+'0'.repeat(64);frame.requestFingerprint=body.receipt.requestFingerprint;
    await assert.rejects(()=>decode(body,frame,role(suffix)));
  }
});

test('performance quote receipt binds quote identity scope family strong tag and the captured full request',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const mutate of [v=>v.receipt.quoteId='de_perfquote_'+'9'.repeat(26),v=>v.receipt.ownerScopeHash='sha256:'+'e'.repeat(64),v=>v.receipt.targetId='authoring-performance-quotes',v=>v.quote.metadata.etag='W/'+v.quote.metadata.etag,v=>v.quote.terms.price.priceVersion='sha256:'+'a'.repeat(64),v=>v.quote.terms.quota.quotaVersion='sha256:'+'a'.repeat(64),v=>v.quote.terms.entitlement.supportHash='sha256:'+'a'.repeat(64)]){const body=quoted('');mutate(body);await assert.rejects(()=>decode(body,proof('')));}
  const body=quoted(''),captured=proof('');captured.request.task.parameters.maxOutputTokens=2;await assert.rejects(()=>decode(body,captured));
});

test('performance quote decoding detaches both source and original proof before asynchronous hashes',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite'),body=quoted(''),expected=structuredClone(body),captured=proof('');
  const pending=decode(body,captured);body.quote.terms.task.quantity=2;captured.ownerScopeHash='changed';captured.request.task.parameters.maxOutputTokens=1;
  assert.deepEqual(await pending,expected);
});

test('performance quote raw admission rejects duplicate decoded keys lossy numbers malformed scalar BOM and strict budgets',()=>{
  const parse=fn('parsePerformanceQuoteJson');
  for(const raw of ['{"x":1,"\\u0078":2}','\ufeff{}','{"x":"\\ud800"}','{"x":1.00000000000000001}','{"x":9007199254740991.1}','{"x":1e10000}','{"x":1e-10000}','['.repeat(25)+'0'+']'.repeat(25)])assert.throws(()=>parse(raw),raw);
  for(const raw of ['{"x":1.0}','{"x":1e3}','{"x":9007199254740991}','{"x":"é é 🌌"}'])assert.deepEqual(parse(raw),JSON.parse(raw));
  assert.throws(()=>parse('{"x":"'+'x'.repeat(65536)+'"}'));
});

test('performance quote public raw readers reject unbounded or invalid caller supplied limits',async()=>{
  const parse=fn('parsePerformanceQuoteJson'),read=fn('readPerformanceQuoteJson');
  for(const limit of [Infinity,NaN,-1,0,1048577]){
    assert.throws(()=>parse('{}',limit));
    await assert.rejects(()=>read(new Response('{}'),new AbortController().signal,()=>{},limit));
  }
  assert.deepEqual(parse('{}',2),{});
});

test('performance quote direct callers cannot execute getters inherit fields hide extensions or exceed traversal bounds',()=>{
  const validate=fn('validatePerformanceRetailQuoteRequest');let reads=0;
  const accessor=request('');Object.defineProperty(accessor.task,'quantity',{get(){reads++;return 1;},enumerable:true});assert.throws(()=>validate(accessor,'PLAYER'));assert.equal(reads,0);
  const inherited=Object.assign(Object.create({privateRoute:'secret'}),request(''));assert.throws(()=>validate(inherited,'PLAYER'));
  const hidden=request('');Object.defineProperty(hidden,'privateRoute',{value:'secret'});assert.throws(()=>validate(hidden,'PLAYER'));
  const huge=request('');huge.extra='x'.repeat(300000);assert.throws(()=>validate(huge,'PLAYER'));
});

test('performance quote public proof rejects every execution flag and private routing or provider field',async()=>{
  const decode=fn('decodePerformanceRetailQuoteWrite');
  for(const mutate of [v=>v.quote.reservesFunds=true,v=>v.quote.reservesQuota=true,v=>v.quote.authorizesExecution=true,v=>v.quote.terms.privateSourcePolicy={},v=>v.quote.terms.price.providerCostUpperBound='0',v=>v.quote.terms.task.parameters.model='supplier',v=>v.quote.terms.task.purpose.instanceId='de_instance_'+'0'.repeat(26)]){const body=quoted('');mutate(body);await assert.rejects(()=>decode(body));}
});

test('performance quote not located metadata is closed read only absence rather than retry authority',async()=>{
  const decode=fn('decodePerformanceRetailQuoteOriginal');
  assert.deepEqual(await decode({kind:'not_located'},query(''),'PLAYER'),{kind:'not_located'});
  await assert.rejects(()=>decode({kind:'not_located',authorizesRetry:true},query(''),'PLAYER'));
  await assert.rejects(()=>decode({kind:'not_located'},query('AuthorZero'),'PLAYER'));
});

test('performance quote five API methods use exact routes roles headers limits and no acceptance or media fetch',async()=>{
  fn('decodePerformanceRetailQuoteWrite');const calls=[],state=fixture('CustomerPerformanceAccountStateV1'),manager=session(state.body.principalId);
  const responses=[reply(quoted(''),201),reply(quoted('')),reply(quoted('AuthorZero'),201),reply(quoted('AuthorZero')),reply(state)];
  const api=new FetchDreamEchoApi(manager,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{calls.push({url,init});return responses.shift();}});
  await method(api,'createPerformanceRetailQuote')(request(''),query('').idempotencyKey);
  await method(api,'readOriginalPerformanceRetailQuote')(query(''));
  await method(api,'createAuthoringPerformanceRetailQuote')(request('AuthorZero'),query('AuthorZero').idempotencyKey);
  await method(api,'readOriginalAuthoringPerformanceRetailQuote')(query('AuthorZero'));
  await method(api,'getAuthoringPerformanceAccountState')();
  assert.deepEqual(calls.map(c=>c.url.split('/api/dreamecho/v1/')[1]),['performance-quotes','performance-quote-original-read-queries','authoring-performance-quotes','authoring-performance-quote-original-read-queries','authoring-performance-account']);
  assert.deepEqual(calls.map(c=>c.init.method),['POST','POST','POST','POST','GET']);
  for(const [i,call]of calls.entries()){assert.equal(call.init.headers['If-Match'],undefined);assert.equal(call.init.headers['Idempotency-Key'],[0,2].includes(i)?query(i===2?'AuthorZero':'').idempotencyKey:undefined);assert.equal(call.init.redirect,'error');assert.equal(call.init.credentials,'omit');}
  assert.equal(calls.length,5);
});

test('performance quote API rejects wrong family malformed key and request before any network dispatch',async()=>{
  fn('validatePerformanceRetailQuoteRequest');let calls=0;const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return reply({});}});
  for(const action of [()=>method(api,'createPerformanceRetailQuote')(request('AuthorZero'),query('').idempotencyKey),()=>method(api,'createAuthoringPerformanceRetailQuote')(request(''),query('').idempotencyKey),()=>method(api,'createPerformanceRetailQuote')(request(''),'bad'),()=>method(api,'readOriginalPerformanceRetailQuote')(query('AuthorZero'))])await assert.rejects(async()=>action());
  assert.equal(calls,0);
});

test('performance quote API rejects invalid success status headers or proof without retrying',async()=>{
  fn('decodePerformanceRetailQuoteWrite');
  for(const response of [reply(quoted(''),200),reply(quoted(''),201,{'Cache-Control':'public'}),reply(quoted(''),201,{'Content-Type':'text/plain'}),reply({...quoted(''),extra:true},201)]){
    let calls=0;const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return response;}});
    await assert.rejects(()=>method(api,'createPerformanceRetailQuote')(request(''),query('').idempotencyKey),error=>error instanceof ApiError&&error.kind==='invalid_response');assert.equal(calls,1);
  }
});

test('performance quote finite unknown outcome problem is sanitized and never resubmits original write',async()=>{
  fn('decodePerformanceQuoteProblem');let calls=0;
  const problem={type:'urn:dreamecho:problem:quote-unavailable',title:'private upstream details',status:503,errorCode:'DREAMECHO_OPERATION_UNKNOWN_OUTCOME',requestId:'de_request_'+'0'.repeat(26),retryable:false,details:{}};
  const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return reply(problem,503);}});
  await assert.rejects(()=>method(api,'createPerformanceRetailQuote')(request(''),query('').idempotencyKey),error=>error instanceof ApiError&&error.kind==='unavailable'&&error.performanceQuoteCode===problem.errorCode&&!error.message.includes('private'));
  assert.equal(calls,1);
  assert.throws(()=>codec.decodePerformanceQuoteProblem({...problem,retryable:true},503));
  assert.throws(()=>codec.decodePerformanceQuoteProblem({...problem,errorCode:'DREAMECHO_PERFORMANCE_QUOTE_INVALID'},503));
});

test('performance quote source failures preserve exact finite codes and closed private details',async()=>{
  const decode=fn('decodePerformanceQuoteProblem');
  const base={type:'urn:dreamecho:problem:source-unavailable',title:'Source unavailable',requestId:'de_request_'+'0'.repeat(26),retryable:false};
  for(const [errorCode,status,details]of [
    ['DREAMECHO_WORLD_REVISION_CONFLICT',409,{}],
    ['DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE',409,{reason:'private_playtest_unavailable'}],
    ['DREAMECHO_PRIVATE_PLAYTEST_LIMIT',409,{reason:'private_playtest_limit',limit:'accepted_turns',maximum:16}],
    ['DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT',422,{reason:'private_playtest_unsupported_content',violation:'locale'}],
  ]){
    const problem={...base,status,errorCode,details};assert.equal(decode(problem,status),errorCode);
    let calls=0;const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return reply(problem,status,{'Content-Type':'application/problem+json'});}});
    await assert.rejects(()=>method(api,'createPerformanceRetailQuote')(request(''),query('').idempotencyKey),error=>error instanceof ApiError&&error.kind===(status===409?'conflict':'rejected')&&error.performanceQuoteCode===errorCode);
    assert.equal(calls,1);
    assert.throws(()=>decode({...problem,details:{...details,privateSource:'hidden'}},status));
    assert.throws(()=>decode({...problem,retryable:true},status));
  }
  for(const [errorCode,status,details]of [
    ['DREAMECHO_PRIVATE_PLAYTEST_FUTURE',409,{}],
    ['DREAMECHO_PRIVATE_PLAYTEST_ETAG_CONFLICT',412,{reason:'private_playtest_etag_conflict'}],
    ['DREAMECHO_PRIVATE_PLAYTEST_LIMIT',409,{reason:'private_playtest_limit',limit:'accepted_turns',maximum:17}],
    ['DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT',422,{reason:'private_playtest_unsupported_content',violation:'private_field'}],
  ])assert.throws(()=>decode({...base,status,errorCode,details},status));
});

test('performance quote session replacement fences late response before any proof is adopted',async()=>{
  fn('decodePerformanceRetailQuoteWrite');const manager=session();let release;let calls=0;
  const api=new FetchDreamEchoApi(manager,{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return new Promise(resolve=>release=resolve);}});
  const pending=method(api,'createPerformanceRetailQuote')(request(''),query('').idempotencyKey);
  while(!release)await new Promise(resolve=>setImmediate(resolve));
  manager.switchSession({principalId:principal,sessionEpoch:1,accessToken:'new-token'});release(reply(quoted(''),201));
  await assert.rejects(()=>pending,error=>error instanceof ApiError&&error.kind==='authentication');assert.equal(calls,1);
});

test('performance quote streamed raw reader cancels over budget and zeroes all received buffers',async()=>{
  const read=fn('readPerformanceQuoteJson');
  const good=encoder.encode(canonicalJson(quoted(''))),signal=new AbortController();
  const response=new Response(new ReadableStream({start(controller){controller.enqueue(good);controller.close();}}));
  assert.deepEqual(await read(response,signal.signal,()=>{}),quoted(''));assert.ok(good.every(value=>value===0));
  const bad=new Uint8Array([0xc3,0x28]);const malformed=new Response(new ReadableStream({start(controller){controller.enqueue(bad);controller.close();}}));
  await assert.rejects(()=>read(malformed,signal.signal,()=>{}));assert.ok(bad.every(value=>value===0));
  let cancelled=false;const excessive=new Uint8Array(65537).fill(91);const oversized=new Response(new ReadableStream({start(controller){controller.enqueue(excessive);},cancel(){cancelled=true;}}));
  await assert.rejects(()=>read(oversized,signal.signal,()=>{}));assert.equal(cancelled,true);assert.ok(excessive.every(value=>value===0));
});
