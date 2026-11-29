import type { StaticExpression, StaticIntensity } from '../../dreamecho-presentation/src/stage.ts';

type Mouth = Readonly<{ kind: 'path'; d: string }> | Readonly<{ kind: 'oval'; rx: number; ry: number }>;
export type StaticFace = Readonly<{ expression: StaticExpression; bucket: StaticIntensity; description: string; leftBrow: string; rightBrow: string; eyeRx: number; eyeRy: number; mouth: Mouth }>;
type Preset = Omit<StaticFace, 'expression' | 'bucket' | 'description'>;
type FaceLevel = Exclude<StaticIntensity, 'neutral'>;

const neutral: StaticFace = Object.freeze({ expression: 'neutral', bucket: 'neutral', description: 'Neutral expression', leftBrow: 'M111 155Q123 149 135 155', rightBrow: 'M166 155Q179 149 190 155', eyeRx: 4, eyeRy: 6, mouth: Object.freeze({ kind: 'path', d: 'M138 203Q151 203 164 203' }) });
function preset(leftBrow: string, rightBrow: string, eyeRx: number, eyeRy: number, mouth: string | readonly [number, number]): Preset {
  return Object.freeze({ leftBrow, rightBrow, eyeRx, eyeRy, mouth: Object.freeze(typeof mouth === 'string' ? { kind: 'path' as const, d: mouth } : { kind: 'oval' as const, rx: mouth[0], ry: mouth[1] }) });
}

// Authored finite SVG geometry. Cue strings never become paths or style values.
const faces: Readonly<Record<Exclude<StaticExpression, 'neutral'>, Readonly<Record<FaceLevel, Preset>>>> = Object.freeze({
  smile: Object.freeze({
    subtle: preset('M111 154Q123 149 135 154', 'M166 154Q179 149 190 154', 4, 5, 'M138 202Q151 211 164 202'),
    normal: preset('M111 153Q123 147 135 153', 'M166 153Q179 147 190 153', 4, 4, 'M136 201Q151 216 166 201'),
    strong: preset('M111 152Q123 145 135 152', 'M166 152Q179 145 190 152', 4, 3, 'M135 199Q151 221 167 199'),
  }),
  sad: Object.freeze({
    subtle: preset('M111 157Q123 152 135 150', 'M166 150Q179 152 190 157', 4, 5, 'M139 207Q151 202 163 207'),
    normal: preset('M111 159Q123 150 135 147', 'M166 147Q179 150 190 159', 4, 5, 'M138 208Q151 199 164 208'),
    strong: preset('M111 161Q123 147 135 143', 'M166 143Q179 147 190 161', 4, 4, 'M136 210Q151 195 166 210'),
  }),
  surprised: Object.freeze({
    subtle: preset('M110 150Q123 144 136 150', 'M165 150Q179 144 191 150', 4, 7, [4, 5]),
    normal: preset('M110 147Q123 139 136 147', 'M165 147Q179 139 191 147', 5, 8, [6, 8]),
    strong: preset('M110 144Q123 134 136 144', 'M165 144Q179 134 191 144', 6, 9, [8, 10]),
  }),
  concerned: Object.freeze({
    subtle: preset('M111 155Q123 149 135 152', 'M166 152Q179 151 190 156', 4, 5, 'M140 205Q151 201 163 204'),
    normal: preset('M111 157Q123 146 135 150', 'M166 151Q179 151 190 158', 4, 5, 'M138 207Q150 201 164 204'),
    strong: preset('M111 159Q123 143 135 148', 'M166 150Q179 152 190 160', 4, 4, 'M137 209Q151 198 166 204'),
  }),
  angry: Object.freeze({
    subtle: preset('M111 151Q123 153 135 159', 'M166 159Q179 153 190 151', 4, 5, 'M139 205Q151 203 163 205'),
    normal: preset('M111 149Q123 154 135 162', 'M166 162Q179 154 190 149', 4, 4, 'M137 207Q151 204 165 207'),
    strong: preset('M111 147Q123 155 135 165', 'M166 165Q179 155 190 147', 4, 3, 'M135 210Q151 205 167 210'),
  }),
});

/** Neutral is the default for existing callers; invalid finite values fail closed. */
export function staticFace(expression: StaticExpression = 'neutral', bucket: StaticIntensity = 'neutral'): StaticFace {
  if (!['neutral', 'subtle', 'normal', 'strong'].includes(bucket) || (expression !== 'neutral' && !Object.hasOwn(faces, expression)))
    throw new Error('Invalid finite static face');
  if (expression === 'neutral' || bucket === 'neutral') return neutral;
  const label = expression[0]!.toUpperCase() + expression.slice(1);
  return Object.freeze({ ...faces[expression][bucket], expression, bucket, description: `${label}, ${bucket} expression` });
}
