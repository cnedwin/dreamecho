import type {CharacterAssetDefinition,CharacterAssetDefinitionV1,CharacterAssetDefinitionV2,CharacterAssetDefinitionV3,CharacterAssetDefinitionV4,CharacterAssetDefinitionV5} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';

/** Explicit editor choices, applied only after an author starts a V2 draft. Never decoder defaults. */
const upgradePreset = {
  "schemaVersion": "2",
  "profile": {
    "gender": "",
    "age": null,
    "occupation": "",
    "city": "",
    "headline": "",
    "genreTags": [],
    "personalityTags": []
  },
  "portrayal": {
    "backgroundStory": "",
    "openingBackground": "",
    "speakingStyle": "",
    "boundaries": "",
    "relationshipSetting": "",
    "characterNotes": "",
    "openings": [],
    "defaultOpeningKey": null,
    "dialogueExamples": [],
    "expressionPreferences": {
      "enabled": false,
      "tone": {
        "kind": "unspecified"
      },
      "verbosity": {
        "kind": "unspecified"
      },
      "helpStyle": {
        "kind": "unspecified"
      },
      "expressionNotes": "",
      "languagePolicy": {
        "kind": "inherit_story"
      }
    }
  },
  "knowledge": {
    "entries": []
  },
  "media": {
    "materials": [],
    "portraitMaterialKey": null,
    "motionMaterialKey": null,
    "voice": {
      "binding": null,
      "characteristics": "",
      "ttsStyle": "",
      "speed": null,
      "dynamicSpeed": null,
      "performance": null,
      "samples": [],
      "defaultSampleKey": null
    }
  },
  "creation": {
    "image": {
      "model": null,
      "styleLabel": "",
      "prompt": "",
      "inputMaterialKey": null,
      "referenceMaterialKeys": [],
      "desiredCount": 1,
      "candidateMaterialKeys": []
    },
    "motion": {
      "model": null,
      "prompt": "",
      "firstFrameMaterialKey": null,
      "referenceMaterialKeys": [],
      "durationSeconds": null,
      "candidateMaterialKeys": []
    },
    "voiceClone": {
      "sourceMaterialKeys": [],
      "model": null,
      "candidates": []
    },
    "auditions": []
  },
  "distribution": {
    "usageScope": "interactive_story",
    "plannedVisibility": "private"
  }
} as const;

export function characterCardFormat(definition:CharacterAssetDefinition):'legacy-v1'|'v2'|'v3'|'v4'|'v5'{
 if(!Object.hasOwn(definition,'schemaVersion'))return 'legacy-v1';
 if((definition as CharacterAssetDefinitionV2).schemaVersion==='2')return 'v2';
 if((definition as CharacterAssetDefinitionV3).schemaVersion==='3')return 'v3';
 if((definition as CharacterAssetDefinitionV4).schemaVersion==='4')return 'v4';
 if((definition as CharacterAssetDefinitionV5).schemaVersion==='5')return 'v5';
 throw new Error('Unsupported character card format.');
}
export function isFullCharacterCard(definition:CharacterAssetDefinition):definition is CharacterAssetDefinitionV2|CharacterAssetDefinitionV3|CharacterAssetDefinitionV4|CharacterAssetDefinitionV5{return characterCardFormat(definition)!=='legacy-v1';}
export function patchCharacterBase(definition:CharacterAssetDefinition,patch:Partial<Pick<CharacterAssetDefinitionV1,'displayName'|'publicDescription'|'tags'|'extensions'>>):CharacterAssetDefinition{return {...definition,...patch};}
/** Legacy V1-to-V2 compatibility transform. New product drafts use the explicit base preset factory. */
export function upgradeCharacterCard(definition:CharacterAssetDefinitionV1):CharacterAssetDefinitionV2{
 if(Object.hasOwn(definition,'schemaVersion'))throw new Error('The legacy upgrade only accepts the unmarked legacy format.');
 return structuredClone({...definition,...upgradePreset}) as CharacterAssetDefinitionV2;
}


