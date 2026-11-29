import type {CharacterAssetDefinition} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {applyJTGOCharacterProfileV4,createDreamEchoCharacterBasePresetV1} from './character-preset.ts';
import {parseDreamEchoCharacterImportJson} from './character-import-json.ts';
import {nestedBasics,nestedPersona} from './character-import-source-maps.ts';
import type {CharacterImportCandidate,DreamEchoCharacterImportFormat} from './character-import-preview.ts';

type Shape='string'|'boolean'|'int32'|'int64'|'int64_string'|'nullable_int32'|Readonly<{array:Shape}>|Readonly<{record:Shape}>|Readonly<{[field:string]:Shape}>;
const array=(item:Shape):Shape=>({array:item});
/** Literal JSON names from the cached JTGO RoleContent decoder; not a claimed file-import protocol. */
export const jtgoRoleContentAuthorShape:Shape={
 basic:{usageMode:'string',name:'string',gender:'string',occupation:'string',age:'nullable_int32',tagline:'string',publicIntro:'string',city:'string',visibility:'string',genreTags:array('string'),personalityTags:array('string')},
 image:{videoProvider:'string',catalogVideoModelId:'int64',videoModelId:'string',videoDurationSeconds:'int32',imageProvider:'string',catalogImageModelId:'int64',imageModelId:'string',videoCandidates:array('string'),candidates:array('string'),prompt:'string',referenceUrl:'string',referenceUrl2:'string',inputMainImageUrl:'string',mainImageUrl:'string',motionPrompt:'string',motionReferenceUrls:array('string'),videoUrl:'string'},
 voice:{characteristics:'string',optionKey:'string',catalogVoiceId:'int64',voiceLanguage:'string',languageOptionKey:'string',cloneSourceUrl:'string',source:'string',provider:'string',voiceKey:'string',previewText:'string',sampleUrl:'string',openingAudioUrl:'string',careText:'string',careAudioUrl:'string',teaseText:'string',teaseAudioUrl:'string',cloneCandidates:array({provider:'string',voiceKey:'string',label:'string',sampleUrl:'string'})},
 persona:{backgroundStory:'string',speakingStyle:'string',boundaries:'string',openingMessage:'string',dialogueExamples:array({userText:'string',characterText:'string'}),relationshipSetting:'string'},
 lorebook:array({keyword:'string',content:'string'}),
};
export const jtgoRoleContentShape:Shape={...(jtgoRoleContentAuthorShape as Record<string,Shape>),voice:{...((jtgoRoleContentAuthorShape as Record<string,Shape>).voice as Record<string,Shape>),auditions:{record:{requestId:'string',inputDigest:'string',kind:'string',optionKey:'string',audioUrl:'string',durationMs:'int32',audioSha256:'string',source:'string',fixtureBatch:'string',simulated:'boolean',renderedText:'string'}}},management:{managerAdminId:'int64_string',recommendationWeight:'int32'}};
export type JTGOExportDiagnostic=Readonly<{path:string;code:'SOURCE_ONLY'|'SOURCE_ROW_CHANGES_UNSAFE'|'TARGET_REBIND_REQUIRED'|'TARGET_TYPE_INVALID'|'TARGET_DRAFT_LIMIT'|'NO_NATIVE_FIELD'|'MEDIA_NOT_URL'|'EXPERIMENT_ONLY';blocking:boolean}>;
export type JTGOCharacterSourceBinding=Readonly<{format:DreamEchoCharacterImportFormat;originalText:string;workingText:string;baseline:CharacterImportCandidate}>;
export type JTGOCharacterExport=Readonly<{nativeContentJSON:string|null;roundtripSourceJSON:string|null;report:Readonly<{kind:'dreamecho.jtgo.role_content.export.v1';targetFileImporter:'UNVERIFIED';targetProtocol:'cached_admin_role_content';operation:'create_content'|'update_content';definitionHash:string;definitionJSON:string;originalSha256:string|null;workingSha256:string|null;sourceOriginal:string|null;sourceWorking:string|null;diagnostics:readonly JTGOExportDiagnostic[];nativeBytes:number;targetIdentity:'USER_MUST_SELECT_IN_JTGO';sourceBindingIsAuthorization:false}>}>;
const escape=(key:string)=>key.replaceAll('~','~0').replaceAll('/','~1');
const object=(v:unknown):v is Record<string,unknown>=>v!==null&&typeof v==='object'&&!Array.isArray(v);
const at=(value:unknown,path:readonly (string|number)[]):unknown=>{for(const key of path){if(!value||typeof value!=='object')return undefined;value=(value as Record<string,unknown>)[key];}return value;};
const same=(a:unknown,b:unknown)=>a===undefined||b===undefined?a===b:canonicalJson(a)===canonicalJson(b);
/** Strict native content adapter. Known management/provenance is data, never save or publishing authority. */
export function validateJTGORoleContentPayload(raw:string):void{
 const document=parseDreamEchoCharacterImportJson(raw),nodes=new Map(document.nodes.map(n=>[n.pointer,n]));
 function visit(value:unknown,shape:Shape,path:string):void{
  if(typeof shape==='string'){
   if(shape==='string'){if(typeof value!=='string')throw Error('JTGO string expected: '+path);return;}
   if(shape==='boolean'){if(typeof value!=='boolean')throw Error('JTGO boolean expected: '+path);return;}
   if(shape==='int64_string'){if(typeof value!=='string'||!(/^-?(?:0|[1-9][0-9]*)$/).test(value)||BigInt(value)<-9223372036854775808n||BigInt(value)>9223372036854775807n)throw Error('JTGO int64 string expected: '+path);return;}
   if(value===null&&shape==='nullable_int32')return;const node=nodes.get(path),token=node?.numberToken;
   if(node?.kind!=='number'||!token||!(/^-?(?:0|[1-9][0-9]*)$/).test(token))throw Error('JTGO integer expected: '+path);
   const n=BigInt(token),min=shape==='int64'?-9223372036854775808n:-2147483648n,max=shape==='int64'?9223372036854775807n:2147483647n;if(n<min||n>max)throw Error('JTGO integer range: '+path);return;
  }
  if('array'in shape){if(!Array.isArray(value))throw Error('JTGO array expected: '+path);value.forEach((v,i)=>visit(v,shape.array,path+'/'+i));return;}
  if('record'in shape){if(!object(value))throw Error('JTGO map expected: '+path);for(const [key,v]of Object.entries(value))visit(v,shape.record,path+'/'+escape(key));return;}
  if(!object(value)||Object.keys(value).some(k=>!Object.hasOwn(shape,k)))throw Error('Unknown JTGO content field: '+path);for(const [key,v]of Object.entries(value))visit(v,shape[key]!,path+'/'+escape(key));
 }
 visit(document.value,jtgoRoleContentShape,'');
 const root=document.value as Record<string,unknown>,get=(path:string)=>at(root,path.slice(1).split('/'));
 for(const [path,max]of [['/basic/name',100],['/basic/occupation',100],['/basic/tagline',200],['/basic/publicIntro',2000],['/persona/backgroundStory',20000],['/persona/openingMessage',300],['/persona/relationshipSetting',5000]] as const){const v=get(path);if(typeof v==='string'&&[...v].length>max)throw Error('JTGO draft length: '+path);}
 for(const path of ['/basic/genreTags','/basic/personalityTags']){const v=get(path);if(Array.isArray(v)&&(v.length>20||new Set(v).size!==v.length||v.some(x=>typeof x!=='string'||x!==x.trim()||[...x].length<2||[...x].length>100)))throw Error('JTGO draft tags: '+path);}
 for(const [path,allowed]of [['/basic/gender',['','male','female','neutral']],['/basic/visibility',['','recommended','search_only','private']],['/basic/usageMode',['','single','theater','both']]] as const){const v=get(path);if(v!==undefined&&!allowed.includes(v as never))throw Error('JTGO draft enum: '+path);}
 if(Array.isArray(root.lorebook)&&root.lorebook.length>20)throw Error('Cached live lorebook limit differs from draft editor');
}
async function rawHash(text:string):Promise<string>{return 'sha256:'+Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(text)))).map(x=>x.toString(16).padStart(2,'0')).join('');}
function fields(card:CharacterImportCandidate,diagnostics:JTGOExportDiagnostic[]):Map<string,unknown>{
 const out=new Map<string,unknown>();
 for(const [name,path]of Object.entries(nestedBasics))out.set('/basic/'+name,at(card,path));
 for(const [name,path]of Object.entries(nestedPersona))out.set('/persona/'+name,at(card,path));
 out.set('/basic/usageMode',({conversation:'single',interactive_story:'theater',both:'both'} as const)[card.distribution.usageScope]);
 out.set('/basic/visibility',card.distribution.plannedVisibility==='private'?'private':undefined);
 const opening=card.portrayal.openings.find(o=>o.key===card.portrayal.defaultOpeningKey);
 out.set('/persona/openingMessage',opening?.message??'');
 if(card.portrayal.openings.length>1)diagnostics.push({path:'/portrayal/openings',code:'NO_NATIVE_FIELD',blocking:false});
 out.set('/persona/dialogueExamples',card.portrayal.dialogueExamples.map(e=>({userText:e.userText,characterText:e.characterText})));
 out.set('/lorebook',card.knowledge.entries.map(e=>({keyword:e.keyword,content:e.content})));
 function url(key:string|null|undefined,path:string):string|undefined{if(!key)return '';const material=card.media.materials.find(m=>m.key===key);if(material?.locator.kind!=='https_url'){diagnostics.push({path,code:'MEDIA_NOT_URL',blocking:true});return undefined;}return material.locator.url;}
 const urls=(keys:readonly string[],path:string):unknown=>{const result=keys.map(k=>url(k,path));return result.some(v=>v===undefined)?undefined:result;};
 out.set('/image/mainImageUrl',url(card.media.portraitMaterialKey,'/media/portraitMaterialKey'));
 out.set('/image/videoUrl',url(card.media.motionMaterialKey,'/media/motionMaterialKey'));
 out.set('/image/inputMainImageUrl',url(card.creation.image.inputMaterialKey,'/creation/image/inputMaterialKey'));
 if(card.creation.image.referenceMaterialKeys.length>2)diagnostics.push({path:'/creation/image/referenceMaterialKeys',code:'TARGET_DRAFT_LIMIT',blocking:true});
 out.set('/image/referenceUrl',url(card.creation.image.referenceMaterialKeys[0],'/creation/image/referenceMaterialKeys/0'));
 out.set('/image/referenceUrl2',url(card.creation.image.referenceMaterialKeys[1],'/creation/image/referenceMaterialKeys/1'));
 out.set('/image/candidates',urls(card.creation.image.candidateMaterialKeys,'/creation/image/candidateMaterialKeys'));
 out.set('/image/videoCandidates',urls(card.creation.motion.candidateMaterialKeys,'/creation/motion/candidateMaterialKeys'));
 out.set('/image/motionReferenceUrls',urls(card.creation.motion.referenceMaterialKeys,'/creation/motion/referenceMaterialKeys'));
 out.set('/image/prompt',card.creation.image.prompt);out.set('/image/motionPrompt',card.creation.motion.prompt);
 for(const [kind,prefix]of [['image','image'],['motion','video']] as const){const model=card.creation[kind].model;out.set('/image/'+prefix+'Provider',model?.provider??'');out.set('/image/'+prefix+'ModelId',model?.model??'');}
 out.set('/image/videoDurationSeconds',card.creation.motion.durationSeconds??0);
 const voice=card.media.voice,binding=voice.binding;
 out.set('/voice/characteristics',voice.characteristics??'');out.set('/voice/languageOptionKey',voice.auditionLanguageKey??'');
 for(const field of ['source','provider','voiceKey','optionKey','voiceLanguage'])out.set('/voice/'+field,'');
 if(binding?.kind==='provider_declaration'){out.set('/voice/source','official');out.set('/voice/provider',binding.provider);out.set('/voice/voiceKey',binding.voiceKey);out.set('/voice/optionKey',binding.catalogueKey);out.set('/voice/voiceLanguage',binding.language);}
 else if(binding?.kind==='clone_material')out.set('/voice/source','clone');
 else if(binding)diagnostics.push({path:'/media/voice/binding',code:'NO_NATIVE_FIELD',blocking:true});
 out.set('/voice/cloneSourceUrl',url(binding?.kind==='clone_material'?binding.materialKey:card.creation.voiceClone.sourceMaterialKeys[0],'/creation/voiceClone/sourceMaterialKeys/0'));
 if(card.creation.voiceClone.sourceMaterialKeys.length>1)diagnostics.push({path:'/creation/voiceClone/sourceMaterialKeys',code:'NO_NATIVE_FIELD',blocking:true});
 out.set('/voice/cloneCandidates',card.creation.voiceClone.candidates.map((c,i)=>{if(c.binding.kind!=='provider_declaration')diagnostics.push({path:'/creation/voiceClone/candidates/'+i+'/binding',code:'NO_NATIVE_FIELD',blocking:true});return {provider:c.binding.kind==='provider_declaration'?c.binding.provider:'',voiceKey:c.binding.kind==='provider_declaration'?c.binding.voiceKey:'',label:c.label,sampleUrl:url(c.sampleMaterialKey,'/creation/voiceClone/candidates')};}));
 for(const [scenario,textName,audioName]of [['opening','previewText','openingAudioUrl'],['care','careText','careAudioUrl'],['tease','teaseText','teaseAudioUrl']] as const){const texts=card.creation.auditions.filter(a=>a.scenario===scenario),samples=voice.samples.filter(s=>s.scenario===scenario);out.set('/voice/'+textName,texts[0]?.text??'');out.set('/voice/'+audioName,url(samples[0]?.materialKey,'/media/voice/samples'));if(texts.length>1||samples.length>1)diagnostics.push({path:'/media/voice/'+scenario,code:'NO_NATIVE_FIELD',blocking:true});}
 const sample=voice.samples.find(s=>s.key===voice.defaultSampleKey);out.set('/voice/sampleUrl',url(sample?.materialKey,'/media/voice/defaultSampleKey'));
 return out;
}

