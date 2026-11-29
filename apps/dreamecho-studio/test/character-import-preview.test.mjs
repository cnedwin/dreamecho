import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';
const converter=await import('../src/character-import-preview.ts').catch(()=>({}));
const run=async(value,format='wishhh_flat')=>{
 assert.equal(typeof converter.previewDreamEchoCharacterImport,'function','the pure preview converter is implemented');
 return converter.previewDreamEchoCharacterImport(typeof value==='string'||value instanceof Uint8Array?value:JSON.stringify(value),format);
};
const base=()=>({name:' Role 🙂 ',bio:' Exact public description\n'});
const finding=(preview,pointer)=>{const found=preview.findings.filter(f=>f.pointer===pointer);assert.equal(found.length,1,pointer+' has exactly one source classification');return found[0];};
const errors=preview=>preview.findings.filter(f=>f.disposition==='error');
const hasCode=(preview,code)=>assert.ok(preview.findings.some(f=>f.code===code),code);
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
function sourceLeaves(value,pointer=''){
 if(value!==null&&typeof value==='object'){
  const items=Object.entries(value);if(items.length)return items.flatMap(([key,item])=>sourceLeaves(item,pointer+'/'+key.replaceAll('~','~0').replaceAll('/','~1')));
 }
 return [pointer];
}
function coverage(value,preview){for(const pointer of sourceLeaves(value))finding(preview,pointer);assert.equal(preview.findings.filter(f=>f.pointer!=='').length,sourceLeaves(value).filter(p=>p!=='').length);}

test('all five explicit formats create independent V3 local candidates and preserve source identity',async()=>{
 const cases=[['wishhh_flat',base()],['jtgo_stored_flat',{name:'Stored',public_intro:'Stored description'}],['jtgo_rolecontent',{basic:{name:'JTGO',publicIntro:'JTGO description'}}],['wishhh_rolecontent',{basic:{name:'Wishhh',publicIntro:'Wishhh description'}}],['dreamecho',fixture('CharacterAssetDefinition')]];
 for(const [format,value] of cases){const raw=JSON.stringify(value),p=await run(raw,format);assert.equal(p.format,format);assert.equal(p.sourceText,raw);assert.equal(p.sourceByteLength,Buffer.byteLength(raw));assert.equal(p.sourceSha256,'sha256:'+createHash('sha256').update(raw).digest('hex'));assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(p.candidate.schemaVersion,'3');validateCharacterAssetDefinition(p.candidate);coverage(value,p);}
 const a=await run(base()),b=await run(base());a.candidate.profile.gender='changed';assert.equal(b.candidate.profile.gender,'');
});

test('Wishhh flat retains all eight independent V3 values and exact Unicode style keys',async()=>{
 const value={...base(),role_identity:'骑士',role_identity_en:'Knight',age:500,apparent_age:-1,is_human:false,relationship_setting:'旧友',intimacy_level:null,relationship_mode:'',speaking_style:'简短',narrative_mode:'  第二人称\n',image_model:'realistic',image_prompt:'MAIN',image_prompts:{'':'empty','é':'composed','é':'decomposed','🙂':'astral'},voice:{languageOptionKey:' language.zh_CN '}};
 const p=await run(value),d=p.candidate;assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.deepEqual([d.profile.occupation,d.profile.occupationEnglish,d.profile.age,d.profile.apparentAge,d.profile.isHuman],['骑士','Knight',500,-1,false]);assert.deepEqual([d.portrayal.relationshipSetting,d.portrayal.intimacyLevel,d.portrayal.relationshipMode,d.portrayal.speakingStyle,d.portrayal.narrativeMode],['旧友',null,'','简短','  第二人称\n']);assert.equal(d.media.voice.auditionLanguageKey,' language.zh_CN ');assert.equal(d.creation.image.prompt,'MAIN');assert.deepEqual(d.creation.image.stylePromptVariants,[{styleKey:'',prompt:'empty'},{styleKey:'é',prompt:'decomposed'},{styleKey:'é',prompt:'composed'},{styleKey:'🙂',prompt:'astral'}]);coverage(value,p);assert.equal(finding(p,'/is_human').raw,'false');assert.equal(finding(p,'/intimacy_level').raw,'null');
});

