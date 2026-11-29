import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {jsonFingerprint,characterAssetEntityTag} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {CharacterLibrary} from '../src/character-library.ts';
import {characterGenerationPort} from '../src/performance-generation-controller.ts';

async function setup(wait=null){
 const a=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CharacterAssetSnapshot.json',import.meta.url),'utf8'));
 const b=structuredClone(a);b.definition.publicDescription='Saved generated description';b.metadata.revision=2;b.metadata.contentHash=await jsonFingerprint(b.definition);b.metadata.etag=await characterAssetEntityTag(b.metadata);
 const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'synthetic'});
 const editor=new CharacterLibrary(session,{getCharacterAssetHead:async()=>({metadata:a.metadata,snapshot:a,headOperationId:'de_operation_'+'0'.repeat(26)}),readCharacterAssetRevision:async()=>{if(wait)await wait;return b;}});
 await editor.open(a.metadata.characterAssetId);const port=characterGenerationPort(()=>editor,'publicDescription');
 const metadata={kind:'character_asset',...Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,b.metadata[k]]))};
 return {editor,port,metadata,a,b};
}
test('dirty local edits survive and blocked generated history adoption reports false',async()=>{const {editor,port,metadata,a}=await setup();editor.edit({...editor.state.definition,displayName:'Unsaved newer name'});const expected={...port.capture(),definition:null};assert.equal(await port.loadAdopted(metadata,expected),false);assert.equal(editor.state.definition.displayName,'Unsaved newer name');assert.equal(editor.state.baseline.revision,a.metadata.revision);});
test('clean character reports success only after adopting the exact requested revision',async()=>{const {editor,port,metadata,b}=await setup();const expected={...port.capture(),definition:null};assert.equal(await port.loadAdopted(metadata,expected),true);assert.equal(editor.state.baseline.revision,b.metadata.revision);assert.equal(editor.state.baseline.contentHash,b.metadata.contentHash);assert.equal(editor.state.definition.publicDescription,b.definition.publicDescription);});
test('new edits while the history read is pending prevent adopting its result',async()=>{let finish;const gate=new Promise(r=>{finish=r});const {editor,port,metadata,a}=await setup(gate);const expected={...port.capture(),definition:null};const pending=port.loadAdopted(metadata,expected);editor.edit({...editor.state.definition,displayName:'Newer edit'});finish();assert.equal(await pending,false);assert.equal(editor.state.definition.displayName,'Newer edit');assert.equal(editor.state.baseline.revision,a.metadata.revision);});
test('invalid raw field prevents replacement and reports false',async()=>{const {editor,port,metadata,a}=await setup();editor.setFieldDraftInvalid('pending-number',true);const expected={...port.capture(),definition:null};assert.equal(await port.loadAdopted(metadata,expected),false);assert.equal(editor.hasInvalidDrafts,true);assert.equal(editor.state.baseline.revision,a.metadata.revision);});
