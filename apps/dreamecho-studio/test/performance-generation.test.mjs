import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {ApiError} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import{characterAssetEntityTag}from'../../../packages/dreamecho-ui/src/fingerprint.ts';
import{generationAdoptionFingerprint}from'../../../packages/dreamecho-ui/src/generation-adoption.ts';
import {CharacterLibrary} from '../src/character-library.ts';
import {DraftSnapshots} from '../src/draft-snapshots.ts';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
// Test-only observation of retained buffers; no raw-body/debug API is shipped.
registerHooks({load(url,context,next){
  const loaded=next(url,context);if(!new URL(url).pathname.endsWith('/performance-generation-controller.ts'))return loaded;
  const source=String(loaded.source),marker='  get state():PerformanceGenerationState';assert.ok(source.includes(marker));
  return {...loaded,source:source.replace(marker,'  get __adoptionBufferPresence(){return {request:!!this.#adoptionFrame?.request,reviewed:!!this.#adoptionFrame?.reviewed};}\n  get __retainedGenerationBuffers(){return {quoteInput:!!this.#quoteFrame?.input,quoteTarget:!!this.#quoteFrame?.target,requestInput:!!this.#frame?.request,applicationTarget:!!this.#frame?.target};}\n'+marker)};
}});
let module={};
try{module=await import('../src/performance-generation-controller.ts?generation-buffer-observation');}catch(error){if(error.code!=='ERR_MODULE_NOT_FOUND'||!error.message.includes('performance-generation-controller.ts'))throw error;}
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const required=name=>{assert.equal(typeof module[name],'function','Missing Studio generation boundary '+name);return module[name];};
const principal=fixture('CustomerPerformanceAccountStateV1').body.principalId;
const newSession=()=>{const session=new SessionManager();session.switchSession({principalId:principal,sessionEpoch:1,accessToken:'author-token'});return session;};
const deferred=()=>{let resolve;return{promise:new Promise(done=>resolve=done),resolve:value=>resolve(value)};};
const retag=async(value,prefix)=>{value.metadata.contentHash=await jsonFingerprint(value.body);value.metadata.tag='"'+prefix+'-'+value.metadata.contentHash.slice(7)+'"';return value;};
async function setup(overrides={},field='publicDescription'){
  const session=newSession(),account=fixture('CustomerPerformanceAccountStateV1'),ready=fixture('PerformanceGenerationReadinessV1SyntheticFixture');
  ready.body.ownerScopeHash=account.body.ownerScopeHash;ready.body.catalogTag=account.body.catalog.etag;ready.body.entitlementRevision=account.body.entitlementRevision;ready.body.preferenceTag=account.body.preferences.metadata.etag;
  ready.body.capabilities= ['ugc_text','ugc_tags'].map(capability=>({capability,available:true,reason:null,eligibleOffers:[{offerKey:capability,availability:{available:true,executionKind:'synthetic_fixture',reason:null}}]}));
  ready.body.readinessVersion=await jsonFingerprint({kind:'dreamecho.authoring.performance.readiness.v1',...Object.fromEntries(['ownerScopeHash','catalogTag','entitlementRevision','preferenceTag','capabilities'].map(key=>[key,ready.body[key]]))});await retag(ready,'de-generation-readiness-v1');
  let target={identity:'editor1',field,selection:0,edit:0,bodyEpoch:0,retirement:0,value:field==='tags'?['before']:'Before',baseline:fixture(field==='synopsis'?'ContentDraftHead':'CharacterAssetSnapshot').metadata,definition:{fixture:'local'},sourceLocale:field==='synopsis'?'en-US':null,blocked:false};
  const port={field,capture:()=>structuredClone(target),apply:(value,expected)=>{if(canonicalJson({...target,definition:null})!==canonicalJson({...expected,definition:null}))return false;target={...target,value:structuredClone(value),edit:target.edit+1};return true;}};
  let original=null,current=null,terminal=null,cancelled=null,lastQuote=null;const calls=[];
  const api={
    getAuthoringPerformanceAccountState:async()=>structuredClone(account),getAuthoringPerformanceGenerationReadiness:async()=>structuredClone(ready),getAuthoringPerformanceWallet:async()=>fixture('PerformanceAuthorWalletV1'),
    createAuthoringPerformanceRetailQuote:async(request,key)=>{
      calls.push(['quote',structuredClone(request),key]);const value=fixture('PerformanceRetailQuoteWriteResultV1AuthorZero');
      value.quote.terms={...value.quote.terms,...Object.fromEntries(['ownerScopeHash','catalogTag','preferenceTag','task'].map(field=>[field,request[field]]))};value.quote.terms.entitlement.entitlementRevision=request.entitlementRevision;
      value.quote.terms.price.priceVersion=await jsonFingerprint({kind:'dreamecho.commerce.performance.retail_price.v1',creditUnit:'dreamecho_credit',displayUnit:'diamond',creditUnitsPerDisplayUnit:'1',selection:request.task.selection,quantity:1,retailBaseUnits:'0'});
      value.quote.metadata.contentHash=await jsonFingerprint(value.quote.terms);value.quote.metadata.etag='"dreamecho-performance-quote-'+(await jsonFingerprint(Object.fromEntries(['quoteId','contentHash','issuedAt','expiresAt'].map(field=>[field,value.quote.metadata[field]])))).slice(7)+'"';
      value.receipt={...value.receipt,idempotencyKey:key,ownerScopeHash:request.ownerScopeHash,quoteContentHash:value.quote.metadata.contentHash,requestFingerprint:await jsonFingerprint({kind:'dreamecho.commerce.authoring_performance_quote.create.v1',request})};lastQuote=value;return value;
    },
    readOriginalAuthoringPerformanceRetailQuote:async()=>lastQuote??{kind:'not_located'},
    createAuthoringPerformanceOperation:async(request,key,quote)=>{
      calls.push(['accept',structuredClone(request),key]);original=fixture('PerformanceAdmissionWriteResultV1');const body=original.admission.body;
      body.ownerScopeHash=request.ownerScopeHash;body.quote=structuredClone(quote);body.binding={...body.binding,ownerScopeHash:request.ownerScopeHash,acceptance:structuredClone(request.acceptance),task:structuredClone(quote.terms.task)};body.anchor.purpose=structuredClone(quote.terms.task.purpose);
      body.inputSource.ownerScopeHash=request.ownerScopeHash;body.inputSource.contentHash=quote.terms.task.inputHash;await retag(original.admission,'de-perfadmit-v1');
      original.receipt={...original.receipt,ownerScopeHash:request.ownerScopeHash,idempotencyKey:key,admissionContentHash:original.admission.metadata.contentHash,admissionTag:original.admission.metadata.tag,requestFingerprint:await jsonFingerprint({kind:'dreamecho.authoring_performance_operation.create.v1',targetId:'authoring-performance-operations',request:Object.fromEntries(['ownerScopeHash','clientMessageId','acceptance','task'].map(field=>[field,body.binding[field]]))})};
      terminal=fixture('PerformanceTerminalV1');terminal.body.ownerScopeHash=request.ownerScopeHash;terminal.body.admissionContentHash=original.admission.metadata.contentHash;terminal.body.admissionRequestFingerprint=original.receipt.requestFingerprint;terminal.body.result.source.ownerScopeHash=request.ownerScopeHash;
      const payload=field==='tags'?{kind:'tags',tags:['é','é']}:{kind:'text',text:'Generated field'};terminal.body.result.kind=payload.kind;terminal.body.result.contentHash=terminal.body.result.source.contentHash=await jsonFingerprint(payload);terminal.body.result.canonicalBytes=new TextEncoder().encode(canonicalJson(payload)).length;await retag(terminal,'de-perfterm-v1');
      current=fixture('PerformanceOperationStateV1');current.body.admission=structuredClone(original.admission);current.body.status='accepted';current.body.controlVersion=1;current.body.terminal=null;current.body.funding=structuredClone(body.funding);current.body.fence=1;await retag(current,'de-perfstate-v1');return original;
    },
    readOriginalAuthoringPerformanceOperation:async query=>{calls.push(['recover',query]);return original?{kind:'located',original:structuredClone(original)}:{kind:'not_located'};},
    getAuthoringPerformanceOperationState:async()=>{calls.push(['current']);return structuredClone(current);},
    readOriginalAuthoringPerformanceTerminal:async()=>{calls.push(['terminal']);return {kind:'located',terminal:structuredClone(terminal)};},
    readAuthoringPerformanceResultBody:async()=>{calls.push(['body']);return {operationId:terminal.body.operationId,admissionContentHash:terminal.body.admissionContentHash,terminalContentHash:terminal.metadata.contentHash,result:structuredClone(terminal.body.result),payload:field==='tags'?{kind:'tags',tags:['é','é']}:{kind:'text',text:'Generated field'}};},
    requestAuthoringPerformanceCancellation:async(id,request,key)=>{
      calls.push(['cancel',request,key]);cancelled=fixture('PerformanceCancellationWriteResultV1');cancelled.decision.body.operationId=id;cancelled.decision.body.request=request;
      const negative=cancelled.decision.body.terminal;negative.body.operationId=id;negative.body.ownerScopeHash=request.ownerScopeHash;negative.body.admissionContentHash=request.admissionContentHash;negative.body.admissionRequestFingerprint=original.receipt.requestFingerprint;negative.body.funding=structuredClone(original.admission.body.funding);negative.body.funding.phase='ABORTED';negative.body.funding.quota.windows.forEach(window=>{window.hardHeld=0;window.hardReleased=1;});await retag(negative,'de-perfterm-v1');await retag(cancelled.decision,'de-perfcancel-v1');
      cancelled.receipt={...cancelled.receipt,operationId:id,ownerScopeHash:request.ownerScopeHash,idempotencyKey:key,requestFingerprint:await jsonFingerprint({kind:'dreamecho.authoring_performance_operation.cancel.v1',operationId:id,request}),decisionContentHash:cancelled.decision.metadata.contentHash,decisionTag:cancelled.decision.metadata.tag};return cancelled;
    },
    readOriginalAuthoringPerformanceCancellation:async()=>cancelled?{kind:'located',original:cancelled}:{kind:'not_located'},
    ...overrides,
  };
  const Controller=required('PerformanceGenerationController');let count=0;const controller=new Controller(session,api,port,{newKey:()=>`studio_generation_${++count}_original`,now:()=>Date.parse('2026-10-31T12:00:10Z')});
  return{controller,session,api,calls,ready,account,getTarget:()=>structuredClone(target),changeTarget:patch=>{target={...target,...patch};controller.observeTarget();},getOriginal:()=>original,getTerminal:()=>terminal};
}
async function quoted(value){await value.controller.loadSources();value.controller.edit('instruction','Author request');value.controller.edit('locale','en-US');value.controller.edit('offerKey','ugc_text');assert.equal(await value.controller.quote(),true);value.controller.confirmQuote(true);}
async function accepted(value){await quoted(value);assert.equal(await value.controller.accept(),true);}

