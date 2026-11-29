import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {canonicalJson,jsonFingerprint} from '../src/fingerprint.ts';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi,ApiError} from '../src/api.ts';

let codec={};
try{codec=await import('../src/performance-generations.ts');}
catch(error){if(error.code!=='ERR_MODULE_NOT_FOUND'||!error.message.includes('performance-generations.ts'))throw error;}
const fn=name=>{assert.equal(typeof codec[name],'function','Missing AUTHOR generation boundary '+name);return codec[name];};
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const write=()=>fixture('PerformanceAdmissionWriteResultV1');
const request=()=>fixture('CreateAuthoringPerformanceOperationRequestV1');
const query=()=>fixture('PerformanceAdmissionOriginalReadQueryV1');
const proof=(suffix='')=>({admission:fixture('PerformanceAdmissionWriteResultV1'+suffix).admission});
const terminalQuery=()=>fixture('PerformanceTerminalOriginalReadQueryV1');
const cancelQuery=()=>fixture('PerformanceCancellationOriginalReadQueryV1');
const resultQuery=()=>fixture('PerformanceAuthorResultBodyReadQueryV1');
const key=query().idempotencyKey;
const encoder=new TextEncoder();
const principal=fixture('CustomerPerformanceAccountStateV1').body.principalId;
const session=()=>{const manager=new SessionManager();manager.switchSession({principalId:principal,sessionEpoch:0,accessToken:'generation-test-token'});return manager;};
const response=(value,status=200,headers={})=>new Response(canonicalJson(value),{status,headers:{'Content-Type':'application/json','Cache-Control':'no-store',...headers}});
const method=(api,name)=>{assert.equal(typeof api[name],'function','Missing generation API '+name);return api[name].bind(api);};
const retag=async(value,prefix)=>{value.metadata.contentHash=await jsonFingerprint(value.body);value.metadata.tag='"'+prefix+'-'+value.metadata.contentHash.slice(7)+'"';return value;};
async function priced(kind){
  const value=write(),body=value.admission.body,quote=body.quote,price=quote.terms.price,quota=quote.terms.quota,free=kind==='free_allowance';
  price.retailBaseUnits='9007199254740993';price.chargeKind=kind;price.chargeUnits=free?'0':price.retailBaseUnits;
  price.priceVersion=await jsonFingerprint({kind:'dreamecho.commerce.performance.retail_price.v1',creditUnit:'dreamecho_credit',displayUnit:'diamond',creditUnitsPerDisplayUnit:'1',selection:quote.terms.task.selection,quantity:1,retailBaseUnits:price.retailBaseUnits});
  quota.freeBasisVersion='sha256:'+'a'.repeat(64);quota.windows[0].freeRemaining=free?1:0;quota.windows[1].freeRemaining=null;
  quota.quotaVersion=await jsonFingerprint({evaluatedAt:quota.evaluatedAt,windows:quota.windows,freeBasisVersion:quota.freeBasisVersion});
  quote.metadata.contentHash=await jsonFingerprint(quote.terms);quote.metadata.etag='"dreamecho-performance-quote-'+(await jsonFingerprint(Object.fromEntries(['quoteId','contentHash','issuedAt','expiresAt'].map(key=>[key,quote.metadata[key]])))).slice(7)+'"';
  body.binding.acceptance.quoteTag=quote.metadata.etag;body.binding.acceptance.priceVersion=price.priceVersion;
  body.funding.money.reservedUnits=body.funding.money.heldUnits=price.chargeUnits;body.funding.quota.freeBasisVersion=quota.freeBasisVersion;
  body.funding.quota.windows.forEach(window=>window.freeHeld=free?1:0);
  await retag(value.admission,'de-perfadmit-v1');
  value.receipt.admissionContentHash=value.admission.metadata.contentHash;value.receipt.admissionTag=value.admission.metadata.tag;
  value.receipt.requestFingerprint=await jsonFingerprint({kind:'dreamecho.authoring_performance_operation.create.v1',targetId:'authoring-performance-operations',request:Object.fromEntries(['ownerScopeHash','clientMessageId','acceptance','task'].map(key=>[key,body.binding[key]]))});
  const terminal=fixture('PerformanceTerminalV1');terminal.body.admissionContentHash=value.admission.metadata.contentHash;terminal.body.admissionRequestFingerprint=value.receipt.requestFingerprint;
  terminal.body.funding=structuredClone(body.funding);terminal.body.funding.phase='COMMITTED';terminal.body.funding.money.heldUnits='0';terminal.body.funding.money.capturedUnits=price.chargeUnits;
  terminal.body.funding.quota.windows.forEach(window=>{window.hardHeld=0;window.hardUsed=1;window.freeHeld=0;window.freeUsed=free?1:0;});
  await retag(terminal,'de-perfterm-v1');return {value,terminal};
}

