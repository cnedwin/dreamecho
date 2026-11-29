import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {newSnapshotDefinition} from '../src/authoring.ts';
import {bindGameplayTemplate,decodeGameplayComponentCatalog,validateGameplayAssemblyConfiguration} from '../../../packages/dreamecho-ui/src/template-registry.ts';
import {GameplayComponentRegistryHttp} from '../../../packages/dreamecho-ui/src/template-registry-http.ts';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
const fixture=()=>JSON.parse(readFileSync(new URL('./fixtures/gameplay-component-catalog.json',import.meta.url),'utf8'));

test('registered narrative template binds current configuration without modifying the authored rule fields',async()=>{
 const catalog=await decodeGameplayComponentCatalog(fixture()),source=newSnapshotDefinition(),before=structuredClone(source);const next=await bindGameplayTemplate(source,catalog,'builtin.narrative_story');
 assert.deepEqual(source,before);assert.deepEqual(next.scenes,before.scenes);assert.deepEqual(next.characters,before.characters);assert.equal(next.componentAssembly.components.length,1);assert.equal(next.componentAssembly.components[0].componentId,'builtin.story');assert.equal(next.componentAssembly.registryHash,catalog.registryHash);await validateGameplayAssemblyConfiguration(next,catalog);
 const prose={...next,title:'Unrelated prose edit'};await validateGameplayAssemblyConfiguration(prose,catalog);
 const drift=structuredClone(next);drift.scenes[0].sceneId='de_scene_00000000000000000000000099';await assert.rejects(validateGameplayAssemblyConfiguration(drift,catalog));
});

test('template binding refuses an incomplete branching composition and does not infer missing rules',async()=>{
 const source=newSnapshotDefinition();await assert.rejects(bindGameplayTemplate(source,fixture(),'builtin.branching_story'));assert.equal(source.componentAssembly,undefined);assert.equal(source.scenes.length,1);
 const next=await bindGameplayTemplate(source,fixture(),'builtin.sandbox_story');const missing=structuredClone(next);missing.componentAssembly.components=[];await assert.rejects(validateGameplayAssemblyConfiguration(missing));
});

test('catalog rejects remote code installation unknown implementations and changed capability matrices',async()=>{
 for(const mutate of [c=>{c.externalCodePolicy.remoteScripts=true;},c=>{c.externalCodePolicy.publicInstallation=true;},c=>{c.components[0].remoteUrl='https://example.invalid/plugin.js';},c=>{c.components[0].implementationHash='sha256:'+'f'.repeat(64);},c=>{c.components[0].componentId='vendor.remote_script';},c=>{c.components[0].requiredCapabilities=['world.wallet.write'];},c=>{c.registryVersion='latest';}]){const c=fixture();mutate(c);await assert.rejects(decodeGameplayComponentCatalog(c));}
});

test('installed catalog transport is read only and old-session responses cannot be adopted',async()=>{
 const session=new SessionManager(),binding={principalId:'de_principal_00000000000000000000000001',sessionEpoch:1,accessToken:'test'};session.switchSession(binding);let complete;const http=new GameplayComponentRegistryHttp(session,{baseUrl:'http://localhost',fetch:async(input,options)=>{assert.match(String(input),/\/content-component-catalog$/);assert.equal(options.method,'GET');assert.equal(options.body,undefined);assert.equal(Object.hasOwn(options.headers,'Idempotency-Key'),false);return new Promise(resolve=>{complete=resolve;});}});const pending=http.read();session.switchSession({...binding,accessToken:'replacement'});complete(new Response(JSON.stringify(fixture()),{status:200,headers:{'cache-control':'no-store'}}));await assert.rejects(pending);
});
