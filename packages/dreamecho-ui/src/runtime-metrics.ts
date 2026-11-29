import type {SessionManager,NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import type {RuntimeMetricsSnapshotV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {UsageAnalyticsApi,usageReportRemaining} from './usage-analytics.ts';

const fail=():never=>{throw Error('Runtime metric source or lease is unavailable');};
function closed(value:unknown,keys:readonly string[]):Record<string,unknown>{if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype||Object.keys(value).length!==keys.length||keys.some(k=>!Object.hasOwn(value,k)))return fail();return value as Record<string,unknown>;}
const counter=(v:unknown):v is number=>typeof v==='number'&&Number.isSafeInteger(v)&&v>=0;
function utc(v:unknown):v is string{if(typeof v!=='string'||!/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(v))return false;const d=new Date(v);return Number.isFinite(d.getTime())&&d.toISOString().slice(0,19)===v.slice(0,19);}
const bounds:readonly(number|null)[]=[5,25,100,250,1000,5000,30000,null];
export function decodeRuntimeMetrics(value:unknown):RuntimeMetricsSnapshotV1{
 const r=closed(value,['schemaVersion','kind','coverage','instanceId','tenantId','region','startedAt','issuedAt','expiresAt','availability','countersCapped','series']);
 if(r.schemaVersion!=='1'||r.kind!=='runtime_metrics'||r.coverage!=='authenticated_canonical_json_http_single_process'||typeof r.instanceId!=='string'||r.instanceId.length!==71||!/^sha256:[a-f0-9]{64}$/.test(r.instanceId)||typeof r.tenantId!=='string'||!/^de_tenant_[0-9a-hjkmnp-tv-z]{26}$(?![\s\S])/.test(r.tenantId)||typeof r.region!=='string'||!/^[a-z][a-z0-9-]{1,31}$(?![\s\S])/.test(r.region)||!utc(r.startedAt)||!utc(r.issuedAt)||!utc(r.expiresAt)||Date.parse(r.startedAt)>Date.parse(r.issuedAt)||Date.parse(r.expiresAt)<=Date.parse(r.issuedAt)||Date.parse(r.expiresAt)-Date.parse(r.issuedAt)>15000||!['observed','not_observed'].includes(String(r.availability))||typeof r.countersCapped!=='boolean'||!Array.isArray(r.series)||r.series.length>512)return fail();
 if(r.availability==='not_observed'&&(r.series.length!==0||r.countersCapped)||r.availability==='observed'&&r.series.length===0)return fail();
 const seen=new Set<string>();let previous='';
 for(const row of r.series){const s=closed(row,['operationId','role','completed','responses2xx','responses3xx','responses4xx','responses5xx','writtenBytes','durationMilliseconds','buckets']);if(typeof s.operationId!=='string'||!/^[A-Za-z][A-Za-z0-9]{0,127}$(?![\s\S])/.test(s.operationId)||seen.has(s.operationId)||s.operationId<previous||!['PLAYER','AUTHOR','OPERATOR'].includes(String(s.role)))return fail();seen.add(s.operationId);previous=s.operationId;
  for(const name of ['completed','responses2xx','responses3xx','responses4xx','responses5xx','writtenBytes','durationMilliseconds'])if(!counter(s[name]))return fail();
  for(const name of ['responses2xx','responses3xx','responses4xx','responses5xx'])if(Number(s[name])>Number(s.completed))return fail();
  if(!r.countersCapped&&BigInt(s.completed as number)!==BigInt(s.responses2xx as number)+BigInt(s.responses3xx as number)+BigInt(s.responses4xx as number)+BigInt(s.responses5xx as number))return fail();
  if(!Array.isArray(s.buckets)||s.buckets.length!==8)return fail();let count=0;
  for(let i=0;i<8;i++){const b=closed(s.buckets[i],['upperMilliseconds','count']);if(b.upperMilliseconds!==bounds[i]||!counter(b.count)||b.count<count||b.count>Number(s.completed))return fail();count=b.count;}
  if(count!==s.completed)return fail();
 }
 return structuredClone(r) as unknown as RuntimeMetricsSnapshotV1;
}
export class RuntimeMetricsApi{
 readonly #session:SessionManager;readonly #transport:UsageAnalyticsApi;
 constructor(session:SessionManager,network:NetworkPort){this.#session=session;this.#transport=new UsageAnalyticsApi(session,network);}
 async read():Promise<RuntimeMetricsSnapshotV1>{const binding=this.#session.capture(),r=decodeRuntimeMetrics(await this.#transport.runtimeMetricsSnapshot());this.#session.assertCurrent(binding);return r;}
}
export const runtimeMetricsRemaining=(r:RuntimeMetricsSnapshotV1,start:number,now=performance.now()):number=>usageReportRemaining(r,start,now);
