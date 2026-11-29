import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {decodeRuntimeMetrics,runtimeMetricsRemaining} from '../../../packages/dreamecho-ui/src/runtime-metrics.ts';

const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
test('runtime report uses fixed roles, exact counters and real cumulative duration bounds',()=>{
 const report=fixture('RuntimeMetricsSnapshotV1Observed');
 assert.deepEqual(decodeRuntimeMetrics(report),report);
 for(const mutate of [r=>{r.series[0].completed++;},r=>{r.series[0].buckets[0].upperMilliseconds=6;},r=>{r.series[0].buckets[7].count=0;},r=>{r.series[0].role='SUPER_ADMIN';},r=>{r.series.push(structuredClone(r.series[0]));},r=>{r.series[0].playerId='private-player';},r=>{r.region='browser-selected/foreign';},r=>{r.issuedAt='2026-02-31T00:01:00Z';},r=>{r.expiresAt='2026-11-03T00:01:30Z';},r=>{r.series[0].completed=Number.MAX_SAFE_INTEGER+1;},r=>{r.availability='not_observed';}]){const bad=structuredClone(report);mutate(bad);assert.throws(()=>decodeRuntimeMetrics(bad));}
});
test('unobserved runtime scope is empty and cannot imply capped or measured zero traffic',()=>{
 const report=fixture('RuntimeMetricsSnapshotV1');assert.deepEqual(decodeRuntimeMetrics(report),report);
 for(const mutate of [r=>{r.countersCapped=true;},r=>{r.availability='observed';},r=>{r.principalId='private-player';}]){const bad=structuredClone(report);mutate(bad);assert.throws(()=>decodeRuntimeMetrics(bad));}
});
test('runtime display lease subtracts actual request delay and expires conservatively',()=>{
 const report=fixture('RuntimeMetricsSnapshotV1Observed');
 // Timestamp moves remain source data; no fake clock attests server authority.
 const now=Date.now();report.issuedAt=new Date(now).toISOString();report.expiresAt=new Date(now+15000).toISOString();
 assert.ok(runtimeMetricsRemaining(report,1000,2000)<=14000);
 assert.equal(runtimeMetricsRemaining(report,1000,17000),0);
});