test('JTGO nested author fields include typed media/model/voice/dialogue/lore declarations',async()=>{
 const value={basic:{name:'N',publicIntro:'D',usageMode:'both',gender:'MiXeD',occupation:'Work',age:0,city:'City',tagline:'Headline',genreTags:['A'],personalityTags:[],visibility:'private'},image:{imageProvider:'declared-provider',imageModelId:'literal-model',catalogImageModelId:42,prompt:'p',mainImageUrl:'https://example.invalid/p.png',inputMainImageUrl:'https://example.invalid/input.png',referenceUrl:'https://example.invalid/r1.png',referenceUrl2:'https://example.invalid/r2.png',candidates:['https://example.invalid/c.png'],motionPrompt:'m',videoProvider:'video-p',videoModelId:'v-model',videoDurationSeconds:3,videoCandidates:['https://example.invalid/c.mp4'],motionReferenceUrls:['https://example.invalid/m.png'],videoUrl:'https://example.invalid/v.mp4'},voice:{characteristics:'char',provider:'voice-p',voiceKey:'v-key',optionKey:'old.option',voiceLanguage:'Chinese (Mandarin)',languageOptionKey:'language.key',previewText:'Say',careText:'Care',teaseText:'Tease',cloneSourceUrl:'https://example.invalid/clone.wav',openingAudioUrl:'https://example.invalid/open.wav',careAudioUrl:'https://example.invalid/care.wav',teaseAudioUrl:'https://example.invalid/tease.wav',sampleUrl:'https://example.invalid/care.wav',cloneCandidates:[{provider:'cp',voiceKey:'cv',label:'CL',sampleUrl:'https://example.invalid/cs.wav'}]},persona:{backgroundStory:'B',speakingStyle:'S',boundaries:'Limits',openingMessage:'Hello',dialogueExamples:[{userText:'U',characterText:'C'}],relationshipSetting:'R'},lorebook:[{keyword:'K',content:'Lore'}],management:{managerAdminId:'9223372036854775807',recommendationWeight:0}};
 const p=await run(value,'jtgo_rolecontent'),d=p.candidate;assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(d.profile.gender,'MiXeD');assert.equal(d.profile.age,0);assert.equal(d.distribution.usageScope,'both');assert.deepEqual(d.creation.image.model,{provider:'declared-provider',catalogueKey:'',model:'literal-model'});assert.equal(finding(p,'/image/catalogImageModelId').disposition,'preserved');assert.deepEqual(d.media.voice.binding,{kind:'provider_declaration',provider:'voice-p',catalogueKey:'old.option',voiceKey:'v-key',label:'',language:'Chinese (Mandarin)'});assert.equal(d.media.voice.auditionLanguageKey,'language.key');assert.equal(d.creation.auditions.length,3);assert.equal(d.media.voice.samples.length,3);assert.equal(d.media.voice.samples.find(s=>s.key===d.media.voice.defaultSampleKey).scenario,'care');assert.deepEqual(d.portrayal.dialogueExamples,[{key:'import_dialogue_0',userText:'U',characterText:'C'}]);assert.deepEqual(d.knowledge.entries,[{key:'import_lore_0',keyword:'K',content:'Lore'}]);coverage(value,p);
});

test('JTGO stored flat retains its real nested image and voice while converting tags and dialogues',async()=>{
 const value={name:'Stored',public_intro:'D',occupation:'Occupation',usage_mode:'single',background_story:'B',opening_message:'Hello',dialogue_examples:[{userText:'u',characterText:'c'}],tags:{genre:['tag'],personality:['kind']},image:{prompt:'p',mainImageUrl:'https://example.invalid/p'},voice:{languageOptionKey:'lng'},lorebook:[]};
 const p=await run(value,'jtgo_stored_flat');assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(p.candidate.distribution.usageScope,'conversation');assert.deepEqual(p.candidate.profile.genreTags,['tag']);assert.equal(p.candidate.portrayal.dialogueExamples[0].userText,'u');assert.equal(p.candidate.creation.image.prompt,'p');coverage(value,p);
});

test('Wishhh nested keeps opening background, dynamic offsets and raw source system evidence',async()=>{
 const dynamic={enabled:false,min:0.9,max:1.25,emotionOffsets:{angry:-0.1,excited:0.2,teasing:0,daily:0,shy:0.1,gentle:-0.2,storytelling:0.3,whisper:0}};
 const value={basic:{name:'N',publicIntro:'D'},persona:{openingBackground:' Before\n'},voice:{dynamicSpeed:dynamic,ttsStyle:'style',speed:0.5,clonedVoiceId:'old-id',auditions:{opening:{requestId:'request',simulated:false,audioSha256:'old-hash'}}},image:{mainAssetId:'old-asset',styleKey:'style'}};
 const p=await run(value,'wishhh_rolecontent');assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.deepEqual(p.candidate.media.voice.dynamicSpeed,{enabled:false,minimum:0.9,maximum:1.25,emotionOffsets:dynamic.emotionOffsets});assert.equal(p.candidate.portrayal.openingBackground,' Before\n');assert.equal(finding(p,'/voice/auditions/opening/simulated').disposition,'preserved');assert.equal(finding(p,'/image/mainAssetId').disposition,'preserved');coverage(value,p);
});

