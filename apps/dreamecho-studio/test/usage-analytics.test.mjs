import test from 'node:test';
import assert from 'node:assert/strict';
import {decodeUsageReport,usageReportRemaining} from '../../../packages/dreamecho-ui/src/usage-analytics.ts';

function fixture(){const q={schemaVersion:'1',from:'2026-11-02T00:00:00Z',to:'2026-11-03T00:00:00Z'};const v={schemaVersion:'1',purpose:'operational_analytics',...q,issuedAt:'2026-11-03T00:00:00.000000001Z',expiresAt:'2026-11-03T00:00:30.000000001Z',coverage:'live_only',clientTrust:'client_reported',clientRetentionStartsAt:'2026-10-04T00:00:00Z',features:[{eventType:'story_presented',events:2,distinctPlayers:1}],business:{accepted:1,committed:0,aborted:0,reconciling:1,open:1,distinctPlayers:1,p95KnownTerminalMs:null},financeAvailability:'not_connected'};return {q,v};}

test('unknown business stays open and cannot become client-reported payment success',()=>{const{q,v}=fixture();const r=decodeUsageReport(v,q);assert.equal(r.business.reconciling,1);assert.equal(r.business.aborted,0);const invalid=structuredClone(v);invalid.features[0].eventType='payment_success';assert.throws(()=>decodeUsageReport(invalid,q));invalid.features[0].eventType='story_presented';invalid.business.aborted=1;assert.throws(()=>decodeUsageReport(invalid,q));});
test('report does not invent a latency for missing known terminals or accept a different range',()=>{const{q,v}=fixture();v.business.p95KnownTerminalMs=0;assert.throws(()=>decodeUsageReport(v,q));v.business.p95KnownTerminalMs=null;assert.throws(()=>decodeUsageReport(v,{...q,to:'2026-11-02T12:00:00Z'}));v.features.push({...v.features[0]});assert.throws(()=>decodeUsageReport(v,q));});
test('slow transport consumes the original report display lease',()=>{const{v}=fixture();assert.equal(usageReportRemaining(v,100,30101),0);});
