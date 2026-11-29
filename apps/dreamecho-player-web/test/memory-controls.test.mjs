import test from 'node:test';
import assert from 'node:assert/strict';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {PlayerMemoryControls} from '../src/memory-controls.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
const id=(kind,n='0')=>`de_${kind}_${n.repeat(26)}`;
const target=n=>({instanceId:id('instance'),branchId:id('branch'),memoryId:id('memory',n),observerCharacterId:id('character')});
const body='A roleplay statement: I did not promise. Only if they return tomorrow.';
const rawDigest=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(body));const bodyHash='sha256:'+Array.from(new Uint8Array(rawDigest),b=>b.toString(16).padStart(2,'0')).join('');
const source={sourceId:id('source'),sourceRevision:1,contentHash:bodyHash,governanceRevision:{scopeRevision:1,sourceEpoch:1,deletionEpoch:0,suppressionEpoch:0,purposeControlRevision:0,permissionRevision:0}};
const selection=n=>({target:target(n),revision:1,source:structuredClone(source),purpose:'character_response'});
async function available(t,q){const manifest={sources:[q.source],governanceRevision:q.source.governanceRevision},now=Date.now();return {kind:'available',memoryId:t.memoryId,observerCharacterId:t.observerCharacterId,memoryRevision:1,source:q.source,primarySource:q.source,sourceKind:'message',purpose:'character_response',text:body,sourceManifest:{...manifest,manifestHash:await jsonFingerprint(manifest)},issuedAt:new Date(now).toISOString(),expiresAt:new Date(now+30000).toISOString()};}
const owner=()=>{const s=new SessionManager();s.switchSession({principalId:id('principal'),sessionEpoch:1,accessToken:'controlled-local-player'});return s;};
test('memory unknown survives scope detachment and recovers only its original key and fingerprint',async()=>{
 const session=owner();let posts=0,reads=0,seen;const api={readSource:available,control:async(t,r,k,current)=>{assert.equal(current(),true);posts++;throw Error('response lost');},original:async(t,q)=>{reads++;seen={t,q};return {kind:'not_located',resultIsNoncommitProof:false};}};
 const c=new PlayerMemoryControls(api,session);c.select(selection('0'));await c.inspectSource();c.edit('Not unless tomorrow.');await c.correct('inaccurate');assert.equal(c.state.phase,'unknown');const original=c.state.original;c.select(selection('1'));c.select(selection('0'));assert.equal(c.state.phase,'unknown');await c.correct('inaccurate');assert.equal(posts,1);await c.recover();assert.equal(reads,1);assert.deepEqual(seen.q,original);assert.deepEqual(seen.t,target('0'));assert.equal(c.state.phase,'unknown');session.switchSession(null);assert.equal(c.state.source,null);assert.equal(c.state.original,null);
});
test('memory reentrant selection before hashing never dispatches the detached command',async()=>{
 const session=owner();let posts=0;const api={readSource:available,control:async()=>{posts++;throw Error('must not run');},original:async()=>({kind:'not_located',resultIsNoncommitProof:false})};const c=new PlayerMemoryControls(api,session);c.select(selection('0'));await c.inspectSource();c.edit('Exact correction');let changed=false;c.subscribe(()=>{if(!changed&&c.state.phase==='writing'){changed=true;c.select(selection('1'));}});await c.correct('inaccurate');assert.equal(posts,0);assert.equal(c.state.selection.target.memoryId,id('memory','1'));c.dispose();
});
test('memory late source response cannot repopulate a detached source panel',async()=>{
 const session=owner();let resolve;const ready=new Promise(r=>resolve=r);const api={readSource:()=>ready,control:async()=>{throw Error('unused');},original:async()=>({kind:'not_located',resultIsNoncommitProof:false})};const c=new PlayerMemoryControls(api,session);c.select(selection('0'));const pending=c.inspectSource();c.select(selection('1'));resolve(await available(target('0'),{source}));await pending;assert.equal(c.state.source,null);assert.equal(c.state.selection.target.memoryId,id('memory','1'));c.dispose();
});
