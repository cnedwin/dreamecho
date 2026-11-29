import test from 'node:test';
import assert from 'node:assert/strict';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {CharacterLibrary} from '../src/character-library.ts';
function setup(){const session=new SessionManager();session.switchSession({principalId:'test-author',sessionEpoch:1,accessToken:'test'});return {session,controller:new CharacterLibrary(session,{})};}
test('new character preserves dirty draft until the same draft is explicitly confirmed',()=>{
 const {controller}=setup();controller.newCharacter();controller.edit({...controller.state.definition,displayName:'unsaved'});
 controller.newCharacter();assert.equal(controller.state.definition.displayName,'unsaved');
 const stale=controller.captureDiscardBoundary('new');controller.edit({...controller.state.definition,displayName:'newer'});controller.newCharacter({discard:stale});assert.equal(controller.state.definition.displayName,'newer');
 const current=controller.captureDiscardBoundary('new');controller.newCharacter({discard:current});assert.notEqual(controller.state.definition.displayName,'newer');
});
test('confirmation cannot outlive the account and invalid fields are protected',()=>{
 const {session,controller}=setup();controller.newCharacter();controller.setFieldDraftInvalid('raw',true);const boundary=controller.captureDiscardBoundary('new');
 session.switchSession({principalId:'other-author',sessionEpoch:2,accessToken:'test2'});controller.newCharacter({discard:boundary});assert.equal(controller.state.phase,'disposed');
});


test('loaded version requires confirmation bound to current draft and read',async()=>{
 const {jsonFingerprint,characterAssetEntityTag}=await import('../../../packages/dreamecho-ui/src/fingerprint.ts');
 const definition={displayName:'saved',publicDescription:'description',tags:[],extensions:[]};
 const metadata={characterAssetId:'de_characterasset_11111111111111111111111111',revision:1,status:'active',contentHash:await jsonFingerprint(definition),createdAt:'2026-10-31T04:00:00Z'};metadata.etag=await characterAssetEntityTag(metadata);
 const snapshot={availability:'available',metadata,definition};const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'test'});
 const controller=new CharacterLibrary(session,{getCharacterAssetHead:async()=>({metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot})});
 await controller.open(metadata.characterAssetId);controller.edit({...definition,displayName:'unsaved'});await controller.open(metadata.characterAssetId);
 controller.useLoaded();assert.equal(controller.state.definition.displayName,'unsaved');
 const stale=controller.captureDiscardBoundary('loaded');await controller.open(metadata.characterAssetId);controller.useLoaded({discard:stale});assert.equal(controller.state.definition.displayName,'unsaved');
 controller.useLoaded({discard:controller.captureDiscardBoundary('loaded')});assert.equal(controller.state.definition.displayName,'saved');
});