export type CardPath=ReadonlyArray<string|number>;
export type CardField=
 | Readonly<{kind:'text';label:string;maximum:number;minimum:number;multiline:boolean;nullable?:boolean}>
 | Readonly<{kind:'number';label:string;minimum:number;maximum:number;integer:boolean;nullable?:boolean}>
 | Readonly<{kind:'boolean';label:string;nullable?:boolean}>
 | Readonly<{kind:'literal';label:string;value:string}>
 | Readonly<{kind:'select';label:string;options:readonly string[]}>
 | Readonly<{kind:'reference';label:string;source:'materials'|'openings'|'samples';materialKind?:'image'|'video'|'audio';nullable:boolean}>
 | Readonly<{kind:'object';label:string;fields:Readonly<Record<string,CardField>>;nullable?:boolean}>
 | Readonly<{kind:'union';label:string;variants:Readonly<Record<string,Readonly<Record<string,CardField>>>>;nullable?:boolean}>
 | Readonly<{kind:'array';label:string;item:CardField;maximum:number;uniqueBy?:string}>;
const line=(label:string,maximum:number,minimum=0):Extract<CardField,{kind:'text'}>=>({kind:'text',label,maximum,minimum,multiline:false});
const paragraph=(label:string,maximum:number,minimum=0):Extract<CardField,{kind:'text'}>=>({kind:'text',label,maximum,minimum,multiline:true});
const number=(label:string,minimum:number,maximum:number,integer=false,nullable=false):CardField=>({kind:'number',label,minimum,maximum,integer,nullable});
const flag=(label:string):CardField=>({kind:'boolean',label});
const select=(label:string,options:readonly string[]):CardField=>({kind:'select',label,options});
const object=(label:string,fields:Readonly<Record<string,CardField>>,nullable=false):CardField=>({kind:'object',label,fields,nullable});
const array=(label:string,item:CardField,maximum:number):Extract<CardField,{kind:'array'}>=>({kind:'array',label,item,maximum});
const key=line('Local key',64,1),tag=line('Tag',40,1);
const reference=(label:string,source:'materials'|'openings'|'samples',nullable:boolean,materialKind?:'image'|'video'|'audio'):CardField=>({kind:'reference',label,source,nullable,...(materialKind?{materialKind}:{})});
const material=(label:string,kind:'image'|'video'|'audio',nullable=false)=>reference(label,'materials',nullable,kind);
const preference=(label:string,choices:readonly string[]):CardField=>({kind:'union',label,variants:{...Object.fromEntries(choices.map(kind=>[kind,{}])),custom:{text:paragraph('Custom instructions',2000,1)}}});
const model=object('Model declaration',{provider:line('Provider declaration',64),catalogueKey:line('Catalogue key',128),model:line('Model declaration',128)},true);
const binding:CardField={kind:'union',label:'Voice binding declaration',nullable:true,variants:{provider_declaration:{provider:line('Provider',64,1),catalogueKey:line('Catalogue key',128),voiceKey:line('Voice key declaration',256),label:line('Voice label',200),language:line('Language declaration',128)},clone_material:{materialKey:material('Clone source audio','audio'),label:line('Clone label',200)}}};
const scenario=select('Scenario',['opening','care','tease','custom']);
const optionalOpening=reference('Opening reference','openings',true);
const materialLocator:CardField={kind:'union',label:'Material locator declaration',variants:{https_url:{url:line('HTTPS URL (stored only)',2048,9)},creator_upload_label:{label:line('Upload label (no upload receipt)',200,1)}}};
const languagePolicy:CardField={kind:'union',label:'Language preference',variants:{inherit_story:{},prefer_player_language:{},fixed:{languageTag:line('Language tag',63,2)}}};
const speed=number('Speed declaration',0.5,2,false,true);
const expressionPreferences=object('Expression preferences',{
 enabled:flag('Enable declared preferences'),tone:preference('Tone',['unspecified','warm','professional','playful','gentle','direct']),
 verbosity:preference('Verbosity',['unspecified','brief','balanced','detailed']),helpStyle:preference('Help style',['unspecified','direct','step_by_step','coaching']),
 expressionNotes:paragraph('Expression notes',4000),languagePolicy,
});
const emotionOffsets=object('Emotion offsets',Object.fromEntries(['angry','excited','teasing','daily','shy','gentle','storytelling','whisper'].map(name=>[name,number(name+' offset',-1.1,1.1)])));
const dynamicSpeed=object('Dynamic speed declaration',{enabled:flag('Enable dynamic speed declaration'),minimum:number('Minimum',0.9,1.25),maximum:number('Maximum',0.9,1.25),emotionOffsets},true);
const performance=object('Voice performance declaration',{tone:line('Tone',80),pace:line('Pace',80),expressiveness:line('Expressiveness',80),pauseStyle:line('Pause style',80),direction:object('Direction',{environment:paragraph('Environment',1000),delivery:paragraph('Delivery',1000),subtext:paragraph('Subtext',2000)})},true);
export const characterBaseFields:Readonly<Record<string,CardField>>={
 displayName:line('Display name',100,1),publicDescription:paragraph('Public description',4000,1),tags:array('Catalog tags',tag,16),
 extensions:array('Typed attributes',object('Attribute',{namespace:line('Namespace',131,1),key:line('Attribute key',64,1),schemaVersion:{kind:'literal',label:'Attribute format',value:'1'},value:{kind:'union',label:'Value type',variants:{text:{text:paragraph('Text value',1000)},integer:{integer:number('Integer value',-9007199254740991,9007199254740991,true)},boolean:{boolean:flag('Boolean value')}}}}),16),
};
/** Explicit UI layout, not a wire validator. Shared canonical decoding remains authoritative. */
export const characterCardFields:Readonly<Record<string,CardField>>={
 profile:object('Author profile',{gender:line('Gender declaration',80),age:number('Fictional age',0,10000,true,true),occupation:line('Occupation',100),city:line('City',200),headline:line('Headline',300),genreTags:array('Genre tags',tag,16),personalityTags:array('Personality tags',tag,16)}),
 portrayal:object('Private portrayal',{
  backgroundStory:paragraph('Background story',20000),openingBackground:paragraph('Opening background',2000),speakingStyle:paragraph('Speaking style',4000),boundaries:paragraph('Boundaries',4000),relationshipSetting:paragraph('Relationship setting',5000),characterNotes:paragraph('Character notes',4000),
  openings:array('Welcome messages',object('Welcome message',{key,label:line('Welcome label',100),message:paragraph('Welcome message',2000,1)}),16),defaultOpeningKey:reference('Default welcome message','openings',true),
  dialogueExamples:array('Example dialogues',object('Example dialogue',{key,userText:paragraph('Example user text',2000,1),characterText:paragraph('Example character text',4000,1)}),32),expressionPreferences,
 }),
 knowledge:object('Authored knowledge declarations',{entries:array('Literal keyword entries',object('Knowledge entry',{key,keyword:line('Literal keyword',256,1),content:paragraph('Authored conditional content',4000,1)}),64)}),
 media:object('Media declarations',{
  materials:array('Materials',object('Material',{key,kind:select('Material kind',['image','video','audio']),label:line('Material label',200),locator:materialLocator}),64),
  portraitMaterialKey:material('Portrait material','image',true),motionMaterialKey:material('Motion material','video',true),
  voice:object('Voice declarations',{binding,characteristics:paragraph('Voice characteristics',4000),ttsStyle:paragraph('TTS style declaration',20000),speed,dynamicSpeed,performance,
   samples:array('Voice sample declarations',object('Voice sample',{key,scenario,openingKey:optionalOpening,label:line('Sample label',100),materialKey:material('Audio material','audio')}),16),defaultSampleKey:reference('Default voice sample','samples',true),
  }),
 }),
 creation:object('Creation specifications',{
  image:object('Image specification',{model,styleLabel:line('Style label',128),prompt:paragraph('Image prompt (not executed)',20000),inputMaterialKey:material('Input image','image',true),referenceMaterialKeys:array('Image references',material('Reference image','image'),8),desiredCount:number('Desired image count',1,8,true),candidateMaterialKeys:array('Image candidates',material('Candidate image','image'),32)}),
  motion:object('Motion specification',{model,prompt:paragraph('Motion prompt (not executed)',20000),firstFrameMaterialKey:material('First frame','image',true),referenceMaterialKeys:array('Motion references',material('Reference image','image'),3),durationSeconds:number('Desired duration in seconds',1,30,true,true),candidateMaterialKeys:array('Video candidates',material('Candidate video','video'),16)}),
  voiceClone:object('Voice clone specification',{sourceMaterialKeys:array('Clone source audio',material('Source audio','audio'),8),model,candidates:array('Clone candidates',object('Clone candidate',{key,label:line('Candidate label',200),binding:{...binding,nullable:false},sampleMaterialKey:material('Candidate sample audio','audio',true)}),16)}),
  auditions:array('Audition specifications',object('Audition specification',{key,scenario,openingKey:optionalOpening,binding,text:paragraph('Audition text',20000),language:line('Language declaration',128),style:paragraph('Audition style',20000),speed,candidateMaterialKey:material('Candidate audition audio','audio',true)}),16),
 }),
 distribution:object('Distribution intent',{usageScope:select('Intended use',['conversation','interactive_story','both']),plannedVisibility:select('Planned visibility',['private','unlisted','public'])}),
};