test('equal aliases keep every original occurrence while differing original numeric tokens conflict',async()=>{
 const equal=await run({...base(),speed:1,voice_speed:1,voice:{speed:1}});assert.equal(equal.canAdopt,true);for(const pointer of ['/speed','/voice_speed','/voice/speed'])assert.equal(finding(equal,pointer).disposition,'mapped');
 for(const extra of ['"speed":1,"voice_speed":1.00000000000000001','"speed":1,"voice":{"speed":1.1}','"tts_style":"a","voice":{"ttsStyle":"b"}']){const p=await run('{"name":"N","bio":"D",'+extra+'}');assert.equal(p.canAdopt,false);hasCode(p,'ALIAS_CONFLICT');}
 const fallback=await run({...base(),speed:null,voice_speed:0.5});assert.equal(fallback.candidate.media.voice.speed,0.5);assert.equal(finding(fallback,'/speed').disposition,'preserved');
});

test('dynamic aliases compare structure independently of object order but never hide unknown members',async()=>{
 const offsets={angry:0,excited:0,teasing:0,daily:0,shy:0,gentle:0,storytelling:0,whisper:0},a={enabled:false,min:1,max:1,emotionOffsets:offsets},b={emotionOffsets:{...offsets},max:1,min:1,enabled:false};
 const p=await run({...base(),dynamic_speed:a,voice:{dynamicSpeed:b}});assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(finding(p,'/dynamic_speed/enabled').disposition,'mapped');
 const bad=await run({...base(),dynamic_speed:{...a,extra:0}});assert.equal(bad.canAdopt,false);assert.equal(finding(bad,'/dynamic_speed/extra').disposition,'error');
});

test('int32 source values require exact integer tokens and preserve valid signed bounds',async()=>{
 for(const token of ['2147483648','-2147483649','0.000000000000000000000000001','1e0','1.0']){const p=await run('{"name":"N","bio":"D","apparent_age":'+token+'}');assert.equal(p.canAdopt,false,token);assert.equal(finding(p,'/apparent_age').disposition,'error');}
 for(const token of ['-2147483648','0','2147483647']){const p=await run('{"name":"N","bio":"D","apparent_age":'+token+'}');assert.equal(p.canAdopt,true,token);assert.equal(p.candidate.profile.apparentAge,Number(token));}
});

test('nonnullable nulls fail visibly while nullable declarations preserve null, false and zero',async()=>{
 for(const field of ['background_story','tts_style','theme_tags','image_prompts']){const p=await run({...base(),[field]:null});assert.equal(p.canAdopt,false,field);assert.equal(finding(p,'/'+field).code,'TYPE_NULL_UNSUPPORTED');}
 const value={...base(),age:null,apparent_age:0,is_human:false,role_identity_en:null,intimacy_level:null,relationship_mode:'',narrative_mode:null};const p=await run(value);assert.equal(p.canAdopt,true);assert.equal(p.candidate.profile.apparentAge,0);assert.equal(p.candidate.profile.isHuman,false);coverage(value,p);
});

test('all unknown, story and system leaves retain exact raw pointers without extensions dumping',async()=>{
 const value={...base(),story_events:[{when:'x',script:'never execute'}],roleId:9007199254740992,allowedActions:['publish'],unknown:{'a/b~':null,empty:{},list:[],flag:false,num:0}};
 const raw=JSON.stringify(value).replace('9007199254740992','9223372036854775807'),p=await run(raw);assert.equal(p.canAdopt,true);assert.equal(finding(p,'/roleId').raw,'9223372036854775807');assert.equal(finding(p,'/story_events/0/script').disposition,'unsupported');assert.equal(finding(p,'/unknown/a~1b~0').raw,'null');assert.deepEqual(p.candidate.extensions,[]);coverage(value,p);
});

test('mixed explicit nested and flat subject forms block adoption in each legacy format',async()=>{
 for(const format of ['jtgo_rolecontent','wishhh_rolecontent','jtgo_stored_flat','wishhh_flat']){const value={...base(),basic:{name:'Different',publicIntro:'D'}};const p=await run(value,format);assert.equal(p.canAdopt,false,format);hasCode(p,'FORMAT_AMBIGUOUS');coverage(value,p);}
});