test('AUTHOR generation captures exact typed input and reviewed quote before asynchronous original fingerprint',async()=>{
  const input=request(),quote=write().admission.body.quote,expected=structuredClone(input);
  assert.deepEqual(fn('validateAuthoringPerformanceOperationRequest')(input),input);
  const pending=fn('authoringPerformanceOperationFingerprint')(input,quote);
  input.input.instruction='changed';quote.terms.task.inputHash='sha256:'+'f'.repeat(64);
  assert.equal(await pending,query().requestFingerprint);
  assert.notEqual(canonicalJson(input),canonicalJson(expected));
  const bad=request();bad.input.instruction='not quoted';await assert.rejects(()=>codec.authoringPerformanceOperationFingerprint(bad,write().admission.body.quote));
});

test('AUTHOR generation active closed request excludes media world providers and inherited or getter fields',()=>{
  const validate=fn('validateAuthoringPerformanceOperationRequest');
  for(const input of [{kind:'voice_clone',transcript:''},{kind:'world_turn',intent:{type:'say',text:'x'}},{kind:'author_instruction',instruction:'',referenceSources:[]}])assert.throws(()=>validate({...request(),input}));
  assert.throws(()=>validate({...request(),provider:{}}));
  let reads=0;const getter=request();Object.defineProperty(getter.input,'instruction',{get(){reads++;return 'x';},enumerable:true});assert.throws(()=>validate(getter));assert.equal(reads,0);
  assert.throws(()=>validate(Object.assign(Object.create({secret:true}),request())));
  const hidden=request();Object.defineProperty(hidden,'extra',{value:'hidden'});assert.throws(()=>validate(hidden));
});

test('AUTHOR generation original receipt reconstructs bodyless metadata fingerprint and every admission link',async()=>{
  for(const suffix of ['','Tags','Aborted']){
    const value=fixture('PerformanceAdmissionWriteResultV1'+suffix),source=structuredClone(value);
    const decoded=await fn('decodePerformanceAdmissionWrite')(value);
    assert.deepEqual(decoded,source);assert.deepEqual(value,source);
    assert.equal(Object.hasOwn(decoded.admission.body.binding,'input'),false);
    decoded.admission.body.binding.task.quantity=2;assert.deepEqual(value,source);
  }
  const value=write(),frame=query();value.receipt.requestFingerprint=frame.requestFingerprint='sha256:'+'f'.repeat(64);
  await assert.rejects(()=>fn('decodePerformanceAdmissionOriginal')({kind:'located',original:value},frame));
  const body=write();body.admission.body.binding.clientMessageId='de_message_'+'0'.repeat(26);await retag(body.admission,'de-perfadmit-v1');await assert.rejects(()=>codec.decodePerformanceAdmissionWrite(body));
});

test('AUTHOR generation captured request and reviewed quote cannot be replaced by coherently changed response',async()=>{
  const decode=fn('decodePerformanceAdmissionWrite'),value=write();
  assert.deepEqual(await decode(value,{...query(),request:request(),quote:write().admission.body.quote}),value);
  const wrong=request();wrong.input.instruction='changed';await assert.rejects(()=>decode(value,{...query(),request:wrong,quote:write().admission.body.quote}));
  const wrongQuote=write().admission.body.quote;wrongQuote.metadata.quoteId='de_perfquote_'+'9'.repeat(26);await assert.rejects(()=>decode(value,{...query(),request:request(),quote:wrongQuote}));
});

