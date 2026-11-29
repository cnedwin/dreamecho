import test from 'node:test';
import assert from 'node:assert/strict';

import {
  parseDreamEchoCharacterImportJson as parse,
  DreamEchoImportJsonError,
} from '../src/character-import-json.ts';
function rejects(source, code, pointer = '') {
  assert.throws(() => parse(source), error => {
    assert.ok(error instanceof DreamEchoImportJsonError);
    assert.equal(error.code, code);
    assert.equal(error.pointer, pointer);
    assert.ok(error.message.length < 300, 'errors must not include private source text');
    return true;
  });
}
const budget = 'SOURCE_PREVIEW_BUDGET_EXCEEDED';

test('preserves source bytes and exact UTF16 spans when earlier strings contain supplementary Unicode', () => {
  const source = '{"s":"🙂","n":9007199254740993}';
  const document = parse(source);
  assert.equal(document.text, source);
  assert.equal(document.byteLength, 33);
  assert.deepEqual(document.value, {s:'🙂', n:9007199254740992});
  assert.deepEqual(document.nodes, [
    {pointer:'', kind:'object', start:0, end:31, numberToken:null},
    {pointer:'/s', kind:'string', start:5, end:9, numberToken:null},
    {pointer:'/n', kind:'number', start:14, end:30, numberToken:'9007199254740993'},
  ]);
});

test('preserves all scalar kinds, empty containers and numeric source spellings in source order', () => {
  const source = ' {"a/b~":[-0,1.250e+2,1E-2,true,false,null,{},[]],"s":"é"} \n';
  const document = parse(source);
  assert.deepEqual(document.nodes.map(node => [node.pointer,node.kind,source.slice(node.start,node.end),node.numberToken]), [
    ['', 'object', source.slice(1,-2), null],
    ['/a~1b~0','array','[-0,1.250e+2,1E-2,true,false,null,{},[]]',null],
    ['/a~1b~0/0','number','-0','-0'],
    ['/a~1b~0/1','number','1.250e+2','1.250e+2'],
    ['/a~1b~0/2','number','1E-2','1E-2'],
    ['/a~1b~0/3','boolean','true',null],
    ['/a~1b~0/4','boolean','false',null],
    ['/a~1b~0/5','null','null',null],
    ['/a~1b~0/6','object','{}',null],
    ['/a~1b~0/7','array','[]',null],
    ['/s','string','"é"',null],
  ]);
  assert.ok(Object.is(document.value['a/b~'][0], -0));
  assert.equal(document.value.s, 'é');
});

test('keeps decoded duplicate keys distinct from prototype setters and RFC6901 escapes the reported path', () => {
  const document = parse('{"__proto__":{"polluted":true},"constructor":null,"toString":false,"":0}');
  assert.equal(Object.getPrototypeOf(document.value), Object.prototype);
  assert.equal(Object.hasOwn(document.value,'__proto__'), true);
  assert.deepEqual(document.value.__proto__, {polluted:true});
  assert.equal({}.polluted, undefined);
  assert.equal(document.nodes.at(-1).pointer, '/');
  rejects('{"outer":{"a/b~":1,"a\\/b\\u007e":2}}', 'DUPLICATE_JSON_KEY', '/outer/a~1b~0');
  rejects('{"__proto__":1,"\\u005f_proto__":2}', 'DUPLICATE_JSON_KEY', '/__proto__');
});

test('does not merge canonically equivalent but distinct Unicode keys', () => {
  const document = parse('{"é":1,"é":2}');
  assert.deepEqual(Object.keys(document.value), ['é','é']);
  assert.deepEqual(document.nodes.slice(1).map(node => node.pointer), ['/é','/é']);
});

test('accepts valid UTF8 bytes without rewriting source escapes or whitespace', () => {
  const source = '\r\n{"s":"\\uD83D\\uDE00\\/\\b\\f\\n\\r\\t\\\\\\\""}\t';
  const bytes = new TextEncoder().encode(source);
  const before = bytes.slice();
  const document = parse(bytes);
  assert.equal(document.text, source);
  assert.equal(document.byteLength, bytes.byteLength);
  assert.equal(document.value.s, '😀/\b\f\n\r\t\\"');
  assert.deepEqual(bytes, before);
});