test('media URLs are only HTTPS text declarations and no preview fetch is performed',async()=>{
 const old=globalThis.fetch;let calls=0;globalThis.fetch=()=>{calls++;throw Error('no network');};
 try{const p=await run({...base(),avatar_url:'https://example.invalid/a?x=%20',live_image_url:'https://example.invalid/v',diff_images:['https://example.invalid/c','https://example.invalid/c'],voice_clone_url:'https://example.invalid/clone'});assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(p.candidate.media.materials.length,5);assert.equal(p.candidate.creation.image.candidateMaterialKeys.length,2);assert.notEqual(...p.candidate.creation.image.candidateMaterialKeys);assert.equal(calls,0);const bad=await run({...base(),avatar_url:'http://127.0.0.1/private'});assert.equal(finding(bad,'/avatar_url').disposition,'unsupported');assert.equal(bad.candidate.media.portraitMaterialKey,null);assert.equal(calls,0);}finally{globalThis.fetch=old;}
});

test('reference aliases require exact slots, preserve all eight refs and reject empty positional holes',async()=>{
 const refs=Array.from({length:8},(_,i)=>'https://example.invalid/r'+i),p=await run({...base(),reference_url:refs[0],image_ref_slots:refs});assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(p.candidate.creation.image.referenceMaterialKeys.length,8);assert.equal(finding(p,'/reference_url').disposition,'mapped');
 const conflict=await run({...base(),reference_url:'https://example.invalid/a',image_ref_slots:['https://example.invalid/b']});assert.equal(conflict.canAdopt,false);hasCode(conflict,'ALIAS_CONFLICT');
 const hole=await run({...base(),image_ref_slots:['','https://example.invalid/b']});assert.equal(hole.canAdopt,false);hasCode(hole,'REFERENCE_SLOT_EMPTY');
});

test('opening audio conflicts and absent or ambiguous sample defaults never silently choose a sample',async()=>{
 const conflict=await run({...base(),opening_audio_url:'https://example.invalid/a',voice_samples:[{type:'opening',url:'https://example.invalid/b'}]});assert.equal(conflict.canAdopt,false);hasCode(conflict,'ALIAS_CONFLICT');
 const missing=await run({...base(),voice_samples:[{type:'care',url:'https://example.invalid/c'}],default_sample:'absent'});assert.equal(missing.canAdopt,false);hasCode(missing,'DEFAULT_SAMPLE_NOT_FOUND');
 const ambiguous=await run({...base(),voice_samples:[{type:'care',url:'https://example.invalid/a'},{type:'care',url:'https://example.invalid/b'}],default_sample:'care'});assert.equal(ambiguous.canAdopt,false);hasCode(ambiguous,'DEFAULT_SAMPLE_AMBIGUOUS');
 const noDefault=await run({...base(),voice_samples:[{type:'care',url:'https://example.invalid/c'}]});assert.equal(noDefault.canAdopt,false);hasCode(noDefault,'DEFAULT_SAMPLE_AMBIGUOUS');
 const custom=await run({...base(),voice_samples:[{type:'whisper-special',url:'https://example.invalid/c'}]});assert.equal(finding(custom,'/voice_samples/0/type').disposition,'unsupported');
});

test('explicit native sample URL selects one matching sample and unmatched sample is retained separately',async()=>{
 const value={basic:{name:'N',publicIntro:'D'},persona:{openingMessage:'Hello'},voice:{careAudioUrl:'https://example.invalid/c',sampleUrl:'https://example.invalid/s'}},p=await run(value,'wishhh_rolecontent');assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.equal(p.candidate.media.voice.samples.length,2);const selected=p.candidate.media.voice.samples.find(s=>s.key===p.candidate.media.voice.defaultSampleKey);assert.equal(selected.scenario,'custom');assert.equal(p.candidate.media.materials.find(m=>m.key===selected.materialKey).locator.url,'https://example.invalid/s');coverage(value,p);
});

test('missing providers and old IDs never manufacture a binding or successful catalogue lookup',async()=>{
 const raw='{"basic":{"name":"N","publicIntro":"D"},"voice":{"catalogVoiceId":9223372036854775807,"optionKey":"old","voiceKey":"v","provider":"","languageOptionKey":"language.zh","voiceLanguage":"Chinese"}}';const p=await run(raw,'jtgo_rolecontent');assert.equal(p.canAdopt,true);assert.equal(p.candidate.media.voice.binding,null);assert.equal(finding(p,'/voice/catalogVoiceId').raw,'9223372036854775807');assert.equal(finding(p,'/voice/provider').disposition,'preserved');assert.equal(p.candidate.media.voice.auditionLanguageKey,'language.zh');assert.ok(p.findings.some(f=>f.code==='INCOMPLETE_PROVIDER_DECLARATION'));
});

