import test from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {validateDraftDefinition} from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import {validateDraft} from '../src/authoring.ts';
const converter=await import('../src/world-import-preview.ts').catch(()=>({}));
const base=()=>{const d=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/ContentDraftPackage.json',import.meta.url),'utf8')).definition;d.title='An imported world';d.synopsis='An exact synopsis';d.characters=[{characterId:'de_character_00000000000000000000000001',displayName:'角色',publicDescription:'公开介绍',initialKnowledgeSources:[]}];d.scenes=[{sceneId:'de_scene_00000000000000000000000001',title:'开场',characterIds:[d.characters[0].characterId],decisionPoints:[]}];return d;};
const run=(value,format)=>{
 assert.equal(typeof converter.previewDreamEchoWorldImport,'function','world preview implementation exists');
 return converter.previewDreamEchoWorldImport(typeof value==='string'||value instanceof Uint8Array?value:JSON.stringify(value),format);
};
const find=(p,pointer)=>{const matches=p.findings.filter(f=>f.pointer===pointer);assert.equal(matches.length,1,pointer);return matches[0];};
const leaves=(value,pointer='')=>{
 if(value!==null&&typeof value==='object'){
  const entries=Object.entries(value);if(entries.length)return entries.flatMap(([key,item])=>leaves(item,pointer+'/'+key.replaceAll('~','~0').replaceAll('/','~1')));
 }
 return[pointer];
};
function coverage(value,p){for(const path of leaves(value))find(p,path);assert.ok(p.findings.length<=512);}
const casting=()=>({schemaVersion:'1',displayColor:null,identity:'',motivation:'',relationships:'',secret:'',knownFactsDeclaration:'',initialRelationship:{favorability:0,summary:''}});

test('world import previews an exact private definition with source hash and one classification per raw leaf',async()=>{
 const value=base();value.title='  星海🌌 é é  ';value.synopsis='原文\n\t<script>text</script>';const source=JSON.stringify(value,null,2).replace('星海','\\u661f\\u6d77');
 const p=await run(source);assert.equal(p.format,'dreamecho');assert.equal(p.sourceText,source);assert.equal(p.sourceByteLength,Buffer.byteLength(source));assert.equal(p.sourceSha256,'sha256:'+createHash('sha256').update(source).digest('hex'));assert.equal(p.canAdopt,true);assert.deepEqual(p.candidate,value);assert.deepEqual(validateDraft(p.candidate),[]);validateDraftDefinition(p.candidate);coverage(value,p);
 for(const f of p.findings){assert.equal(f.disposition,'mapped');assert.deepEqual(f.targets,[f.pointer]);assert.equal(f.code,'FIELD_MAPPED');assert.deepEqual(JSON.parse(f.raw),f.pointer.split('/').slice(1).reduce((x,k)=>x[k.replaceAll('~1','/').replaceAll('~0','~')],value));}
 assert.ok(find(p,'/title').raw.includes('\\u661f'));assert.equal(find(p,'/characters/0/initialKnowledgeSources').raw,'[]');
});

test('world import retains exact library references casting null zero Unicode and independent candidates',async()=>{
 const value=base(),id=value.characters[0].characterId;value.characters[0].casting=casting();value.characters[0].casting.secret='私密声明🌌';value.characterReferences=[{characterId:id,characterAssetId:'de_characterasset_00000000000000000000000001',revision:Number.MAX_SAFE_INTEGER,contentHash:'sha256:'+'a'.repeat(64)}];
 const p=await run(value),other=await run(value);assert.equal(p.canAdopt,true);assert.deepEqual(p.candidate,value);assert.equal(find(p,'/characters/0/casting/displayColor').raw,'null');assert.equal(find(p,'/characters/0/casting/initialRelationship/favorability').raw,'0');assert.equal(find(p,'/characterReferences/0/revision').raw,'9007199254740991');coverage(value,p);
 p.candidate.characters[0].casting.secret='local change';assert.equal(other.candidate.characters[0].casting.secret,'私密声明🌌');assert.equal(value.characters[0].casting.secret,'私密声明🌌');
});

test('world import blocks unknown nested fields and keeps false null and escaped pointer evidence',async()=>{
 const value=base();value.characters[0].casting=casting();value.characters[0].casting['future~/field']={enabled:false,extra:null,empty:{}};value.unrecognized=[];
 const p=await run(value);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);coverage(value,p);
 for(const [pointer,raw]of[['/characters/0/casting/future~0~1field/enabled','false'],['/characters/0/casting/future~0~1field/extra','null'],['/characters/0/casting/future~0~1field/empty','{}'],['/unrecognized','[]']]){assert.equal(find(p,pointer).disposition,'unsupported');assert.equal(find(p,pointer).code,'UNKNOWN_SOURCE_FIELD');assert.equal(find(p,pointer).raw,raw);assert.deepEqual(find(p,pointer).targets,[]);}
});

