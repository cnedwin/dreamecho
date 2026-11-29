import test from 'node:test';
import assert from 'node:assert/strict';
import {createContentTransfer,parseContentTransfer,serializeContentTransfer,parseContentTransferPayloadJson} from '../src/content-transfer.ts';
import {validateJTGORoleContentPayload} from '../src/character-jtgo-export.ts';
const payload='{ "basic":{"name":"Mira","age":50000},"image":{"catalogImageModelId":9223372036854775807}}';
const input=()=>({kind:'character',originPlatform:'jtgo',payloadFormat:'jtgo.role_content.v1',payloadJson:payload,sourceReference:{sourceId:'9007199254740993123',sourceRevision:'9007199254740993124'},sidecar:{originalPayloadJson:payload,preservedFields:[{path:'/unknown',rawJson:'900719925474099312345'}],diagnostics:[],referenceBindings:[]}});
const adapters={'jtgo.role_content.v1':validateJTGORoleContentPayload};
test('shared transfer exports and reopens exact native text and string source references without dispatch',async()=>{
 const before=input(),envelope=await createContentTransfer(before,adapters),opened=await parseContentTransfer(serializeContentTransfer(envelope),adapters);assert.equal(opened.payloadJson,payload);assert.deepEqual(opened.sourceReference,before.sourceReference);assert.deepEqual(opened.sidecar,before.sidecar);assert.deepEqual(before,input());assert.equal(Object.hasOwn(opened,'operation'),false);
});
test('transfer validation requires the corresponding adapter hash kind and closed data',async()=>{
 const good=await createContentTransfer(input(),adapters);await assert.rejects(()=>parseContentTransfer(JSON.stringify(good),{}),/TRANSFER_ADAPTER_REQUIRED/);
 for(const mutate of [e=>e.payloadJson+=' ',e=>e.kind='world',e=>e.sidecar.permission='approved',e=>e.sourceReference.sourceId=123]){const e=structuredClone(good);mutate(e);await assert.rejects(()=>parseContentTransfer(JSON.stringify(e),adapters));}
 await assert.rejects(()=>parseContentTransfer(JSON.stringify(good).replace('"schemaVersion":"1"','"schemaVersion":"1","schemaVersion":"1"'),adapters));
});
test('transfer lexical index preserves large unknown numeric tokens and escaped field paths',()=>{
 const raw='{"a/b":{"~key":[900719925474099312345,"🙂"]}}',document=parseContentTransferPayloadJson(raw),node=document.nodes.find(n=>n.pointer==='/a~1b/~0key/0');assert.equal(node.numberToken,'900719925474099312345');assert.equal(raw.slice(node.start,node.end),node.numberToken);assert.equal(document.text,raw);assert.throws(()=>parseContentTransferPayloadJson('{"x":1,"x":2}'));assert.throws(()=>parseContentTransferPayloadJson('{"x":"\\ud800"}'));
});