test('incomplete clone candidates block without silently deleting candidate rows',async()=>{
 const value={basic:{name:'N',publicIntro:'D'},voice:{cloneCandidates:[{provider:'',voiceKey:'v',label:'l',sampleUrl:''}]}},p=await run(value,'wishhh_rolecontent');assert.equal(p.canAdopt,false);hasCode(p,'INCOMPLETE_PROVIDER_DECLARATION');coverage(value,p);
});

test('source and target array budgets are errors and never truncation or deduplication',async()=>{
 for(const field of ['theme_tags','personality_tags']){const p=await run({...base(),[field]:Array.from({length:17},(_,i)=>'tag'+i)});assert.equal(p.canAdopt,false);hasCode(p,'TARGET_CONSTRAINT');assert.equal(finding(p,'/'+field+'/16').disposition,'error');}
 const duplicate=await run({...base(),theme_tags:['a','a']});assert.equal(duplicate.canAdopt,false);hasCode(duplicate,'TARGET_CONSTRAINT');
 const styles=Object.fromEntries(Array.from({length:65},(_,i)=>['k'+i,'p'])),p=await run({...base(),image_prompts:styles});assert.equal(p.canAdopt,false);assert.equal(p.candidate.creation.image.stylePromptVariants.length,65);coverage({...base(),image_prompts:styles},p);
});

test('independent body and request budgets stay strict even beneath the source preview limit',async()=>{
 const value={...base(),role_identity_en:'x'.repeat(20000),intimacy_level:'y'.repeat(20000),relationship_mode:'z'.repeat(20000),narrative_mode:'a'.repeat(20000),background_story:'b'.repeat(20000),image_prompt:'c'.repeat(20000),tts_style:'d'.repeat(20000)},p=await run(value);assert.equal(p.canAdopt,false);hasCode(p,'TARGET_BODY_BUDGET_EXCEEDED');coverage(value,p);
});

test('diagnostic budget rejects whole previews rather than truncating exact leaf coverage',async()=>{
 const value={...base(),unknown:Array.from({length:511},()=>null)};await assert.rejects(()=>run(value),e=>e.code==='DIAGNOSTIC_BUDGET_EXCEEDED');
});

test('DreamEcho V1, V2 and V3 use shared strict validation before explicit V3 copying',async()=>{
 for(const version of ['CharacterAssetDefinition','CharacterAssetDefinitionV2','CharacterAssetDefinitionV3']){const value=fixture(version),before=structuredClone(value),p=await run(value,'dreamecho');assert.equal(p.canAdopt,true,version);assert.equal(p.candidate.schemaVersion,'3');assert.deepEqual(value,before);coverage(value,p);}
 const value={...fixture('CharacterAssetDefinition'),unrecognized:{a:false}},p=await run(value,'dreamecho');assert.equal(p.canAdopt,false);assert.equal(finding(p,'/unrecognized/a').disposition,'unsupported');
});

test('missing required target fields receive a separate root error without losing source classifications',async()=>{
 const p=await run({unknown:false});assert.equal(p.canAdopt,false);assert.equal(finding(p,'/unknown').disposition,'unsupported');assert.equal(finding(p,'').disposition,'error');hasCode(p,'TARGET_VALIDATION_FAILED');
 const empty=await run({});assert.equal(empty.findings.length,1);assert.equal(finding(empty,'').disposition,'error');
});

test('generated preset values are individually labeled and exact mapped values are not called defaults',async()=>{
 const p=await run({...base(),apparent_age:0,is_human:false,image_prompts:{'':'P'}});assert.ok(p.generatedDefaults.includes('/profile/age'));assert.ok(p.generatedDefaults.includes('/portrayal/expressionPreferences/enabled'));assert.ok(!p.generatedDefaults.includes('/profile/apparentAge'));assert.ok(!p.generatedDefaults.includes('/profile/isHuman'));assert.ok(!p.generatedDefaults.includes('/creation/image/stylePromptVariants/0/styleKey'));assert.ok(p.generatedDefaults.includes('/schemaVersion'));assert.ok(!p.generatedDefaults.includes('/displayName'));
});

test('style variants use Unicode scalar order while raw source member order remains unchanged',async()=>{
 const value={...base(),image_prompts:{'𐀀':'supplementary','\uE000':'BMP','a':'ASCII'}},raw=JSON.stringify(value),p=await run(raw);assert.equal(p.canAdopt,true);assert.deepEqual(p.candidate.creation.image.stylePromptVariants.map(v=>v.styleKey),['a','\uE000','𐀀']);assert.equal(p.sourceText,raw);assert.ok(raw.indexOf('supplementary')<raw.indexOf('BMP'));coverage(value,p);
});