test('world import rejects snapshot envelopes and undeclared legacy formats without guessing',async()=>{
 const value={definition:base(),revision:1};const p=await run(value);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);coverage(value,p);assert.equal(find(p,'/definition/title').code,'UNKNOWN_SOURCE_FIELD');
 const legacy=await run(base(),'jtgo');assert.equal(legacy.canAdopt,false);assert.equal(legacy.candidate,null);assert.ok(legacy.findings.some(f=>f.code==='FORMAT_AMBIGUOUS'));
});

test('world import explicitly blocks every wider private-unsupported subtree without clearing it',async t=>{
 const cases={assets:d=>{d.assetManifest.assets=[{assetId:'de_asset_00000000000000000000000001',unknown:false}];},sources:d=>{d.sourceManifest.sources=[{sourceId:'old-source',extra:null}];},knowledge:d=>{d.characters[0].initialKnowledgeSources=[{sourceId:'old-source'}];},decisions:d=>{d.scenes[0].decisionPoints=[{decisionPointId:'old-decision',options:[{text:'Keep exact choice'}]}];},avatar:d=>{d.characters[0].avatarAsset={assetId:'old-avatar'};},background:d=>{d.scenes[0].background={assetId:'old-background'};},governance:d=>{d.sourceManifest.governanceRevision.sourceEpoch=1;},manifest:d=>{d.assetManifest.manifestVersion='sha256:'+'b'.repeat(64);}};
 for(const [name,edit]of Object.entries(cases))await t.test(name,async()=>{const value=base();edit(value);const raw=JSON.stringify(value),p=await run(raw);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);assert.equal(p.sourceText,raw);coverage(value,p);assert.ok(p.findings.some(f=>f.code==='PRIVATE_SLICE_UNSUPPORTED'&&f.disposition==='error'));});
});

test('world import refuses empty cast scenes and unresolved references while preserving all identifiers',async()=>{
 for(const edit of[d=>{d.characters=[];},d=>{d.scenes=[];},d=>{d.scenes[0].characterIds=['de_character_99999999999999999999999999'];},d=>{d.characterReferences=[{characterId:'de_character_99999999999999999999999999',characterAssetId:'de_characterasset_00000000000000000000000001',revision:1,contentHash:'sha256:'+'a'.repeat(64)}];}]){
  const value=base();edit(value);const p=await run(value);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);coverage(value,p);assert.ok(p.findings.some(f=>f.disposition==='error'));
 }
});

test('world import rejects rounded fractional exponential and out-of-range integer tokens without losing their raw text',async()=>{
 const value=base();value.characters[0].casting=casting();
 for(const [token,code]of[['0.99999999999999999999','INTEGER_TOKEN_REQUIRED'],['1.0','INTEGER_TOKEN_REQUIRED'],['1e0','INTEGER_TOKEN_REQUIRED'],['9007199254740993','TARGET_CONSTRAINT'],['101','TARGET_CONSTRAINT'],['-0','TARGET_CONSTRAINT'],['1e10000','INTEGER_TOKEN_REQUIRED']]){
  const source=JSON.stringify(value).replace('"favorability":0','"favorability":'+token),p=await run(source);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);assert.equal(find(p,'/characters/0/casting/initialRelationship/favorability').raw,token);assert.equal(find(p,'/characters/0/casting/initialRelationship/favorability').code,code);
 }
});

test('world import reports missing and wrong-kind fields instead of inventing defaults',async()=>{
 for(const edit of[d=>{delete d.synopsis;},d=>{d.characters=null;},d=>{d.title=false;},d=>{d.scenes[0].characterIds={};},d=>{d.characters[0].casting=casting();d.characters[0].casting.displayColor=false;},d=>{d.characters[0].characterId+='\n';}]){
  const value=base();edit(value);const p=await run(value);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);coverage(value,p);assert.ok(p.findings.some(f=>f.disposition==='error'));assert.equal(p.sourceText,JSON.stringify(value));
 }
 const duplicate=base();duplicate.characters.push(structuredClone(duplicate.characters[0]));const p=await run(duplicate);assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);
});

