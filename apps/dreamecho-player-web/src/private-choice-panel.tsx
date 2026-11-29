import type {ChooseIntent,DecisionPoint}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {playtestPlayerText,type PrivatePlaytestUiLocale}from './private-playtest-i18n.ts';
import './private-choice-panel.css';
type Props={point:DecisionPoint;disabled:boolean;locale:PrivatePlaytestUiLocale;selectedOptionId:string|null;onSelect:(intent:ChooseIntent)=>void};
/** Render only a runtime point from the already-verified presentation join. */
export function PrivateChoicePanel({point,disabled,locale,selectedOptionId,onSelect}:Props){
 return<div className="choice-area private-choice-area"><div className="choice-heading"><span className="eyebrow">{playtestPlayerText(locale,'choiceHeading')}</span><span>{playtestPlayerText(locale,'choiceReview')}</span></div><div className="choices">{point.options.map((option,index)=><button type="button" key={option.optionId} className={selectedOptionId===option.optionId?'selected':''} disabled={disabled||option.intent.type!=='choose'} onClick={()=>{if(!disabled&&option.intent.type==='choose')onSelect(option.intent);}}><span className="choice-number">{String(index+1).padStart(2,'0')}</span><span className="private-choice-label">{option.label}</span><span className="choice-arrow" aria-hidden="true">↗</span></button>)}</div></div>;
}