test('native DreamEcho conversion rejects source numbers that round into a valid target number',async()=>{
 const value=fixture('CharacterAssetDefinitionV3'),raw=JSON.stringify(value).replace('"apparentAge":0','"apparentAge":0.000000000000000000000000000000000000000000000000000000000001');
 // Use a guaranteed valid integer target whose original fractional token rounds to it.
 value.profile.apparentAge=1;const fractional=JSON.stringify(value).replace('"apparentAge":1','"apparentAge":1.00000000000000001'),p=await run(fractional,'dreamecho');assert.equal(p.canAdopt,false);assert.equal(finding(p,'/profile/apparentAge').disposition,'error');assert.equal(finding(p,'/profile/apparentAge').raw,'1.00000000000000001');void raw;
});

test('unknown child values are never swept into a mapped parent finding or copied to candidate',async()=>{
 const value={...base(),dialogue_examples:[{user:'u',assistant:'a',hiddenMotivation:'secret'}],lorebook:[{keyword:'k',content:'c',unknown:{flag:false}}],image_prompts:{bad:{unusual:null}}},p=await run(value);assert.equal(finding(p,'/dialogue_examples/0/user').disposition,'mapped');assert.equal(finding(p,'/dialogue_examples/0/hiddenMotivation').disposition,'unsupported');assert.equal(finding(p,'/lorebook/0/unknown/flag').disposition,'unsupported');assert.equal(finding(p,'/image_prompts/bad/unusual').disposition,'error');assert.equal(Object.hasOwn(p.candidate.portrayal.dialogueExamples[0],'hiddenMotivation'),false);assert.equal(Object.hasOwn(p.candidate.knowledge.entries[0],'unknown'),false);coverage(value,p);
});

test('unsupported custom samples remain only in source and can be explicitly excluded without hidden adoption',async()=>{
 const value={...base(),voice_samples:[{type:'whisper-special',url:'https://example.invalid/custom'}]},p=await run(value);assert.equal(p.canAdopt,true);assert.equal(finding(p,'/voice_samples/0/type').disposition,'unsupported');assert.equal(finding(p,'/voice_samples/0/url').disposition,'unsupported');assert.deepEqual(p.candidate.media.voice.samples,[]);assert.deepEqual(p.candidate.media.materials,[]);coverage(value,p);
});

test('an unsupported standalone URL cannot accidentally select the preceding audio sample',async()=>{
 const value={basic:{name:'N',publicIntro:'D'},voice:{careAudioUrl:'https://example.invalid/care',sampleUrl:'http://127.0.0.1/private'}},p=await run(value,'wishhh_rolecontent');assert.equal(p.canAdopt,false);assert.equal(p.candidate.media.voice.defaultSampleKey,null);assert.equal(finding(p,'/voice/sampleUrl').disposition,'unsupported');
});

test('empty first reference followed by a populated second reference is a positional error',async()=>{
 const value={basic:{name:'N',publicIntro:'D'},image:{referenceUrl:'',referenceUrl2:'https://example.invalid/second'}},p=await run(value,'jtgo_rolecontent');assert.equal(p.canAdopt,false);assert.equal(finding(p,'/image/referenceUrl').code,'REFERENCE_SLOT_EMPTY');coverage(value,p);
});

test('a complete wrong-shaped source group does not read inherited names or confuse empty and null groups',async()=>{
 for(const group of ['basic','persona','image','voice']){const value={basic:{name:'N',publicIntro:'D'},[group]:null},p=await run(value,'wishhh_rolecontent');assert.equal(finding(p,'/'+group).code,'TYPE_NULL_UNSUPPORTED');assert.equal(p.canAdopt,false);coverage(value,p);}
 const raw='{"name":"N","bio":"D","__proto__":{"name":"Inherited","polluted":true},"voice":{}}',p=await run(raw);assert.equal(p.candidate.displayName,'N');assert.equal(({}).polluted,undefined);assert.equal(finding(p,'/__proto__/polluted').disposition,'unsupported');assert.equal(finding(p,'/voice').code,'EMPTY_SOURCE_CONTAINER');
});

test('exact same sample occurrences remain separate and ambiguous defaults cannot choose by first occurrence',async()=>{
 const value={...base(),voice_samples:[{type:'care',url:'https://example.invalid/c'},{type:'care',url:'https://example.invalid/c'}],default_sample:'care'},p=await run(value);assert.equal(p.canAdopt,false);assert.equal(p.candidate.media.voice.samples.length,2);assert.notEqual(p.candidate.media.voice.samples[0].key,p.candidate.media.voice.samples[1].key);hasCode(p,'DEFAULT_SAMPLE_AMBIGUOUS');coverage(value,p);
});

