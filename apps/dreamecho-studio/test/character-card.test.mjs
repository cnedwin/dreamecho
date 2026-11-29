import test from 'node:test';
import './character-preset.test.mjs';
import assert from 'node:assert/strict';
import { SessionManager } from '../../../packages/dreamecho-client-core/src/index.ts';
import { readFileSync } from 'node:fs';
import { ApiError } from '../../../packages/dreamecho-ui/src/api.ts';
import { jsonFingerprint,characterAssetEntityTag,characterAssetCreateFingerprint,characterAssetUpdateFingerprint,characterAssetArchiveFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { CharacterLibrary } from '../src/character-library.ts';

const legacy=()=>({displayName:'Original 雪',publicDescription:'Original public description\nUnchanged.',tags:['Original'],extensions:[{namespace:'dreamecho.test',key:'count',schemaVersion:'1',value:{kind:'integer',integer:0}}]});
function library(api={}){const session=new SessionManager();session.switchSession({principalId:'author-v2',sessionEpoch:1,accessToken:'fixture-author'});let serial=0;return {session,controller:new CharacterLibrary(session,api,{newKey:()=> 'character_card_original_key_'+String(++serial)})};}

test('character card V2 upgrades only by explicit local action and preserves the unmarked legacy definition',()=>{
 const {controller}=library();controller.newCharacter();controller.edit(legacy());
 const old=structuredClone(controller.state.definition);assert.equal(Object.hasOwn(old,'schemaVersion'),false);
 controller.edit({...controller.state.definition,displayName:'Edited old base'});assert.equal(Object.hasOwn(controller.state.definition,'schemaVersion'),false);
 assert.equal(typeof controller.enableFullCard,'function','the editor must expose an explicit local V2 action');
 controller.enableFullCard();const upgraded=controller.state.definition;assert.equal(upgraded.schemaVersion,'2');
 for(const key of ['displayName','publicDescription','tags','extensions'])assert.deepEqual(upgraded[key],key==='displayName'?'Edited old base':old[key]);
 assert.equal(upgraded.profile.age,null);assert.equal(upgraded.portrayal.expressionPreferences.enabled,false);
 assert.equal(upgraded.creation.image.desiredCount,1);assert.deepEqual(upgraded.distribution,{usageScope:'interactive_story',plannedVisibility:'private'});
 assert.equal(controller.state.dirty,true);assert.equal(controller.state.baseline,null);assert.equal(controller.state.original,null);
 assert.equal(Object.hasOwn(old,'schemaVersion'),false,'a local upgrade cannot mutate the original legacy object');
});


test('character card field edits retain V1 until explicit upgrade and reject unknown paths',async()=>{
 const editor=await import('../src/character-card-editor.ts');assert.equal(typeof editor.editCharacterCardField,'function');
 const before=legacy();const base=editor.editCharacterCardField(before,['tags'],['exact','No normalization']);assert.equal(Object.hasOwn(base,'schemaVersion'),false);assert.deepEqual(before,legacy());
 assert.throws(()=>editor.editCharacterCardField(before,['profile','age'],0));
 const full=editor.upgradeCharacterCard(before);const changed=editor.editCharacterCardField(full,['profile','age'],0);assert.equal(changed.profile.age,0);assert.equal(full.profile.age,null);
 assert.throws(()=>editor.editCharacterCardField(full,['profile','missing'],true));assert.throws(()=>editor.editCharacterCardField(full,['__proto__','polluted'],true));
 assert.deepEqual(Object.keys(editor.characterCardFields),['profile','portrayal','knowledge','media','creation','distribution']);
});

test('character card numeric drafts reject coercion and range rounding while retaining valid precision',async()=>{
 const editor=await import('../src/character-card-editor.ts');assert.equal(typeof editor.parseCardNumber,'function');
 const speed={kind:'number',label:'Speed',minimum:0.5,maximum:2,integer:false};
 for(const raw of ['',' ','NaN','Infinity','01','1e0','2.0000000000000001','0.49999999999999999'])assert.equal(editor.parseCardNumber(raw,speed),null,raw);
 for(const raw of ['0.5','0.987654321','2'])assert.equal(editor.parseCardNumber(raw,speed),Number(raw));
 const age={...speed,minimum:0,maximum:10000,integer:true};assert.equal(editor.parseCardNumber('0',age),0);assert.equal(editor.parseCardNumber('0.1',age),null);
});


test('character card V2 exposes separate visual field sections without media requests',async()=>{
 const fs=await import('node:fs');const module=await import('node:module');const ts=await import('typescript');const url=await import('node:url');
 const hook=module.registerHooks({load(path,context,next){if(path.endsWith('.tsx')&&path.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(fs.readFileSync(url.fileURLToPath(path),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(path,context);}});
 let sections,provider;try{sections=await Promise.all(['profile','private','media','creation'].map(name=>import('../src/character-card-'+name+'-form.tsx')));provider=(await import('../src/i18n.tsx')).StudioI18nProvider;}catch{sections=null;}finally{hook.deregister();}
 assert.ok(sections,'the card needs native visual controls for all four sections');
 const {createElement}=await import('react');const {renderToStaticMarkup}=await import('react-dom/server');const {upgradeCharacterCard}=await import('../src/character-card-editor.ts');
 const definition=upgradeCharacterCard(legacy());definition.media.materials=[{key:'portrait',kind:'image',label:'Unfetched media',locator:{kind:'https_url',url:'https://example.invalid/not-loaded.png'}}];
 const originalFetch=globalThis.fetch;let requests=0;globalThis.fetch=()=>{requests++;throw Error('No authoring media fetch allowed');};
 try{const components=[sections[0].CharacterCardProfileForm,sections[1].CharacterCardPrivateForm,sections[2].CharacterCardMediaForm,sections[3].CharacterCardCreationForm];
 const html=components.map(Component=>renderToStaticMarkup(createElement(provider,{initialLocale:'en-US'},createElement(Component,{definition,disabled:false,onChange(){},onInvalid(){},onRawEdit(){}})))).join('');
 for(const label of ['Display name','Fictional age','Welcome messages','Example dialogues','Literal keyword entries','Materials','Voice declarations','Image specification','Motion specification','Voice clone specification','Audition specifications','Distribution intent'])assert.ok(html.includes(label),label);
 assert.match(html,/textarea/);assert.match(html,/type="checkbox"/);assert.ok(html.includes('https://example.invalid/not-loaded.png'));
 assert.doesNotMatch(html,/<(?:img|audio|video|iframe)\b|\bsrc=|\bhref=/);assert.equal(requests,0);
 }finally{globalThis.fetch=originalFetch;}
});


test('an incomplete card number blocks controller writes and is cleared when the editor selection changes',async()=>{
 let writes=0;const {controller}=library({createCharacterAsset:async()=>{writes++;throw Error('unexpected network write');}});controller.newCharacter();controller.edit(legacy());
 assert.equal(typeof controller.setFieldDraftInvalid,'function');controller.setFieldDraftInvalid('number-row',true);await controller.save();assert.equal(writes,0);assert.equal(controller.state.original,null);assert.equal(controller.hasInvalidDrafts,true);
 controller.newCharacter({discard:controller.captureDiscardBoundary('new')});assert.equal(controller.hasInvalidDrafts,false);controller.edit(legacy());controller.setFieldDraftInvalid('old-row',true);controller.dispose();assert.equal(controller.hasInvalidDrafts,false);controller.setFieldDraftInvalid('late-old-row',true);assert.equal(controller.hasInvalidDrafts,false);
});


const cardFixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const wait=()=>{let resolve;const promise=new Promise(r=>resolve=r);return{promise,resolve};};
async function cardSnapshot(definition,revision=1,status='active'){const metadata={characterAssetId:'de_characterasset_11111111111111111111111111',revision,status,contentHash:await jsonFingerprint(definition),createdAt:'2026-10-31T04:'+String(revision-1).padStart(2,'0')+':00Z'};metadata.etag=await characterAssetEntityTag(metadata);return{availability:'available',metadata,definition:structuredClone(definition)};}
async function cardProof(definition,key,previous=null,kind=previous?'character.update':'character.create'){const snapshot=await cardSnapshot(definition,previous?previous.revision+1:1,kind==='character.archive'?'archived':'active');const requestFingerprint=kind==='character.create'?await characterAssetCreateFingerprint({definition}):kind==='character.update'?await characterAssetUpdateFingerprint(previous.characterAssetId,previous.etag,{definition}):await characterAssetArchiveFingerprint(previous.characterAssetId,previous.etag,{reason:'owner_requested'});return{kind:'located',receipt:{operationId:'de_operation_'+String(snapshot.metadata.revision).padStart(26,'0'),operationType:kind,targetId:previous?.characterAssetId??'character-assets',idempotencyKey:key,requestFingerprint,previousMetadata:previous,metadata:snapshot.metadata,createdAt:snapshot.metadata.createdAt},snapshot};}

test('a forbidden character read hides loaded V2 private bodies without revoking the session or inventing erasure',async()=>{
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));let denied=false;
 const {controller,session}=library({getCharacterAssetHead:async()=>{if(denied)throw new ApiError('forbidden','resource denied',403);return{metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot};}});
 await controller.open(snapshot.metadata.characterAssetId);assert.equal(controller.state.definition.schemaVersion,'2');controller.enableFullCard();denied=true;await controller.open(snapshot.metadata.characterAssetId);
 assert.equal(controller.state.definition,null,'a resource denial must hide a loaded private portrayal');assert.equal(controller.state.snapshot,null);assert.equal(controller.state.loaded,null);assert.equal(session.capture().principalId,'author-v2');assert.equal(controller.state.baseline.characterAssetId,snapshot.metadata.characterAssetId);
 denied=false;await controller.open(snapshot.metadata.characterAssetId);controller.useLoaded();assert.deepEqual(controller.state.definition,snapshot.definition,'403 is not an erasure tombstone');
});


test('character card visual field registry covers every V1 and V2 schema branch',async t=>{
 const {characterBaseFields,characterCardFields}=await import('../src/character-card-editor.ts');
 const schema=JSON.parse(readFileSync(new URL('../../../contracts/json-schema/dreamecho.schema.json',import.meta.url),'utf8'));const defs=schema.$defs;let leaves=0;
 const resolve=source=>{while(source.$ref)source=defs[source.$ref.split('/').pop()];return source;};
 function check(field,source,path){
  let raw=resolve(source);const nullable=raw.oneOf?.some(item=>item.type==='null')??false;
  if(nullable){assert.equal(field.nullable,true,path+' null control');raw=resolve(raw.oneOf.find(item=>item.type!=='null'));}
  if(raw.oneOf){assert.equal(field.kind,'union',path);const variants={};for(let branch of raw.oneOf){branch=resolve(branch);const discriminator=branch.properties.kind;for(const kind of discriminator.enum??[discriminator.const])variants[kind]=branch;}
   assert.deepEqual(Object.keys(field.variants).sort(),Object.keys(variants).sort(),path+' variants');for(const [kind,branch] of Object.entries(variants)){const expected={...branch.properties};delete expected.kind;assert.deepEqual(Object.keys(field.variants[kind]).sort(),Object.keys(expected).sort(),path+'.'+kind);for(const [key,value] of Object.entries(expected))check(field.variants[kind][key],value,path+'.'+kind+'.'+key);}return;
  }
  if(raw.type==='object'){assert.equal(field.kind,'object',path);assert.deepEqual(Object.keys(field.fields).sort(),Object.keys(raw.properties).sort(),path);for(const [key,value]of Object.entries(raw.properties))check(field.fields[key],value,path+'.'+key);return;}
  if(raw.type==='array'){assert.equal(field.kind,'array',path);assert.equal(field.maximum,raw.maxItems,path);check(field.item,raw.items,path+'[]');return;}
  leaves++;
  if(raw.const!==undefined){assert.equal(field.kind,'literal',path);assert.equal(field.value,raw.const,path);return;}
  if(raw.enum){assert.equal(field.kind,'select',path);assert.deepEqual(field.options,raw.enum,path);return;}
  if(raw.type==='string'){assert.ok(field.kind==='text'||field.kind==='reference',path);if(field.kind==='text'){if(raw.maxLength!==undefined)assert.equal(field.maximum,raw.maxLength,path);if(raw.minLength!==undefined)assert.equal(field.minimum,raw.minLength,path);}return;}
  if(raw.type==='boolean'){assert.equal(field.kind,'boolean',path);return;}
  assert.equal(field.kind,'number',path);assert.equal(field.integer,raw.type==='integer',path);assert.equal(field.minimum,raw.minimum,path);assert.equal(field.maximum,raw.maximum,path);
 }
 for(const [key,field] of Object.entries(characterBaseFields))check(field,defs.CharacterAssetDefinitionV1.properties[key],key);
 for(const [key,field] of Object.entries(characterCardFields))check(field,defs.CharacterAssetDefinitionV2.properties[key],key);
 t.diagnostic('Exact visual leaf variants checked against canonical schema: '+leaves);
});

test('a complete V2 character is created and updated through exact full-body receipts while later edits survive',async()=>{
 const full=cardFixture('CharacterAssetDefinitionV2');const gate=wait();let created,stored,creates=0,updates=0;
 const {controller}=library({createCharacterAsset:async(request,key)=>{creates++;created=structuredClone(request);await gate.promise;const proof=await cardProof(request.definition,key);stored=proof.snapshot;return proof;},updateCharacterAsset:async(id,request,key,tag)=>{updates++;assert.equal(id,stored.metadata.characterAssetId);assert.equal(tag,stored.metadata.etag);const proof=await cardProof(request.definition,key,stored.metadata);stored=proof.snapshot;return proof;},getCharacterAssetHead:async()=>({metadata:stored.metadata,headOperationId:'de_operation_'+String(stored.metadata.revision).padStart(26,'0'),snapshot:stored})});
 controller.newCharacter();controller.edit(full);const saving=controller.save();await controller.save();while(!created)await new Promise(resolve=>setImmediate(resolve));assert.equal(creates,1);assert.deepEqual(created.definition,full);
 const later=structuredClone(full);later.portrayal.backgroundStory='Independent later private portrayal';later.knowledge.entries[0].content='Independent later authored entry';controller.edit(later);gate.resolve();await saving;
 assert.equal(controller.state.phase,'saved');assert.deepEqual(controller.state.snapshot.definition,full);assert.deepEqual(controller.state.definition,later);assert.equal(controller.state.dirty,true);assert.equal(controller.pick(),null);
 await controller.save();assert.equal(creates,1);assert.equal(updates,1);assert.equal(controller.state.baseline.revision,2);assert.deepEqual(stored.definition,later);assert.equal(controller.state.dirty,false);
 await controller.open(stored.metadata.characterAssetId);assert.deepEqual(controller.state.definition,later);assert.equal(controller.pick().metadata.contentHash,await jsonFingerprint(later));
});

test('upgrading an existing V1 character saves V2 as a new revision without rewriting the old body',async()=>{
 const v1=cardFixture('CharacterAssetDefinition');const first=await cardSnapshot(v1);const originalHash=first.metadata.contentHash;let written;
 const {controller}=library({getCharacterAssetHead:async()=>({metadata:first.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:first}),updateCharacterAsset:async(id,request,key,tag)=>{assert.equal(id,first.metadata.characterAssetId);assert.equal(tag,first.metadata.etag);written=structuredClone(request);return cardProof(request.definition,key,first.metadata);},readCharacterAssetRevision:async()=>first});
 await controller.open(first.metadata.characterAssetId);assert.equal(Object.hasOwn(controller.state.definition,'schemaVersion'),false);controller.enableFullCard();assert.equal(controller.state.baseline.contentHash,originalHash);await controller.save();
 assert.equal(written.definition.schemaVersion,'2');assert.equal(controller.state.baseline.revision,2);assert.equal(Object.hasOwn(first.definition,'schemaVersion'),false);assert.equal(await jsonFingerprint(first.definition),originalHash);
 await controller.loadRevision(first.metadata.characterAssetId,1);assert.deepEqual(controller.state.loaded.definition,v1);assert.equal(controller.state.baseline.revision,2,'history is not a request to downgrade the working head');
});

for(const loss of ['network','503','invalid_response'])test('V2 '+loss+' stays bound to its original operation and preserves later private edits during recovery',async()=>{
 const full=cardFixture('CharacterAssetDefinitionV2');let request,key,proof,located=false,writes=0,reads=0;
 const {controller}=library({createCharacterAsset:async(r,k)=>{writes++;request=structuredClone(r);key=k;proof=await cardProof(r.definition,k);if(loss==='503')throw new ApiError('unavailable','unknown commit',503);if(loss==='invalid_response')return {...proof,snapshot:{...proof.snapshot,definition:{...full,displayName:'Wrong body'}}};throw Error('lost response');},readCharacterAssetOriginal:async query=>{reads++;assert.equal(query.idempotencyKey,key);assert.equal(query.requestFingerprint,proof.receipt.requestFingerprint);return located?proof:{kind:'not_located',resultIsNoncommitProof:false};}});
 controller.newCharacter();controller.edit(full);await controller.save();assert.equal(controller.state.phase,'unknown');const original=structuredClone(controller.state.original);const later=structuredClone(full);later.portrayal.characterNotes='Later private note';controller.edit(later);
 await controller.save();controller.newCharacter();controller.enableFullCard();await controller.recover();assert.equal(controller.state.phase,'unknown');assert.deepEqual(controller.state.original,original);assert.equal(writes,1);assert.equal(reads,1);
 located=true;await controller.recover();assert.equal(controller.state.phase,'saved');assert.deepEqual(controller.state.definition,later);assert.deepEqual(controller.state.snapshot.definition,request.definition);assert.equal(controller.state.dirty,true);assert.equal(writes,1);
});

test('switching accounts during a V2 fingerprint prevents dispatch and disposes every private section',async()=>{
 let writes=0;const {controller,session}=library({createCharacterAsset:async()=>{writes++;throw Error('must not dispatch');}});controller.newCharacter();controller.edit(cardFixture('CharacterAssetDefinitionV2'));const writing=controller.save();session.switchSession({principalId:'another-author',sessionEpoch:2,accessToken:'different-session'});await writing;
 assert.equal(writes,0);assert.equal(controller.state.phase,'disposed');for(const key of ['definition','snapshot','loaded','page','original','receipt'])assert.equal(controller.state[key],null,key);
});

test('a late V2 authentication failure cannot clear the replacement account session',async()=>{
 const gate=wait();let sent=false;const {controller,session}=library({createCharacterAsset:async()=>{sent=true;await gate.promise;throw new ApiError('authentication','old session',401);}});controller.newCharacter();controller.edit(cardFixture('CharacterAssetDefinitionV2'));const writing=controller.save();while(!sent)await new Promise(resolve=>setImmediate(resolve));session.switchSession({principalId:'replacement-author',sessionEpoch:2,accessToken:'replacement'});gate.resolve();await writing;
 assert.equal(controller.state.phase,'disposed');assert.equal(session.capture().principalId,'replacement-author');assert.equal(controller.state.definition,null);
});

test('a forbidden V2 write hides a server-derived edited card but retains its original metadata',async()=>{
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));const {controller,session}=library({getCharacterAssetHead:async()=>({metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot}),updateCharacterAsset:async()=>{throw new ApiError('forbidden','resource denied',403);}});await controller.open(snapshot.metadata.characterAssetId);const changed=structuredClone(snapshot.definition);changed.portrayal.characterNotes='Local edit to loaded secret';controller.edit(changed);await controller.save();
 assert.equal(controller.state.definition,null);assert.equal(controller.state.snapshot,null);assert.equal(controller.state.loaded,null);assert.equal(controller.state.original.operationType,'character.update');assert.equal(controller.state.baseline.characterAssetId,snapshot.metadata.characterAssetId);assert.equal(session.capture().principalId,'author-v2');
});

