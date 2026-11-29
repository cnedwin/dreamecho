export type DreamEchoImportJsonKind = 'object' | 'array' | 'string' | 'number' | 'boolean' | 'null';

export type DreamEchoImportJsonNode = {
  pointer: string;
  kind: DreamEchoImportJsonKind;
  start: number;
  end: number;
  numberToken: string | null;
};

export type DreamEchoImportDocument = {
  text: string;
  byteLength: number;
  value: unknown;
  nodes: readonly DreamEchoImportJsonNode[];
};

export class DreamEchoImportJsonError extends Error {
  readonly code: string;
  readonly pointer: string;

  constructor(code: string, pointer: string, message = 'Character import JSON was rejected.') {
    super(message);
    this.name = 'DreamEchoImportJsonError';
    this.code = code;
    this.pointer = pointer;
  }
}

const maximumBytes = 524288;
const maximumDepth = 64;
const maximumNodes = 20000;
const maximumObjectMembers = 4096;
const maximumPointerCharacters = 2048;
const maximumStoredPointerCharacters = 1048576;

function fail(code: string, pointer: string, message: string): never {
  throw new DreamEchoImportJsonError(code, pointer, message);
}

function budget(pointer: string, dimension: string): never {
  return fail('SOURCE_PREVIEW_BUDGET_EXCEEDED', pointer, `Character import JSON exceeds the ${dimension} limit.`);
}

function scalarByteLength(text: string, pointer: string): number {
  let bytes = 0;
  for (let index = 0; index < text.length; index++) {
    const unit = text.charCodeAt(index);
    if (unit >= 0xd800 && unit <= 0xdbff) {
      const low = text.charCodeAt(index + 1);
      if (!(low >= 0xdc00 && low <= 0xdfff)) {
        fail('JSON_INVALID_UNICODE_SCALAR', pointer, 'Character import JSON contains an unpaired surrogate.');
      }
      index++;
      bytes += 4;
    } else if (unit >= 0xdc00 && unit <= 0xdfff) {
      fail('JSON_INVALID_UNICODE_SCALAR', pointer, 'Character import JSON contains an unpaired surrogate.');
    } else {
      bytes += unit <= 0x7f ? 1 : unit <= 0x7ff ? 2 : 3;
    }
  }
  return bytes;
}

/**
 * Parse a bounded source document without losing number spellings or source ranges.
 * Limits are inclusive: 524288 UTF8 bytes, 64 containers deep (root is one),
 * 20000 values, 4096 members per object, 2048 UTF16 units per JSON Pointer,
 * and 1048576 UTF16 units across all stored node pointers.
 */