test('exact decimal aliases accept alternate lexemes without merging rounded mathematical values',async()=>{
 const p=await run('{"name":"N","bio":"D","speed":1,"voice_speed":1.0,"voice":{"speed":1e0}}');assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.deepEqual(['/speed','/voice_speed','/voice/speed'].map(path=>finding(p,path).raw),['1','1.0','1e0']);
 const offsets={angry:0,excited:0,teasing:0,daily:0,shy:0,gentle:0,storytelling:0,whisper:0},raw=JSON.stringify({...base(),dynamic_speed:{enabled:false,min:1,max:1,emotionOffsets:offsets},voice:{dynamicSpeed:{enabled:false,min:1,max:1,emotionOffsets:offsets}}}).replace('"min":1','"min":1.00').replace('"angry":0','"angry":0e5'),nested=await run(raw);assert.equal(nested.canAdopt,true,JSON.stringify(errors(nested)));
 const distinct=await run('{"name":"N","bio":"D","speed":1,"voice_speed":1.00000000000000001}');assert.equal(distinct.canAdopt,false);hasCode(distinct,'ALIAS_CONFLICT');
});

test('media keys hash explicit format and exact pointer and stay stable across unrelated field insertion',async()=>{
 const a=await run({...base(),avatar_url:'https://example.invalid/avatar'}),b=await run({unrelated:{before:true},avatar_url:'https://example.invalid/avatar',...base()}),expected='im_'+createHash('sha256').update('wishhh_flat\0/avatar_url').digest('hex').slice(0,24);assert.equal(a.candidate.media.portraitMaterialKey,expected);assert.equal(b.candidate.media.portraitMaterialKey,expected);assert.deepEqual(a.candidate.media.materials,b.candidate.media.materials);
});

test('explicit clone source honors clone material and preserves stale provider metadata separately',async()=>{
 const value={basic:{name:'N',publicIntro:'D'},voice:{source:'clone',provider:'stale-provider',voiceKey:'stale-voice',optionKey:'stale-option',cloneSourceUrl:'https://example.invalid/clone'}},p=await run(value,'jtgo_rolecontent');assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.deepEqual(p.candidate.media.voice.binding,{kind:'clone_material',materialKey:p.candidate.creation.voiceClone.sourceMaterialKeys[0],label:''});for(const key of ['provider','voiceKey','optionKey'])assert.equal(finding(p,'/voice/'+key).disposition,'preserved');assert.equal(finding(p,'/voice/source').disposition,'mapped');coverage(value,p);
 const unknown=await run({...value,voice:{...value.voice,source:'unknown-source'}},'jtgo_rolecontent');assert.equal(unknown.candidate.media.voice.binding,null);assert.equal(finding(unknown,'/voice/source').disposition,'preserved');
 const nonstring=await run({...value,voice:{...value.voice,source:false}},'jtgo_rolecontent');assert.equal(nonstring.canAdopt,false);assert.equal(finding(nonstring,'/voice/source').code,'TYPE_MISMATCH');assert.equal(nonstring.candidate.media.voice.binding,null);
});

test('nonfinite source projections remain structured errors without untyped candidate serialization throws',async()=>{
 const cases=['{"name":"N","bio":"D","lorebook":[{"keyword":"K","content":1e10000}]}','{"name":"N","bio":"D","image_prompts":{"style":1e10000}}','{"name":"N","bio":"D","dynamic_speed":{"enabled":false,"min":1e10000,"max":1,"emotionOffsets":{"angry":0,"excited":0,"teasing":0,"daily":0,"shy":0,"gentle":0,"storytelling":0,"whisper":0}}}'];
 for(const raw of cases){const p=await run(raw);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);assert.equal(p.sourceText,raw);assert.ok(p.findings.some(f=>f.raw==='1e10000'&&f.disposition==='error'));coverage(JSON.parse(raw),p);}
});

test('native complete V3 source leaves never appear simultaneously as generated defaults',async()=>{
 const value=fixture('CharacterAssetDefinitionV3'),p=await run(value,'dreamecho');assert.equal(p.canAdopt,true);assert.deepEqual(p.generatedDefaults,[]);for(const f of p.findings)for(const target of f.targets)assert.equal(p.generatedDefaults.includes(target),false,target);
});

test('an opening sample requires an actual imported opening before its declaration can be adopted',async()=>{
 const value={...base(),voice_samples:[{type:'opening',url:'https://example.invalid/open'}],default_sample:'opening'},p=await run(value);assert.equal(p.canAdopt,false);assert.equal(finding(p,'/voice_samples/0/url').code,'REFERENCE_TARGET_MISSING');
 const bound=await run({...value,opening_line:'Exact greeting'});assert.equal(bound.canAdopt,true,JSON.stringify(errors(bound)));assert.equal(bound.candidate.media.voice.samples[0].openingKey,bound.candidate.portrayal.defaultOpeningKey);
});