test('a forbidden catalog read preserves an independent local V2 draft without treating it as server body',async()=>{
 const full=cardFixture('CharacterAssetDefinitionV2');const {controller,session}=library({listCharacterAssets:async()=>{throw new ApiError('forbidden','catalog denied',403);}});controller.newCharacter();controller.edit(full);await controller.search();assert.deepEqual(controller.state.definition,full);assert.equal(controller.state.page,null);assert.equal(session.capture().principalId,'author-v2');
});

test('archiving V2 preserves its full private definition and blocks new world adoption',async()=>{
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));const {controller}=library({getCharacterAssetHead:async()=>({metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot}),archiveCharacterAsset:async(id,request,key,tag)=>{assert.equal(tag,snapshot.metadata.etag);assert.deepEqual(request,{reason:'owner_requested'});return cardProof(snapshot.definition,key,snapshot.metadata,'character.archive');}});await controller.open(snapshot.metadata.characterAssetId);await controller.archive();assert.equal(controller.state.baseline.status,'archived');assert.deepEqual(controller.state.definition,snapshot.definition);assert.equal(controller.pick(),null);
});

test('V2 story adoption copies only the public base and exact version reference',async()=>{
 const {adoptLibraryCharacter,emptyWorldDefinition}=await import('../src/world-authoring.ts');const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));const world=adoptLibraryCharacter(emptyWorldDefinition(),snapshot);const actor=world.characters[0];assert.equal(actor.displayName,snapshot.definition.displayName);assert.equal(actor.publicDescription,snapshot.definition.publicDescription);
 for(const name of ['profile','portrayal','knowledge','media','creation','distribution','tags','extensions'])assert.equal(Object.hasOwn(actor,name),false,name);assert.equal(world.characterReferences[0].revision,snapshot.metadata.revision);assert.equal(world.characterReferences[0].contentHash,snapshot.metadata.contentHash);
});