test('retains huge finite and nonfinite numeric tokens rather than treating the numeric projection as identity', () => {
  const document = parse('{"id":9223372036854775807,"next":9223372036854775808,"tiny":1e-9999,"large":1e9999}');
  assert.deepEqual(document.nodes.slice(1).map(node => node.numberToken), ['9223372036854775807','9223372036854775808','1e-9999','1e9999']);
  assert.equal(document.value.id, document.value.next);
  assert.equal(document.value.tiny, 0);
  assert.equal(document.value.large, Infinity);
});

test('requires a single root object', () => {
  for (const source of ['[]','null','true','42','"text"']) rejects(source,'JSON_OBJECT_REQUIRED');
  assert.deepEqual(parse(' \r\n {}\t ').value, {});
});

test('rejects malformed JSON syntax, suffixes, forbidden whitespace and BOMs', () => {
  for (const source of ['', ' ', '{', '{}{}', '{} true', '{"x":01}', '{"x":+1}', '{"x":.1}', '{"x":1.}', '{"x":1e}', '{"x":NaN}', '{"x":Infinity}', '{"x":undefined}', '{"x":true,}', '{"x":[0,]}', '{"x":}', '{"x" 1}', '{"x":1 "y":2}', '{x:1}', '{"x":"\\q"}', '{"x":"\\u12xz"}', '{"x":"raw\nline"}', '\u00a0{}', '\ufeff{}']) {
    assert.throws(() => parse(source), error => error instanceof DreamEchoImportJsonError && error.code === 'JSON_INVALID_SYNTAX', source);
  }
  rejects(new Uint8Array([0xef,0xbb,0xbf,0x7b,0x7d]), 'JSON_INVALID_SYNTAX');
});

test('reports syntax errors at the value pointer without copying raw input into the error', () => {
  rejects('{"private/~":[0,nope]}', 'JSON_INVALID_SYNTAX', '/private~1~0/1');
});

test('rejects malformed UTF8 sequences rather than decoding replacement characters', () => {
  for (const invalid of [[0x80],[0xc0,0xaf],[0xc2],[0xe2,0x28,0xa1],[0xed,0xa0,0x80],[0xf4,0x90,0x80,0x80]]) {
    rejects(new Uint8Array([0x7b,0x22,0x78,0x22,0x3a,0x22,...invalid,0x22,0x7d]), 'JSON_INVALID_UTF8');
  }
  assert.equal(parse('{"s":"�"}').value.s, '�', 'an explicitly supplied replacement character remains valid');
});

test('rejects unpaired escaped surrogate values and keys with an exact containing value pointer', () => {
  for (const literal of ['"\\ud800"','"\\udc00"','"\\ud800x"','"\\ud800\\ud800"','"\\udc00\\ud800"']) rejects('{"s":'+literal+'}', 'JSON_INVALID_UNICODE_SCALAR', '/s');
  rejects('{"\\ud800":1}', 'JSON_INVALID_UNICODE_SCALAR');
  assert.equal(parse('{"s":"\\udbff\\udfff"}').value.s, '\u{10ffff}');
});

test('rejects unpaired raw UTF16 input before any replacement encoding can hide it', () => {
  for (const source of ['{"s":"\ud800"}','{"s":"\udc00"}','{"\ud800":1}','{"s":"\\ud800\udc00"}']) rejects(source,'JSON_INVALID_UNICODE_SCALAR');
});

test('accepts exactly 524288 UTF8 bytes and rejects larger strings and byte buffers', () => {
  const source = '{"x":"'+'x'.repeat(524280)+'"}';
  assert.equal(parse(source).byteLength,524288);
  assert.equal(parse(new TextEncoder().encode(source)).byteLength,524288);
  rejects(source+' ',budget);
  rejects(new Uint8Array(524289),budget);
});

test('counts UTF8 bytes rather than UTF16 units for non-ASCII source budgets', () => {
  const source = '{"x":"'+'🙂'.repeat(131070)+'"}';
  assert.equal(parse(source).byteLength,524288);
  rejects(source.replace('"}', 'x"}'),budget);
});