test('AUTHOR generation originals are exact closed read-only absence and cannot cross PLAYER family',async()=>{
  assert.deepEqual(await fn('decodePerformanceAdmissionOriginal')({kind:'not_located'},query()),{kind:'not_located'});
  await assert.rejects(()=>codec.decodePerformanceAdmissionOriginal({kind:'not_located',canRetry:true},query()));
  assert.throws(()=>fn('validatePerformanceAdmissionOriginalQuery')({...query(),operationType:'performance_turn.create'}));
  assert.throws(()=>codec.validatePerformanceAdmissionOriginalQuery({...query(),request:{}}));
});

test('AUTHOR generation full terminal proof requires captured admission and preserves exact original funding and windows',async()=>{
  const decode=fn('decodePerformanceTerminal');
  for(const suffix of ['','Aborted']){
    const terminal=fixture('PerformanceTerminalV1'+suffix);assert.deepEqual(await decode(terminal,proof(suffix)),terminal);
    await assert.rejects(()=>decode(terminal));
    const bad=structuredClone(terminal);bad.body.funding.money.heldUnits='1';await retag(bad,'de-perfterm-v1');await assert.rejects(()=>decode(bad,proof(suffix)));
    const shifted=structuredClone(terminal);shifted.body.funding.quota.windows[0].startsAt='2026-11-01T00:00:00Z';await retag(shifted,'de-perfterm-v1');await assert.rejects(()=>decode(shifted,proof(suffix)));
  }
});

test('AUTHOR generation zero charge never consumes free counters or invents alternate charge and original quote',async()=>{
  const decode=fn('decodePerformanceTerminal'),value=fixture('PerformanceTerminalV1');
  for(const mutate of [v=>v.body.funding.quota.windows.forEach(w=>w.freeUsed=1),v=>v.body.funding.money.capturedUnits='9007199254740993',v=>v.body.funding.reservationId='de_reservation_'+'9'.repeat(26),v=>v.body.funding.quota.allocationHash='sha256:'+'f'.repeat(64)]){
    const bad=structuredClone(value);mutate(bad);await retag(bad,'de-perfterm-v1');await assert.rejects(()=>decode(bad,proof()));
  }
});

test('AUTHOR generation preserves exact paid units above2pow53 and both free windows even a null limit',async()=>{
  for(const kind of ['diamonds','free_allowance']){
    const {value,terminal}=await priced(kind),bound={admission:value.admission};
    assert.deepEqual(await fn('decodePerformanceAdmissionWrite')(value),value);
    assert.deepEqual(await fn('decodePerformanceTerminal')(terminal,bound),terminal);
    assert.equal(terminal.body.funding.money.capturedUnits,kind==='diamonds'?'9007199254740993':'0');
    if(kind==='free_allowance'){
      terminal.body.funding.quota.windows[1].freeUsed=0;await retag(terminal,'de-perfterm-v1');await assert.rejects(()=>codec.decodePerformanceTerminal(terminal,bound));
    }
  }
});

test('AUTHOR generation terminal queries allow pending or absence without financial transition and require full proof when located',async()=>{
  const decode=fn('decodePerformanceTerminalOriginal'),frame=terminalQuery();
  assert.deepEqual(await decode({kind:'not_located'},frame),{kind:'not_located'});
  const pending={kind:'pending',operationId:frame.operationId,admissionContentHash:frame.admissionContentHash};assert.deepEqual(await decode(pending,frame),pending);
  await assert.rejects(()=>decode({kind:'located',terminal:fixture('PerformanceTerminalV1')},frame));
  assert.deepEqual(await decode({kind:'located',terminal:fixture('PerformanceTerminalV1')},frame,proof()),{kind:'located',terminal:fixture('PerformanceTerminalV1')});
  await assert.rejects(()=>decode({...pending,released:true},frame));
});

