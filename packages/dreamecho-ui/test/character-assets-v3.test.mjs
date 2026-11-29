import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {validateCharacterAssetDefinition as validate,decodeCharacterAssetWrite,decodeCharacterAssetList} from '../src/character-assets.ts';
import {jsonFingerprint} from '../src/fingerprint.ts';
const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
const clone=structuredClone;
test('V3 author declarations retain exact false zero null empty Unicode and independent clone audition key',()=>{
 const full=fixture('CharacterAssetDefinitionV3');assert.deepEqual(validate(full),full);assert.deepEqual(validate(fixture('CharacterAssetDefinitionV3Minimal')),fixture('CharacterAssetDefinitionV3Minimal'));
 for(const age of [null,-2147483648,0,2147483647]){const card=clone(full);card.profile.apparentAge=age;assert.equal(validate(card).profile.apparentAge,age);}
 for(const value of [null,'',' \t\n','中文 👩‍🚀 e\u0301 é','😀'.repeat(20000)])for(const [group,key]of [['profile','occupationEnglish'],['portrayal','intimacyLevel'],['portrayal','relationshipMode'],['portrayal','narrativeMode']]){const card=clone(full);card[group][key]=value;assert.equal(validate(card)[group][key],value);}
 for(const binding of [null,full.media.voice.binding,fixture('CharacterAssetDefinitionV2').media.voice.binding]){const card=clone(full);card.media.voice.binding=binding;card.media.voice.auditionLanguageKey=' 字典 key ';assert.equal(validate(card).media.voice.auditionLanguageKey,' 字典 key ');}
 const result=validate(full);result.creation.image.stylePromptVariants[0].prompt='detached';assert.notDeepEqual(result,full);assert.deepEqual(full,fixture('CharacterAssetDefinitionV3'));
});
test('V3 rejects missing extra coerced out-of-range and invalid scalar declarations',()=>{
 const full=fixture('CharacterAssetDefinitionV3');assert.deepEqual(validate(full),full);
 const bad=[v=>v.profile.apparentAge=-2147483649,v=>v.profile.apparentAge=2147483648,v=>v.profile.apparentAge=0.5,v=>v.profile.apparentAge=true,v=>v.profile.apparentAge='0',v=>v.profile.isHuman=0,
  v=>v.profile.occupationEnglish='x'.repeat(20001),v=>v.portrayal.intimacyLevel='\ud800',v=>v.portrayal.relationshipMode='a\rb',v=>v.portrayal.narrativeMode=false,
  v=>v.media.voice.auditionLanguageKey='x'.repeat(257),v=>v.media.voice.auditionLanguageKey='a\nb',v=>v.media.voice.auditionLanguageKey=0,
  v=>delete v.profile.apparentAge,v=>delete v.profile.isHuman,v=>delete v.profile.occupationEnglish,v=>delete v.portrayal.intimacyLevel,v=>delete v.portrayal.relationshipMode,v=>delete v.portrayal.narrativeMode,
  v=>delete v.media.voice.auditionLanguageKey,v=>delete v.creation.image.stylePromptVariants,v=>v.profile.verifiedHuman=true,v=>v.creation.image.stylePromptVariants=[{styleKey:'x',prompt:'',grant:'forged'}]];
 for(const edit of bad){const card=clone(full);edit(card);assert.throws(()=>validate(card),String(edit));}
});
test('V3 style variants preserve main prompt and byte-exact distinct keys but reject every duplicate key',()=>{
 const full=fixture('CharacterAssetDefinitionV3');assert.deepEqual(validate(full),full);
 const variants=full.creation.image.stylePromptVariants;assert.notEqual(full.creation.image.prompt,variants[0].prompt);assert.notEqual(variants[1].styleKey,variants[2].styleKey);
 for(const key of ['', ' ', '字'.repeat(256)]){const card=clone(full);card.creation.image.stylePromptVariants=[{styleKey:key,prompt:' \t\n'}];assert.deepEqual(validate(card),card);}
 for(const second of ['first','different']){const card=clone(full);card.creation.image.stylePromptVariants=[{styleKey:'same',prompt:'first'},{styleKey:'same',prompt:second}];assert.throws(()=>validate(card));}
 for(const key of ['字'.repeat(257),'x\t','\ud800']){const card=clone(full);card.creation.image.stylePromptVariants=[{styleKey:key,prompt:''}];assert.throws(()=>validate(card));}
 const card=clone(full);card.creation.image.stylePromptVariants=Array.from({length:64},(_,i)=>({styleKey:String(i),prompt:''}));assert.deepEqual(validate(card),card);card.creation.image.stylePromptVariants.push({styleKey:'extra',prompt:''});assert.throws(()=>validate(card));
});
test('V3 hashing original decoding and whole-object budget cover the complete private author definition',async()=>{
 const full=fixture('CharacterAssetDefinitionV3');assert.deepEqual(validate(full),full);
 const proof=fixture('CharacterAssetWriteResultV3'),frame={operationType:proof.receipt.operationType,targetId:proof.receipt.targetId,idempotencyKey:proof.receipt.idempotencyKey,requestFingerprint:proof.receipt.requestFingerprint,request:fixture('CreateCharacterAssetRequestV3')};
 assert.equal(await jsonFingerprint(validate(full)),'sha256:15c1b25a2b69d69ff99b614b4cf131d1354eb71f0a30e6c210fc6c976df0dc16');assert.deepEqual(await decodeCharacterAssetWrite(proof,frame),proof);
 const altered=clone(proof);altered.snapshot.definition.profile.isHuman=true;await assert.rejects(()=>decodeCharacterAssetWrite(altered,frame));
 const pending=decodeCharacterAssetWrite(proof,frame);proof.snapshot.definition.profile.apparentAge=7;assert.deepEqual(await pending,fixture('CharacterAssetWriteResultV3'));
 const large=fixture('CharacterAssetDefinitionV3Minimal');for(const key of ['intimacyLevel','relationshipMode','narrativeMode'])large.portrayal[key]='x'.repeat(20000);large.profile.occupationEnglish='x'.repeat(20000);large.creation.image.stylePromptVariants=[{styleKey:'a',prompt:'x'.repeat(20000)},{styleKey:'b',prompt:'x'.repeat(20000)},{styleKey:'c',prompt:'x'.repeat(20000)}];assert.throws(()=>validate(large));
});
test('V3 support leaves V1 and V2 golden identities closed and never expands public summaries',async()=>{
 const full=fixture('CharacterAssetDefinitionV3');assert.deepEqual(validate(full),full);
 for(const [name,hash]of [['CharacterAssetDefinition','sha256:e722392d577e3e50f0940bb10f0c7f865b33905ff3dbfdfd383edcf2b34abde0'],['CharacterAssetDefinitionV2','sha256:2833f4db760be6ce6284fbe01ba6278cba5bde61969aac880caaa2ddba46472b']]){const value=fixture(name);assert.deepEqual(validate(value),value);assert.equal(await jsonFingerprint(validate(value)),hash);}
 const old=fixture('CharacterAssetDefinitionV2');old.profile.apparentAge=null;assert.throws(()=>validate(old));
 const summary=fixture('CharacterAssetSummary');summary.profile=full.profile;await assert.rejects(()=>decodeCharacterAssetList({items:[summary],watermark:1,nextCursor:null}));
});
