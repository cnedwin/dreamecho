import {parseDreamEchoCharacterImportJson,parseCharacterImportWorkingEnvelopeJson,DreamEchoImportJsonError} from './character-import-json.ts';
import type {DreamEchoCharacterImportFormat} from './character-import-preview.ts';

export type CharacterSourceEdit=Readonly<{pointer:string;beforeRaw:string;afterRaw:string}>;
export type CharacterImportWorking=Readonly<{originalText:string;text:string;edits:readonly CharacterSourceEdit[]}>;
const formats=['dreamecho','jtgo_rolecontent','jtgo_stored_flat','wishhh_rolecontent','wishhh_ugc','wishhh_flat'] as const;
export const characterWorkingFileLimit=4194304;
function invalid():never{throw new DreamEchoImportJsonError('IMPORT_WORKING_INVALID','');}
function keys(value:unknown,expected:readonly string[]):value is Record<string,unknown>{return value!==null&&typeof value==='object'&&!Array.isArray(value)&&Object.keys(value).length===expected.length&&expected.every(k=>Object.hasOwn(value,k));}
async function hash(text:string):Promise<string>{return 'sha256:'+Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(text)))).map(x=>x.toString(16).padStart(2,'0')).join('');}
export function beginCharacterImportWorking(text:string):CharacterImportWorking{parseDreamEchoCharacterImportJson(text);return Object.freeze({originalText:text,text,edits:Object.freeze([])});}
/** Replace one lexical node. Unedited numbers, whitespace and unknown fields stay byte-for-byte intact. */
export function editCharacterImportWorking(working:CharacterImportWorking,pointer:string,afterRaw:string):CharacterImportWorking{
 if(working.edits.length>=128||pointer.length>2048||afterRaw.length>65536)invalid();
 const document=parseDreamEchoCharacterImportJson(working.text),node=document.nodes.find(n=>n.pointer===pointer);
 if(!node)invalid();
 // A wrapper validates a single JSON value with the same parser and rejects trailing data.
 const replacement=parseDreamEchoCharacterImportJson('{"value":'+afterRaw+'}');
 if(replacement.nodes.find(n=>n.pointer==='/value')===undefined)invalid();
 const beforeRaw=working.text.slice(node.start,node.end),text=working.text.slice(0,node.start)+afterRaw+working.text.slice(node.end);
 parseDreamEchoCharacterImportJson(text);
 const edits=[...working.edits,Object.freeze({pointer,beforeRaw,afterRaw})];
 if(edits.reduce((n,e)=>n+e.pointer.length+e.beforeRaw.length+e.afterRaw.length,0)>524288)invalid();
 return Object.freeze({originalText:working.originalText,text,edits:Object.freeze(edits)});
}
export async function exportCharacterImportWorking(working:CharacterImportWorking,format:DreamEchoCharacterImportFormat,profileVersion:'3'|'4'|'5'):Promise<string>{
 const result=JSON.stringify({kind:'dreamecho.character_import.working.v1',originalSource:working.originalText,originalSha256:await hash(working.originalText),workingSha256:await hash(working.text),format,profileVersion,edits:working.edits},null,2);
 if(new TextEncoder().encode(result).byteLength>characterWorkingFileLimit)invalid();return result;
}
export async function resumeCharacterImportWorking(source:string):Promise<Readonly<{working:CharacterImportWorking;format:DreamEchoCharacterImportFormat;profileVersion:'3'|'4'|'5'}>>{
 if(source.length>characterWorkingFileLimit||new TextEncoder().encode(source).byteLength>characterWorkingFileLimit)invalid();
 let envelope:unknown;try{envelope=parseCharacterImportWorkingEnvelopeJson(source).value;}catch{invalid();}
 if(!keys(envelope,['kind','originalSource','originalSha256','workingSha256','format','profileVersion','edits'])||envelope.kind!=='dreamecho.character_import.working.v1'||typeof envelope.originalSource!=='string'||typeof envelope.originalSha256!=='string'||typeof envelope.workingSha256!=='string'||!formats.includes(envelope.format as DreamEchoCharacterImportFormat)||(envelope.profileVersion!=='3'&&envelope.profileVersion!=='4'&&envelope.profileVersion!=='5')||!Array.isArray(envelope.edits)||envelope.edits.length>128)invalid();
 let working=beginCharacterImportWorking(envelope.originalSource);
 if(await hash(working.originalText)!==envelope.originalSha256)invalid();
 for(const edit of envelope.edits){if(!keys(edit,['pointer','beforeRaw','afterRaw'])||typeof edit.pointer!=='string'||typeof edit.beforeRaw!=='string'||typeof edit.afterRaw!=='string')invalid();
  const document=parseDreamEchoCharacterImportJson(working.text),node=document.nodes.find(n=>n.pointer===edit.pointer);if(!node||working.text.slice(node.start,node.end)!==edit.beforeRaw)invalid();
  working=editCharacterImportWorking(working,edit.pointer,edit.afterRaw);
 }
 if(await hash(working.text)!==envelope.workingSha256)invalid();
 return Object.freeze({working,format:envelope.format as DreamEchoCharacterImportFormat,profileVersion:envelope.profileVersion});
}