test('counts root as container depth one and rejects a sixty-fifth container before recursing', () => {
  const atLimit = '{"x":'+'['.repeat(63)+'0'+']'.repeat(63)+'}';
  assert.equal(parse(atLimit).nodes.length,65);
  const tooDeep = '{"x":'+'['.repeat(64)+'0'+']'.repeat(64)+'}';
  rejects(tooDeep,budget,'/x'+'/0'.repeat(63));
  rejects('{"x":'+'['.repeat(10000)+'0'+']'.repeat(10000)+'}',budget,'/x'+'/0'.repeat(63));
});

test('accepts 20000 values including root and array containers and refuses the next value', () => {
  const source = '{"x":['+Array(19998).fill('0').join(',')+']}';
  assert.equal(parse(source).nodes.length,20000);
  rejects('{"x":['+Array(19999).fill('0').join(',')+']}',budget,'/x/19998');
});

test('accepts 4096 decoded object members and refuses the next before parsing its value', () => {
  const source = '{'+Array.from({length:4096},(_,i)=>'"k'+i+'":null').join(',')+'}';
  assert.equal(Object.keys(parse(source).value).length,4096);
  rejects(source.slice(0,-1)+',"extra":null}',budget,'/extra');
});

test('applies object member limits independently inside nested objects', () => {
  const members = Array.from({length:4096},(_,i)=>'"k'+i+'":null').join(',');
  assert.equal(parse('{"a":{'+members+'},"b":{'+members+'}}').nodes.length,8195);
  rejects('{"a":{'+members+',"extra":null}}',budget,'/a/extra');
});

test('does not confuse escaped and literal duplicate array-member paths', () => {
  rejects('{"list":[{"":1,"":2}]}','DUPLICATE_JSON_KEY','/list/0/');
  rejects('{"list":[{"x":1,"\\u0078":2}]}','DUPLICATE_JSON_KEY','/list/0/x');
});

test('accepts a 2048 UTF16-unit pointer and rejects a larger key path at its admitted parent', () => {
  const key = 'x'.repeat(2047);
  assert.equal(parse('{"'+key+'":null}').nodes[1].pointer.length,2048);
  rejects('{"'+key+'x":null}',budget);
  rejects('{"'+ 'x'.repeat(100000)+'":[0,1,2]}',budget);
  const ancestor = 'x'.repeat(2045);
  assert.equal(parse('{"'+ancestor+'":{"":0}}').nodes[2].pointer.length,2047);
  rejects('{"'+ancestor+'":{"ab":0}}',budget,'/'+ancestor);
});

test('counts escaped tilde and slash expansion before constructing a 2048-unit child pointer', () => {
  const key = '~/'.repeat(511)+'x';
  const document = parse('{"'+key+'":null}');
  assert.equal(document.nodes[1].pointer.length,2046);
  assert.equal(parse('{"'+key+'~":null}').nodes[1].pointer.length,2048);
  rejects('{"'+key+'~/":null}',budget);
  const supplementaryKey = '🙂'.repeat(1023)+'x';
  assert.equal(parse('{"'+supplementaryKey+'":null}').nodes[1].pointer.length,2048);
  rejects('{"'+supplementaryKey+'x":null}',budget);
});

test('accepts exactly 1048576 stored pointer characters and rejects the next at the admitted root', () => {
  // Ancestor path2040 + 512 array paths1046418 + final scalar path118 =1048576.
  const sourcePrefix = '{"'+'a'.repeat(2039)+'":['+Array(512).fill('0').join(',')+'],"';
  const atLimit = sourcePrefix+'b'.repeat(117)+'":null}';
  const document = parse(atLimit);
  assert.equal(document.nodes.length,515);
  assert.equal(document.nodes.reduce((total,node)=>total+node.pointer.length,0),1048576);
  rejects(sourcePrefix+'b'.repeat(118)+'":null}',budget);
});

test('rejects ancestor pointer amplification before admitting the next array descendant', () => {
  const key = 'a'.repeat(2039);
  rejects('{"'+key+'":['+Array(513).fill('0').join(',')+']}',budget,'/'+key);
});