test('AUTHOR generation current state is bound to captured admission and cannot reframe originals as a newer head',async()=>{
  const value=fixture('PerformanceOperationStateV1'),id=value.body.admission.body.operationId;
  assert.deepEqual(await fn('decodePerformanceOperationState')(value,id,proof()),value);
  await assert.rejects(()=>codec.decodePerformanceOperationState(value,id));
  await assert.rejects(()=>codec.decodePerformanceOperationState(value,'de_perfop_'+'9'.repeat(26),proof()));
  const bad=structuredClone(value);bad.body.status='reconciling';await retag(bad,'de-perfstate-v1');await assert.rejects(()=>codec.decodePerformanceOperationState(bad,id,proof()));
});

test('AUTHOR generation cancellation reconstructs exact request proof and full known terminal instead of trusting caller fingerprint',async()=>{
  const value=fixture('PerformanceCancellationWriteResultV1'),frame=cancelQuery(),bound=proof('Aborted');
  assert.deepEqual(await fn('decodePerformanceCancellationOriginal')({kind:'located',original:value},frame,bound),{kind:'located',original:value});
  await assert.rejects(()=>codec.decodePerformanceCancellationOriginal({kind:'located',original:value},frame));
  value.receipt.requestFingerprint=frame.requestFingerprint='sha256:'+'f'.repeat(64);await assert.rejects(()=>codec.decodePerformanceCancellationOriginal({kind:'located',original:value},frame,bound));
  const body=fixture('RequestAuthoringPerformanceCancellationV1');assert.throws(()=>fn('validatePerformanceCancellationRequest')({...body,reason:'timeout'}));
  assert.throws(()=>codec.validatePerformanceCancellationRequest({...body,committed:false}));
});

test('AUTHOR generation new deterministic cancellation advances exactly one control version',async()=>{
  const value=fixture('PerformanceCancellationWriteResultV1');value.decision.body.terminal.body.controlVersion=4;
  await retag(value.decision.body.terminal,'de-perfterm-v1');await retag(value.decision,'de-perfcancel-v1');
  value.receipt.decisionContentHash=value.decision.metadata.contentHash;value.receipt.decisionTag=value.decision.metadata.tag;
  await assert.rejects(()=>fn('decodePerformanceCancellationOriginal')({kind:'located',original:value},cancelQuery(),proof('Aborted')));
});

test('AUTHOR generation governed text/tag body needs positive terminal proof and exact payload hash byte count and query',async()=>{
  for(const suffix of ['','Tags']){
    const value=fixture('PerformanceAuthorResultBodyV1'+suffix),terminal=fixture('PerformanceTerminalV1'+suffix),bound={...proof(suffix),terminal};
    const frame={ownerScopeHash:value.result.source.ownerScopeHash,operationId:value.operationId,admissionContentHash:value.admissionContentHash,terminalContentHash:value.terminalContentHash,resultId:value.result.resultId,resultContentHash:value.result.contentHash};
    assert.deepEqual(await fn('decodePerformanceAuthorResultBody')(value,frame,bound),value);
    await assert.rejects(()=>codec.decodePerformanceAuthorResultBody(value,frame,proof(suffix)));
    const bad=structuredClone(value);if(bad.payload.kind==='text')bad.payload.text+='x';else bad.payload.tags.push('x');await assert.rejects(()=>codec.decodePerformanceAuthorResultBody(bad,frame,bound));
    await assert.rejects(()=>codec.decodePerformanceAuthorResultBody({...value,governanceEpoch:0},frame,bound));
  }
});

test('AUTHOR generation wallet absent exposes zeros with no ID and existing uses exact shared single wallet arithmetic',()=>{
  const absent=fixture('PerformanceAuthorWalletV1');assert.deepEqual(fn('decodePerformanceAuthorWallet')(absent),absent);
  assert.throws(()=>codec.decodePerformanceAuthorWallet({...absent,walletId:'de_wallet_'+'0'.repeat(26)}));
  const existing=fixture('PerformanceAuthorWalletV1Existing');assert.deepEqual(codec.decodePerformanceAuthorWallet(existing),existing);
  const bad=structuredClone(existing);bad.wallet.availableUnits='1';assert.throws(()=>codec.decodePerformanceAuthorWallet(bad));
});