async function adoptionReady(overrides={}){
 const value=await setup(overrides);value.changeTarget({definition:fixture('CharacterAssetDefinitionV3')});await accepted(value);await value.controller.readTerminal();assert.equal(await value.controller.readBody(),true);return value;
}
async function adoptionResult(request,key,reviewed){
 const definition={...request.definition,[request.field]:reviewed.payload.kind==='text'?reviewed.payload.text:reviewed.payload.tags};const metadata={...request.target,revision:request.target.revision+1,contentHash:await jsonFingerprint(definition)};metadata.etag=await characterAssetEntityTag({...metadata,status:'active'});
 return{kind:'located',receipt:{operationId:'de_operation_'+'1'.repeat(26),ownerScopeHash:request.ownerScopeHash,idempotencyKey:key,requestFingerprint:await generationAdoptionFingerprint(request),source:request.source,resultSource:reviewed.result.source,field:request.field,previous:request.target,metadata,definitionHash:await jsonFingerprint(request.definition),createdAt:'2026-11-01T00:00:00Z'}};
}
test('generation explicit adoption latches one save and never locally applies or regenerates',async()=>{
 const wait=deferred(),calls=[];const value=await adoptionReady({adoptGeneratedContent:async(...args)=>{calls.push(args);return wait.promise;}});const before=value.getTarget();
 assert.equal(value.controller.canAdoptAndSave,true);const first=value.controller.adoptAndSave(),second=value.controller.adoptAndSave();assert.equal(await second,false);
 for(let i=0;i<20&&calls.length===0;i++)await new Promise(r=>setTimeout(r,0));assert.equal(calls.length,1);const[request,key,reviewed]=calls[0];wait.resolve(await adoptionResult(request,key,reviewed));assert.equal(await first,true);
 assert.deepEqual(value.getTarget(),before);assert.equal(value.controller.state.adoptionStatus,'saved');assert.equal(value.controller.state.candidate,null);assert.equal(value.calls.filter(c=>c[0]==='accept').length,1);
});
test('generation unknown adoption reads only exact original and session emission cannot dispatch old body',async()=>{
 let original,posts=0,reads=0;const value=await adoptionReady({adoptGeneratedContent:async(...args)=>{posts++;original=await adoptionResult(...args);throw new ApiError('unavailable','commit unknown',503);},readOriginalGeneratedContentAdoption:async query=>{reads++;assert.equal(query.requestFingerprint,original.receipt.requestFingerprint);return original;}});
 assert.equal(await value.controller.adoptAndSave(),false);assert.equal(value.controller.state.adoptionStatus,'unknown');assert.deepEqual(value.controller.__adoptionBufferPresence,{request:true,reviewed:true});assert.equal(value.controller.newRequest(),false);assert.equal(await value.controller.adoptAndSave(),false);assert.equal(await value.controller.recoverAdoption(),true);assert.equal(posts,1);assert.equal(reads,1);assert.deepEqual(value.controller.__adoptionBufferPresence,{request:false,reviewed:false});
 const blocked=await adoptionReady({adoptGeneratedContent:async()=>{throw Error('Old body dispatched under new session');}});let replaced=false;blocked.controller.subscribe(()=>{if(!replaced&&blocked.controller.state.adoptionStatus==='saving'){replaced=true;blocked.session.switchSession({principalId:principal,sessionEpoch:2,accessToken:'replacement'});}});assert.equal(await blocked.controller.adoptAndSave(),false);assert.equal(blocked.controller.state.phase,'disposed');assert.equal(blocked.controller.state.adoptionOriginal,null);
});
test('generation adoption loads only exact staged history and rejects another target before dispatch',async t=>{
 async function snapshot(revision,text){const value=fixture('CharacterAssetSnapshot');value.definition=fixture('CharacterAssetDefinitionV3');value.definition.publicDescription=text;value.metadata.revision=revision;value.metadata.contentHash=await jsonFingerprint(value.definition);value.metadata.etag=await characterAssetEntityTag(value.metadata);return value;}
 for(const kind of['mismatching history','exact history','other target'])await t.test(kind,async()=>{
  const a=await snapshot(1,'Saved baseline'),b=await snapshot(2,'Adopted exact value'),newer=await snapshot(3,'Concurrent head never reviewed'),session=newSession();let heads=0,histories=0;
  const api={getCharacterAssetHead:async()=>{heads++;const s=heads===1?a:newer;return{metadata:s.metadata,snapshot:s,headOperationId:'de_operation_'+'0'.repeat(26)};},readCharacterAssetRevision:async query=>{histories++;assert.equal(query.revision,2);return kind==='exact history'?b:newer;}};
  const library=new CharacterLibrary(session,api);await library.open(a.metadata.characterAssetId);const port=required('characterGenerationPort')(()=>library,'publicDescription'),expected={...port.capture(),definition:null},metadata={kind:'character_asset',...Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,b.metadata[k]]))};
  if(kind==='other target')metadata.characterAssetId='de_characterasset_'+'9'.repeat(26);
  const result=await port.loadAdopted(metadata,expected);
  if(kind==='exact history'){assert.equal(result,true);assert.equal(library.state.baseline.revision,2);assert.equal(library.state.definition.publicDescription,b.definition.publicDescription);}else{assert.equal(result,false);assert.equal(library.state.baseline.revision,1);assert.deepEqual(library.state.definition,a.definition);}
  assert.equal(heads,1);assert.equal(histories,kind==='other target'?0:1);
 });
});

