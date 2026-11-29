import type { CharacterAssetDefinitionV3,CharacterAssetDefinitionV4,CharacterAssetDefinitionV5 } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { validateCharacterAssetDefinition } from '../../../packages/dreamecho-ui/src/character-assets.ts';
import { canonicalJson } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { createDreamEchoCharacterBasePresetV1, applyDreamEchoCharacterBasePresetV1,applyJTGOCharacterProfileV4,applyCharacterKnowledgeV5 } from './character-preset.ts';
import { characterBaseFields, characterCardV3Fields,characterCardV4Fields,characterCardV5Fields, type CardField } from './character-card-editor.ts';
import { parseDreamEchoCharacterImportJson, DreamEchoImportJsonError, type DreamEchoImportDocument, type DreamEchoImportJsonNode } from './character-import-json.ts';
import { nestedBasics, nestedPersona, flatWish, flatJT, type ImportTargetPath } from './character-import-source-maps.ts';
import { importDecimalIdentity as decimalIdentity, exactImportNumber as exactNumber } from './character-import-numbers.ts';
export type DreamEchoCharacterImportFormat = 'dreamecho' | 'jtgo_rolecontent' | 'jtgo_stored_flat' | 'wishhh_rolecontent' | 'wishhh_ugc' | 'wishhh_flat';
export type CharacterImportCandidate=CharacterAssetDefinitionV3|CharacterAssetDefinitionV4|CharacterAssetDefinitionV5;
export type DreamEchoCharacterImportFinding = {
    pointer: string;
    raw: string;
    disposition: 'mapped' | 'preserved' | 'unsupported' | 'error';
    targets: readonly string[];
    code: string | null;
};
export type DreamEchoCharacterImportPreview = {
    format: DreamEchoCharacterImportFormat;
    sourceText: string;
    sourceByteLength: number;
    sourceSha256: string;
    candidate: CharacterImportCandidate | null;
    findings: readonly DreamEchoCharacterImportFinding[];
    generatedDefaults: readonly string[];
    authorSupplements?: readonly Readonly<{target:'/publicDescription';value:string;origin:'author_supplied'}>[];
    canAdopt: boolean;
};
type ObjectValue = Record<string, unknown>;
type Mutable<T> = T extends readonly (infer Item)[] ? Mutable<Item>[] : T extends object ? {
    -readonly [Key in keyof T]: Mutable<T[Key]>;
} : T;
type Path = ImportTargetPath;
type Disposition = DreamEchoCharacterImportFinding['disposition'];
const escape = (part: string | number) => String(part).replaceAll('~', '~0').replaceAll('/', '~1');
const pointer = (path: Path) => path.length ? '/' + path.map(escape).join('/') : '';
const parts = (p: string) => p === '' ? [] : p.slice(1).split('/').map(s => s.replaceAll('~1', '/').replaceAll('~0', '~'));
const object = (v: unknown): v is ObjectValue => v !== null && typeof v === 'object' && !Array.isArray(v);
const beneath = (p: string, base: string) => p === base || p.startsWith(base + '/');
const scalarCompare = (a: string, b: string): number => { const x = [...a], y = [...b]; for (let i = 0; i < Math.min(x.length, y.length); i++) {
    const delta = x[i]!.codePointAt(0)! - y[i]!.codePointAt(0)!;
    if (delta)
        return delta;
} return x.length - y.length; };
function at(value: unknown, path: Path): unknown { for (const key of path) {
    if (value === null || typeof value !== 'object' || !Object.hasOwn(value, key))
        return undefined;
    value = (value as ObjectValue)[key];
} return value; }
function put(value: unknown, path: Path, replacement: unknown): void { let parent = value as ObjectValue; for (const key of path.slice(0, -1))
    parent = parent[key] as ObjectValue; parent[path.at(-1)!] = structuredClone(replacement); }