test('malformed flat voice source selectors cannot be dismissed as valid source-only metadata',async()=>{
 const value={...base(),voice_source:false,voice_clone_url:'https://example.invalid/clone'},p=await run(value);assert.equal(p.canAdopt,false);assert.equal(finding(p,'/voice_source').code,'TYPE_MISMATCH');assert.equal(p.candidate.media.voice.binding,null);
});

test('Wishhh nested full author inventory maps fields without source dictionary or system-proof leakage',async()=>{
 const value={basic:{name:'Inventory',publicIntro:'Description',gender:'ExactCase',occupation:'Job',age:0,tagline:'Headline',city:'City',visibility:'private',genreTags:['Genre'],personalityTags:['Personality']},image:{mainAssetId:'old-main',liveAssetId:'old-live',optionKey:'old-style',modelKey:'old-model',styleKey:'Chosen style',prompt:'Image prompt',referenceUrl:'https://example.invalid/r1',referenceUrl2:'https://example.invalid/r2',inputMainImageUrl:'https://example.invalid/input',mainImageUrl:'https://example.invalid/main',motionPrompt:'Motion prompt',motionReferenceUrls:['https://example.invalid/mref'],videoUrl:'https://example.invalid/video',candidates:['https://example.invalid/candidate'],videoCandidates:['https://example.invalid/vcandidate']},voice:{clonedVoiceId:'old-clone',openingAudioAssetId:'old-audio',source:'official',provider:'voice-provider',voiceKey:'voice-key',optionKey:'voice-option',languageOptionKey:'audition-language',cloneSourceUrl:'https://example.invalid/clone',previewText:'Audition opening',careText:'Audition care',teaseText:'Audition tease',openingAudioUrl:'https://example.invalid/open',careAudioUrl:'https://example.invalid/care',teaseAudioUrl:'https://example.invalid/tease',sampleUrl:'https://example.invalid/tease',cloneCandidates:[{provider:'candidate-provider',voiceKey:'candidate-key',label:'Candidate label',sampleUrl:'https://example.invalid/sample'}],ttsStyle:'TTS style',speed:1.25,auditions:{opening:{requestId:'old-request',durationMs:0,simulated:false}}},persona:{openingBackground:'Opening background',backgroundStory:'Background',speakingStyle:'Speaking',boundaries:'Boundaries',openingMessage:'Welcome',dialogueExamples:[{userText:'User',characterText:'Character'}],relationshipSetting:'Relationship'},lorebook:[{keyword:'Keyword',content:'Content'}],management:{recommendationStartsAt:null,recommendationExpiresAt:null,recommendationReason:'Reason',managerAdminId:'9223372036854775807',recommendationWeight:0}};
 const p=await run(value,'wishhh_rolecontent'),d=p.candidate;assert.equal(p.canAdopt,true,JSON.stringify(errors(p)));assert.deepEqual([d.profile.gender,d.profile.occupation,d.profile.age,d.profile.headline,d.profile.city],['ExactCase','Job',0,'Headline','City']);assert.deepEqual([d.portrayal.openingBackground,d.portrayal.backgroundStory,d.portrayal.speakingStyle,d.portrayal.boundaries,d.portrayal.relationshipSetting],['Opening background','Background','Speaking','Boundaries','Relationship']);assert.deepEqual([d.creation.image.styleLabel,d.creation.image.prompt,d.creation.motion.prompt],['Chosen style','Image prompt','Motion prompt']);assert.equal(d.media.voice.binding.kind,'provider_declaration');assert.equal(d.media.voice.binding.provider,'voice-provider');assert.equal(d.media.voice.binding.language,'');assert.equal(d.media.voice.auditionLanguageKey,'audition-language');assert.equal(d.media.voice.ttsStyle,'TTS style');assert.equal(d.media.voice.speed,1.25);
 for(const f of p.findings){if(f.pointer.startsWith('/management/')||f.pointer.startsWith('/voice/auditions/')||['/image/mainAssetId','/image/liveAssetId','/image/optionKey','/image/modelKey','/voice/clonedVoiceId','/voice/openingAudioAssetId'].includes(f.pointer))assert.equal(f.disposition,'preserved',f.pointer);else assert.equal(f.disposition,'mapped',f.pointer);}
 assert.deepEqual(d.extensions,[]);assert.equal(JSON.stringify(d).includes('old-request'),false);coverage(value,p);
});