test('card number drafts reject decimal precision loss before integer and interval admission',async()=>{
 const {parseCardNumber}=await import('../src/character-card-editor.ts');const integer={kind:'number',label:'Age',minimum:0,maximum:10000,integer:true};const speed={...integer,integer:false,minimum:0.5,maximum:2};
 assert.equal(parseCardNumber('0.999999999999999999999',integer),null);assert.equal(parseCardNumber('1.0000000000000001',speed),null);assert.equal(parseCardNumber('1.00000000000000001',speed),null);
 assert.equal(parseCardNumber('1.00',integer),1);assert.equal(parseCardNumber('0.10000000000000000',{...speed,minimum:0}),0.1);
 const tiny='0.'+'0'.repeat(99)+'1';assert.equal(parseCardNumber(tiny,{...speed,minimum:0}),1e-100,'canonical scientific notation must compare exactly and within a bounded budget');
});


test('a retained card form callback cannot repopulate a denied body or edit another selection',async()=>{
 const editor=await import('../src/character-card-editor.ts');assert.equal(typeof editor.characterCardFormBinding,'function');
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));let denied=false;const {controller}=library({getCharacterAssetHead:async()=>{if(denied)throw new ApiError('forbidden','resource denied',403);return{metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot};}});await controller.open(snapshot.metadata.characterAssetId);const old=editor.characterCardFormBinding(controller);denied=true;await controller.open(snapshot.metadata.characterAssetId);
 old.onChange(['portrayal','characterNotes'],'Late old input');old.onRawEdit();old.onInvalid('late-number',true);assert.equal(controller.state.definition,null);assert.equal(controller.hasInvalidDrafts,false);
 controller.newCharacter();controller.edit(legacy());old.onChange(['displayName'],'Wrong target');assert.equal(controller.state.definition.displayName,legacy().displayName);
 const current=editor.characterCardFormBinding(controller);current.onChange(['displayName'],'Current independent edit');assert.equal(controller.state.definition.displayName,'Current independent edit');
});