test('world import delegates duplicate UTF8 Unicode BOM and syntax rejection to the shared strict parser',async()=>{
 for(const [source,code,pointer]of[['{"title":"a","ti\\u0074le":"b"}','DUPLICATE_JSON_KEY','/title'],[new Uint8Array([0xc3,0x28]),'JSON_INVALID_UTF8',''],['{"title":"\\ud800"}','JSON_INVALID_UNICODE_SCALAR','/title'],['\ufeff{}','JSON_INVALID_SYNTAX',''],['{} {}','JSON_INVALID_SYNTAX',''],['[]','JSON_OBJECT_REQUIRED','']])await assert.rejects(()=>run(source),error=>error.code===code&&error.pointer===pointer);
});

test('world import enforces inclusive source bytes and complete diagnostics budgets without truncation',async()=>{
 const raw=JSON.stringify(base()),limit=524288,exact=raw+' '.repeat(limit-Buffer.byteLength(raw));const p=await run(exact);assert.equal(p.sourceByteLength,limit);assert.equal(p.sourceText,exact);assert.equal(p.canAdopt,true);
 await assert.rejects(()=>run(exact+' '),error=>error.code==='SOURCE_PREVIEW_BUDGET_EXCEEDED');
 await assert.rejects(()=>run(new Uint8Array(limit+1)),error=>error.code==='SOURCE_PREVIEW_BUDGET_EXCEEDED');
 await assert.rejects(()=>run({unknown:Array.from({length:513},()=>false)}),error=>error.code==='DIAGNOSTIC_BUDGET_EXCEEDED');
 const duplicated=base();delete duplicated.title;duplicated.unknown='x'.repeat(270000);
 await assert.rejects(()=>run(duplicated),error=>error.code==='DIAGNOSTIC_BUDGET_EXCEEDED','overlapping container+leaf diagnostics have a total UTF8 byte budget');
});

test('world import preserves prototype-named fields as inert unsupported evidence with no network access',async()=>{
 const value=base(),originalFetch=globalThis.fetch;let calls=0;globalThis.fetch=()=>{calls++;throw Error('No source URL may be fetched');};
 try{
  const p=await run(JSON.stringify(value).slice(0,-1)+',"__proto__":{"polluted":true},"constructor":{"url":"https://example.invalid/private"}}');assert.equal(p.canAdopt,false);assert.equal(p.candidate,null);assert.equal(find(p,'/__proto__/polluted').raw,'true');assert.equal(find(p,'/constructor/url').disposition,'unsupported');assert.equal({}.polluted,undefined);assert.equal(calls,0);
 }finally{globalThis.fetch=originalFetch;}
});

test('world import byte input hashes the exact original UTF8 including whitespace and Unicode without normalization',async()=>{
 const value=base();value.title='é é 🌌';const raw='\n'+JSON.stringify(value,null,1)+'\t ',bytes=new TextEncoder().encode(raw),p=await run(bytes);assert.equal(p.canAdopt,true);assert.equal(p.sourceText,raw);assert.equal(p.sourceByteLength,bytes.byteLength);assert.equal(p.sourceSha256,'sha256:'+createHash('sha256').update(bytes).digest('hex'));assert.equal(p.candidate.title,'é é 🌌');bytes.fill(0);assert.equal(p.sourceText,raw);
});

test('world import preserves shared parser depth node member and pointer resource fences',async()=>{
 const sources=['{"unknown":'+ '['.repeat(64)+'0'+']'.repeat(64)+'}',JSON.stringify({unknown:Array.from({length:20000},()=>0)}),JSON.stringify(Object.fromEntries(Array.from({length:4097},(_,i)=>['k'+i,0]))),JSON.stringify({['x'.repeat(2048)]:0})];
 let aggregate={values:Array.from({length:1000},()=>false)};for(let depth=0;depth<60;depth++)aggregate={['x'.repeat(30)]:aggregate};sources.push(JSON.stringify(aggregate));
 for(const raw of sources)await assert.rejects(()=>run(raw),error=>error.code==='SOURCE_PREVIEW_BUDGET_EXCEEDED');
});
