import {validateWorldAuthoringGraph} from '../../../packages/dreamecho-ui/src/world-scene-graph.ts';
import { validateCharacterCasting } from '../../../packages/dreamecho-ui/src/content-casting.ts';
import {validatePublicSceneGraph}from '../../../packages/dreamecho-ui/src/public-scene-transition.ts';
import {validateContentAuthoredChoices}from '../../../packages/dreamecho-ui/src/content-choices.ts';
import {validatePublicChoiceConsequences}from '../../../packages/dreamecho-ui/src/public-choice-consequence.ts';
import type { ContentDefinition, PresentationCue } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { dreamEchoStatic2DSemanticIdentity } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { previewDefinition,makePreview } from '../../../packages/dreamecho-ui/src/preview.ts';
import { emptyDraftManifests } from '../../../packages/dreamecho-ui/src/content-drafts.ts';
/** An original reference-free authoring starter, distinct from local cue rehearsal. */
export function newSnapshotDefinition():ContentDefinition{return {...structuredClone(previewDefinition),...emptyDraftManifests(),compatibilityRequirements:{...structuredClone(previewDefinition.compatibilityRequirements),approvedFallbackSemanticIdentity:dreamEchoStatic2DSemanticIdentity}};}
/** Only the explicit public workbench seeds synthetic rehearsal cues. */
export function initialLocalCueDraft(seed:'public_preview'|'empty'):ReadonlyArray<PresentationCue>{return seed==='public_preview'?makePreview().plan.orderedCues:[];}
export function parseRevisionInput(value:string):number|null{if(!/^[1-9][0-9]{0,15}$/.test(value))return null;const revision=Number(value);return Number.isSafeInteger(revision)?revision:null;}
export type DraftIssue=Readonly<{path:string;code:string;message:string}>;
const fields:Record<string,ReadonlyArray<string>>={scene:['sceneId'],background:['asset','fit'],dialogue:['speakerCharacterId','approvedText','observationId','audience'],expression:['characterId','expression','intensity'],gesture:['characterId','gesture','intensity'],voice:['characterId','asset','segmentStartMs','segmentEndMs','subtitleCueId','availability','fallback'],sound:['asset','channel','volumePercent','loop'],transition:['transition','fallback'],camera:['shot','targetCharacterId','motion','fallback'],interaction:['interactionId','allowedIntentTypes','submitToCore'],checkpoint:['checkpointId','committedEventId','worldRevision','presentationSequence']};
export function validateDraft(definition:ContentDefinition):DraftIssue[]{
  const issues:DraftIssue[]=[];const add=(path:string,code:string,message:string)=>issues.push({path,code,message});
  if(!definition.title.trim()||[...definition.title].length>256)add('title','title','Give the story a title of 1–256 characters.');
  if(!definition.synopsis.trim())add('synopsis','synopsis','Add a synopsis before saving the package.');
  if(!definition.characters.length)add('characters','empty_cast','Add at least one character.');
  if(!definition.scenes.length)add('scenes','empty_scenes','Add at least one scene.');
  const characters=new Set<string>();
  for(const [i,character] of definition.characters.entries()){if(characters.has(character.characterId))add(`characters.${i}`,'duplicate_character','Character IDs must be unique.');characters.add(character.characterId);if(!character.displayName.trim())add(`characters.${i}.displayName`,'name','Every character needs a display name.');if(!character.publicDescription.trim())add(`characters.${i}.publicDescription`,'description','Add a public description.');if(Object.hasOwn(character,'casting')){try{validateCharacterCasting(character.casting);}catch{add(`characters.${i}.casting`,'casting','Check author-only casting: valid color, text limits and an integer relationship start from −100 to 100.');}}}
  const scenes=new Set<string>();const decisions=new Set<string>(),options=new Set<string>();
  for(const [i,scene] of definition.scenes.entries()){
    if(scenes.has(scene.sceneId))add(`scenes.${i}`,'duplicate_scene','Scene IDs must be unique.');scenes.add(scene.sceneId);
    if(!scene.title.trim())add(`scenes.${i}.title`,'scene_title','Every scene needs a title.');
    for(const id of scene.characterIds)if(!characters.has(id))add(`scenes.${i}.characterIds`,'missing_character',`Scene references an unknown character: ${id}.`);
    if(scene.background&&!definition.assetManifest.assets.some(asset=>asset.assetId===scene.background?.assetId))add(`scenes.${i}.background`,'missing_asset','Background must belong to the approved asset manifest.');
    for(const decision of scene.decisionPoints){if(decisions.has(decision.decisionPointId))add(`scenes.${i}.decisionPoints`,'duplicate_decision','Decision IDs must be unique.');decisions.add(decision.decisionPointId);for(const option of decision.options)if(option.intent.type!=='choose'||option.intent.decisionPointId!==decision.decisionPointId||option.intent.optionId!==option.optionId)add(`scenes.${i}.decisionPoints`,'decision_binding','Option intent must bind its original decision and option.');}
    if(Object.hasOwn(scene,'authoredChoiceConsequences'))try{validatePublicChoiceConsequences(scene.authoredChoiceConsequences,scene.authoredChoices,scene.characterIds);}catch{add(`scenes.${i}.authoredChoiceConsequences`,'authored_choice','Check the declared public consequence before saving.');}
    if(Object.hasOwn(scene,'authoredChoices'))try{for(const choice of validateContentAuthoredChoices(scene.authoredChoices)){if(decisions.has(choice.decisionPointId))throw Error();decisions.add(choice.decisionPointId);for(const option of choice.options){if(options.has(option.optionId))throw Error();options.add(option.optionId);}}}catch{add(`scenes.${i}.authoredChoices`,'authored_choice','Check authored choice labels and IDs before saving.');}
  }
  try{if(definition.worldAuthoring)validateWorldAuthoringGraph(definition);else validatePublicSceneGraph(definition);}catch{add('scenes','authored_choice','Check the complete public scene transition graph before saving.');}
  if(definition.compatibilityRequirements.decisionSemantics!=='core_validated_idempotent_v1')add('compatibilityRequirements','decision_semantics','Core validated decision semantics are required.');
  return issues;
}
/** This local editor check is separate from Core schema, authorization and playtest validation. */
export function validateCueDraft(cues:ReadonlyArray<PresentationCue|Record<string,unknown>>,definition:ContentDefinition):DraftIssue[]{
  const issues:DraftIssue[]=[];const ids=new Set<string>();const characters=new Set(definition.characters.map(value=>value.characterId));
  let sequence=-1;let offset=-1;
  cues.forEach((cue,index)=>{
    const item=cue as Record<string,unknown>;const add=(code:string,message:string)=>issues.push({path:`cues.${index}`,code,message});
    const type=String(item.type);const allowed=fields[type];if(!allowed){add('cue_kind','Unsupported cue type.');return;}
    if(Object.keys(item).some(key=>!['cueId','sequence','startOffsetMs','durationMs','type',...allowed].includes(key)))add('unsupported_field','Executable or unsupported cue fields are not allowed.');
    if(typeof item.cueId!=='string'||ids.has(item.cueId))add('cue_id','Cue IDs must be present and unique.');else ids.add(item.cueId);
    if(typeof item.sequence!=='number'||!Number.isSafeInteger(item.sequence)||item.sequence<=sequence)add('cue_order','Cue sequences must strictly increase.');else sequence=item.sequence;
    if(typeof item.startOffsetMs!=='number'||!Number.isSafeInteger(item.startOffsetMs)||item.startOffsetMs<0||item.startOffsetMs<offset)add('cue_time','Cue offsets must be nonnegative and ordered.');else offset=item.startOffsetMs;
    if(typeof item.durationMs!=='number'||!Number.isSafeInteger(item.durationMs)||item.durationMs<0)add('cue_duration','Cue duration must be a nonnegative integer.');
    for(const field of ['speakerCharacterId','characterId','targetCharacterId'])if(typeof item[field]==='string'&&!characters.has(item[field]))add('missing_character','Cue references a character outside this package.');
    if(type==='scene'&&!definition.scenes.some(scene=>scene.sceneId===item.sceneId))add('missing_scene','Cue references a scene outside this package.');
    if('asset'in item&&!definition.assetManifest.assets.some(asset=>JSON.stringify(asset)===JSON.stringify(item.asset)))add('missing_asset','Cue asset must exactly match the approved manifest; arbitrary URLs are forbidden.');
    if(type==='dialogue'&&(typeof item.approvedText!=='string'||!item.approvedText.trim()))add('dialogue_text','Add dialogue text.');
    if(type==='expression'&&!['neutral','smile','sad','surprised','concerned','angry'].includes(String(item.expression)))add('expression','Choose a supported expression.');
    if('intensity'in item&&(typeof item.intensity!=='number'||!Number.isSafeInteger(item.intensity)||item.intensity<0||item.intensity>100))add('intensity','Expression intensity must be an integer from 0 to 100.');
  });
  return issues;
}