function fieldsOf(field:CardField):Readonly<Record<string,CardField>>{if(field.kind!=='object')throw Error('Expected an object field.');return field.fields;}
const v2Profile=fieldsOf(characterCardFields.profile!),v2Portrayal=fieldsOf(characterCardFields.portrayal!),v2Media=fieldsOf(characterCardFields.media!),v2Voice=fieldsOf(v2Media.voice!),v2Creation=fieldsOf(characterCardFields.creation!),v2Image=fieldsOf(v2Creation.image!);
/** New wire fields are selected only for an actual V3 draft; old V2 controls stay exact. */
export const characterCardV3Fields:Readonly<Record<string,CardField>>={
 ...characterCardFields,
 profile:object('Author profile',{...v2Profile,apparentAge:number('Apparent age declaration',-2147483648,2147483647,true,true),isHuman:{kind:'boolean',label:'Human declaration',nullable:true},occupationEnglish:{...paragraph('Occupation in English',20000),nullable:true}}),
 portrayal:object('Private portrayal',{...v2Portrayal,intimacyLevel:{...paragraph('Intimacy level declaration',20000),nullable:true},relationshipMode:{...paragraph('Relationship mode declaration',20000),nullable:true},narrativeMode:{...paragraph('Narrative mode declaration',20000),nullable:true}}),
 media:object('Media declarations',{...v2Media,voice:object('Voice declarations',{...v2Voice,auditionLanguageKey:{...line('Audition language dictionary key',256),nullable:true}})}),
 creation:object('Creation specifications',{...v2Creation,image:object('Image specification',{...v2Image,stylePromptVariants:{...array('Style prompt variants',object('Style prompt variant',{styleKey:line('Literal style key',256),prompt:v2Image.prompt!}),64),uniqueBy:'styleKey'}})}),
};
export const characterCardV4Fields:Readonly<Record<string,CardField>>={
 ...characterCardV3Fields,
 profile:object('Author profile',{...fieldsOf(characterCardV3Fields.profile!),age:number('Fictional age',-2147483648,2147483647,true,true),genreTags:array('Genre tags',line('Tag',100,1),20),personalityTags:array('Personality tags',line('Tag',100,1),20)}),
};
export const characterCardV5Fields:Readonly<Record<string,CardField>>={...characterCardV4Fields,knowledge:object('Authored knowledge declarations',{entries:array('Literal keyword entries',object('Knowledge entry',{key,keyword:line('Literal keyword',256,1),content:paragraph('Authored conditional content',4000,1)}),200)})};
export function characterCardFieldsFor(definition:CharacterAssetDefinition):Readonly<Record<string,CardField>>{const format=characterCardFormat(definition);return format==='v5'?characterCardV5Fields:format==='v4'?characterCardV4Fields:format==='v3'?characterCardV3Fields:characterCardFields;}

