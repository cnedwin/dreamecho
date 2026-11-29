import test from 'node:test';
import assert from 'node:assert/strict';
import {interactionBodyLeaseRemaining} from '../../../packages/dreamecho-ui/src/interaction-evidence.ts';

test('inspection body display lease ignores device wall clock and pays for transport time',()=>{
 const detail={bodyIssuedAt:'2026-11-02T01:00:00Z',bodyReadableUntil:'2026-11-02T01:00:15Z'};
 assert.equal(interactionBodyLeaseRemaining(detail,1000,6000),10000);
 assert.equal(interactionBodyLeaseRemaining(detail,1000,17000),0);
});
test('inspection lease uses the earlier actual grant deadline and rejects invalid intervals',()=>{
 const detail={bodyIssuedAt:'2026-11-02T01:00:00Z',bodyReadableUntil:'2026-11-02T01:00:02Z'};
 assert.equal(interactionBodyLeaseRemaining(detail,1000,2000),1000);
 assert.equal(interactionBodyLeaseRemaining({...detail,bodyReadableUntil:'2026-11-02T01:00:16Z'},1000,2000),0);
 assert.equal(interactionBodyLeaseRemaining(detail,2000,1000),0);
 assert.equal(interactionBodyLeaseRemaining(detail,1000,Number.NaN),0);
});