test('generation character field hooks preserve every V3 field and baseline while applying exactly one field',()=>{
  const session=newSession(),library=new CharacterLibrary(session,{});library.newCharacter();library.edit(fixture('CharacterAssetDefinitionV3'));const before=structuredClone(library.state),expected={selection:library.selectionVersion,edit:library.importDraftVersion,bodyEpoch:library.bodyAuthorizationGeneration,retirement:library.importRetirementGeneration,value:before.definition.publicDescription,baseline:before.baseline};
  assert.equal(typeof library.applyGeneratedField,'function','Missing guarded character field hook');assert.equal(library.applyGeneratedField('publicDescription','Explicit candidate',expected),true);
  assert.deepEqual(library.state.definition,{...before.definition,publicDescription:'Explicit candidate'});assert.deepEqual(library.state.baseline,before.baseline);assert.deepEqual(library.state.original,before.original);
  assert.equal(library.applyGeneratedField('publicDescription','Stale',expected),false);
});
test('generation guarded character tags reject invalid values and preserve explicit empty array',()=>{
  const library=new CharacterLibrary(newSession(),{});library.newCharacter();library.edit({...library.state.definition,displayName:'Character',publicDescription:'Before'});const expected=()=>({selection:library.selectionVersion,edit:library.importDraftVersion,bodyEpoch:library.bodyAuthorizationGeneration,retirement:library.importRetirementGeneration,value:library.state.definition.tags,baseline:library.state.baseline});
  assert.equal(typeof library.applyGeneratedField,'function','Missing guarded character field hook');const before=library.state;assert.equal(library.applyGeneratedField('tags',['x'.repeat(41)],expected()),false);assert.equal(library.state,before);assert.equal(library.applyGeneratedField('tags',[],expected()),true);assert.deepEqual(library.state.definition.tags,[]);
});
test('generation world synopsis hook preserves cast scenes source language baseline and originals',()=>{
  const controller=new DraftSnapshots(newSession(),{},fixture('ContentDraftPackage').definition),before=structuredClone(controller.state);const expected={selection:controller.selectionVersion,edit:controller.state.editGeneration,bodyEpoch:controller.state.erasureGeneration,retirement:0,value:before.definition.synopsis,baseline:before.revision.baseline};
  assert.equal(typeof controller.applyGeneratedSynopsis,'function','Missing guarded world synopsis hook');assert.equal(controller.applyGeneratedSynopsis('Explicit synopsis',expected),true);assert.deepEqual(controller.state.definition,{...before.definition,synopsis:'Explicit synopsis'});assert.deepEqual(controller.state.revision.baseline,before.revision.baseline);assert.deepEqual(controller.state.original,before.original);
});
test('generation needs actual selected-offer readiness and visible character locale before quotation',async()=>{
  const value=await setup();assert.equal(value.controller.canQuote,false);await value.controller.loadSources();value.controller.edit('instruction','Request');value.controller.edit('offerKey','ugc_text');assert.equal(value.controller.canQuote,false);value.controller.edit('locale','en-US');assert.equal(value.controller.canQuote,true);
  value.ready.body.capabilities[0].available=false;value.ready.body.capabilities[0].reason='execution_not_configured';value.ready.body.capabilities[0].eligibleOffers[0].availability={available:false,executionKind:null,reason:'execution_not_configured'};value.ready.body.readinessVersion=await jsonFingerprint({kind:'dreamecho.authoring.performance.readiness.v1',...Object.fromEntries(['ownerScopeHash','catalogTag','entitlementRevision','preferenceTag','capabilities'].map(field=>[field,value.ready.body[field]]))});await retag(value.ready,'de-generation-readiness-v1');await value.controller.loadSources();assert.equal(value.controller.canQuote,false);assert.equal(value.calls.length,0);
});
test('generation unsaved drafts require an actual saved baseline and never request a scratch quote',async()=>{
  const value=await setup();value.changeTarget({baseline:null});await value.controller.loadSources();value.controller.edit('instruction','Request');value.controller.edit('offerKey','ugc_text');value.controller.edit('locale','en-US');
  assert.equal(value.controller.canQuote,false);assert.equal(await value.controller.quote(),false);assert.equal(value.calls.length,0);
});
test('generation saved character may regenerate a cleared target while all other fields stay valid',async()=>{
  const value=await setup(),snapshot=fixture('CharacterAssetSnapshot'),library=new CharacterLibrary(value.session,{readCharacterAssetRevision:async()=>snapshot});await library.loadRevision(snapshot.metadata.characterAssetId,snapshot.metadata.revision);library.useLoaded();library.edit({...fixture('CharacterAssetDefinitionV3'),publicDescription:''});
  const port=required('characterGenerationPort')(()=>library,'publicDescription'),target=port.capture();assert.equal(target.blocked,false);assert.deepEqual(target.baseline,snapshot.metadata);assert.equal(target.definition.publicDescription,'');
  const controller=new (required('PerformanceGenerationController'))(value.session,value.api,port,{newKey:()=> 'cleared_saved_character_quote',now:()=>Date.parse('2026-10-31T12:00:10Z')});await controller.loadSources();controller.edit('instruction','Describe this character');controller.edit('offerKey','ugc_text');controller.edit('locale','en-US');assert.equal(await controller.quote(),true);
  const editor=value.calls.find(call=>call[0]==='quote')[1].task.purpose.editor;assert.equal(editor.kind,'character_asset');assert.equal(editor.contentHash,snapshot.metadata.contentHash);assert.equal(editor.editGeneration,library.importDraftVersion);
  assert.equal(port.canApply('Replacement description',target),true);assert.equal(port.apply('Replacement description',target),true);assert.equal(library.state.definition.publicDescription,'Replacement description');assert.deepEqual(library.state.baseline,snapshot.metadata);
  library.edit({...library.state.definition,displayName:''});assert.equal(port.capture().blocked,true);controller.dispose();
});
test('generation saved world may regenerate a cleared synopsis without changing the saved source hash',async()=>{
  const value=await setup({},'synopsis'),head=fixture('ContentDraftHead'),editor=new DraftSnapshots(value.session,{contentDraftHead:async()=>head},fixture('ContentDraftPackage').definition);await editor.loadDraftHead(head.metadata.packageId);editor.useLoadedRevision({discard:editor.captureDiscardBoundary('revision')});editor.edit({...editor.state.definition,synopsis:''});
  const port=required('worldGenerationPort')(()=>editor),target=port.capture();assert.equal(target.blocked,false);assert.deepEqual(target.baseline,head.metadata);assert.equal(target.definition.synopsis,'');
  const controller=new (required('PerformanceGenerationController'))(value.session,value.api,port,{newKey:()=> 'cleared_saved_world_quote',now:()=>Date.parse('2026-10-31T12:00:10Z')});await controller.loadSources();controller.edit('instruction','Describe this world');controller.edit('offerKey','ugc_text');assert.equal(await controller.quote(),true);
  const source=value.calls.find(call=>call[0]==='quote')[1].task.purpose;assert.equal(source.editor.kind,'world_draft');assert.equal(source.editor.contentHash,head.metadata.contentHash);assert.equal(source.locale,head.metadata.locale);
  assert.equal(port.apply('Replacement synopsis',target),true);assert.deepEqual(editor.state.revision.baseline,head.metadata);editor.edit({...editor.state.definition,title:''});assert.equal(port.capture().blocked,true);controller.dispose();
});
test('generation quotes exact typed input and requires explicit separate confirmation before accept',async()=>{
  const value=await setup();await value.controller.loadSources();value.controller.edit('instruction','Exact é é 🌌');value.controller.edit('offerKey','ugc_text');value.controller.edit('locale','en-US');assert.equal(await value.controller.quote(),true);assert.equal(await value.controller.accept(),false);assert.equal(value.calls.filter(call=>call[0]==='accept').length,0);value.controller.confirmQuote(true);assert.equal(await value.controller.accept(),true);assert.equal(value.controller.state.admission.body.binding.task.inputHash,await jsonFingerprint({kind:'author_instruction',instruction:'Exact é é 🌌',referenceSources:[]}));
});
test('generation concurrent acceptance latches before hashing and dispatches only one original purchase',async()=>{
  const value=await setup();await quoted(value);const [first,second]=await Promise.all([value.controller.accept(),value.controller.accept()]);assert.equal(first,true);assert.equal(second,false);assert.equal(value.calls.filter(call=>call[0]==='accept').length,1);assert.equal(value.controller.state.original.idempotencyKey,'studio_generation_2_original');
});
test('generation known admission drops unused quote buffers while unresolved outcome retains the exact recovery frame',async()=>{
  const value=await setup();await accepted(value);assert.deepEqual(value.controller.__retainedGenerationBuffers,{quoteInput:false,quoteTarget:false,requestInput:false,applicationTarget:true});assert.equal(value.controller.state.instruction,'Author request');
  const unresolved=await setup(),send=unresolved.api.createAuthoringPerformanceOperation;unresolved.api.createAuthoringPerformanceOperation=async(...args)=>{await send(...args);throw new ApiError('unavailable','unknown',503);};await quoted(unresolved);await unresolved.controller.accept();const query=unresolved.controller.state.original;
  assert.equal(unresolved.controller.__retainedGenerationBuffers.requestInput,true);assert.equal(unresolved.controller.__retainedGenerationBuffers.quoteInput,true);assert.equal(await unresolved.controller.recover(),true);assert.deepEqual(unresolved.controller.state.original,query);assert.deepEqual(unresolved.controller.__retainedGenerationBuffers,{quoteInput:false,quoteTarget:false,requestInput:false,applicationTarget:true});
});
test('generation body erasure and session disposal drop unused raw input and application buffers',async()=>{
  const value=await setup({readAuthoringPerformanceResultBody:async()=>{throw new ApiError('gone','erased',410);}});await accepted(value);await value.controller.readTerminal();await value.controller.readBody();assert.equal(value.controller.state.instruction,'');assert.deepEqual(value.controller.__retainedGenerationBuffers,{quoteInput:false,quoteTarget:false,requestInput:false,applicationTarget:false});
  const unresolved=await setup({createAuthoringPerformanceOperation:async()=>{throw new ApiError('unavailable','unknown',503);}});await quoted(unresolved);await unresolved.controller.accept();assert.equal(unresolved.controller.__retainedGenerationBuffers.requestInput,true);unresolved.session.switchSession({principalId:principal,sessionEpoch:2,accessToken:'replacement'});assert.deepEqual(unresolved.controller.__retainedGenerationBuffers,{quoteInput:false,quoteTarget:false,requestInput:false,applicationTarget:false});
});
test('generation input or editor changes invalidate unsent quote without discarding local authored values',async()=>{
  const value=await setup();await quoted(value);value.controller.edit('instruction','Later local draft');assert.equal(value.controller.canAccept,false);assert.equal(await value.controller.accept(),false);assert.equal(value.controller.state.instruction,'Later local draft');assert.equal(value.calls.filter(call=>call[0]==='accept').length,0);
});
test('generation synchronous loading subscriber replacement fences every source read before dispatch',async()=>{
  let calls=0;const value=await setup({getAuthoringPerformanceAccountState:async()=>{calls++;return fixture('CustomerPerformanceAccountStateV1');}});value.controller.subscribe(()=>{if(value.controller.state.reading)value.session.switchSession({principalId:principal,sessionEpoch:1,accessToken:'replacement'});});assert.equal(await value.controller.loadSources(),false);assert.equal(calls,0);assert.equal(value.controller.state.phase,'disposed');
});
test('generation synchronous original subscriber editor change prevents a not-yet-dispatched acceptance',async()=>{
  const value=await setup();await quoted(value);value.controller.subscribe(()=>{if(value.controller.state.original&&value.controller.state.phase==='accepting')value.controller.edit('instruction','Changed before send');});assert.equal(await value.controller.accept(),false);assert.equal(value.calls.filter(call=>call[0]==='accept').length,0);assert.equal(value.controller.state.instruction,'Changed before send');
});
test('generation unknown acceptance freezes its original and not-located never permits another purchase',async()=>{
  const value=await setup({createAuthoringPerformanceOperation:async()=>{value.calls.push(['sent']);throw new ApiError('unavailable','unknown',503);}});await quoted(value);assert.equal(await value.controller.accept(),false);const original=value.controller.state.original;assert.equal(value.controller.state.phase,'unknown');assert.equal(await value.controller.recover(),false);assert.deepEqual(value.controller.state.original,original);assert.equal(value.controller.canQuote,false);await value.controller.accept();assert.equal(value.calls.filter(call=>call[0]==='sent').length,1);
});
test('generation unknown quote uses exact quote-original recovery without issuing another quote',async()=>{
  const value=await setup(),send=value.api.createAuthoringPerformanceRetailQuote;value.api.createAuthoringPerformanceRetailQuote=async(...args)=>{await send(...args);throw new ApiError('unavailable','unknown',503);};
  await value.controller.loadSources();value.controller.edit('instruction','Request');value.controller.edit('locale','en-US');value.controller.edit('offerKey','ugc_text');
  assert.equal(await value.controller.quote(),false);assert.equal(value.controller.state.phase,'quote_unknown');assert.equal(value.controller.canQuote,false);assert.equal(await value.controller.recoverQuote(),true);assert.equal(value.controller.state.confirmed,false);assert.equal(value.calls.filter(call=>call[0]==='quote').length,1);
});
test('generation stale quote rejection cannot revive an unknown phase or erase a newer quote frame',async()=>{
  for(const successor of [false,true]){
    const value=await setup(),oldGate=deferred(),newGate=deferred(),send=value.api.createAuthoringPerformanceRetailQuote;let calls=0;value.api.createAuthoringPerformanceRetailQuote=async(...args)=>{if(++calls===1){await oldGate.promise;throw new ApiError('unavailable','late unknown',503);}await newGate.promise;return send(...args);};
    await value.controller.loadSources();value.controller.edit('instruction','Request');value.controller.edit('offerKey','ugc_text');value.controller.edit('locale','en-US');const first=value.controller.quote();while(calls<1)await new Promise(done=>setImmediate(done));value.changeTarget({edit:1,value:'Newer field'});assert.equal(value.controller.state.phase,'idle');
    const second=successor?value.controller.quote():null;if(successor)while(calls<2)await new Promise(done=>setImmediate(done));const query=value.controller.state.quoteOriginal;oldGate.resolve();assert.equal(await first,false);assert.equal(value.controller.state.phase,successor?'quoting':'idle');assert.deepEqual(value.controller.state.quoteOriginal,query);
    if(second){newGate.resolve();assert.equal(await second,true);assert.equal(value.controller.state.phase,'quoted');}else assert.equal(value.controller.canQuote,true);
  }
});
test('generation recovery obtains admission first and manual originals never become an editor or apply baseline',async()=>{
  const value=await setup();await accepted(value);const original=structuredClone(value.controller.state.original);const before=value.getTarget();assert.equal(await value.controller.recover(original),true);assert.deepEqual(value.getTarget(),before);assert.equal(value.controller.state.candidate,null);
  const snapshot=value.controller.state;assert.equal(await value.controller.recover({...original,ownerScopeHash:'sha256:'+'f'.repeat(64)}),false);assert.equal(value.controller.state,snapshot);
});
test('generation manual admission recovery rechecks synchronous disposal session and target changes before installing private proof',async()=>{
  for(const kind of ['dispose','session','same-session','target']){
    const value=await setup();await accepted(value);const query=structuredClone(value.controller.state.original);await value.controller.readTerminal();assert.equal(value.controller.newRequest(),true);let fired=false;
    value.controller.subscribe(()=>{if(!fired&&value.controller.state.reading&&value.controller.state.original?.idempotencyKey===query.idempotencyKey&&value.controller.state.admission===null){fired=true;if(kind==='dispose')value.controller.dispose();else if(kind==='target')value.changeTarget({edit:1,value:'Keep newer target'});else value.session.switchSession({principalId:principal,sessionEpoch:kind==='same-session'?1:2,accessToken:'successor-author'});}});
    assert.equal(await value.controller.recover(query),false,kind);assert.equal(fired,true,kind);assert.equal(value.controller.state.admission,null,kind);assert.equal(value.controller.state.receipt,null,kind);assert.equal(value.controller.state.candidate,null,kind);assert.equal(value.controller.state.phase,kind==='target'?'idle':'disposed',kind);if(kind==='target')assert.equal(value.getTarget().value,'Keep newer target');
  }
});
test('generation explicit terminal and governed body reads enable one guarded local field apply only',async()=>{
  const value=await setup();await accepted(value);assert.equal(value.controller.canApply,false);await value.controller.readTerminal();assert.equal(value.controller.state.candidate,null);assert.equal(await value.controller.readBody(),true);assert.equal(value.controller.canApply,true);const before=value.getTarget();assert.equal(value.controller.apply(),true);assert.equal(value.getTarget().value,'Generated field');assert.equal(value.getTarget().identity,before.identity);assert.equal(value.controller.canApply,false);
});
test('generation later local edits and target selection prevent apply while retaining result for inspection',async()=>{
  const value=await setup();await accepted(value);await value.controller.readTerminal();await value.controller.readBody();value.changeTarget({edit:1,value:'Newer local text'});assert.equal(value.controller.canApply,false);assert.equal(value.controller.apply(),false);assert.equal(value.getTarget().value,'Newer local text');assert.equal(value.controller.state.candidate.payload.text,'Generated field');
});
test('generation body erasure clears candidate and prevents resurrection from older body responses',async()=>{
  const value=await setup();await accepted(value);await value.controller.readTerminal();await value.controller.readBody();value.api.readAuthoringPerformanceResultBody=async()=>{const error=new ApiError('suppressed','erased',410);error.performanceGenerationCode='DREAMECHO_GENERATION_SOURCE_ERASED';throw error;};assert.equal(await value.controller.readBody(),false);assert.equal(value.controller.state.candidate,null);assert.equal(value.controller.canApply,false);
});
test('generation cancel UNKNOWN keeps exact original and does not report released funds',async()=>{
  const value=await setup({requestAuthoringPerformanceCancellation:async()=>{value.calls.push(['cancel_sent']);throw new ApiError('unavailable','unknown',503);}});await accepted(value);await value.controller.readCurrent();await value.controller.cancel();assert.equal(value.controller.state.phase,'cancel_unknown');assert.equal(value.controller.state.terminal,null);await value.controller.recoverCancel();assert.equal(value.controller.state.phase,'cancel_unknown');assert.equal(value.calls.filter(call=>call[0]==='cancel_sent').length,1);
});
test('generation known cancel requires verified terminal and keeps source/editor data unchanged',async()=>{
  const value=await setup();await accepted(value);await value.controller.readCurrent();const before=value.getTarget();assert.equal(await value.controller.cancel(),true);assert.equal(value.controller.state.terminal.body.kind,'aborted');assert.deepEqual(value.getTarget(),before);assert.equal(value.controller.state.candidate,null);
});
test('generation known cancellation acknowledgment survives later editor changes without applying old content',async()=>{
  const value=await setup();await accepted(value);await value.controller.readCurrent();const send=value.api.requestAuthoringPerformanceCancellation;let release;
  value.api.requestAuthoringPerformanceCancellation=async(...args)=>{const result=await send(...args);return new Promise(resolve=>release=()=>resolve(result));};
  const pending=value.controller.cancel();while(!release)await new Promise(resolve=>setImmediate(resolve));value.changeTarget({edit:1,value:'New local content'});release();
  assert.equal(await pending,true);assert.equal(value.controller.state.phase,'complete');assert.equal(value.controller.state.terminal.body.kind,'aborted');assert.equal(value.getTarget().value,'New local content');
});
test('generation same-session replacement clears raw input proof and candidate without allowing a late reply',async()=>{
  const waiting=deferred(),value=await setup();await accepted(value);await value.controller.readTerminal();value.api.readAuthoringPerformanceResultBody=()=>waiting.promise;const pending=value.controller.readBody();await new Promise(resolve=>setImmediate(resolve));value.session.switchSession({principalId:principal,sessionEpoch:1,accessToken:'next'});waiting.resolve({});assert.equal(await pending,false);assert.equal(value.controller.state.phase,'disposed');assert.equal(value.controller.state.instruction,'');assert.equal(value.controller.state.candidate,null);
});
test('generation retirement fences a pending old body and disables reread of the known retired result',async()=>{
  const value=await setup();await accepted(value);await value.controller.readTerminal();const send=value.api.readAuthoringPerformanceResultBody;let release;
  value.api.readAuthoringPerformanceResultBody=async()=>{const result=await send();return new Promise(resolve=>release=()=>resolve(result));};
  const pending=value.controller.readBody();while(!release)await new Promise(resolve=>setImmediate(resolve));value.changeTarget({bodyEpoch:1});release();
  assert.equal(await pending,false);assert.equal(value.controller.state.candidate,null);assert.equal(value.controller.canReadBody,false);assert.equal(await value.controller.readBody(),false);
});
test('generation editor adapters disable oversized field application without shortening any candidate',()=>{
  const library=new CharacterLibrary(newSession(),{});library.newCharacter();library.edit(fixture('CharacterAssetDefinitionV3'));const port=required('characterGenerationPort')(()=>library,'publicDescription'),before=library.state,expected=port.capture();
  assert.equal(port.canApply('x'.repeat(4001),expected),false);assert.equal(port.apply('x'.repeat(4001),expected),false);assert.equal(library.state,before);
});
test('generation Studio session owns all three controllers and disposes private input on replacement',async()=>{
  const {StudioSession}=await import('../src/session.ts');const studio=new StudioSession({baseUrl:'http://localhost:8080',fetch:async()=>{throw Error('No automatic reads');}});
  studio.connect({principalId:principal,sessionEpoch:1,accessToken:'author-token'});const old=[studio.characterDescriptionGeneration,studio.characterTagsGeneration,studio.synopsisGeneration];
  old.forEach(controller=>controller.edit('instruction','private instruction'));studio.connect({principalId:principal,sessionEpoch:1,accessToken:'replacement'});
  old.forEach(controller=>{assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.instruction,'');});assert.notEqual(studio.characterDescriptionGeneration,old[0]);
});
test('generation panels render bilingual explicit actions escaped authored text and no nested save form',async()=>{
  const value=await setup();await value.controller.loadSources();value.controller.edit('instruction','<script>author text</script>');value.controller.edit('offerKey','ugc_text');
  const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
  let Panel,Provider;try{Panel=(await import('../src/performance-generation-panel.tsx')).PerformanceGenerationPanel;Provider=(await import('../src/i18n.tsx')).StudioI18nProvider;}finally{hook.deregister();}
  for(const locale of ['en-US','zh-CN']){
    const html=renderToStaticMarkup(createElement(Provider,{initialLocale:locale},createElement(Panel,{controller:value.controller,connected:true})));
    assert.ok(html.includes(locale==='zh-CN'?'查看报价':'Review a quote'));assert.ok(html.includes(locale==='zh-CN'?'本地合成示例':'local synthetic fixture'));assert.ok(html.includes('&lt;script&gt;author text&lt;/script&gt;'));assert.equal(html.includes('<script>'),false);assert.equal(html.includes('<form'),false);
    for(const match of html.matchAll(/<button\b([^>]*)>/g))assert.ok(match[1].includes('type="button"'),'Optional generation never submits the surrounding save form');
  }
  assert.equal(value.calls.length,0);
});

