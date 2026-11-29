/** The existing private draft lane supports a strict subset of ContentDefinition.
 * These descriptors classify source fields; Core retains schema/permission authority. */
export type WorldImportSourceField =
  | Readonly<{kind:'object';fields:Readonly<Record<string,WorldImportSourceField>>;optional?:readonly string[]}>
  | Readonly<{kind:'array';item:WorldImportSourceField;maximum:number;minimum?:number;emptyOnly?:boolean}>
  | Readonly<{kind:'string';minimum:number;maximum:number;pattern?:RegExp;values?:readonly string[];nullable?:boolean;privateLiteral?:string}>
  | Readonly<{kind:'integer';minimum:number;maximum:number;privateZero?:boolean}>
  | Readonly<{kind:'unsupported'}>;

const object=(fields:Readonly<Record<string,WorldImportSourceField>>,optional:readonly string[]=[]):WorldImportSourceField=>({kind:'object',fields,optional});
const text=(minimum:number,maximum:number,pattern?:RegExp):WorldImportSourceField=>({kind:'string',minimum,maximum,...(pattern?{pattern}:{})});
const literal=(value:string):WorldImportSourceField=>({kind:'string',minimum:value.length,maximum:value.length,values:[value]});
const array=(item:WorldImportSourceField,maximum:number,emptyOnly=false,minimum=0):WorldImportSourceField=>({kind:'array',item,maximum,emptyOnly,minimum});
const unsupported:WorldImportSourceField={kind:'unsupported'};
const hash=/^sha256:[a-f0-9]{64}$(?![\s\S])/;
const id=(kind:string)=>text(1,128,new RegExp('^de_'+kind+'_[0-9a-hjkmnp-tv-z]{26}$(?![\\s\\S])'));
const multiline=(maximum:number)=>text(0,maximum,/^[^\u0000-\u0008\u000b-\u001f\u007f]*$(?![\s\S])/u);
const governance=object(Object.fromEntries(['scopeRevision','sourceEpoch','deletionEpoch','suppressionEpoch','purposeControlRevision','permissionRevision'].map(key=>[key,{kind:'integer',minimum:0,maximum:Number.MAX_SAFE_INTEGER,privateZero:true} as const])));
const manifest=(kind:'source'|'asset',emptyHash:string)=>object({
  [kind==='source'?'manifestHash':'manifestVersion']:{kind:'string',minimum:71,maximum:71,pattern:hash,privateLiteral:emptyHash},
  [kind==='source'?'sources':'assets']:array(unsupported,256,true),
  governanceRevision:governance,
});
const casting=object({schemaVersion:literal('1'),displayColor:{kind:'string',minimum:7,maximum:7,pattern:/^#[0-9A-Fa-f]{6}$(?![\s\S])/,nullable:true},identity:multiline(2000),motivation:multiline(4000),relationships:multiline(4000),secret:multiline(4000),knownFactsDeclaration:multiline(4000),initialRelationship:object({favorability:{kind:'integer',minimum:-100,maximum:100},summary:multiline(2000)})});
const publicConsequence=object({schemaVersion:literal('1'),decisionPointId:id('decisionpoint'),characterId:id('character'),metric:literal('trust'),initialValue:{kind:'integer',minimum:50,maximum:50},minimum:{kind:'integer',minimum:0,maximum:0},maximum:{kind:'integer',minimum:100,maximum:100},optionEffects:array(object({optionId:id('option'),delta:{kind:'integer',minimum:-10,maximum:10}}),4,false,2)});
const authoredChoice=object({schemaVersion:literal('1'),decisionPointId:id('decisionpoint'),options:array(object({optionId:id('option'),label:text(1,512)}),4,false,2)});

export const worldImportSourceFields:WorldImportSourceField=object({
  schemaVersion:literal('1'),title:text(1,256),synopsis:text(1,8192),entrySceneId:id('scene'),
  characters:array(object({characterId:id('character'),displayName:text(1,128),publicDescription:text(1,4096),initialKnowledgeSources:array(unsupported,128,true),avatarAsset:unsupported,casting},['avatarAsset','casting']),64),
  scenes:array(object({sceneId:id('scene'),title:text(1,256),characterIds:array(id('character'),32),background:unsupported,decisionPoints:array(unsupported,32,true),authoredChoices:array(authoredChoice,1),authoredChoiceConsequences:array(publicConsequence,1),authoredSceneTransitions:array(object({schemaVersion:literal('1'),decisionPointId:id('decisionpoint'),optionTargets:array(object({optionId:id('option'),targetSceneId:id('scene')}),4,false,2)}),1)},['background','authoredChoices','authoredChoiceConsequences','authoredSceneTransitions']),128),
  characterReferences:array(object({characterId:id('character'),characterAssetId:id('characterasset'),revision:{kind:'integer',minimum:1,maximum:Number.MAX_SAFE_INTEGER},contentHash:text(71,71,hash)}),64),
  assetManifest:manifest('asset','sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f'),
  sourceManifest:manifest('source','sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72'),
  compatibilityRequirements:object({minReaderProtocol:literal('1'),presentationSchemaVersion:literal('1'),requiredCueKinds:array({kind:'string',minimum:1,maximum:32,values:['scene','background','dialogue','expression','gesture','voice','sound','transition','camera','interaction','checkpoint']},11),decisionSemantics:literal('core_validated_idempotent_v1'),approvedFallbackSemanticIdentity:text(71,71,hash)}),
},['characterReferences','entrySceneId']);