test('AUTHOR generation readiness verifies two exact capabilities finite per-offer status version owner and synthetic label',async()=>{
  for(const suffix of ['','SyntheticFixture']){
    const value=fixture('PerformanceGenerationReadinessV1'+suffix);assert.deepEqual(await fn('decodePerformanceGenerationReadiness')(value,{principalId:principal}),value);
    await assert.rejects(()=>codec.decodePerformanceGenerationReadiness(value,{principalId:'de_principal_'+'9'.repeat(26)}));
  }
  for(const mutate of [v=>v.body.capabilities.reverse(),v=>v.body.capabilities[0].available=true,v=>v.body.capabilities[0].eligibleOffers[0].availability.providerKey='secret',v=>v.body.readinessVersion='sha256:'+'f'.repeat(64)]){
    const value=fixture('PerformanceGenerationReadinessV1');mutate(value);await retag(value,'de-generation-readiness-v1');await assert.rejects(()=>codec.decodePerformanceGenerationReadiness(value,{principalId:principal}));
  }
});

test('AUTHOR generation bounded raw reader rejects duplicates rounded tokens invalid Unicode and finite route limits',async()=>{
  const parse=fn('parsePerformanceGenerationJson');
  for(const raw of ['{"x":1,"\\u0078":2}','\ufeff{}','{"x":"\\ud800"}','{"x":1.00000000000001}','{"x":9007199254740991.1}','{"x":1e-10000}','{"x":1e10000}'])assert.throws(()=>parse(raw));
  for(const limit of [0,-1,Infinity,NaN,1052673])assert.throws(()=>parse('{}',limit));
  assert.deepEqual(parse('{"x":1.0}',1052672),{x:1});
  let cancelled=false;const chunk=new Uint8Array(1052673).fill(91);const stream=new Response(new ReadableStream({start(c){c.enqueue(chunk);},cancel(){cancelled=true;}}));
  await assert.rejects(()=>fn('readPerformanceGenerationJson')(stream,new AbortController().signal,()=>{},1052672));assert.equal(cancelled,true);assert.ok(chunk.every(byte=>byte===0));
});

test('AUTHOR generation typed input snapshot bounds whole request before getters or asynchronous hashing',()=>{
  const validate=fn('validateAuthoringPerformanceOperationRequest');
  for(const text of ['x'.repeat(65537),'\ud800']){const value=request();value.input.instruction=text;assert.throws(()=>validate(value));}
  const references=Array(17).fill(fixture('PerformanceGenerationSourceReferenceV1'));const value=request();value.input.referenceSources=references;assert.throws(()=>validate(value));
});

test('AUTHOR generation nine API methods call exact AUTHOR routes once with no role cast or terminal mutation',async()=>{
  fn('decodePerformanceAdmissionWrite');const calls=[],bound=proof(),complete={...bound,terminal:fixture('PerformanceTerminalV1')},cancelBound=proof('Aborted');
  const cancellation=fixture('PerformanceCancellationWriteResultV1'),cancelRequest=cancellation.decision.body.request;
  const values=[response(write(),202),response({kind:'located',original:write()}),response(fixture('PerformanceOperationStateV1')),response({kind:'located',terminal:fixture('PerformanceTerminalV1')}),response(cancellation),response({kind:'located',original:cancellation}),response(fixture('PerformanceAuthorResultBodyV1')),response(fixture('PerformanceAuthorWalletV1')),response(fixture('PerformanceGenerationReadinessV1'))];
  const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{calls.push({url,init});return values.shift();}});
  await method(api,'createAuthoringPerformanceOperation')(request(),key,write().admission.body.quote);
  await method(api,'readOriginalAuthoringPerformanceOperation')(query());
  await method(api,'getAuthoringPerformanceOperationState')(write().admission.body.operationId,bound);
  await method(api,'readOriginalAuthoringPerformanceTerminal')(terminalQuery(),bound);
  await method(api,'requestAuthoringPerformanceCancellation')(cancellation.receipt.operationId,cancelRequest,cancellation.receipt.idempotencyKey,cancelBound);
  await method(api,'readOriginalAuthoringPerformanceCancellation')(cancelQuery(),cancelBound);
  await method(api,'readAuthoringPerformanceResultBody')(resultQuery(),complete);
  await method(api,'getAuthoringPerformanceWallet')();await method(api,'getAuthoringPerformanceGenerationReadiness')();
  assert.equal(calls.length,9);assert.ok(calls.every(call=>call.url.includes('/authoring-performance-')));
  assert.deepEqual(calls.map(call=>call.init.method),['POST','POST','GET','POST','POST','POST','POST','GET','GET']);
  for(const[index,call]of calls.entries()){assert.equal(call.init.headers['If-Match'],undefined);assert.equal(!!call.init.headers['Idempotency-Key'],[0,4].includes(index));assert.equal(call.init.redirect,'error');assert.equal(call.init.credentials,'omit');}
});