test('synthetic development label survives manual recovery view with no current readiness or selected offer',async()=>{
  const value=await setup();
  const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
  let Panel,Provider;try{Panel=(await import('../src/performance-generation-panel.tsx')).PerformanceGenerationPanel;Provider=(await import('../src/i18n.tsx')).StudioI18nProvider;}finally{hook.deregister();}
  for(const locale of ['en-US','zh-CN']) {
    const html=renderToStaticMarkup(createElement(Provider,{initialLocale:locale},createElement(Panel,{controller:value.controller,connected:true,syntheticDevelopment:true})));
    assert.ok(html.includes(locale==='zh-CN'?'本地合成示例':'local synthetic fixture'));
    assert.equal(value.controller.state.readiness,null);assert.equal(value.calls.length,0);
  }
});

async function cancellationRecoveryFixture(){
  const value=await setup();await accepted(value);await value.controller.readCurrent();const send=value.api.requestAuthoringPerformanceCancellation;
  value.api.requestAuthoringPerformanceCancellation=async(...args)=>{await send(...args);throw new ApiError('unavailable','lost cancellation acknowledgment',503);};
  assert.equal(await value.controller.cancel(),false);assert.equal(value.controller.state.phase,'cancel_unknown');
  return value;
}
test('generation cancellation recovery bundle restores admission before exact cancel original without replaying a write',async()=>{
  const old=await cancellationRecoveryFixture(),bundle=old.controller.recoveryBundle;
  assert.deepEqual(Object.keys(bundle).sort(),['admissionQuery','cancellationQuery','version']);assert.equal(bundle.version,'1');assert.equal(JSON.stringify(bundle).includes('Author request'),false);
  const calls=[],fresh=await setup({readOriginalAuthoringPerformanceOperation:async(...args)=>{calls.push('admission');return old.api.readOriginalAuthoringPerformanceOperation(...args);},readOriginalAuthoringPerformanceCancellation:async(...args)=>{calls.push('cancellation');return old.api.readOriginalAuthoringPerformanceCancellation(...args);}});
  fresh.controller.edit('manual',canonicalJson(bundle));assert.equal(await fresh.controller.inspectManual(),true);
  assert.deepEqual(calls,['admission','cancellation']);assert.equal(fresh.controller.state.phase,'complete');assert.equal(fresh.controller.state.terminal.body.kind,'aborted');assert.equal(fresh.controller.canApply,false);assert.equal(fresh.calls.length,0);
});
test('generation cancellation bundle rejects raw cancel queries foreign links and open metadata objects',async()=>{
  const old=await cancellationRecoveryFixture(),bundle=structuredClone(old.controller.recoveryBundle);
  for(const value of [bundle.cancellationQuery,{...bundle,version:1},{...bundle,input:'private instruction'},{...bundle,cancellationQuery:{...bundle.cancellationQuery,ownerScopeHash:'sha256:'+'f'.repeat(64)}}]){
    const calls=[],fresh=await setup({readOriginalAuthoringPerformanceOperation:async()=>{calls.push('admission');throw Error('must reject before API');},readOriginalAuthoringPerformanceCancellation:async()=>{calls.push('cancel');throw Error('must reject before API');}});
    fresh.controller.edit('manual',canonicalJson(value));assert.equal(await fresh.controller.inspectManual(),false);assert.deepEqual(calls,[]);assert.equal(fresh.controller.state.admission,null);
  }
  const calls=[],fresh=await setup({readOriginalAuthoringPerformanceOperation:async(...args)=>{calls.push('admission');return old.api.readOriginalAuthoringPerformanceOperation(...args);},readOriginalAuthoringPerformanceCancellation:async()=>{calls.push('cancel');throw Error('wrong operation must not be queried');}});
  fresh.controller.edit('manual',canonicalJson({...bundle,cancellationQuery:{...bundle.cancellationQuery,targetId:'de_perfop_'+'1'.repeat(26)}}));assert.equal(await fresh.controller.inspectManual(),false);assert.deepEqual(calls,['admission']);assert.equal(fresh.controller.state.admission,null);
});
test('generation cancellation bundle fences synchronous disposal and account replacement before the cancel original read',async()=>{
  const old=await cancellationRecoveryFixture(),bundle=old.controller.recoveryBundle;
  for(const kind of ['dispose','session','same-session','target']){
    const calls=[],fresh=await setup({readOriginalAuthoringPerformanceOperation:async(...args)=>{calls.push('admission');return old.api.readOriginalAuthoringPerformanceOperation(...args);},readOriginalAuthoringPerformanceCancellation:async()=>{calls.push('cancel');throw Error('invalidated workbench must not query cancel');}});let fired=false;
    fresh.controller.subscribe(()=>{if(!fired&&fresh.controller.state.reading&&fresh.controller.state.original?.idempotencyKey===bundle.admissionQuery.idempotencyKey&&fresh.controller.state.admission===null){fired=true;if(kind==='dispose')fresh.controller.dispose();else if(kind==='target')fresh.changeTarget({edit:1,value:'Keep current local field'});else fresh.session.switchSession({principalId:principal,sessionEpoch:kind==='same-session'?1:2,accessToken:'replacement-author'});}});
    fresh.controller.edit('manual',canonicalJson(bundle));assert.equal(await fresh.controller.inspectManual(),false,kind);assert.equal(fired,true,kind);assert.deepEqual(calls,['admission'],kind);assert.equal(fresh.controller.state.admission,null,kind);assert.equal(fresh.controller.state.terminal,null,kind);
  }
});
test('generation late cancellation bundle result cannot revive a disposed or replaced session',async()=>{
  const old=await cancellationRecoveryFixture(),bundle=old.controller.recoveryBundle;
  for(const kind of ['dispose','session']){
    const gate=deferred();let dispatched=false;
    const fresh=await setup({readOriginalAuthoringPerformanceOperation:(...args)=>old.api.readOriginalAuthoringPerformanceOperation(...args),readOriginalAuthoringPerformanceCancellation:async(...args)=>{dispatched=true;await gate.promise;return old.api.readOriginalAuthoringPerformanceCancellation(...args);}});
    fresh.controller.edit('manual',canonicalJson(bundle));const pending=fresh.controller.inspectManual();while(!dispatched)await new Promise(done=>setImmediate(done));
    if(kind==='dispose')fresh.controller.dispose();else fresh.session.switchSession({principalId:principal,sessionEpoch:2,accessToken:'next-author'});gate.resolve();
    assert.equal(await pending,false);assert.equal(fresh.controller.state.phase,'disposed');assert.equal(fresh.controller.state.admission,null);assert.equal(fresh.controller.state.terminal,null);assert.equal(fresh.controller.state.cancelOriginal,null);
  }
});

