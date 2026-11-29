import type { DreamEchoImportJsonNode } from './character-import-json.ts';
/** Decimal identity never uses the rounded JS projection and never expands exponents.
 * A bounded coefficient plus power permits mathematical alias equality, including 1/1.0/1e0.
 */
export function importDecimalIdentity(token: string): string | null {
    const match = /^(-?)(\d+)(?:\.(\d+))?(?:[eE]([+-]?\d+))?$/.exec(token);
    if (!match)
        return null;
    const exponent = match[4] ?? '0';
    if (exponent.replace(/^[+-]?0*/, '').length > 6)
        return null;
    let digits = (match[2]! + (match[3] ?? '')).replace(/^0+/, '');
    if (digits === '')
        return match[1] === '-' ? '-0' : '0';
    let power = Number(exponent) - (match[3]?.length ?? 0);
    const ending = /0+$/.exec(digits)?.[0].length ?? 0;
    if (ending) {
        digits = digits.slice(0, -ending);
        power += ending;
    }
    return match[1] + digits + 'e' + power;
}
/** An int32-like source must use an integer token, before range validation in the card.
 * Decimal values must survive the target's JS/JSON numeric projection without rounding.
 */
export function exactImportNumber(node: DreamEchoImportJsonNode, value: unknown, integer = false): string | null {
    const raw = node.numberToken;
    if (typeof value !== 'number' || raw === null)
        return 'TYPE_MISMATCH';
    if (integer && !/^-?(0|[1-9][0-9]*)$/.test(raw))
        return 'INTEGER_TOKEN_REQUIRED';
    if (!Number.isFinite(value) || importDecimalIdentity(raw) !== importDecimalIdentity(String(value)))
        return 'TARGET_CONSTRAINT';
    if (integer && !Number.isSafeInteger(value))
        return 'INTEGER_RANGE';
    return null;
}
