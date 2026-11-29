import type { CharacterCastingV1 } from '../../dreamecho-sdk-typescript/generated/types.ts';

function invalid(): never { throw new Error('Invalid author-only world casting declaration'); }
function closed(value: unknown, fields: readonly string[]): Record<string, unknown> {
    if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype) invalid();
    const object = value as Record<string, unknown>;
    if (Object.keys(object).length !== fields.length || fields.some(field => !Object.hasOwn(object, field))) invalid();
    return object;
}
function multiline(value: unknown, maximum: number): boolean {
    return typeof value === 'string' && value.length <= maximum * 2 && [...value].length <= maximum &&
        !/[\u0000-\u0008\u000b-\u001f\u007f\ud800-\udfff]/u.test(value);
}
/** Author declarations only: does not acquire knowledge or change live relationships. */
export function validateCharacterCasting(value: unknown): CharacterCastingV1 {
    const c = closed(value, ['schemaVersion', 'displayColor', 'identity', 'motivation', 'relationships', 'secret', 'knownFactsDeclaration', 'initialRelationship']);
    if (c.schemaVersion !== '1' || (c.displayColor !== null && (typeof c.displayColor !== 'string' || !/^#[0-9A-Fa-f]{6}$/.test(c.displayColor))) ||
        !multiline(c.identity, 2000) || !multiline(c.motivation, 4000) || !multiline(c.relationships, 4000) ||
        !multiline(c.secret, 4000) || !multiline(c.knownFactsDeclaration, 4000)) invalid();
    const r = closed(c.initialRelationship, ['favorability', 'summary']);
    if (typeof r.favorability !== 'number' || !Number.isSafeInteger(r.favorability) || r.favorability < -100 || r.favorability > 100 || !multiline(r.summary, 2000)) invalid();
    return value as CharacterCastingV1;
}
