import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi} from '../src/api.ts';
const fixture=n=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${n}.json`,import.meta.url),'utf8'));
test('private world directory is bounded current summaries rather than a published or recovered result',async()=>{
 const {decodeContentPackageList:decode}=await import('../src/content-catalog.ts');const page=fixture('ContentPackageList');assert.deepEqual(await decode(page,{limit:20,cursor:null}),page);assert.deepEqual(await decode({items:[],watermark:0,nextCursor:null}),{items:[],watermark:0,nextCursor:null});
 for(const mutate of [v=>{v.items[0].definition={private:'body'};},v=>{v.items[0].published=true;},v=>{v.items[0].metadata.etag='"invalid"';},v=>{v.items.push(structuredClone(v.items[0]));},v=>{v.watermark='2026-10-31T04:00:00Z';},v=>{v.nextCursor='raw';},v=>{v.items[0].title='\ud800';}]){const bad=structuredClone(page);mutate(bad);await assert.rejects(()=>decode(bad,{limit:20,cursor:null}));}
});
test('world directory decoder freezes summary bytes before tag hashing and never orders by wall clock',async()=>{
 const {decodeContentPackageList:decode}=await import('../src/content-catalog.ts');const page=fixture('ContentPackageList');page.items[0].updatedAt='2026-10-30T00:00:00Z';const before=structuredClone(page);const pending=decode(page);page.items[0].title='Changed during digest';assert.deepEqual(await pending,before);
});
test('world directory API is a read-only scoped POST without minting an original write',async()=>{
 const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const page=fixture('ContentPackageList');let captured;const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async(url,init)=>{captured={url,init};return Response.json(page);}});const query={limit:20,cursor:null};assert.deepEqual(await api.listContentPackages(query),page);assert.match(captured.url,/\/content-package-list-queries$/);assert.equal(captured.init.method,'POST');assert.equal(captured.init.headers['Idempotency-Key'],undefined);assert.equal(captured.init.headers['If-Match'],undefined);assert.deepEqual(JSON.parse(captured.init.body),query);
});