function leafPaths(value: unknown, path: Path = []): string[] { if (value !== null && typeof value === 'object') {
    const entries = Object.entries(value);
    if (entries.length)
        return entries.flatMap(([key, item]) => leafPaths(item, [...path, key]));
} return [pointer(path)]; }
const targetFields: Readonly<Record<string, CardField>> = { ...characterBaseFields, ...characterCardV3Fields };
function fieldAt(path: Path, value: unknown): CardField | undefined {
    const version=at(value,['schemaVersion']);const selectedFields:Readonly<Record<string,CardField>>=version==='5'?{...characterBaseFields,...characterCardV5Fields}:version==='4'?{...characterBaseFields,...characterCardV4Fields}:targetFields;
    let field: CardField | undefined;
    let current = value;
    for (const key of path) {
        if (!field)
            field = selectedFields[String(key)];
        else if (field.kind === 'array')
            field = field.item;
        else if (field.kind === 'object')
            field = field.fields[String(key)];
        else if (field.kind === 'union' && object(current)) {
            if (key === 'kind')
                return { kind: 'literal', label: 'Kind', value: String(current.kind) };
            field = field.variants[String(current.kind)]?.[String(key)];
        }
        else
            return undefined;
        current = at(current, [key]);
    }
    return field;
}
const controlSingle = /[\u0000-\u001f\u007f]/, controlMulti = /[\u0000-\u0008\u000b-\u001f\u007f]/, blank = /^[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]*$/;
function fits(value: unknown, field: CardField): boolean {
    if (value === null)
        return 'nullable' in field && field.nullable === true;
    switch (field.kind) {
        case 'text': return typeof value === 'string' && [...value].length >= field.minimum && [...value].length <= field.maximum && !(field.multiline ? controlMulti : controlSingle).test(value) && (field.minimum === 0 || field.label === 'Public description' || !blank.test(value));
        case 'number': return typeof value === 'number' && Number.isFinite(value) && value >= field.minimum && value <= field.maximum && (!field.integer || Number.isSafeInteger(value));
        case 'boolean': return typeof value === 'boolean';
        case 'literal': return value === field.value;
        case 'select': return typeof value === 'string' && field.options.includes(value);
        case 'reference': return typeof value === 'string' && /^[a-z][a-z0-9_-]{0,63}$/.test(value);
        case 'array': return Array.isArray(value) && value.length <= field.maximum && value.every(item => fits(item, field.item));
        case 'object': return object(value) && Object.keys(value).length === Object.keys(field.fields).length && Object.entries(field.fields).every(([key, item]) => Object.hasOwn(value, key) && fits(value[key], item));
        case 'union': {
            if (!object(value) || typeof value.kind !== 'string')
                return false;
            const variant = field.variants[value.kind];
            return !!variant && Object.keys(value).length === Object.keys(variant).length + 1 && Object.entries(variant).every(([key, item]) => Object.hasOwn(value, key) && fits(value[key], item));
        }
    }
}
function sourceCode(p: string): {
    disposition: Disposition;
    code: string;
} {
    const root = parts(p)[0] ?? '';
    if (/^(story_events|world|theater|rules|cast|locations|playerIdentity|opening|stages|events)$/.test(root))
        return { disposition: 'unsupported', code: 'STORY_SOURCE_ONLY' };
    if (/^(management|roleId|role_id|versionId|version_id|revision|roleRevision|publishedVersionId|allowedActions|state|publishStatus|dialogueCount|revenueAmount|revenueCurrency|recommendation|recommendation_weight|managerAdminId|managerName|createdAt|updatedAt|source|creatorUserId|effectiveVisibility|ugcReview|publishedAt|publisherName)$/.test(root) || /^\/voice\/auditions(?:\/|$)/.test(p))
        return { disposition: 'preserved', code: 'SOURCE_SYSTEM_FIELD' };
    return { disposition: 'unsupported', code: 'UNKNOWN_SOURCE_FIELD' };
}
class Conversion {
    readonly candidate:Mutable<CharacterImportCandidate>;
    readonly nodes: Map<string, DreamEchoImportJsonNode>;
    readonly findings: Map<string, DreamEchoCharacterImportFinding>;
    readonly mappedTargets = new Set<string>();
    readonly document: DreamEchoImportDocument;
    readonly materialKeys: ReadonlyMap<string, string>;
    constructor(document: DreamEchoImportDocument, leaves: readonly DreamEchoImportJsonNode[], materialKeys: ReadonlyMap<string, string>,profileVersion:'3'|'4'|'5'='3') {
        this.candidate=(profileVersion==='5'?applyCharacterKnowledgeV5(createDreamEchoCharacterBasePresetV1()):profileVersion==='4'?applyJTGOCharacterProfileV4(createDreamEchoCharacterBasePresetV1()):createDreamEchoCharacterBasePresetV1()) as Mutable<CharacterImportCandidate>;
        this.materialKeys = materialKeys;
        this.document = document;
        this.nodes = new Map(document.nodes.map(n => [n.pointer, n]));
        this.findings = new Map(leaves.map(n => [n.pointer, { pointer: n.pointer, raw: document.text.slice(n.start, n.end), ...sourceCode(n.pointer), targets: [] }]));
    }
    has(p: string): boolean { return this.nodes.has(p); }
    value(p: string): unknown { return at(this.document.value, parts(p)); }
    mark(p: string, disposition: Disposition, targets: readonly string[] = [], code = 'FIELD_MAPPED'): void {
        for (const [key, prior] of this.findings) {
            if (!beneath(key, p))
                continue;
            if (prior.disposition === 'error' && disposition !== 'error')
                continue;
            this.findings.set(key, { ...prior, disposition, targets: [...targets], code });
            if (disposition === 'mapped')
                for (const target of targets)
                    this.mappedTargets.add(target);
        }
    }
    diagnostic(code: string, targets: readonly string[], owner?: string): void {
        if (owner !== undefined && this.has(owner)) {
            this.mark(owner, 'error', targets, code);
            return;
        }
        const old = this.findings.get('');
        this.findings.set('', { pointer: '', raw: this.document.text, disposition: 'error', targets: [...new Set([...(old?.targets ?? []), ...targets])], code });
        if (this.findings.size > 512)
            throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED', '');
    }
    copy(from: string, target: Path, integer = false): void {
        if (!this.has(from))
            return;
        const value = this.value(from), dest = pointer(target), field = fieldAt(target, this.candidate);
        if (value === null && !(field && 'nullable' in field && field.nullable)) {
            this.mark(from, 'error', [dest], 'TYPE_NULL_UNSUPPORTED');
            return;
        }
        if (value !== null && typeof value === 'number') {
            const error = exactNumber(this.nodes.get(from)!, value, integer || (field?.kind === 'number' && field.integer));
            if (error) {
                this.mark(from, 'error', [dest], error);
                return;
            }
        }
        if (!field || !fits(value, field)) {
            this.mark(from, 'error', [dest], value === null ? 'TYPE_NULL_UNSUPPORTED' : typeof value === typeof at(this.candidate, target) ? 'TARGET_CONSTRAINT' : 'TYPE_MISMATCH');
            return;
        }
        put(this.candidate, target, value);
        if (Array.isArray(value)) {
            if (new Set(value).size !== value.length && value.every(v => typeof v === 'string')) {
                this.mark(from, 'error', [dest], 'TARGET_CONSTRAINT');
                return;
            }
            if (value.length === 0)
                this.mark(from, 'mapped', [dest]);
            else
                for (let i = 0; i < value.length; i++)
                    this.mark(from + '/' + i, 'mapped', [dest + '/' + i]);
        }
        else
            this.mark(from, 'mapped', [dest]);
    }
    container(p: string, kind: 'object' | 'array'): boolean {
        if (!this.has(p))
            return false;
        const value = this.value(p);
        if (kind === 'object' ? object(value) : Array.isArray(value)) {
            if (Object.keys(value as object).length === 0)
                this.mark(p, 'preserved', [], 'EMPTY_SOURCE_CONTAINER');
            return true;
        }
        this.mark(p, 'error', [], value === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
        return false;
    }
    ugcTags(p: string, target: Path, alternate: string): void {
        if (!this.has(p)) return;
        const dest = pointer(target);
        if (this.has(alternate)) {
            this.mark(p, 'error', [dest], 'ALIAS_CONFLICT');
            this.mark(alternate, 'error', [dest], 'ALIAS_CONFLICT');
            return;
        }
        if (!this.container(p, 'array')) return;
        const items = this.value(p) as unknown[], field = fieldAt(target, this.candidate);
        if (!field || field.kind !== 'array') { this.mark(p, 'error', [dest], 'TARGET_CONSTRAINT'); return; }
        if (!items.length) { put(this.candidate, target, []); this.mark(p, 'mapped', [dest]); return; }
        const labels: string[] = [], seen = new Map<string,string>();
        for (let i=0;i<items.length;i++) {
            const row=p+'/'+i, item=items[i];
            if (!this.container(row, 'object')) continue;
            const tag=item as ObjectValue, hasKind=Object.hasOwn(tag,'kind'), hasId=Object.hasOwn(tag,'id');
            const id=tag.id, presentId=hasId&&id!==null&&id!=='', idValid=typeof id==='string'||(typeof id==='number'&&Number.isFinite(id));
            const kind=hasKind?tag.kind:presentId?'dictionary':'custom';
            if ((kind!=='dictionary'&&kind!=='custom')||(kind==='dictionary'&&(!presentId||!idValid))||(kind==='custom'&&hasKind&&hasId)||(!hasKind&&presentId&&!idValid)||!fits(tag.label,field.item)) {
                this.mark(row,'error',[dest+'/'+i],'TARGET_CONSTRAINT'); continue;
            }
            const label=tag.label as string, labelPath=row+'/label', previous=seen.get(label);
            if (previous) { this.mark(previous,'error',[dest],'TARGET_CONSTRAINT'); this.mark(labelPath,'error',[dest],'TARGET_CONSTRAINT'); }
            else seen.set(label,labelPath);
            labels.push(label); this.mark(labelPath,'mapped',[dest+'/'+(labels.length-1)]);
            if (hasKind) this.mark(row+'/kind','preserved',[],'SOURCE_IDENTIFIER_ONLY');
            if (hasId) this.mark(row+'/id','preserved',[],'SOURCE_IDENTIFIER_ONLY');
        }
        if (items.length>field.maximum) this.mark(p,'error',[dest],'TARGET_CONSTRAINT');
        put(this.candidate,target,labels);
    }
    aliases(sources: readonly string[], target: Path, nullableFallback = false): string | null {
        const present = sources.filter(s => this.has(s));
        if (!present.length)
            return null;
        const active = nullableFallback ? present.filter(s => this.value(s) !== null) : present;
        if (nullableFallback)
            for (const p of present.filter(s => this.value(s) === null))
                this.mark(p, 'preserved', [pointer(target)], 'EMPTY_VALUE_PRESERVED');
        if (active.length === 0) {
            this.copy(present[0]!, target);
            return null;
        }
        const signature = (p: string): string => { const value = this.value(p), node = this.nodes.get(p)!; if (node.kind === 'number')
            return 'number:' + (decimalIdentity(node.numberToken!) ?? node.numberToken); if (value === null || typeof value !== 'object')
            return node.kind + ':' + JSON.stringify(value); if (Array.isArray(value))
            return '[' + value.map((_, i) => signature(p + '/' + i)).join(',') + ']'; return '{' + Object.keys(value).sort(scalarCompare).map(k => JSON.stringify(k) + ':' + signature(p + '/' + escape(k))).join(',') + '}'; };
        const first = active[0]!;
        if (active.some(p => signature(p) !== signature(first))) {
            for (const p of active)
                this.mark(p, 'error', [pointer(target)], 'ALIAS_CONFLICT');
            return null;
        }
        return first;
    }
    mirror(from: string, to: string): void {
        for (const [p, f] of [...this.findings]) {
            if (!beneath(p, from))
                continue;
            const dest = to + p.slice(from.length);
            if (this.findings.has(dest))
                this.findings.set(dest, { ...this.findings.get(dest)!, disposition: f.disposition, targets: [...f.targets], code: f.code });
        }
    }
    material(p: string, kind: 'image' | 'video' | 'audio'): string | null {
        if (!this.has(p))
            return null;
        const value = this.value(p);
        if (value === '') {
            this.mark(p, 'preserved', [], 'EMPTY_VALUE_PRESERVED');
            return null;
        }
        if (typeof value !== 'string') {
            this.mark(p, 'error', [], value === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
            return null;
        }
        // The canonical validator owns the URL grammar. A temporary complete card isolates it.
        const probe = createDreamEchoCharacterBasePresetV1() as Mutable<CharacterAssetDefinitionV3>;
        probe.displayName = 'URL validation';
        probe.publicDescription = 'URL validation';
        probe.media.materials = [{ key: 'url_probe', kind, label: '', locator: { kind: 'https_url', url: value } }];
        try {
            validateCharacterAssetDefinition(probe);
        }
        catch {
            this.mark(p, 'unsupported', [], 'HTTPS_LOCATOR_UNSUPPORTED');
            return null;
        }
        const key = this.materialKeys.get(p)!;
        const index = this.candidate.media.materials.length;
        this.candidate.media.materials.push({ key, kind, label: '', locator: { kind: 'https_url', url: value } });
        this.mark(p, 'mapped', ['/media/materials/' + index + '/locator/url']);
        return key;
    }
    linkMaterial(p: string, kind: 'image' | 'video' | 'audio', target: Path): string | null { const key = this.material(p, kind); if (key !== null) {
        put(this.candidate, target, key);
        this.mark(p, 'mapped', [...(this.findings.get(p)?.targets ?? []), pointer(target)]);
    } return key; }
    materials(p: string, kind: 'image' | 'video' | 'audio', target: Path, maximum: number): void {
        if (!this.container(p, 'array'))
            return;
        const items = this.value(p) as unknown[];
        if (items.length === 0) {
            put(this.candidate, target, []);
            this.mark(p, 'mapped', [pointer(target)]);
            return;
        }
        const keys: string[] = [];
        for (let i = 0; i < items.length; i++) {
            const source = p + '/' + i, key = this.material(source, kind);
            if (key !== null) {
                keys.push(key);
                this.mark(source, 'mapped', [...(this.findings.get(source)?.targets ?? []), pointer([...target, keys.length - 1])]);
            }
        }
        put(this.candidate, target, keys);
        if (items.length > maximum)
            this.mark(p, 'error', [pointer(target)], 'TARGET_CONSTRAINT');
    }
    opening(p: string): void {
        if (!this.has(p))
            return;
        const value = this.value(p);
        if (value === '') {
            this.candidate.portrayal.openings = [];
            this.candidate.portrayal.defaultOpeningKey = null;
            this.mark(p, 'preserved', ['/portrayal/openings', '/portrayal/defaultOpeningKey'], 'EMPTY_VALUE_PRESERVED');
            return;
        }
        if (typeof value !== 'string') {
            this.mark(p, 'error', ['/portrayal/openings'], value === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
            return;
        }
        this.candidate.portrayal.openings = [{ key: 'import_opening_0', label: '', message: value }];
        this.candidate.portrayal.defaultOpeningKey = 'import_opening_0';
        this.mark(p, 'mapped', ['/portrayal/openings/0/message']);
        if (!fits(value, { kind: 'text', label: 'Welcome message', minimum: 1, maximum: 2000, multiline: true }))
            this.mark(p, 'error', ['/portrayal/openings/0/message'], 'TARGET_CONSTRAINT');
    }
    entries(p: string, kind: 'dialogue' | 'lore', flatDialogue = false, ugcDialogue = false): void {
        if (!this.container(p, 'array'))
            return;
        const items = this.value(p) as unknown[], target = kind === 'lore' ? ['knowledge', 'entries'] : ['portrayal', 'dialogueExamples'], dest = pointer(target), output: unknown[] = [];
        if (items.length === 0) {
            put(this.candidate, target, []);
            this.mark(p, 'mapped', [dest]);
            return;
        }
        const fields = kind === 'lore' ? ['keyword', 'content'] : ugcDialogue ? ['user', 'role'] : flatDialogue ? ['user', 'assistant'] : ['userText', 'characterText'];
        for (let i = 0; i < items.length; i++) {
            const row = p + '/' + i, item = items[i];
            if (!this.container(row, 'object'))
                continue;
            if (ugcDialogue && ['userText','characterText','assistant'].some(name => Object.hasOwn(item as object, name))) {
                this.mark(row, 'error', [dest + '/' + output.length], 'FORMAT_AMBIGUOUS');
                continue;
            }
            const names = kind === 'lore' ? ['keyword', 'content'] : ['userText', 'characterText'], entry: ObjectValue = { key: 'import_' + kind + '_' + i };
            let missing = false;
            for (let n = 0; n < fields.length; n++) {
                const name = fields[n]!, to = names[n]!, source = row + '/' + name;
                if (!Object.hasOwn(item as object, name)) {
                    missing = true;
                    continue;
                }
                entry[to] = (item as ObjectValue)[name];
                const maximum = kind === 'lore' ? (n === 0 ? 256 : 4000) : (n === 0 ? 2000 : 4000);
                if (!fits(entry[to], { kind: 'text', label: 'Authored value', minimum: 1, maximum, multiline: kind !== 'lore' || n > 0 }))
                    this.mark(source, 'error', [dest + '/' + output.length + '/' + to], entry[to] === null ? 'TYPE_NULL_UNSUPPORTED' : 'TARGET_CONSTRAINT');
                else
                    this.mark(source, 'mapped', [dest + '/' + output.length + '/' + to]);
            }
            if (missing)
                this.mark(row, 'error', [dest + '/' + output.length], 'TARGET_CONSTRAINT');
            output.push(entry);
        }
        put(this.candidate, target, output);
        if (items.length > (kind === 'lore' ? (this.candidate.schemaVersion==='5'?200:64) : 32))
            this.mark(p, 'error', [dest], 'TARGET_CONSTRAINT');
    }
    variants(p: string): void {
        if (!this.container(p, 'object'))
            return;
        const value = this.value(p) as ObjectValue, entries = Object.entries(value).sort(([a], [b]) => scalarCompare(a, b));
        this.candidate.creation.image.stylePromptVariants = entries.map(([styleKey, prompt]) => ({ styleKey, prompt: prompt as string }));
        if (!entries.length)
            this.mark(p, 'mapped', ['/creation/image/stylePromptVariants']);
        for (let i = 0; i < entries.length; i++) {
            const [styleKey, prompt] = entries[i]!, from = p + '/' + escape(styleKey), targets = ['/creation/image/stylePromptVariants/' + i + '/styleKey', '/creation/image/stylePromptVariants/' + i + '/prompt'];
            if (!fits(styleKey, { kind: 'text', label: 'Literal style key', minimum: 0, maximum: 256, multiline: false }) || !fits(prompt, { kind: 'text', label: 'Image prompt', minimum: 0, maximum: 20000, multiline: true }))
                this.mark(from, 'error', targets, prompt === null ? 'TYPE_NULL_UNSUPPORTED' : 'TARGET_CONSTRAINT');
            else
                this.mark(from, 'mapped', targets);
        }
        if (entries.length > 64)
            this.mark(p, 'error', ['/creation/image/stylePromptVariants'], 'TARGET_CONSTRAINT');
    }
    dynamic(p: string): void {
        if (!this.container(p, 'object'))
            return;
        const value = this.value(p) as ObjectValue, target = ['media', 'voice', 'dynamicSpeed'], dest = pointer(target), offsets = ['angry', 'excited', 'teasing', 'daily', 'shy', 'gentle', 'storytelling', 'whisper'];
        const allowed = ['enabled', 'min', 'max', 'emotionOffsets'];
        for (const key of Object.keys(value))
            if (!allowed.includes(key))
                this.mark(p + '/' + escape(key), 'error', [dest], 'TARGET_CONSTRAINT');
        if (!allowed.every(k => Object.hasOwn(value, k)) || !object(value.emotionOffsets) || !offsets.every(k => Object.hasOwn(value.emotionOffsets as object, k))) {
            this.mark(p, 'error', [dest], 'TARGET_CONSTRAINT');
            return;
        }
        const mapped = { enabled: value.enabled, minimum: value.min, maximum: value.max, emotionOffsets: structuredClone(value.emotionOffsets) };
        put(this.candidate, target, mapped);
        const leaves = [['enabled', 'enabled'], ['min', 'minimum'], ['max', 'maximum'], ...Object.keys(value.emotionOffsets).map(k => ['emotionOffsets/' + escape(k), 'emotionOffsets/' + escape(k)])];
        for (const [from, to] of leaves) {
            const source = p + '/' + from, targetPointer = dest + '/' + to, node = this.nodes.get(source)!, item = this.value(source);
            if (!node)
                continue;
            const field = fieldAt(parts(targetPointer), this.candidate);
            const numberError = node.kind === 'number' ? exactNumber(node, item) : null;
            if (numberError || !field || !fits(item, field))
                this.mark(source, 'error', [targetPointer], numberError ?? (item === null ? 'TYPE_NULL_UNSUPPORTED' : 'TARGET_CONSTRAINT'));
            else
                this.mark(source, 'mapped', [targetPointer]);
        }
        if (!fits(mapped, fieldAt(target, this.candidate)!) || typeof value.min !== 'number' || typeof value.max !== 'number' || value.min > value.max)
            this.mark(p, 'error', [dest], 'TARGET_CONSTRAINT');
    }
    model(p: string, kind: 'image' | 'motion'): void {
        const prefix = kind === 'image' ? 'image' : 'video', provider = p + '/' + prefix + 'Provider', model = p + '/' + prefix + 'ModelId', catalogue = p + '/catalog' + (kind === 'image' ? 'Image' : 'Video') + 'ModelId', dest = '/creation/' + kind + '/model';
        if (this.has(catalogue))
            this.mark(catalogue, 'preserved', [], 'SOURCE_IDENTIFIER_ONLY');
        const present = [provider, model].filter(s => this.has(s));
        if (!present.length)
            return;
        if (present.length !== 2 || typeof this.value(provider) !== 'string' || typeof this.value(model) !== 'string') {
            for (const source of present)
                this.mark(source, 'preserved', [dest], 'INCOMPLETE_PROVIDER_DECLARATION');
            return;
        }
        put(this.candidate, ['creation', kind, 'model'], { provider: this.value(provider), catalogueKey: '', model: this.value(model) });
        for (const [source, field] of [[provider, 'provider'], [model, 'model']]) {
            const target = dest + '/' + field, value = this.value(source!);
            if (!fits(value, fieldAt(parts(target), this.candidate)!))
                this.mark(source!, 'error', [target], 'TARGET_CONSTRAINT');
            else
                this.mark(source!, 'mapped', [target]);
        }
    }
    voiceBinding(p: string, clonePointer: string, withLanguage: boolean): void {
        const dest = '/media/voice/binding', provider = p + '/provider', key = p + '/voiceKey', option = p + '/optionKey', language = p + '/voiceLanguage', source = p + '/source', id = p + '/catalogVoiceId';
        if (this.has(id))
            this.mark(id, 'preserved', [], 'SOURCE_IDENTIFIER_ONLY');
        const declaration = [provider, key, option, ...(withLanguage ? [language] : [])].filter(s => this.has(s));
        for (const from of declaration)
            if (typeof this.value(from) !== 'string')
                this.mark(from, 'error', [dest], this.value(from) === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
        if (this.has(source)) {
            const mode = this.value(source);
            if (mode === 'clone') {
                for (const from of declaration)
                    this.mark(from, 'preserved', [], 'SOURCE_IDENTIFIER_ONLY');
                const material = this.candidate.creation.voiceClone.sourceMaterialKeys[0];
                if (material) {
                    this.candidate.media.voice.binding = { kind: 'clone_material', materialKey: material, label: '' };
                    this.mark(source, 'mapped', [dest + '/kind']);
                    const prior = this.findings.get(clonePointer);
                    this.mark(clonePointer, 'mapped', [...(prior?.targets ?? []), dest + '/materialKey']);
                }
                else
                    this.mark(source, 'preserved', [dest], 'INCOMPLETE_PROVIDER_DECLARATION');
                return;
            }
            if (mode !== 'official') {
                this.mark(source, typeof mode === 'string' ? 'preserved' : 'error', [dest], typeof mode === 'string' ? 'INCOMPLETE_PROVIDER_DECLARATION' : mode === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
                for (const from of declaration)
                    this.mark(from, 'preserved', [dest], 'INCOMPLETE_PROVIDER_DECLARATION');
                return;
            }
        }
        if (this.has(provider) && this.has(key) && typeof this.value(provider) === 'string' && !blank.test(this.value(provider) as string) && typeof this.value(key) === 'string') {
            const binding = { kind: 'provider_declaration', provider: this.value(provider) as string, catalogueKey: this.has(option) ? this.value(option) : '', voiceKey: this.value(key), label: '', language: withLanguage && this.has(language) ? this.value(language) : '' };
            put(this.candidate, ['media', 'voice', 'binding'], binding);
            for (const [from, to] of [[provider, 'provider'], [key, 'voiceKey'], [option, 'catalogueKey'], ...(withLanguage ? [[language, 'language']] : [])])
                if (this.has(from!)) {
                    const target = dest + '/' + to, value = this.value(from!);
                    if (!fits(value, fieldAt(parts(target), this.candidate)!))
                        this.mark(from!, 'error', [target], value === null ? 'TYPE_NULL_UNSUPPORTED' : 'TARGET_CONSTRAINT');
                    else
                        this.mark(from!, 'mapped', [target]);
                }
            if (this.has(source))
                this.mark(source, 'mapped', [dest + '/kind']);
            return;
        }
        if (declaration.length)
            for (const from of declaration)
                this.mark(from, 'preserved', [dest], 'INCOMPLETE_PROVIDER_DECLARATION');
        if (this.has(source))
            this.mark(source, 'preserved', [dest], 'INCOMPLETE_PROVIDER_DECLARATION');
    }
    cloneCandidates(p: string): void {
        if (!this.container(p, 'array'))
            return;
        const value = this.value(p) as unknown[], output: Mutable<CharacterAssetDefinitionV3['creation']['voiceClone']['candidates']> = [];
        if (!value.length)
            this.mark(p, 'mapped', ['/creation/voiceClone/candidates']);
        for (let i = 0; i < value.length; i++) {
            const row = p + '/' + i, item = value[i];
            if (!this.container(row, 'object'))
                continue;
            const dest = '/creation/voiceClone/candidates/' + output.length;
            if (!object(item) || typeof item.provider !== 'string' || blank.test(item.provider) || typeof item.voiceKey !== 'string' || typeof item.label !== 'string' || !Object.hasOwn(item, 'sampleUrl')) {
                this.mark(row, 'error', [dest], 'INCOMPLETE_PROVIDER_DECLARATION');
                continue;
            }
            const sample = this.material(row + '/sampleUrl', 'audio'), entry = { key: 'import_clone_' + i, label: item.label, binding: { kind: 'provider_declaration' as const, provider: item.provider, catalogueKey: '', voiceKey: item.voiceKey, label: '', language: '' }, sampleMaterialKey: sample };
            output.push(entry);
            for (const [name, to] of [['provider', 'binding/provider'], ['voiceKey', 'binding/voiceKey'], ['label', 'label']])
                this.mark(row + '/' + name, 'mapped', [dest + '/' + to]);
            if (sample)
                this.mark(row + '/sampleUrl', 'mapped', [...(this.findings.get(row + '/sampleUrl')?.targets ?? []), dest + '/sampleMaterialKey']);
            if (!fits(entry, fieldAt(['creation', 'voiceClone', 'candidates'], this.candidate)!.kind === 'array' ? (fieldAt(['creation', 'voiceClone', 'candidates'], this.candidate) as Extract<CardField, {
                kind: 'array';
            }>).item : fieldAt(['creation', 'voiceClone', 'candidates'], this.candidate)!))
                this.mark(row, 'error', [dest], 'TARGET_CONSTRAINT');
        }
        this.candidate.creation.voiceClone.candidates = output;
        if (value.length > 16)
            this.mark(p, 'error', ['/creation/voiceClone/candidates'], 'TARGET_CONSTRAINT');
    }
    audition(p: string, scenario: 'opening' | 'care' | 'tease'): void {
        if (!this.has(p))
            return;
        const value = this.value(p);
        if (typeof value !== 'string') {
            this.mark(p, 'error', ['/creation/auditions'], value === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
            return;
        }
        const index = this.candidate.creation.auditions.length;
        this.candidate.creation.auditions.push({ key: 'import_audition_' + index, scenario, openingKey: scenario === 'opening' ? this.candidate.portrayal.defaultOpeningKey : null, binding: null, text: value, language: '', style: '', speed: null, candidateMaterialKey: null });
        this.mark(p, 'mapped', ['/creation/auditions/' + index + '/text']);
        if (!fits(value, { kind: 'text', label: 'Audition text', minimum: 0, maximum: 20000, multiline: true }))
            this.mark(p, 'error', ['/creation/auditions/' + index + '/text'], 'TARGET_CONSTRAINT');
    }
    samples(items: readonly {
        url: string;
        type: string;
        typePointer?: string;
    }[], defaultPointer: string | null, standalonePointer: string | null): void {
        const samples = this.candidate.media.voice.samples;
        const scenarioFor = (type: string): 'opening' | 'care' | 'tease' | 'custom' => type === 'opening' || type === 'care' || type === 'tease' ? type : 'custom';
        const add = (item: {
            url: string;
            type: string;
            typePointer?: string;
        }): string | null => {
            if (!this.has(item.url))
                return null;
            const scenario = scenarioFor(item.type);
            // A new scenario requires a separate author choice. Excluding its source findings
            // must not leave the proposed custom scenario hidden inside the adopted card.
            if (scenario === 'custom' && item.typePointer) {
                this.mark(item.typePointer, 'unsupported', [], 'CUSTOM_SAMPLE_REQUIRES_CHOICE');
                this.mark(item.url, 'unsupported', [], 'CUSTOM_SAMPLE_REQUIRES_CHOICE');
                return null;
            }
            const material = this.material(item.url, 'audio');
            if (!material)
                return null;
            const index = samples.length, key = 'import_sample_' + index, label = scenario === 'custom' ? item.type : '';
            samples.push({ key, scenario, openingKey: scenario === 'opening' ? this.candidate.portrayal.defaultOpeningKey : null, label, materialKey: material });
            this.mark(item.url, 'mapped', [...(this.findings.get(item.url)?.targets ?? []), '/media/voice/samples/' + index + '/materialKey']);
            if (scenario === 'opening' && this.candidate.portrayal.defaultOpeningKey === null && this.findings.get(item.url)?.disposition !== 'error')
                this.mark(item.url, 'error', ['/media/voice/samples/' + index + '/openingKey'], 'REFERENCE_TARGET_MISSING');
            if (item.typePointer) {
                if (scenario === 'custom')
                    this.mark(item.typePointer, 'unsupported', [], 'CUSTOM_SAMPLE_REQUIRES_CHOICE');
                else
                    this.mark(item.typePointer, 'mapped', ['/media/voice/samples/' + index + '/scenario']);
            }
            if (!fits(label, { kind: 'text', label: 'Sample label', minimum: 0, maximum: 100, multiline: false }))
                this.mark(item.typePointer ?? item.url, 'error', ['/media/voice/samples/' + index + '/label'], 'TARGET_CONSTRAINT');
            return key;
        };
        const openings = items.filter(item => item.type === 'opening' && this.has(item.url) && this.value(item.url) !== '');
        if (openings.length > 1) {
            const first = this.value(openings[0]!.url);
            if (openings.some(item => this.value(item.url) !== first))
                for (const item of openings)
                    this.mark(item.url, 'error', ['/media/voice/samples'], 'ALIAS_CONFLICT');
        }
        // All source occurrences remain independent declarations; a default may only identify one sample.
        for (const item of items)
            add(item);
        let selected: string | null = null;
        if (standalonePointer && this.has(standalonePointer) && this.value(standalonePointer) !== '') {
            const url = this.value(standalonePointer), matching = samples.filter(s => this.candidate.media.materials.find(m => m.key === s.materialKey)?.locator.kind === 'https_url' && (this.candidate.media.materials.find(m => m.key === s.materialKey)!.locator as {
                url: string;
            }).url === url);
            if (matching.length === 1) {
                selected = matching[0]!.key;
                this.mark(standalonePointer, 'mapped', ['/media/voice/defaultSampleKey']);
            }
            else if (matching.length > 1)
                this.mark(standalonePointer, 'error', ['/media/voice/defaultSampleKey'], 'DEFAULT_SAMPLE_AMBIGUOUS');
            else {
                selected = add({ url: standalonePointer, type: '' });
                if (selected)
                    this.mark(standalonePointer, 'mapped', [...(this.findings.get(standalonePointer)?.targets ?? []), '/media/voice/defaultSampleKey']);
            }
        }
        else if (standalonePointer && this.has(standalonePointer))
            this.mark(standalonePointer, 'preserved', [], 'EMPTY_VALUE_PRESERVED');
        if (defaultPointer && this.has(defaultPointer)) {
            const requested = this.value(defaultPointer);
            if (typeof requested !== 'string')
                this.mark(defaultPointer, 'error', ['/media/voice/defaultSampleKey'], requested === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
            else {
                const keys = items.filter(item => item.type === requested).flatMap(item => samples.filter(s => { const m = this.candidate.media.materials.find(material => material.key === s.materialKey); return m?.locator.kind === 'https_url' && m.locator.url === this.value(item.url) && s.scenario === scenarioFor(item.type); }).map(s => s.key));
                const unique = [...new Set(keys)];
                if (unique.length !== 1)
                    this.mark(defaultPointer, 'error', ['/media/voice/defaultSampleKey'], unique.length ? 'DEFAULT_SAMPLE_AMBIGUOUS' : 'DEFAULT_SAMPLE_NOT_FOUND');
                else if (selected !== null && selected !== unique[0])
                    this.mark(defaultPointer, 'error', ['/media/voice/defaultSampleKey'], 'ALIAS_CONFLICT');
                else {
                    selected = unique[0]!;
                    this.mark(defaultPointer, 'mapped', ['/media/voice/defaultSampleKey']);
                }
            }
        }
        this.candidate.media.voice.defaultSampleKey = selected;
        if (samples.length && selected === null && !this.findingsHasDefaultError())
            this.diagnostic('DEFAULT_SAMPLE_AMBIGUOUS', ['/media/voice/defaultSampleKey']);
        if (samples.length > 16)
            for (const item of items)
                this.mark(item.url, 'error', ['/media/voice/samples'], 'TARGET_CONSTRAINT');
    }
    findingsHasDefaultError(): boolean { return [...this.findings.values()].some(f => f.disposition === 'error' && f.targets.includes('/media/voice/defaultSampleKey')); }
}
function usage(c: Conversion, p: string): void { if (!c.has(p))
    return; const value = c.value(p), mapping: Record<string, string> = { single: 'conversation', theater: 'interactive_story', both: 'both' }; if (typeof value === 'string' && Object.hasOwn(mapping, value)) {
    c.candidate.distribution.usageScope = mapping[value] as CharacterAssetDefinitionV3['distribution']['usageScope'];
    c.mark(p, 'mapped', ['/distribution/usageScope']);
}
else
    c.mark(p, 'preserved', [], 'USAGE_SCOPE_UNSUPPORTED'); }
function visibility(c: Conversion, p: string): void { if (!c.has(p))
    return; if (c.value(p) === 'private') {
    c.candidate.distribution.plannedVisibility = 'private';
    c.mark(p, 'mapped', ['/distribution/plannedVisibility']);
}
else
    c.mark(p, 'preserved', [], 'VISIBILITY_INTENT_ONLY'); }
function referenceSlots(c: Conversion, prefix: string, flat: boolean): void {
    const slots = flat ? '/image_ref_slots' : null, single = flat ? '/reference_url' : prefix + '/referenceUrl', second = flat ? null : prefix + '/referenceUrl2';
    const sources: string[][] = [];
    if (slots && c.container(slots, 'array')) {
        const values = c.value(slots) as unknown[];
        for (let i = 0; i < values.length; i++)
            sources[i] = [slots + '/' + i];
        if (values.length === 0)
            c.mark(slots, 'mapped', ['/creation/image/referenceMaterialKeys']);
        if (values.length > 8)
            c.mark(slots, 'error', ['/creation/image/referenceMaterialKeys'], 'TARGET_CONSTRAINT');
    }
    for (const [index, p] of [[0, single], [1, second]] as const)
        if (p && c.has(p)) {
            if (!sources[index])
                sources[index] = [];
            sources[index]!.push(p);
        }
    const keys: string[] = [];
    for (let i = 0; i < sources.length; i++) {
        const aliases = sources[i];
        if (!aliases?.length)
            continue;
        const first = c.aliases(aliases, ['creation', 'image', 'referenceMaterialKeys', i]);
        if (first === null)
            continue;
        if (c.value(first) === '') {
            const laterPopulated = sources.slice(i + 1).some(group => group?.some(p => c.value(p) !== ''));
            if (laterPopulated || (slots && aliases.some(p => p.startsWith(slots + '/'))))
                for (const p of aliases)
                    c.mark(p, 'error', ['/creation/image/referenceMaterialKeys/' + i], 'REFERENCE_SLOT_EMPTY');
            else
                for (const p of aliases)
                    c.mark(p, 'preserved', [], 'EMPTY_VALUE_PRESERVED');
            continue;
        }
        const key = c.material(first, 'image');
        if (key) {
            keys.push(key);
            c.mark(first, 'mapped', [...(c.findings.get(first)?.targets ?? []), '/creation/image/referenceMaterialKeys/' + (keys.length - 1)]);
        }
        for (const alias of aliases.filter(p => p !== first))
            c.mirror(first, alias);
    }
    c.candidate.creation.image.referenceMaterialKeys = keys;
}
function nestedMedia(c: Conversion, jtgo: boolean): void {
    if (c.container('/image', 'object')) {
        for (const [from, to] of [['prompt', ['creation', 'image', 'prompt']], ['motionPrompt', ['creation', 'motion', 'prompt']]] as [
            string,
            Path
        ][])
            c.copy('/image/' + from, to);
        if (jtgo) {
            c.model('/image', 'image');
            c.model('/image', 'motion');
            // JTGO uses integer zero for an unset duration (and omits it in Go JSON).
            // Preserve the original token in the source report; do not invent a duration.
            if (c.nodes.get('/image/videoDurationSeconds')?.numberToken === '0')
                c.mark('/image/videoDurationSeconds', 'mapped', ['/creation/motion/durationSeconds']);
            else
                c.copy('/image/videoDurationSeconds', ['creation', 'motion', 'durationSeconds'], true);
            for (const key of ['optionKey', 'styleKey', 'modelKey'])
                if (c.has('/image/' + key))
                    c.mark('/image/' + key, 'preserved', [], 'SOURCE_IDENTIFIER_ONLY');
        }
        else {
            c.copy('/image/styleKey', ['creation', 'image', 'styleLabel']);
            for (const key of ['mainAssetId', 'liveAssetId', 'optionKey', 'modelKey'])
                if (c.has('/image/' + key))
                    c.mark('/image/' + key, 'preserved', [], 'SOURCE_IDENTIFIER_ONLY');
        }
        c.linkMaterial('/image/mainImageUrl', 'image', ['media', 'portraitMaterialKey']);
        c.linkMaterial('/image/inputMainImageUrl', 'image', ['creation', 'image', 'inputMaterialKey']);
        c.linkMaterial('/image/videoUrl', 'video', ['media', 'motionMaterialKey']);
        referenceSlots(c, '/image', false);
        c.materials('/image/candidates', 'image', ['creation', 'image', 'candidateMaterialKeys'], 32);
        c.materials('/image/videoCandidates', 'video', ['creation', 'motion', 'candidateMaterialKeys'], 16);
        c.materials('/image/motionReferenceUrls', 'image', ['creation', 'motion', 'referenceMaterialKeys'], 3);
    }
    if (c.container('/voice', 'object')) {
        if (jtgo)
            c.copy('/voice/characteristics', ['media', 'voice', 'characteristics']);
        else {
            c.copy('/voice/ttsStyle', ['media', 'voice', 'ttsStyle']);
            c.copy('/voice/speed', ['media', 'voice', 'speed']);
            if (c.has('/voice/dynamicSpeed'))
                c.dynamic('/voice/dynamicSpeed');
        }
        c.copy('/voice/languageOptionKey', ['media', 'voice', 'auditionLanguageKey']);
        const clone = c.material('/voice/cloneSourceUrl', 'audio');
        if (clone) {
            c.candidate.creation.voiceClone.sourceMaterialKeys = [clone];
            c.mark('/voice/cloneSourceUrl', 'mapped', [...(c.findings.get('/voice/cloneSourceUrl')?.targets ?? []), '/creation/voiceClone/sourceMaterialKeys/0']);
        }
        c.voiceBinding('/voice', '/voice/cloneSourceUrl', jtgo);
        c.cloneCandidates('/voice/cloneCandidates');
        for (const [name, scenario] of [['previewText', 'opening'], ['careText', 'care'], ['teaseText', 'tease']] as const)
            c.audition('/voice/' + name, scenario);
        const samples = [{ url: '/voice/openingAudioUrl', type: 'opening' }, { url: '/voice/careAudioUrl', type: 'care' }, { url: '/voice/teaseAudioUrl', type: 'tease' }];
        c.samples(samples, null, '/voice/sampleUrl');
        for (const key of ['clonedVoiceId', 'openingAudioAssetId'])
            if (c.has('/voice/' + key))
                c.mark('/voice/' + key, 'preserved', [], 'SOURCE_IDENTIFIER_ONLY');
    }
}
function flatMedia(c: Conversion): void {
    c.linkMaterial('/avatar_url', 'image', ['media', 'portraitMaterialKey']);
    c.linkMaterial('/live_image_url', 'video', ['media', 'motionMaterialKey']);
    referenceSlots(c, '', true);
    c.materials('/diff_images', 'image', ['creation', 'image', 'candidateMaterialKeys'], 32);
    c.materials('/video_ref_slots', 'image', ['creation', 'motion', 'referenceMaterialKeys'], 3);
    const clone = c.material('/voice_clone_url', 'audio');
    if (clone) {
        c.candidate.creation.voiceClone.sourceMaterialKeys = [clone];
        c.mark('/voice_clone_url', 'mapped', [...(c.findings.get('/voice_clone_url')?.targets ?? []), '/creation/voiceClone/sourceMaterialKeys/0']);
        if (c.value('/voice_source') === 'clone') {
            c.candidate.media.voice.binding = { kind: 'clone_material', materialKey: clone, label: '' };
            c.mark('/voice_source', 'mapped', ['/media/voice/binding/kind']);
            c.mark('/voice_clone_url', 'mapped', [...(c.findings.get('/voice_clone_url')?.targets ?? []), '/media/voice/binding/materialKey']);
        }
    }
    for (const p of ['/voice_source', '/voice_id'])
        if (c.has(p) && c.findings.get(p)?.disposition !== 'mapped') {
            const value = c.value(p);
            c.mark(p, typeof value === 'string' ? 'preserved' : 'error', [], typeof value === 'string' ? 'INCOMPLETE_PROVIDER_DECLARATION' : value === null ? 'TYPE_NULL_UNSUPPORTED' : 'TYPE_MISMATCH');
        }
    for (const [name, scenario] of [['tts_sample_text', 'opening'], ['care_line', 'care'], ['tease_line', 'tease']] as const)
        c.audition('/' + name, scenario);
    if (c.has('/voice'))
        c.container('/voice', 'object');
    c.copy('/voice/languageOptionKey', ['media', 'voice', 'auditionLanguageKey']);
    const speed = c.aliases(['/speed', '/voice_speed', '/voice/speed'], ['media', 'voice', 'speed'], true);
    if (speed) {
        c.copy(speed, ['media', 'voice', 'speed']);
        for (const p of ['/speed', '/voice_speed', '/voice/speed'])
            if (c.has(p) && c.value(p) !== null && p !== speed)
                c.mirror(speed, p);
    }
    const style = c.aliases(['/tts_style', '/voice/ttsStyle'], ['media', 'voice', 'ttsStyle']);
    if (style) {
        c.copy(style, ['media', 'voice', 'ttsStyle']);
        for (const p of ['/tts_style', '/voice/ttsStyle'])
            if (c.has(p) && p !== style)
                c.mirror(style, p);
    }
    const dynamic = c.aliases(['/dynamic_speed', '/voice/dynamicSpeed'], ['media', 'voice', 'dynamicSpeed']);
    if (dynamic) {
        c.dynamic(dynamic);
        for (const p of ['/dynamic_speed', '/voice/dynamicSpeed'])
            if (c.has(p) && p !== dynamic)
                c.mirror(dynamic, p);
    }
    const samples: {
        url: string;
        type: string;
        typePointer?: string;
    }[] = [{ url: '/opening_audio_url', type: 'opening' }];
    if (c.container('/voice_samples', 'array')) {
        const values = c.value('/voice_samples') as unknown[];
        if (!values.length)
            c.mark('/voice_samples', 'mapped', ['/media/voice/samples']);
        for (let i = 0; i < values.length; i++) {
            const p = '/voice_samples/' + i;
            if (!c.container(p, 'object'))
                continue;
            const value = values[i] as ObjectValue;
            if (typeof value.type !== 'string' || !Object.hasOwn(value, 'url')) {
                c.mark(p, 'error', ['/media/voice/samples'], 'TARGET_CONSTRAINT');
                continue;
            }
            samples.push({ url: p + '/url', type: value.type, typePointer: p + '/type' });
        }
    }
    c.samples(samples, '/default_sample', null);
}
function native(c: Conversion): CharacterImportCandidate | null {
    let validated;
    try {
        validated = validateCharacterAssetDefinition(c.document.value);
    }
    catch {
        const version = at(c.document.value, ['schemaVersion']);
        for (const f of c.findings.values())
            if (f.pointer === '/schemaVersion')
                c.mark(f.pointer, version === '2' || version === '3'||version==='4'||version==='5' ? 'mapped' : 'error', ['/schemaVersion'], 'TARGET_CONSTRAINT');
        for (const p of c.findings.keys())
            if (p !== '' && fieldAt(parts(p), c.document.value))
                c.mark(p, 'error', [p], 'TARGET_VALIDATION_FAILED');
        c.diagnostic('TARGET_VALIDATION_FAILED', ['']);
        return null;
    }
    const candidate = c.candidate.schemaVersion==='5'||('schemaVersion'in validated&&validated.schemaVersion==='5')?applyCharacterKnowledgeV5(validated):c.candidate.schemaVersion==='4'||('schemaVersion'in validated&&validated.schemaVersion==='4')?applyJTGOCharacterProfileV4(validated):applyDreamEchoCharacterBasePresetV1(validated);
    for (const p of c.findings.keys()) {
        c.mark(p, 'mapped', [p]);
        const node = c.nodes.get(p), field = fieldAt(parts(p), c.document.value);
        if (node?.kind === 'number') {
            const error = exactNumber(node, c.value(p), field?.kind === 'number' && field.integer);
            if (error)
                c.mark(p, 'error', [p], error);
        }
    }
    if (at(c.document.value, ['schemaVersion']) !== candidate.schemaVersion)
        c.mappedTargets.delete('/schemaVersion');
    return candidate;
}
/** Local parsing and declarations only: this function never reads a provider or dispatches a write. */
export async function previewDreamEchoCharacterImport(source: string | Uint8Array, format: DreamEchoCharacterImportFormat,profileVersion:'3'|'4'|'5'='3',supplementDescription=''): Promise<DreamEchoCharacterImportPreview> {
    const document = parseDreamEchoCharacterImportJson(source);
    const parents = new Set(document.nodes.filter(n => n.pointer !== '').map(n => n.pointer.slice(0, n.pointer.lastIndexOf('/')))), leaves = document.nodes.filter(n => !parents.has(n.pointer));
    if (leaves.length > 512)
        throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED', '');
    const materialKeys = new Map<string, string>(), usedKeys = new Map<string, string>();
    const hashes = await Promise.all(leaves.map(async (n) => { const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(format + '\0' + n.pointer)); return [n.pointer, 'im_' + Array.from(new Uint8Array(hash), byte => byte.toString(16).padStart(2, '0')).join('').slice(0, 24)] as const; }));
    for (const [path, key] of hashes) {
        if (usedKeys.has(key) && usedKeys.get(key) !== path)
            throw new DreamEchoImportJsonError('LOCAL_KEY_COLLISION', path);
        materialKeys.set(path, key);
        usedKeys.set(key, path);
    }
    const c = new Conversion(document, leaves, materialKeys,profileVersion);
    let candidate: CharacterImportCandidate | null = c.candidate;
    if (!['dreamecho', 'jtgo_rolecontent', 'jtgo_stored_flat', 'wishhh_rolecontent', 'wishhh_ugc', 'wishhh_flat'].includes(format)) {
        c.diagnostic('FORMAT_AMBIGUOUS', []);
        candidate = null;
    }
    else if (format === 'dreamecho')
        candidate = native(c);
    else {
        const nested = format === 'jtgo_rolecontent' || format === 'wishhh_rolecontent' || format === 'wishhh_ugc', jtgo = format === 'jtgo_rolecontent' || format === 'jtgo_stored_flat';
        const flatSubject = ['name', 'bio', 'public_intro', 'role_identity', 'gender', 'age', 'background_story', 'opening_line', 'opening_message', 'role_identity_en', 'apparent_age'];
        const hasNested = ['basic', 'persona'].some(key => c.has('/' + key)), hasFlat = flatSubject.some(key => c.has('/' + key));
        if ((nested && hasFlat) || (!nested && hasNested))
            for (const f of c.findings.values())
                c.mark(f.pointer, 'error', [], 'FORMAT_AMBIGUOUS');
        if (nested) {
            if (c.container('/basic', 'object'))
                for (const [from, to] of Object.entries(nestedBasics))
                    c.copy('/basic/' + from, to, from === 'age');
            if (format === 'wishhh_ugc' && c.container('/tags', 'object')) {
                c.ugcTags('/tags/genre', ['profile','genreTags'], '/basic/genreTags');
                c.ugcTags('/tags/personality', ['profile','personalityTags'], '/basic/personalityTags');
            }
            if (jtgo)
                usage(c, '/basic/usageMode');
            visibility(c, '/basic/visibility');
            if (c.container('/persona', 'object')) {
                for (const [from, to] of Object.entries(nestedPersona))
                    c.copy('/persona/' + from, to);
                if (!jtgo)
                    c.copy('/persona/openingBackground', ['portrayal', 'openingBackground']);
                c.opening('/persona/openingMessage');
                c.entries('/persona/dialogueExamples', 'dialogue', false, format === 'wishhh_ugc');
            }
            nestedMedia(c, jtgo);
        }
        else {
            for (const [from, to] of Object.entries(jtgo ? flatJT : flatWish))
                c.copy('/' + from, to, from === 'age' || from === 'apparent_age');
            c.opening(jtgo ? '/opening_message' : '/opening_line');
            c.entries('/dialogue_examples', 'dialogue', !jtgo);
            if (jtgo) {
                if (c.has('/tags'))
                    c.container('/tags', 'object');
                usage(c, '/usage_mode');
                visibility(c, '/visibility');
                nestedMedia(c, true);
            }
            else {
                c.variants('/image_prompts');
                flatMedia(c);
            }
        }
        c.entries('/lorebook', 'lore');
    }
    const authorSupplements:Array<{target:'/publicDescription';value:string;origin:'author_supplied'}>=[];
    if(supplementDescription){
        if(format!=='wishhh_ugc'||!candidate||c.has('/basic/publicIntro'))c.diagnostic('ALIAS_CONFLICT',['/publicDescription'],c.has('/basic/publicIntro')?'/basic/publicIntro':undefined);
        else{put(candidate,['publicDescription'],supplementDescription);c.mappedTargets.add('/publicDescription');authorSupplements.push({target:'/publicDescription',value:supplementDescription,origin:'author_supplied'});}
    }
    let valid = candidate !== null;
    if (candidate) {
        try {
            const bytes = new TextEncoder().encode(canonicalJson(candidate)).byteLength, requestBytes = new TextEncoder().encode(canonicalJson({ definition: candidate })).byteLength;
            if (bytes > 122880) {
                c.diagnostic('TARGET_BODY_BUDGET_EXCEEDED', ['']);
                valid = false;
            }
            if (requestBytes > 131072) {
                if (bytes <= 122880)
                    c.diagnostic('TARGET_REQUEST_BUDGET_EXCEEDED', ['']);
                valid = false;
            }
        }
        catch {
            valid = false;
            candidate = null;
            if (![...c.findings.values()].some(f => f.disposition === 'error'))
                c.diagnostic('TARGET_VALIDATION_FAILED', ['']);
        }
        if (candidate)
            try {
                validateCharacterAssetDefinition(candidate);
            }
            catch {
                valid = false;
                if (![...c.findings.values()].some(f => f.disposition === 'error'))
                    c.diagnostic('TARGET_VALIDATION_FAILED', ['']);
            }
    }
    if (c.findings.size > 512)
        throw new DreamEchoImportJsonError('DIAGNOSTIC_BUDGET_EXCEEDED', '');
    const sourceBytes = new TextEncoder().encode(document.text), digest = await crypto.subtle.digest('SHA-256', sourceBytes), sourceSha256 = 'sha256:' + Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('');
    const findings = [...c.findings.values()].sort((a, b) => (c.nodes.get(a.pointer)?.start ?? -1) - (c.nodes.get(b.pointer)?.start ?? -1));
    const generatedDefaults = candidate ? leafPaths(candidate).filter(p => !c.mappedTargets.has(p)) : [];
    return { format, sourceText: document.text, sourceByteLength: document.byteLength, sourceSha256, candidate, findings, generatedDefaults, ...(authorSupplements.length?{authorSupplements}:{}), canAdopt: valid && !findings.some(f => f.disposition === 'error') };
}
