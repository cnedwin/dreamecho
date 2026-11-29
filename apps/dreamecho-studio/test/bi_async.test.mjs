import test from 'node:test';
import assert from 'node:assert/strict';
import {decodeBIAsyncReport} from '../../../packages/dreamecho-ui/src/bi_async.ts';
const now=()=>new Date();
function fixture(){let issued=now(),expires=new Date(issued.getTime()+10000);return {schemaVersion:'1',purpose:'financial_reporting',fromDay:'2026-11-01',toDay:'2026-11-03',coverage:'live_only',eventTimeWatermark:'NOT_MEASURED',lastProcessedSequence:'17',lastProcessedAt:issued.toISOString(),oldestCommittedQueuedAt:null,lag:'NOT_MEASURED',issuedAt:issued.toISOString(),expiresAt:expires.toISOString(),rows:[{day:'2026-11-02',source:'provider_cost',dimension:'UNKNOWN',currency:'USD',basis:'currency_minor:2',observed:1,amount:null}]};}
test('unknown cost is not promoted to a real amount',()=>{const v=fixture();assert.equal(decodeBIAsyncReport(v,'financial_reporting',v.fromDay,v.toDay).rows[0].amount,null);v.rows[0].amount='123';assert.throws(()=>decodeBIAsyncReport(v,'financial_reporting',v.fromDay,v.toDay));});
test('live coverage cannot claim complete or cross-purpose sources',()=>{const v=fixture();v.coverage='complete';assert.throws(()=>decodeBIAsyncReport(v,'financial_reporting',v.fromDay,v.toDay));v.coverage='live_only';v.rows[0].source='observation';assert.throws(()=>decodeBIAsyncReport(v,'financial_reporting',v.fromDay,v.toDay));});
test('expired leases cannot display reports',()=>{const v=fixture();v.expiresAt=new Date(Date.now()-1).toISOString();assert.throws(()=>decodeBIAsyncReport(v,'financial_reporting',v.fromDay,v.toDay));});