test('AUTHOR generation API requires admission and reviewed quote before dispatch and fences same-session replacement during preflight hash',async()=>{
  fn('decodePerformanceAdmissionWrite');let calls=0;const manager=session(),api=new FetchDreamEchoApi(manager,{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return response(write(),202);}});
  await assert.rejects(async()=>method(api,'createAuthoringPerformanceOperation')(request(),key));
  await assert.rejects(async()=>method(api,'getAuthoringPerformanceOperationState')(write().admission.body.operationId));
  const pending=method(api,'createAuthoringPerformanceOperation')(request(),key,write().admission.body.quote);
  manager.switchSession({principalId:principal,sessionEpoch:0,accessToken:'new-same-session-token'});
  await assert.rejects(()=>pending,error=>error instanceof ApiError&&error.kind==='authentication');assert.equal(calls,0);
});

test('AUTHOR generation finite problems preserve unknown no retry and exact expiry409 insufficient422 erased410',async()=>{
  const decode=fn('decodePerformanceGenerationProblem');
  for(const [errorCode,status]of [['DREAMECHO_PERFORMANCE_QUOTE_EXPIRED',409],['DREAMECHO_COMMERCE_INSUFFICIENT_CREDITS',422],['DREAMECHO_GENERATION_SOURCE_ERASED',410],['DREAMECHO_OPERATION_UNKNOWN_OUTCOME',503]]){
    const problem={type:'urn:dreamecho:problem:generation',title:'private provider text',status,errorCode,requestId:'de_request_'+'0'.repeat(26),retryable:false,details:{}};assert.equal(decode(problem,status),errorCode);
    assert.throws(()=>decode({...problem,retryable:true},status));assert.throws(()=>decode({...problem,details:{private:true}},status));
    let calls=0;const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return response(problem,status);}});
    await assert.rejects(()=>method(api,'createAuthoringPerformanceOperation')(request(),key,write().admission.body.quote),error=>error instanceof ApiError&&error.performanceGenerationCode===errorCode&&!error.message.includes('private provider'));
    assert.equal(calls,1);
  }
});

test('AUTHOR generation API rejects bad success status framing proof and unauthorized before any adoption without retries',async()=>{
  fn('decodePerformanceAdmissionWrite');for(const reply of [response(write(),200),response(write(),202,{'Cache-Control':'public'}),response(write(),202,{'Content-Type':'text/plain'}),response({...write(),private:true},202)]){
    let calls=0;const api=new FetchDreamEchoApi(session(),{baseUrl:'http://localhost:8080',fetch:async()=>{calls++;return reply;}});
    await assert.rejects(()=>method(api,'createAuthoringPerformanceOperation')(request(),key,write().admission.body.quote),error=>error instanceof ApiError&&error.kind==='invalid_response');assert.equal(calls,1);
  }
});

test('AUTHOR generation API session disposal fences late response and never exposes raw governed body',async()=>{
  fn('decodePerformanceAdmissionWrite');const manager=session();let release;const api=new FetchDreamEchoApi(manager,{baseUrl:'http://localhost:8080',fetch:()=>new Promise(resolve=>release=resolve)});
  const pending=method(api,'readAuthoringPerformanceResultBody')(resultQuery(),{...proof(),terminal:fixture('PerformanceTerminalV1')});
  while(!release)await new Promise(resolve=>setImmediate(resolve));manager.switchSession(null);release(response(fixture('PerformanceAuthorResultBodyV1')));
  await assert.rejects(()=>pending,error=>error instanceof ApiError&&error.kind==='authentication');
});
