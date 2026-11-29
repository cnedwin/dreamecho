import {mediaMaximumPlayableAssetBytes} from '../../dreamecho-client-core/src/media.ts';
import type { ClientCapabilities } from '../../dreamecho-sdk-typescript/generated/types.ts';
import { webCapabilities } from './preview.ts';

/** Opt-in capability snapshot. The exact same snapshot must be used for author
 * grant creation, player world entry, plan admission and every media read. */
export function mediaWebCapabilities(enabled = false, locale = 'en-US', reducedMotion = false): ClientCapabilities {
  const original = webCapabilities(reducedMotion);
  return { ...original, locale, ...(enabled ? { audio: 'playback' as const, maxAssetBytes: mediaMaximumPlayableAssetBytes } : {}) };
}
export function readMediaEnabled(markers: ReadonlyArray<string | null>): boolean { return markers.length === 1 && markers[0] === '1'; }
