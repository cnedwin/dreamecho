import type {ContentDefinition} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {validateDraftDefinition} from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import {validateDraft} from './authoring.ts';
import {parseDreamEchoCharacterImportJson,DreamEchoImportJsonError} from './character-import-json.ts';
import {exactImportNumber} from './character-import-numbers.ts';
import {worldImportSourceFields,type WorldImportSourceField} from './world-import-source-maps.ts';

export type DreamEchoWorldImportFormat='dreamecho';
export type DreamEchoWorldImportFinding=Readonly<{pointer:string;raw:string;disposition:'mapped'|'unsupported'|'error';targets:readonly string[];code:string|null}>;
export type DreamEchoWorldImportPreview=Readonly<{format:DreamEchoWorldImportFormat;sourceText:string;sourceByteLength:number;sourceSha256:string;candidate:ContentDefinition|null;findings:readonly DreamEchoWorldImportFinding[];canAdopt:boolean}>;
const escape=(part:string)=>part.replaceAll('~','~0').replaceAll('/','~1');
const under=(pointer:string,parent:string)=>pointer===parent||pointer.startsWith(parent+'/');
const object=(value:unknown):value is Record<string,unknown>=>value!==null&&typeof value==='object'&&!Array.isArray(value);
const maximumFindings=512;
const maximumFindingBytes=524288;

/** Local declarations only: no source/asset/library permission or executable world is granted. */
export async function previewDreamEchoWorldImport(source:string|Uint8Array,format:DreamEchoWorldImportFormat='dreamecho'):Promise<DreamEchoWorldImportPreview>{
  const document=parseDreamEchoCharacterImportJson(source);
  const nodes=new Map(document.nodes.map(node=>[node.pointer,node]));
  const parents=new Set(document.nodes.filter(node=>node.pointer!=='').map(node=>node.pointer.slice(0,node.pointer.lastIndexOf('/'))));
  const leaves=document.nodes.filter(node=>!parents.has(node.pointer));
  if(leaves.length>maximumFindings)throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED','');
  const findings=new Map<string,DreamEchoWorldImportFinding>(leaves.map(node=>[node.pointer,{pointer:node.pointer,raw:document.text.slice(node.start,node.end),disposition:'mapped',targets:[node.pointer],code:'FIELD_MAPPED'}]));
  const encoder=new TextEncoder();
  let findingBytes=0;
  for(const finding of findings.values())findingBytes+=encoder.encode(finding.raw).byteLength;
  if(findingBytes>maximumFindingBytes)throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED','');
  const mark=(pointer:string,disposition:DreamEchoWorldImportFinding['disposition'],code:string)=>{
    for(const [key,finding]of findings)if(under(key,pointer))findings.set(key,{...finding,disposition,targets:disposition==='unsupported'?[]:[key],code});
  };
  const diagnostic=(pointer:string,code:string,targets:readonly string[]=[pointer])=>{
    const previous=findings.get(pointer),node=nodes.get(pointer)!;
    if(!previous&&findings.size>=maximumFindings)throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED',pointer);
    const raw=previous?.raw??document.text.slice(node.start,node.end);
    const additionalBytes=previous?0:encoder.encode(raw).byteLength;
    if(findingBytes+additionalBytes>maximumFindingBytes)throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED',pointer);
    findingBytes+=additionalBytes;
    findings.set(pointer,{pointer,raw,disposition:'error',targets:[...new Set([...(previous?.targets??[]),...targets])],code});
  };
  function check(value:unknown,field:WorldImportSourceField,pointer:string):void{
    if(field.kind==='unsupported'){mark(pointer,'error','PRIVATE_SLICE_UNSUPPORTED');return;}
    if(value===null){if(field.kind==='string'&&field.nullable)return;mark(pointer,'error','TYPE_NULL_UNSUPPORTED');return;}
    if(field.kind==='object'){
      if(!object(value)){mark(pointer,'error','TYPE_MISMATCH');return;}
      const missing=Object.keys(field.fields).filter(key=>!field.optional?.includes(key)&&!Object.hasOwn(value,key));
      if(missing.length)diagnostic(pointer,'TARGET_VALIDATION_FAILED',missing.map(key=>pointer+'/'+escape(key)));
      for(const [key,item]of Object.entries(value)){
        const path=pointer+'/'+escape(key);
        if(!Object.hasOwn(field.fields,key))mark(path,'unsupported','UNKNOWN_SOURCE_FIELD');
        else check(item,field.fields[key]!,path);
      }
      return;
    }
    if(field.kind==='array'){
      if(!Array.isArray(value)){mark(pointer,'error','TYPE_MISMATCH');return;}
      if(field.emptyOnly&&value.length){mark(pointer,'error','PRIVATE_SLICE_UNSUPPORTED');return;}
      if(value.length<(field.minimum??0)||value.length>field.maximum){mark(pointer,'error','TARGET_CONSTRAINT');return;}
      for(let index=0;index<value.length;index++)check(value[index],field.item,pointer+'/'+index);
      return;
    }
    if(field.kind==='integer'){
      const code=exactImportNumber(nodes.get(pointer)!,value,true);
      if(code){mark(pointer,'error',code);return;}
      if(typeof value!=='number'||value<field.minimum||value>field.maximum){mark(pointer,'error','TARGET_CONSTRAINT');return;}
      if(field.privateZero&&value!==0)mark(pointer,'error','PRIVATE_SLICE_UNSUPPORTED');
      return;
    }
    if(typeof value!=='string'){mark(pointer,'error','TYPE_MISMATCH');return;}
    const length=[...value].length;
    if(length<field.minimum||length>field.maximum||(field.pattern&&!field.pattern.test(value))||(field.values&&!field.values.includes(value))){mark(pointer,'error','TARGET_CONSTRAINT');return;}
    if(field.privateLiteral!==undefined&&value!==field.privateLiteral)mark(pointer,'error','PRIVATE_SLICE_UNSUPPORTED');
  }
  let candidate:ContentDefinition|null=null;
  if(format!=='dreamecho')diagnostic('','FORMAT_AMBIGUOUS');
  else{
    check(document.value,worldImportSourceFields,'');
    if([...findings.values()].every(f=>f.disposition==='mapped')){
      try{
        const definition=validateDraftDefinition(document.value);
        const issues=validateDraft(definition);
        if(issues.length)for(const issue of issues){const path='/'+issue.path.split('.').map(escape).join('/');if(nodes.has(path))mark(path,'error','TARGET_VALIDATION_FAILED');else diagnostic('','TARGET_VALIDATION_FAILED',[path]);}
        else candidate=structuredClone(definition);
      }catch(error){
        if(error instanceof DreamEchoImportJsonError)throw error;
        diagnostic('','TARGET_VALIDATION_FAILED');
      }
    }
  }
  const digest=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(document.text));
  const sourceSha256='sha256:'+Array.from(new Uint8Array(digest),byte=>byte.toString(16).padStart(2,'0')).join('');
  const ordered=[...findings.values()].sort((left,right)=>(nodes.get(left.pointer)?.start??0)-(nodes.get(right.pointer)?.start??0));
  return{format,sourceText:document.text,sourceByteLength:document.byteLength,sourceSha256,candidate,findings:ordered,canAdopt:candidate!==null};
}
