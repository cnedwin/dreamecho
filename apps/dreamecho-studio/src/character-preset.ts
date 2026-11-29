import type {CharacterAssetDefinition,CharacterAssetDefinitionV2,CharacterAssetDefinitionV3,CharacterAssetDefinitionV4,CharacterAssetDefinitionV5} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {characterCardFormat,upgradeCharacterCard} from './character-card-editor.ts';

/** Product preset identity is editor metadata; it is never added to a wire definition. */
export const dreamEchoCharacterBasePreset=Object.freeze({presetId:'dreamecho.character.base',presetVersion:1,wireSchemaVersion:3} as const);

/** Explicit local adoption only. Reads and original-operation recovery never call this transform. */
export function applyDreamEchoCharacterBasePresetV1(definition:CharacterAssetDefinition):CharacterAssetDefinitionV3{
 const format=characterCardFormat(definition);
 if(format==='v3')return structuredClone(definition) as CharacterAssetDefinitionV3;
 if(format==='v4'||format==='v5')throw Error('A newer character cannot be implicitly downgraded to V3.');
 const full=format==='legacy-v1'?upgradeCharacterCard(definition as Parameters<typeof upgradeCharacterCard>[0]):definition;
 const copy=structuredClone(full) as CharacterAssetDefinitionV2;
 return {
  ...copy,schemaVersion:'3',
  profile:{...copy.profile,apparentAge:null,isHuman:null,occupationEnglish:null},
  portrayal:{...copy.portrayal,intimacyLevel:null,relationshipMode:null,narrativeMode:null},
  media:{...copy.media,voice:{...copy.media.voice,auditionLanguageKey:null}},
  creation:{...copy.creation,image:{...copy.creation.image,stylePromptVariants:[]}},
 };
}

export function createDreamEchoCharacterBasePresetV1():CharacterAssetDefinitionV3{
 return applyDreamEchoCharacterBasePresetV1({displayName:'',publicDescription:'',tags:[],extensions:[]});
}

/** Explicit capacity upgrade; no author value, identifier or provenance is inferred. */
export function applyJTGOCharacterProfileV4(definition:CharacterAssetDefinition):CharacterAssetDefinitionV4{
 if(characterCardFormat(definition)==='v4')return structuredClone(definition) as CharacterAssetDefinitionV4;
 const card=applyDreamEchoCharacterBasePresetV1(definition);
 return {...card,schemaVersion:'4'};
}
/** Explicit local upgrade; older stored revisions remain untouched. */
export function applyCharacterKnowledgeV5(definition:CharacterAssetDefinition):CharacterAssetDefinitionV5{
 if(characterCardFormat(definition)==='v5')return structuredClone(definition) as CharacterAssetDefinitionV5;
 return {...applyJTGOCharacterProfileV4(definition),schemaVersion:'5'};
}