export function parseDreamEchoCharacterImportJson(source: string | Uint8Array): DreamEchoImportDocument {
  return parseBoundedImportJson(source,maximumBytes);
}
/** Local working envelopes contain an escaped copy of the bounded source; source previews retain the original limit. */
export function parseCharacterImportWorkingEnvelopeJson(source:string):DreamEchoImportDocument{return parseBoundedImportJson(source,4194304);}
function parseBoundedImportJson(source: string | Uint8Array,inputMaximumBytes:number): DreamEchoImportDocument {
  let text: string;
  let byteLength: number;
  if (typeof source === 'string') {
    // Every well-formed UTF16 source occupies at least this many UTF8 bytes.
    if (source.length > inputMaximumBytes) budget('', 'UTF8 byte');
    byteLength = scalarByteLength(source, '');
    if (byteLength > inputMaximumBytes) budget('', 'UTF8 byte');
    text = source;
  } else {
    byteLength = source.byteLength;
    if (byteLength > inputMaximumBytes) budget('', 'UTF8 byte');
    try {
      // Preserve a BOM for the grammar check instead of silently discarding it.
      text = new TextDecoder('utf-8', {fatal: true, ignoreBOM: true}).decode(source);
    } catch {
      fail('JSON_INVALID_UTF8', '', 'Character import JSON must contain valid UTF8 bytes.');
    }
  }

  let offset = 0;
  const nodes: DreamEchoImportJsonNode[] = [];
  let storedPointerCharacters = 0;
  function childPointer(parent: string, key: string): string {
    let length = parent.length + 1 + key.length;
    if (length > maximumPointerCharacters) budget(parent, '2048 JSON Pointer character');
    // Count RFC6901 expansion before constructing either the escaped key or path.
    for (let index = 0; index < key.length; index++) {
      const unit = key.charCodeAt(index);
      if (unit === 0x7e || unit === 0x2f) length++;
      if (length > maximumPointerCharacters) budget(parent, '2048 JSON Pointer character');
    }
    if (storedPointerCharacters + length > maximumStoredPointerCharacters) {
      budget(parent, '1048576 stored JSON Pointer character');
    }
    return `${parent}/${key.replace(/~/g, '~0').replace(/\//g, '~1')}`;
  }
  function syntax(pointer: string): never {
    return fail('JSON_INVALID_SYNTAX', pointer, 'Character import JSON has invalid JSON syntax.');
  }
  function whitespace(): void {
    while (offset < text.length) {
      const code = text.charCodeAt(offset);
      if (code !== 0x20 && code !== 0x09 && code !== 0x0a && code !== 0x0d) break;
      offset++;
    }
  }
  function digit(): boolean {
    const code = text.charCodeAt(offset);
    return code >= 0x30 && code <= 0x39;
  }
  function string(pointer: string): string {
    if (text[offset] !== '"') syntax(pointer);
    offset++;
    let chunkStart = offset;
    const chunks: string[] = [];
    while (offset < text.length) {
      const code = text.charCodeAt(offset);
      if (code === 0x22) {
        chunks.push(text.slice(chunkStart, offset));
        offset++;
        const value = chunks.join('');
        // A valid source may still contain unpaired surrogates through escapes.
        scalarByteLength(value, pointer);
        return value;
      }
      if (code < 0x20) syntax(pointer);
      if (code !== 0x5c) {
        offset++;
        continue;
      }
      chunks.push(text.slice(chunkStart, offset));
      offset++;
      const escaped = text[offset];
      if (escaped === 'u') {
        let unit = 0;
        for (let count = 0; count < 4; count++) {
          offset++;
          const hex = text.charCodeAt(offset);
          const value = hex >= 0x30 && hex <= 0x39 ? hex - 0x30
            : hex >= 0x41 && hex <= 0x46 ? hex - 0x41 + 10
            : hex >= 0x61 && hex <= 0x66 ? hex - 0x61 + 10 : -1;
          if (value < 0) syntax(pointer);
          unit = unit * 16 + value;
        }
        chunks.push(String.fromCharCode(unit));
      } else {
        switch (escaped) {
          case '"': case '\\': case '/': chunks.push(escaped); break;
          case 'b': chunks.push('\b'); break;
          case 'f': chunks.push('\f'); break;
          case 'n': chunks.push('\n'); break;
          case 'r': chunks.push('\r'); break;
          case 't': chunks.push('\t'); break;
          default: syntax(pointer);
        }
      }
      offset++;
      chunkStart = offset;
    }
    return syntax(pointer);
  }
  function number(pointer: string): string {
    const start = offset;
    if (text[offset] === '-') offset++;
    if (text[offset] === '0') {
      offset++;
    } else {
      const code = text.charCodeAt(offset);
      if (!(code >= 0x31 && code <= 0x39)) syntax(pointer);
      do { offset++; } while (digit());
    }
    if (text[offset] === '.') {
      offset++;
      if (!digit()) syntax(pointer);
      do { offset++; } while (digit());
    }
    if (text[offset] === 'e' || text[offset] === 'E') {
      offset++;
      if (text[offset] === '+' || text[offset] === '-') offset++;
      if (!digit()) syntax(pointer);
      do { offset++; } while (digit());
    }
    return text.slice(start, offset);
  }
  function value(pointer: string, parentDepth: number, admittedParent: string): unknown {
    whitespace();
    if (pointer.length > maximumPointerCharacters) budget(admittedParent, '2048 JSON Pointer character');
    if (storedPointerCharacters + pointer.length > maximumStoredPointerCharacters) {
      budget(admittedParent, '1048576 stored JSON Pointer character');
    }
    if (nodes.length >= maximumNodes) budget(pointer, '20000 value node');
    const start = offset;
    const token = text[offset];
    const container = token === '{' || token === '[';
    const depth = parentDepth + (container ? 1 : 0);
    if (depth > maximumDepth) budget(pointer, '64 container depth');
    const kind: DreamEchoImportJsonKind = token === '{' ? 'object' : token === '[' ? 'array'
      : token === '"' ? 'string' : token === 't' || token === 'f' ? 'boolean'
      : token === 'n' ? 'null' : 'number';
    const node: DreamEchoImportJsonNode = {pointer, kind, start, end: start, numberToken: null};
    storedPointerCharacters += pointer.length;
    nodes.push(node);
    let result: unknown;
    if (token === '{') {
      offset++;
      const object: Record<string, unknown> = {};
      const keys = new Set<string>();
      whitespace();
      if (text[offset] !== '}') {
        while (true) {
          whitespace();
          const key = string(pointer);
          const target = childPointer(pointer, key);
          if (keys.has(key)) fail('DUPLICATE_JSON_KEY', target, 'Character import JSON contains a duplicate decoded key.');
          if (keys.size >= maximumObjectMembers) budget(target, '4096 object member');
          keys.add(key);
          whitespace();
          if (text[offset] !== ':') syntax(target);
          offset++;
          const member = value(target, depth, pointer);
          // Defining an own data property keeps __proto__ ordinary JSON data.
          Object.defineProperty(object, key, {value: member, enumerable: true, writable: true, configurable: true});
          whitespace();
          if (text[offset] !== ',') break;
          offset++;
        }
      }
      if (text[offset] !== '}') syntax(pointer);
      offset++;
      result = object;
    } else if (token === '[') {
      offset++;
      const array: unknown[] = [];
      whitespace();
      if (text[offset] !== ']') {
        while (true) {
          array.push(value(childPointer(pointer, String(array.length)), depth, pointer));
          whitespace();
          if (text[offset] !== ',') break;
          offset++;
        }
      }
      if (text[offset] !== ']') syntax(pointer);
      offset++;
      result = array;
    } else if (token === '"') {
      result = string(pointer);
    } else if (token === 't' && text.slice(offset, offset + 4) === 'true') {
      offset += 4;
      result = true;
    } else if (token === 'f' && text.slice(offset, offset + 5) === 'false') {
      offset += 5;
      result = false;
    } else if (token === 'n' && text.slice(offset, offset + 4) === 'null') {
      offset += 4;
      result = null;
    } else if (token === '-' || digit()) {
      node.numberToken = number(pointer);
      result = Number(node.numberToken);
    } else {
      return syntax(pointer);
    }
    node.end = offset;
    return result;
  }

  const result = value('', 0, '');
  whitespace();
  if (offset !== text.length) syntax('');
  if (nodes[0]?.kind !== 'object') {
    fail('JSON_OBJECT_REQUIRED', '', 'Character import JSON requires a single root object.');
  }
  return {text, byteLength, value: result, nodes};
}
