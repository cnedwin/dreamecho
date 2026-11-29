import type {ContentDefinition} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validateContentAuthoredChoices} from './content-choices.ts';
import {validatePublicChoiceConsequences} from './public-choice-consequence.ts';
/** Saved catalog semantics only. Current-scene action eligibility is Core-owned.
 * Omitted scene effects mean no declared effects; explicit invalid values stay invalid. */
export function validateWorldAuthoringGraph(d:ContentDefinition):void{
 const invalid=()=>{throw Error('Invalid world story scene graph');},scenes=new Set(d.scenes.map(s=>s.sceneId));if(!d.scenes.length||scenes.size!==d.scenes.length||(d.entrySceneId!==undefined&&!scenes.has(d.entrySceneId)))invalid();
 const decisions=new Set<string>(),options=new Set<string>();for(const s of d.scenes){const choices=validateContentAuthoredChoices(s.authoredChoices??[]);for(const c of choices){if(decisions.has(c.decisionPointId))invalid();decisions.add(c.decisionPointId);for(const o of c.options){if(options.has(o.optionId))invalid();options.add(o.optionId);}}validatePublicChoiceConsequences(s.authoredChoiceConsequences===undefined?[]:s.authoredChoiceConsequences,s.authoredChoices,s.characterIds);const transitions=s.authoredSceneTransitions??[];if(transitions.length>1)invalid();if(!transitions.length)continue;const t=transitions[0]!,choice=choices[0];if(!choice||t.schemaVersion!=='1'||t.decisionPointId!==choice.decisionPointId||t.optionTargets.length!==choice.options.length)invalid();for(const [i,target]of t.optionTargets.entries())if(target.optionId!==choice!.options[i]!.optionId||!scenes.has(target.targetSceneId))invalid();}
}