test('generation missing admission or cancellation original never permits a replacement request or refund',async()=>{
  const old=await cancellationRecoveryFixture(),bundle=old.controller.recoveryBundle;
  for(const absent of ['admission','cancellation']){
    const calls=[],fresh=await setup({readOriginalAuthoringPerformanceOperation:async(...args)=>{calls.push('admission');return absent==='admission'?{kind:'not_located'}:old.api.readOriginalAuthoringPerformanceOperation(...args);},readOriginalAuthoringPerformanceCancellation:async()=>{calls.push('cancellation');return {kind:'not_located'};}});
    fresh.controller.edit('manual',canonicalJson(bundle));assert.equal(await fresh.controller.inspectManual(),false);assert.equal(fresh.controller.canNewRequest,false);assert.equal(fresh.controller.state.terminal,null);assert.equal(fresh.controller.state.candidate,null);assert.equal(fresh.controller.state.phase,absent==='admission'?'unknown':'cancel_unknown');assert.deepEqual(calls,absent==='admission'?['admission']:['admission','cancellation']);
  }
});
test('generation repeated cancellation bundle recovery retains the already verified immutable terminal proof',async()=>{
  const old=await cancellationRecoveryFixture(),bundle=old.controller.recoveryBundle;
  const fresh=await setup({readOriginalAuthoringPerformanceOperation:(...args)=>old.api.readOriginalAuthoringPerformanceOperation(...args),readOriginalAuthoringPerformanceCancellation:(...args)=>old.api.readOriginalAuthoringPerformanceCancellation(...args)});
  fresh.controller.edit('manual',canonicalJson(bundle));assert.equal(await fresh.controller.inspectManual(),true);const terminal=structuredClone(fresh.controller.state.terminal);let observed=false;
  fresh.api.readOriginalAuthoringPerformanceCancellation=async(query,proof)=>{observed=true;assert.deepEqual(proof.terminal,terminal);return old.api.readOriginalAuthoringPerformanceCancellation(query,proof);};
  assert.equal(await fresh.controller.inspectManual(),true);assert.equal(observed,true);assert.deepEqual(fresh.controller.state.terminal,terminal);
});

