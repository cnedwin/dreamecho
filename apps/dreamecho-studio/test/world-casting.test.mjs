import test from 'node:test';
import assert from 'node:assert/strict';
import * as world from '../src/world-authoring.ts';
import { validateDraft } from '../src/authoring.ts';
import { jsonFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
const empty={schemaVersion:'1',displayColor:null,identity:'',motivation:'',relationships:'',secret:'',knownFactsDeclaration:'',initialRelationship:{favorability:0,summary:''}};
const fixture=()=>world.addWorldCharacter(world.emptyWorldDefinition());
test('world casting starts only through an explicit local transform',()=>{
 const d=fixture();assert.equal(Object.hasOwn(d.characters[0],'casting'),false);
 assert.deepEqual(world.newWorldCasting?.(),empty);
});
test('world casting updates an exact slot without changing library identity or scene presence',()=>{
 const d=fixture(),before=structuredClone(d),id=d.characters[0].characterId;const setting={...empty,secret:'Do not disclose',initialRelationship:{favorability:-7,summary:'Strangers'}};
 const next=world.withWorldCharacterCasting?.(d,id,setting);assert.ok(next,'casting transform must exist');
 assert.deepEqual(d,before);assert.deepEqual(next.characters[0].casting,setting);assert.deepEqual(next.scenes,d.scenes);
 assert.notEqual(next.characters[0].casting,setting);setting.initialRelationship.summary='Mutated local caller';assert.equal(next.characters[0].casting.initialRelationship.summary,'Strangers');
});
test('removing world casting returns the original exact definition hash',async()=>{
 const d=fixture(),id=d.characters[0].characterId,hash=await jsonFingerprint(d);const next=world.withWorldCharacterCasting?.(d,id,empty);assert.ok(next,'casting transform must exist');
 const removed=world.withWorldCharacterCasting(next,id,undefined);assert.deepEqual(removed,d);assert.equal(await jsonFingerprint(removed),hash);
 assert.throws(()=>world.withWorldCharacterCasting(d,'de_character_00000000000000000000000000',empty));
});
test('local world validation explains invalid casting instead of sending it',()=>{
 const d=fixture();d.title='A world';d.synopsis='A story';d.characters[0].casting={...empty,initialRelationship:{favorability:NaN,summary:''}};
 assert.ok(validateDraft(d).some(x=>x.path==='characters.0.casting'),'invalid integer must block save');
 d.characters[0].casting={...empty,identity:'🪷'.repeat(2001)};assert.ok(validateDraft(d).some(x=>x.path==='characters.0.casting'),'overlong scalar value must block save');
 d.characters[0].casting={...empty,secret:'This is not public.'};assert.equal(validateDraft(d).some(x=>x.path==='characters.0.casting'),false);
});

test('world relationship raw input rejects incomplete and noninteger values without rounding',()=>{for(const raw of ['', '-', '1.0', '1000', '0.99999999999999999999', ' 1'])assert.equal(world.parseWorldRelationshipDraft?.(raw),null);for(const raw of ['-100','0','100'])assert.equal(world.parseWorldRelationshipDraft(raw),Number(raw));});
