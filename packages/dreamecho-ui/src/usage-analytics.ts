import {SessionManager,type NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import type {UsageEventTypeV1,UsageEventReceiptV1,UsageReportV1,UsageReportQueryV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {newId,ApiError} from './api.ts';
import {jsonFingerprint} from './fingerprint.ts';
import {readPerformancePolicyJson} from './performance-policy-json.ts';
import {sessionNetwork} from './session-network.ts';
import {playerMemorySourceLeaseMs} from './player-memory-controls.ts';

export const usageEventTypes:readonly UsageEventTypeV1[]=['character_library_opened','story_library_opened','mode_picker_opened','memory_panel_opened','quote_reviewed','story_presented','ugc_editor_opened'];
function closed(v:unknown,keys:string[]):Record<string,unknown>{if(!v||typeof v!=='object'||Array.isArray(v)||Object.getPrototypeOf(v)!==Object.prototype||Object.keys(v).length!==keys.length||keys.some(k=>!Object.hasOwn(v,k)))throw Error('Invalid operational analytics');return v as Record<string,unknown>;}
const count=(v:unknown,max=25000):v is number=>Number.isSafeInteger(v)&&Number(v)>=0&&Number(v)<=max;
function utc(v:unknown):v is string{return typeof v==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(v)&&Number.isFinite(Date.parse(v));}
export function decodeUsageReport(v:unknown,q:UsageReportQueryV1):UsageReportV1{
 const r=closed(v,['schemaVersion','purpose','from','to','issuedAt','expiresAt','coverage','clientTrust','clientRetentionStartsAt','features','business','financeAvailability']);
 if(r.schemaVersion!=='1'||r.purpose!=='operational_analytics'||r.clientTrust!=='client_reported'||r.financeAvailability!=='not_connected'||!['backfill_pending','live_only','complete'].includes(String(r.coverage))||!utc(r.from)||!utc(r.to)||Date.parse(r.from)!==Date.parse(q.from)||Date.parse(r.to)!==Date.parse(q.to)||!utc(r.clientRetentionStartsAt)||!utc(r.issuedAt)||!utc(r.expiresAt)||playerMemorySourceLeaseMs(r)<=0)throw Error('Invalid analytics period or authority lease');
 if(!Array.isArray(r.features)||r.features.length>7)throw Error('Invalid feature counts');const seen=new Set();let total=0;
 for(const item of r.features){const f=closed(item,['eventType','events','distinctPlayers']);if(!usageEventTypes.includes(f.eventType as UsageEventTypeV1)||seen.has(f.eventType)||!count(f.events)||!count(f.distinctPlayers)||f.distinctPlayers>f.events)throw Error('Invalid feature count');seen.add(f.eventType);total+=f.events;}
 const b=closed(r.business,['accepted','committed','aborted','reconciling','open','distinctPlayers','p95KnownTerminalMs']);for(const k of ['accepted','committed','aborted','reconciling','open','distinctPlayers'])if(!count(b[k]))throw Error('Invalid business count');
 if(total>25000||Number(b.committed)+Number(b.aborted)+Number(b.open)!==b.accepted||Number(b.reconciling)>Number(b.accepted)||Number(b.distinctPlayers)>Number(b.accepted)||(b.p95KnownTerminalMs!==null&&!count(b.p95KnownTerminalMs,Number.MAX_SAFE_INTEGER))||(Number(b.committed)+Number(b.aborted)===0&&b.p95KnownTerminalMs!==null))throw Error('Inconsistent business evidence');
 return structuredClone(r) as unknown as UsageReportV1;
}
export function usageReportRemaining(r:Pick<UsageReportV1,'issuedAt'|'expiresAt'>,start:number,now=performance.now()):number{return Math.max(0,Math.min(playerMemorySourceLeaseMs(r)-(now-start),Date.parse(r.expiresAt)-Date.now()));}

export class UsageAnalyticsApi {
 readonly session:SessionManager;readonly network:NetworkPort;
 constructor(session:SessionManager,network:NetworkPort){this.session=session;this.network=sessionNetwork(session,network);}
 private async post(path:string,body:unknown,key?:string):Promise<unknown>{const binding=this.session.capture(),abort=new AbortController(),release=this.session.trackAbort(binding,abort),timer=setTimeout(()=>abort.abort(),Math.min(this.network.timeoutMs??10000,15000));try{const u=new URL(this.network.baseUrl);if(!['http:','https:'].includes(u.protocol)||u.username||u.password)throw Error('Invalid analytics origin');const response=await this.network.fetch(u.origin+'/api/dreamecho/v1/'+path,{method:'POST',headers:{Authorization:this.session.authorization(binding),'Content-Type':'application/json',Accept:'application/json',...(key?{'Idempotency-Key':key}:{})},body:JSON.stringify(body),cache:'no-store',credentials:'omit',redirect:'error',signal:abort.signal});this.session.assertCurrent(binding);if(!response.ok)throw new ApiError(response.status===401?'authentication':response.status===403?'forbidden':'unavailable','Operational analytics unavailable',response.status);if(!response.headers.get('Content-Type')?.includes('application/json')||!response.headers.get('Cache-Control')?.split(',').map(x=>x.trim()).includes('no-store'))throw Error('Invalid analytics response');const result=await readPerformancePolicyJson(response,abort.signal,()=>this.session.assertCurrent(binding));this.session.assertCurrent(binding);return result;}finally{clearTimeout(timer);release();}}
 async record(eventType:UsageEventTypeV1):Promise<UsageEventReceiptV1>{if(!usageEventTypes.includes(eventType))throw Error('Invalid analytics event');const request={schemaVersion:'1' as const,eventId:newId('usageevent'),eventType,clientOccurredAt:new Date().toISOString()},binding=this.session.capture(),fp=await jsonFingerprint(request);this.session.assertCurrent(binding);const value=closed(await this.post('usage-events',request,newId('idempotency')),['schemaVersion','eventId','eventType','purpose','trust','requestFingerprint','recordedAt','expiresAt']);if(value.schemaVersion!=='1'||value.eventId!==request.eventId||value.eventType!==eventType||value.purpose!=='operational_analytics'||value.trust!=='client_reported'||value.requestFingerprint!==fp||!utc(value.recordedAt)||!utc(value.expiresAt)||Date.parse(value.expiresAt)-Date.parse(value.recordedAt)!==30*86400000)throw Error('Invalid observation receipt');return value as unknown as UsageEventReceiptV1;}
 async financialSnapshot():Promise<unknown>{return this.post('operations/finance-reports',{schemaVersion:'1'});}
 async runtimeMetricsSnapshot():Promise<unknown>{return this.post('operations/runtime-metrics',{schemaVersion:'1'});}
 async report(query:UsageReportQueryV1):Promise<UsageReportV1>{const binding=this.session.capture();if(query.schemaVersion!=='1'||!utc(query.from)||!utc(query.to)||Date.parse(query.to)<=Date.parse(query.from)||Date.parse(query.to)-Date.parse(query.from)>31*86400000)throw Error('Invalid report period');const result=decodeUsageReport(await this.post('operations/usage-reports',query),query);this.session.assertCurrent(binding);return result;}
}

/** Best effort UI observations. Never persist/replay an unknown request across accounts. */
export class UsageTelemetry {
 readonly #api:UsageAnalyticsApi;readonly #recent=new Map<UsageEventTypeV1,number>();readonly #release:()=>void;#disposed=false;
 constructor(session:SessionManager,network:NetworkPort){this.#api=new UsageAnalyticsApi(session,network);this.#release=session.trackDisposal(session.capture(),()=>this.dispose());}
 record(type:UsageEventTypeV1):void{const now=performance.now();if(this.#disposed||!usageEventTypes.includes(type)||now-(this.#recent.get(type)??-Infinity)<30000)return;this.#recent.set(type,now);void this.#api.record(type).catch(()=>{});}
 dispose():void{if(this.#disposed)return;this.#disposed=true;this.#recent.clear();this.#release?.();}
}