/** Exports content only. Account/role/version IDs, request IDs, publishing and network writes stay in JTGO. */
export async function exportJTGOCharacterContent(definition:CharacterAssetDefinition,operation:'create_content'|'update_content',source?:JTGOCharacterSourceBinding):Promise<JTGOCharacterExport>{
 const validated=validateCharacterAssetDefinition(definition),card=('schemaVersion'in validated&&validated.schemaVersion==='5')?validated:applyJTGOCharacterProfileV4(validated),diagnostics:JTGOExportDiagnostic[]=[],values=fields(card,diagnostics);
 const original=source?parseDreamEchoCharacterImportJson(source.originalText):null,working=source?parseDreamEchoCharacterImportJson(source.workingText):null;
 const sourceDocument=source?.format==='jtgo_rolecontent'?working:null;
 if(source&&!sourceDocument)diagnostics.push({path:'',code:'SOURCE_ONLY',blocking:false});
 const baseline=sourceDocument?fields(source!.baseline,[]):null;
 if(baseline)for(const [field,dependent]of [['/image/imageProvider','/image/catalogImageModelId'],['/image/imageModelId','/image/catalogImageModelId'],['/image/videoProvider','/image/catalogVideoModelId'],['/image/videoModelId','/image/catalogVideoModelId'],['/voice/provider','/voice/catalogVoiceId'],['/voice/voiceKey','/voice/catalogVoiceId']] as const){if(!same(values.get(field),baseline.get(field))&&sourceDocument!.nodes.some(n=>n.pointer===dependent&&n.numberToken!==null&&n.numberToken!=='0'))diagnostics.push({path:dependent,code:'TARGET_REBIND_REQUIRED',blocking:true});}
 const replacements=new Map<string,string>();
 const orderedRows=new Map<string,boolean>();if(source){for(const [path,current,previous]of [['/lorebook',card.knowledge.entries,source.baseline.knowledge.entries],['/persona/dialogueExamples',card.portrayal.dialogueExamples,source.baseline.portrayal.dialogueExamples],['/voice/cloneCandidates',card.creation.voiceClone.candidates,source.baseline.creation.voiceClone.candidates]] as const)orderedRows.set(path,current.length===previous.length&&current.every((row,i)=>row.key===previous[i]?.key));}
 // Imported row keys are editable and do not prove identity after replacement.
 // Never rebuild a changed list or associate unknown source fields with a possibly
 // different row. The exact original remains available in the diagnostic report.
 if(sourceDocument&&source){for(const [path,current,previous,known]of [
  ['/lorebook',card.knowledge.entries,source.baseline.knowledge.entries,['keyword','content']],
  ['/persona/dialogueExamples',card.portrayal.dialogueExamples,source.baseline.portrayal.dialogueExamples,['userText','characterText']],
  ['/voice/cloneCandidates',card.creation.voiceClone.candidates,source.baseline.creation.voiceClone.candidates,['provider','voiceKey','label','sampleUrl']],
 ] as const){const rows=at(sourceDocument.value,path.slice(1).split('/'));const unknown=Array.isArray(rows)&&rows.some(row=>object(row)&&Object.keys(row).some(key=>!known.includes(key as never)));if(orderedRows.get(path)===false||(unknown&&!same(current,previous)))diagnostics.push({path,code:'SOURCE_ROW_CHANGES_UNSAFE',blocking:true});}}
 function diff(path:string,value:unknown,previous:unknown):void{if(value===undefined||same(value,previous))return;if(Array.isArray(value)&&Array.isArray(previous)&&value.length===previous.length&&orderedRows.get(path)!==false){value.forEach((v,i)=>diff(path+'/'+i,v,previous[i]));return;}if(object(value)&&object(previous)&&Object.keys(value).every(k=>Object.hasOwn(previous,k))){for(const [key,v]of Object.entries(value))diff(path+'/'+escape(key),v,previous[key]);return;}replacements.set(path,JSON.stringify(value));}
 for(const [path,value]of values){if(baseline)diff(path,value,baseline.get(path));else if(value!==undefined)replacements.set(path,JSON.stringify(value));}
 // An unchanged native document is preserved verbatim as a roundtrip source, including unknown/read-only fields.
 let roundtripSourceJSON:string|null=diagnostics.some(d=>d.code==='SOURCE_ROW_CHANGES_UNSAFE')?null:sourceDocument?.text??null;
 function upsert(text:string,path:string,raw:string):string{const document=parseDreamEchoCharacterImportJson(text),node=document.nodes.find(n=>n.pointer===path);if(node)return text.slice(0,node.start)+raw+text.slice(node.end);const slash=path.lastIndexOf('/'),parentPath=path.slice(0,slash),parent=document.nodes.find(n=>n.pointer===parentPath);if(!parent)return upsert(upsert(text,parentPath,'{}'),path,raw);if(parent.kind!=='object')throw Error('Native source parent is not an object');const key=path.slice(slash+1).replaceAll('~1','/').replaceAll('~0','~'),value=at(document.value,parentPath===''?[]:parentPath.slice(1).split('/'));return text.slice(0,parent.end-1)+(object(value)&&Object.keys(value).length?',':'')+JSON.stringify(key)+':'+raw+text.slice(parent.end-1);}
 if(sourceDocument&&roundtripSourceJSON!==null)for(const [path,raw]of replacements)roundtripSourceJSON=upsert(roundtripSourceJSON,path,raw);
 const nodes=new Map(sourceDocument?.nodes.map(n=>[n.pointer,n])??[]);
 function project(shape:Shape,path:string):string|undefined{
  const replacement=replacements.get(path);if(replacement!==undefined)return checked(replacement,shape,path);
  const node=nodes.get(path);
  if(typeof shape==='string'){if(!node)return undefined;return checked(sourceDocument!.text.slice(node.start,node.end),shape,path);}
  if('array'in shape){if(!node)return undefined;const value=at(sourceDocument!.value,path.slice(1).split('/').map(x=>x.replaceAll('~1','/').replaceAll('~0','~')));if(!Array.isArray(value)){diagnostics.push({path,code:'TARGET_TYPE_INVALID',blocking:true});return undefined;}const rows=value.map((_,i)=>project(shape.array,path+'/'+i));if(rows.some(v=>v===undefined))return undefined;return '['+rows.join(',')+']';}
  const parts:string[]=[];for(const [key,child]of Object.entries(shape)){const raw=project(child,path+'/'+escape(key));if(raw!==undefined)parts.push(JSON.stringify(key)+':'+raw);}
  if(!parts.length&&path!=='')return undefined;return '{'+parts.join(',')+'}';
 }
 function checked(raw:string,shape:Shape,path:string):string|undefined{
  const value=JSON.parse(raw) as unknown;
  function valid(v:unknown,s:Shape,lexeme?:string):boolean{if(typeof s==='string'){if(s==='string')return typeof v==='string';if(s==='boolean')return typeof v==='boolean';if(s==='int64_string')return typeof v==='string'&&/^-?(?:0|[1-9][0-9]*)$/.test(v)&&BigInt(v)>=-9223372036854775808n&&BigInt(v)<=9223372036854775807n;if(s==='nullable_int32'&&v===null)return true;if(typeof v!=='number'||!Number.isInteger(v))return false;if(s==='int64'){return !!lexeme&&/^-?(?:0|[1-9][0-9]*)$/.test(lexeme)&&BigInt(lexeme)>=-9223372036854775808n&&BigInt(lexeme)<=9223372036854775807n;}return v>=-2147483648&&v<=2147483647;}if('array'in s)return Array.isArray(v)&&v.every(x=>valid(x,s.array));if('record'in s)return object(v)&&Object.values(v).every(x=>valid(x,s.record));return object(v)&&Object.keys(v).every(k=>Object.hasOwn(s,k)&&valid(v[k],(s as Record<string,Shape>)[k]!));}
  if(!valid(value,shape,raw)){diagnostics.push({path,code:'TARGET_TYPE_INVALID',blocking:true});return undefined;}return raw;
 }
 let native=project(jtgoRoleContentAuthorShape,'')??'{}';
 if(sourceDocument)for(const node of sourceDocument.nodes){if(node.pointer===''||node.kind==='object'||node.kind==='array')continue;let shape:Shape|undefined=jtgoRoleContentAuthorShape;for(const segment of node.pointer.slice(1).split('/').map(x=>x.replaceAll('~1','/').replaceAll('~0','~'))){if(typeof shape==='string'||!shape){shape=undefined;break;}shape='array'in shape?shape.array:'record'in shape?shape.record:shape[segment];}if(!shape)diagnostics.push({path:node.pointer,code:node.pointer.startsWith('/management')||node.pointer.startsWith('/voice/auditions')?'TARGET_REBIND_REQUIRED':'SOURCE_ONLY',blocking:false});}
 const target=JSON.parse(native) as Record<string,unknown>;
 const get=(path:string)=>at(target,path.slice(1).split('/'));
 for(const [path,max]of [['/basic/name',100],['/basic/occupation',100],['/basic/tagline',200],['/basic/publicIntro',2000],['/persona/backgroundStory',20000],['/persona/openingMessage',300],['/persona/relationshipSetting',5000]] as const){const v=get(path);if(typeof v==='string'&&[...v].length>max)diagnostics.push({path,code:'TARGET_DRAFT_LIMIT',blocking:true});}
 for(const path of ['/basic/genreTags','/basic/personalityTags']){const v=get(path);if(Array.isArray(v)&&(v.length>20||new Set(v).size!==v.length||v.some(x=>typeof x!=='string'||x!==x.trim()||[...x].length<2||[...x].length>100)))diagnostics.push({path,code:'TARGET_DRAFT_LIMIT',blocking:true});}
 for(const [path,allowed]of [['/basic/gender',['','male','female','neutral']],['/basic/visibility',['','recommended','search_only','private']],['/basic/usageMode',['','single','theater','both']]] as const){const v=get(path);if(v!==undefined&&!allowed.includes(v as never))diagnostics.push({path,code:'TARGET_DRAFT_LIMIT',blocking:true});}
 // Current cached live publisher and editor disagree on lorebook 20/200. The conservative live bound is reported, never truncated.
 if(Array.isArray(target.lorebook)&&target.lorebook.length>20)diagnostics.push({path:'/lorebook',code:'TARGET_DRAFT_LIMIT',blocking:true});
 const defaultCard=applyJTGOCharacterProfileV4(createDreamEchoCharacterBasePresetV1());
 const covered=['/schemaVersion','/displayName','/publicDescription','/profile/gender','/profile/age','/profile/occupation','/profile/city','/profile/headline','/profile/genreTags','/profile/personalityTags','/portrayal/backgroundStory','/portrayal/speakingStyle','/portrayal/boundaries','/portrayal/relationshipSetting','/portrayal/openings','/portrayal/defaultOpeningKey','/portrayal/dialogueExamples','/knowledge/entries','/media/materials','/media/portraitMaterialKey','/media/motionMaterialKey','/media/voice/characteristics','/media/voice/auditionLanguageKey','/media/voice/binding','/media/voice/samples','/media/voice/defaultSampleKey','/creation/image/model','/creation/image/prompt','/creation/image/inputMaterialKey','/creation/image/referenceMaterialKeys','/creation/image/candidateMaterialKeys','/creation/motion/model','/creation/motion/prompt','/creation/motion/durationSeconds','/creation/motion/referenceMaterialKeys','/creation/motion/candidateMaterialKeys','/creation/voiceClone/sourceMaterialKeys','/creation/voiceClone/candidates','/creation/auditions','/distribution/usageScope','/distribution/plannedVisibility'];
 function unmapped(value:unknown,defaults:unknown,path:string):void{if(covered.some(p=>path===p||path.startsWith(p+'/')))return;if(same(value,defaults))return;if(object(value)){for(const [key,v]of Object.entries(value))unmapped(v,object(defaults)?defaults[key]:undefined,path+'/'+escape(key));}else diagnostics.push({path,code:'NO_NATIVE_FIELD',blocking:false});}unmapped(card,defaultCard,'');
 const nativeBytes=new TextEncoder().encode(native).byteLength;if(nativeBytes>500000)diagnostics.push({path:'',code:'TARGET_DRAFT_LIMIT',blocking:true});
 if(!diagnostics.some(d=>d.blocking)){try{validateJTGORoleContentPayload(native);}catch{diagnostics.push({path:'',code:'TARGET_TYPE_INVALID',blocking:true});}}
 const report={kind:'dreamecho.jtgo.role_content.export.v1' as const,targetFileImporter:'UNVERIFIED' as const,targetProtocol:'cached_admin_role_content' as const,operation,definitionHash:await jsonFingerprint(validated),definitionJSON:canonicalJson(validated),originalSha256:original?await rawHash(original.text):null,workingSha256:working?await rawHash(working.text):null,sourceOriginal:original?.text??null,sourceWorking:working?.text??null,diagnostics:Object.freeze(diagnostics),nativeBytes,targetIdentity:'USER_MUST_SELECT_IN_JTGO' as const,sourceBindingIsAuthorization:false as const};
 return Object.freeze({nativeContentJSON:diagnostics.some(d=>d.blocking)?null:native,roundtripSourceJSON,report:Object.freeze(report)});
}
