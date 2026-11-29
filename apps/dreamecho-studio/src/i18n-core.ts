export type StudioLocale='en-US'|'zh-CN';
export type StudioCatalog=Readonly<Record<string,Readonly<{en:string;zh:string}>>>;
export type StudioParams=Readonly<Record<string,string|number>>;
export interface StudioLocaleStorage{getItem(key:string):string|null;setItem(key:string,value:string):void;}
export interface StudioLocaleStore{getSnapshot():StudioLocale;getServerSnapshot():StudioLocale;subscribe(listener:()=>void):()=>void;setLocale(locale:StudioLocale):void;}
export const studioLocaleStorageKey='dreamecho.studio.locale';
export function isStudioLocale(value:unknown):value is StudioLocale{return value==='en-US'||value==='zh-CN';}
function assertLocale(value:unknown):asserts value is StudioLocale{if(!isStudioLocale(value))throw new RangeError('Unsupported Studio locale');}
const tokens=/\{\{|\}\}|\{([A-Za-z][A-Za-z0-9_]*)\}/g;
function placeholders(template:string):string[]{return [...new Set([...template.matchAll(tokens)].flatMap(match=>match[1]?[match[1]]:[]))].sort();}

/** Only explicit resource keys are translated; interpolated user strings stay literal. */
export function translate<C extends StudioCatalog>(catalog:C,locale:StudioLocale,key:keyof C&string,params?:StudioParams):string{
 assertLocale(locale);
 if(!Object.hasOwn(catalog,key))throw new RangeError('Unknown Studio translation key');
 const entry=catalog[key];if(!entry||typeof entry.en!=='string'||typeof entry.zh!=='string')throw new TypeError('Incomplete Studio translation resource');
 const expected=placeholders(entry.en),other=placeholders(entry.zh);if(expected.join('\0')!==other.join('\0'))throw new TypeError('Studio translation placeholders differ');
 const values=params??{};if(typeof values!=='object'||Array.isArray(values)||Object.keys(values).sort().join('\0')!==expected.join('\0'))throw new TypeError('Studio translation parameters do not match');
 for(const value of Object.values(values))if(typeof value!=='string'&&(typeof value!=='number'||!Number.isFinite(value)))throw new TypeError('Invalid Studio translation parameter');
 return entry[locale==='zh-CN'?'zh':'en'].replace(tokens,(literal,name:string|undefined)=>literal==='{{'?'{':literal==='}}'?'}':typeof values[name!]==='number'?formatStudioNumber(locale,values[name!] as number):values[name!] as string);
}
export const translateStudioText=translate;

function browserStorage():StudioLocaleStorage|null{try{return typeof window==='undefined'?null:window.localStorage;}catch{return null;}}
export function createStudioLocaleStore(options:Readonly<{initialLocale?:StudioLocale;storage?:StudioLocaleStorage|null}>={}):StudioLocaleStore{
 const storage=options.storage===undefined?browserStorage():options.storage;
 let locale:StudioLocale='en-US';
 if(options.initialLocale!==undefined){assertLocale(options.initialLocale);locale=options.initialLocale;}
 else{try{const saved=storage?.getItem(studioLocaleStorageKey);if(isStudioLocale(saved))locale=saved;}catch{/* A denied preference store must not prevent using Studio. */}}
 const listeners=new Set<()=>void>();
 const snapshot=()=>locale;
 return Object.freeze({getSnapshot:snapshot,getServerSnapshot:snapshot,subscribe:(listener:()=>void)=>{listeners.add(listener);return ()=>{listeners.delete(listener);};},setLocale:(next:StudioLocale)=>{assertLocale(next);try{storage?.setItem(studioLocaleStorageKey,next);}catch{/* The in-memory choice still works. */}if(next===locale)return;locale=next;for(const listener of [...listeners])listener();}});
}

export function formatStudioNumber(locale:StudioLocale,value:number|bigint,options?:Intl.NumberFormatOptions):string{
 assertLocale(locale);if(typeof value!=='bigint'&&(typeof value!=='number'||!Number.isFinite(value)))throw new RangeError('Invalid Studio display number');
 return new Intl.NumberFormat(locale,{maximumFractionDigits:20,...options}).format(value);
}
export function formatStudioDate(locale:StudioLocale,value:Date|string|number,options?:Intl.DateTimeFormatOptions):string{
 assertLocale(locale);const date=value instanceof Date?new Date(value.getTime()):new Date(value);if(!Number.isFinite(date.getTime()))throw new RangeError('Invalid Studio display date');
 return new Intl.DateTimeFormat(locale,options?{timeZone:'UTC',...options}:{year:'numeric',month:'short',day:'numeric',hour:'2-digit',minute:'2-digit',timeZone:'UTC',timeZoneName:'short'}).format(date);
}
export function applyStudioDocumentLocale(document:{documentElement:{lang:string};title:string},locale:StudioLocale):void{
 assertLocale(locale);document.documentElement.lang=locale;document.title=locale==='zh-CN'?'DreamEcho 创作工作台':'DreamEcho Studio';
}