test('generation recovered result explains inspect-only local field binding without presenting it as a changed draft',async()=>{
  const old=await setup();await accepted(old);const fresh=await setup({readOriginalAuthoringPerformanceOperation:(...args)=>old.api.readOriginalAuthoringPerformanceOperation(...args),readOriginalAuthoringPerformanceTerminal:(...args)=>old.api.readOriginalAuthoringPerformanceTerminal(...args),readAuthoringPerformanceResultBody:(...args)=>old.api.readAuthoringPerformanceResultBody(...args)});
  assert.equal(await fresh.controller.recover(old.controller.state.original),true);await fresh.controller.readTerminal();await fresh.controller.readBody();assert.equal(fresh.controller.canApply,false);
  const hook=registerHooks({load(url,context,next){if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});
  let Panel,Provider;try{Panel=(await import('../src/performance-generation-panel.tsx')).PerformanceGenerationPanel;Provider=(await import('../src/i18n.tsx')).StudioI18nProvider;}finally{hook.deregister();}
  for(const locale of ['en-US','zh-CN']){
    const html=renderToStaticMarkup(createElement(Provider,{initialLocale:locale},createElement(Panel,{controller:fresh.controller,connected:true})));
    assert.ok(html.includes(locale==='zh-CN'?'通过原记录恢复的结果仅供核验':'recovered for inspection only'));assert.equal(html.includes(locale==='zh-CN'?'草稿已变化，或候选':'The draft changed or this candidate'),false);
  }
});
