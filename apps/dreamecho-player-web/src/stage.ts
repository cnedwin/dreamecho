import { staticCharacterStage, staticStageRoster, type PlaybackSnapshot, type StaticCharacterStage } from '../../../packages/dreamecho-presentation/src/index.ts';
import type { OutputAudience } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { presentSpeaker, type SpeakerPresentation,type VerifiedStoryDisplayContext } from './speaker.ts';

export type PresentedStageActor = Readonly<{ characterId: string; identity: SpeakerPresentation; stage: StaticCharacterStage; expressionCaption: string | null; gestureCaption: string | null }>;

/** A view of the current authorized snapshot, with no retained state or business port. */
export function presentStaticStage(snapshot: PlaybackSnapshot | null, audience: OutputAudience | undefined,context?:VerifiedStoryDisplayContext): ReadonlyArray<PresentedStageActor> {
  if (!snapshot || !audience) return Object.freeze([]);
  const roster = staticStageRoster(audience);
  const allowed = new Set(roster);
  for (const channel of [snapshot.expressions, snapshot.gestures])
    for (const [key, cue] of Object.entries(channel))
      if (!allowed.has(key) || cue.characterId !== key) throw new Error('Stage actor differs from its admitted roster or map key');
  return Object.freeze(roster.map(characterId => {
    const identity = Object.freeze(presentSpeaker(characterId, audience,context)!);
    const expression = snapshot.expressions[characterId];
    const stage = staticCharacterStage(expression, snapshot.gestures[characterId]);
    return Object.freeze({ characterId, identity, stage, expressionCaption: expression ? `${identity.name} · ${stage.expressionLabel}${stage.expressionBucket === 'neutral' ? '' : ` (${stage.expressionBucket})`}` : null, gestureCaption: stage.gestureLabel ? `Latest stage direction: ${identity.name} — ${stage.gestureLabel}` : null });
  }));
}