/** A local choice only when the author explicitly enables a null declaration; never used on reads or edits. */
export function enableCardFieldValue(field:CardField):unknown{
 if(field.kind==='number'&&field.minimum<=0&&field.maximum>=0)return 0;
 return newCardFieldValue({...field,nullable:false} as CardField);
}

export function newCardFieldValue(field:CardField):unknown{
 if('nullable'in field&&field.nullable)return null;
 switch(field.kind){
  case 'text':return '';
  case 'number':return field.minimum;
  case 'boolean':return false;
  case 'literal':return field.value;
  case 'select':return field.options[0];
  case 'reference':return field.nullable?null:'';
  case 'array':return [];
  case 'object':return Object.fromEntries(Object.entries(field.fields).map(([name,item])=>[name,newCardFieldValue(item)]));
  case 'union':{const kind=Object.keys(field.variants)[0]!;return {kind,...Object.fromEntries(Object.entries(field.variants[kind]!).map(([name,item])=>[name,newCardFieldValue(item)]))};}
 }
}
export function editCharacterCardField(definition:CharacterAssetDefinition,path:CardPath,value:unknown):CharacterAssetDefinition{
 if(path.length===0||path.length>32||path.some(key=>typeof key==='string'&&['__proto__','constructor','prototype'].includes(key)))throw Error('Unknown character card field.');
 const root=path[0];if(typeof root!=='string')throw Error('Unknown character card field.');
 let field:CardField|undefined=characterBaseFields[root]??(isFullCharacterCard(definition)?characterCardFieldsFor(definition)[root]:undefined);
 if(!field||!Object.hasOwn(definition,root))throw Error('Enable the full character card before editing this field.');
 let current:unknown=(definition as unknown as Record<string,unknown>)[root];
 for(const part of path.slice(1)){
  if(field.kind==='object'&&typeof part==='string')field=field.fields[part];
  else if(field.kind==='union'&&typeof part==='string'&&current&&typeof current==='object')field=field.variants[String((current as Record<string,unknown>).kind)]?.[part];
  else if(field.kind==='array'&&typeof part==='number'&&Array.isArray(current)&&Number.isSafeInteger(part)&&part>=0&&part<current.length)field=field.item;
  else throw Error('Unknown character card field.');
  if(!field||!current||typeof current!=='object'||!Object.hasOwn(current,part))throw Error('Unknown character card field.');
  current=(current as Record<string|number,unknown>)[part];
 }
 if(field.kind==='literal')throw Error('The character format is not editable.');
 const copy=structuredClone(definition) as unknown as Record<string|number,unknown>;let parent=copy;
 for(const part of path.slice(0,-1))parent=parent[part] as Record<string|number,unknown>;
 parent[path[path.length-1]!]=structuredClone(value);return copy as unknown as CharacterAssetDefinition;
}
function compareDecimal(a:string,b:string):number{
 const exact=(value:string):readonly[bigint,bigint]=>{
  const parts=/^(-?)([0-9]+)(?:\.([0-9]+))?(?:e([+-]?[0-9]+))?$/i.exec(value);
  if(!parts)throw Error('Invalid decimal comparison.');
  const fraction=parts[3]??'',power=Number(parts[4]??0)-fraction.length;
  if(!Number.isSafeInteger(power)||Math.abs(power)>500)throw Error('Decimal comparison budget exceeded.');
  const numerator=BigInt(parts[1]!+parts[2]!+fraction);
  return power>=0?[numerator*(10n**BigInt(power)),1n]:[numerator,10n**BigInt(-power)];
 };
 const [an,ad]=exact(a),[bn,bd]=exact(b);const delta=an*bd-bn*ad;return delta<0n?-1:delta>0n?1:0;
}
/** A field draft is decimal text. Never trim, clamp, round or coerce an incomplete draft. */
export function parseCardNumber(raw:string,field:Extract<CardField,{kind:'number'}>):number|null{
 if(raw.length>128||! /^-?(0|[1-9][0-9]*)(\.[0-9]+)?$/.test(raw))return null;
 if(field.integer&&raw.includes('.')&&!/^0+$/.test(raw.split('.')[1]!))return null;
 const value=Number(raw);if(!Number.isFinite(value)||(field.integer&&!Number.isSafeInteger(value)))return null;
 if(compareDecimal(raw,String(value))!==0)return null;
 if(compareDecimal(raw,String(field.minimum))<0||compareDecimal(raw,String(field.maximum))>0)return null;
 return value;
}


export interface CharacterCardEditorPort{
 readonly selectionVersion:number;
 readonly bodyAuthorizationGeneration:number;
 readonly state:Readonly<{definition:CharacterAssetDefinition|null}>;
 edit(definition:CharacterAssetDefinition):void;
 setFieldDraftInvalid(id:string,invalid:boolean):void;
}
/** Retains only selection metadata. Late DOM/IME callbacks never retain or restore an old private definition. */
export function characterCardFormBinding(editor:CharacterCardEditorPort){
 const selection=editor.selectionVersion,bodyGeneration=editor.bodyAuthorizationGeneration;
 const active=()=>editor.selectionVersion===selection&&editor.bodyAuthorizationGeneration===bodyGeneration?editor.state.definition:null;
 return {
  onChange(path:CardPath,value:unknown):void{const definition=active();if(definition)editor.edit(editCharacterCardField(definition,path,value));},
  onRawEdit():void{const definition=active();if(definition)editor.edit(definition);},
  onInvalid(id:string,invalid:boolean):void{if(!invalid||active())editor.setFieldDraftInvalid(id,invalid);},
 };
}
