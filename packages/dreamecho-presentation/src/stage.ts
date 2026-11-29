import type { ExpressionCue, GestureCue, OutputAudience } from '../../dreamecho-sdk-typescript/generated/types.ts';

export type StaticExpression = ExpressionCue['expression'];
export type StaticGesture = GestureCue['gesture'];
export type StaticIntensity = 'neutral' | 'subtle' | 'normal' | 'strong';
export type StaticCharacterStage = Readonly<{
  expression: StaticExpression;
  expressionIntensity: number;
  expressionBucket: StaticIntensity;
  expressionLabel: string;
  gesture: StaticGesture;
  gestureIntensity: number;
  gestureBucket: StaticIntensity;
  gestureLabel: string | null;
}>;

const expressions: readonly StaticExpression[] = ['neutral', 'smile', 'sad', 'surprised', 'concerned', 'angry'];
const gestures: readonly StaticGesture[] = ['none', 'nod', 'shake_head', 'wave', 'point'];
const expressionLabels: Readonly<Record<StaticExpression, string>> = Object.freeze({ neutral: 'Neutral', smile: 'Smile', sad: 'Sad', surprised: 'Surprised', concerned: 'Concerned', angry: 'Angry' });
const gestureLabels: Readonly<Record<StaticGesture, string | null>> = Object.freeze({ none: null, nod: 'Nod', shake_head: 'Head shake', wave: 'Wave', point: 'Point' });

export function staticIntensity(value: unknown): StaticIntensity {
  if (!Number.isInteger(value) || Number(value) < 0 || Number(value) > 100)
    throw new Error('Invalid stage intensity');
  return value === 0 ? 'neutral' : Number(value) <= 33 ? 'subtle' : Number(value) <= 66 ? 'normal' : 'strong';
}

/** Only an explicitly admitted public roster can select a character's stage state. */
export function staticStageRoster(audience: OutputAudience): ReadonlyArray<string> {
  if (audience.kind !== 'public_scene') return Object.freeze([]);
  const ids = audience.participantCharacterIds;
  if (!Array.isArray(ids) || ids.length < 1 || ids.length > 32 || new Set(ids).size !== ids.length || ids.some(id => typeof id !== 'string' || !/^de_character_[0-9a-hjkmnp-tv-z]{26}$/.test(id)))
    throw new Error('Invalid public stage roster');
  return Object.freeze([...ids]);
}

export function validateStaticDirection(cue: Pick<ExpressionCue, 'type' | 'expression' | 'intensity'> | Pick<GestureCue, 'type' | 'gesture' | 'intensity'>): void {
  staticIntensity(cue.intensity);
  if ((cue.type === 'expression' && !expressions.includes(cue.expression)) || (cue.type === 'gesture' && !gestures.includes(cue.gesture)))
    throw new Error('Invalid stage expression or gesture');
}

/** Sticky channels are normalized for static drawing; no elapsed clock or action is created. */
export function staticCharacterStage(expression?: Pick<ExpressionCue, 'expression' | 'intensity'>, gesture?: Pick<GestureCue, 'gesture' | 'intensity'>): StaticCharacterStage {
  if (expression) validateStaticDirection({ ...expression, type: 'expression' });
  if (gesture) validateStaticDirection({ ...gesture, type: 'gesture' });
  const expressionBucket = expression && expression.expression !== 'neutral' ? staticIntensity(expression.intensity) : 'neutral';
  const gestureBucket = gesture && gesture.gesture !== 'none' ? staticIntensity(gesture.intensity) : 'neutral';
  const shownExpression = expressionBucket === 'neutral' ? 'neutral' : expression!.expression;
  const shownGesture = gestureBucket === 'neutral' ? 'none' : gesture!.gesture;
  return Object.freeze({ expression: shownExpression, expressionIntensity: expressionBucket === 'neutral' ? 0 : expression!.intensity, expressionBucket, expressionLabel: expressionLabels[shownExpression], gesture: shownGesture, gestureIntensity: gestureBucket === 'neutral' ? 0 : gesture!.intensity, gestureBucket, gestureLabel: gestureLabels[shownGesture] });
}