test('a pre-denial V2 save ACK preserves its exact receipt without reviving private bodies',async()=>{
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));const gate=wait();let sent=false;
 const {controller}=library({getCharacterAssetHead:async()=>({metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot}),updateCharacterAsset:async(_id,r,key)=>{sent=true;await gate.promise;return cardProof(r.definition,key,snapshot.metadata);},listCharacterAssets:async()=>{throw new ApiError('forbidden','catalog denied',403);}});
 await controller.open(snapshot.metadata.characterAssetId);const changed=structuredClone(snapshot.definition);changed.portrayal.characterNotes='Submitted private text';controller.edit(changed);const writing=controller.save();while(!sent)await new Promise(resolve=>setImmediate(resolve));const original=structuredClone(controller.state.original);await controller.search();assert.equal(controller.state.definition===null,true);gate.resolve();await writing;
 assert.equal(controller.state.receipt?.idempotencyKey,original.idempotencyKey,'real original metadata must survive the body denial');for(const key of ['definition','snapshot','loaded','page'])assert.equal(controller.state[key]===null,true,key);assert.notEqual(controller.state.phase,'erased');
});

test('a pre-denial V2 head read cannot refill the loaded candidate after a concurrent forbidden catalog read',async()=>{
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));const gate=wait();let slow=false;
 const {controller}=library({getCharacterAssetHead:async()=>{if(slow)await gate.promise;return{metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot};},listCharacterAssets:async()=>{throw new ApiError('forbidden','catalog denied',403);}});
 await controller.open(snapshot.metadata.characterAssetId);slow=true;const reading=controller.open(snapshot.metadata.characterAssetId);await controller.search();gate.resolve();await reading;for(const key of ['definition','snapshot','loaded','page'])assert.equal(controller.state[key]===null,true,key);
});

test('a pre-denial character catalog read cannot refill private page titles after a forbidden head read',async()=>{
 const snapshot=await cardSnapshot(cardFixture('CharacterAssetDefinitionV2'));const gate=wait();let denied=false;
 const page={items:[{metadata:snapshot.metadata,displayName:snapshot.definition.displayName,publicDescription:snapshot.definition.publicDescription,tags:snapshot.definition.tags}],watermark:1,nextCursor:null};
 const {controller}=library({getCharacterAssetHead:async()=>{if(denied)throw new ApiError('forbidden','head denied',403);return{metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot};},listCharacterAssets:async()=>{await gate.promise;return page;}});
 await controller.open(snapshot.metadata.characterAssetId);const reading=controller.search();denied=true;await controller.open(snapshot.metadata.characterAssetId);gate.resolve();await reading;assert.equal(controller.state.page===null,true);assert.equal(controller.state.definition===null,true);
});

