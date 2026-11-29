import type {SessionManager,NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import type {FinanceReportV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {UsageAnalyticsApi,usageReportRemaining} from './usage-analytics.ts';

function closed(value:unknown,keys:readonly string[]):Record<string,unknown>{
 if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype||Object.keys(value).length!==keys.length||keys.some(k=>!Object.hasOwn(value,k)))throw Error('Invalid financial report');
 return value as Record<string,unknown>;
}
function units(v:unknown):v is string{return typeof v==='string'&&/^(0|[1-9][0-9]{0,22})$/.test(v);}
function count(v:unknown):v is number{return Number.isSafeInteger(v)&&Number(v)>=0&&Number(v)<=25000;}
const currency=(v:unknown):v is string=>typeof v==='string'&&/^[A-Z][A-Z0-9_]{1,15}$/.test(v);
const utc=(v:unknown):v is string=>typeof v==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(v)&&Number.isFinite(Date.parse(v));
export function decodeFinanceReport(value:unknown):FinanceReportV1{
 const r=closed(value,['schemaVersion','purpose','basis','issuedAt','expiresAt','wallets','providerCosts','coverage']);
 if(r.schemaVersion!=='1'||r.purpose!=='financial_reporting'||r.basis!=='current_bounded_authoritative_snapshot'||!utc(r.issuedAt)||!utc(r.expiresAt)||Date.parse(r.expiresAt)<=Date.parse(r.issuedAt)||Date.parse(r.expiresAt)-Date.parse(r.issuedAt)>30000||!Array.isArray(r.wallets)||r.wallets.length>16||!Array.isArray(r.providerCosts)||r.providerCosts.length>64)throw Error('Invalid financial authority lease');
 let accounts=0,receipts=0;const walletCurrencies=new Set<string>(),providerCurrencies=new Set<string>(),providerGroups=new Set<string>();
 for(const value of r.wallets){const w=closed(value,['currency','accounts','balanceUnits','heldUnits','availableUnits']);if(!currency(w.currency)||walletCurrencies.has(w.currency)||!count(w.accounts)||w.accounts<1||!units(w.balanceUnits)||!units(w.heldUnits)||!units(w.availableUnits)||BigInt(w.balanceUnits)!==BigInt(w.heldUnits)+BigInt(w.availableUnits))throw Error('Invalid wallet aggregate');walletCurrencies.add(w.currency);accounts+=w.accounts;}
 for(const value of r.providerCosts){const p=closed(value,['currency','amountBasis','minorExponent','knownReceipts','unknown','reconciling','disputed','knownCostUnits']);const key=JSON.stringify([p.currency,p.amountBasis,p.minorExponent]);if(!currency(p.currency)||providerGroups.has(key)||(p.amountBasis!=='legacy_units'&&p.amountBasis!=='currency_minor')||(p.minorExponent!==null&&(!Number.isSafeInteger(p.minorExponent)||Number(p.minorExponent)<0||Number(p.minorExponent)>9))||(p.amountBasis==='legacy_units'&&p.minorExponent!==null)||(p.amountBasis==='currency_minor'&&Number(p.knownReceipts)>0&&p.minorExponent===null)||!count(p.knownReceipts)||!count(p.unknown)||!count(p.reconciling)||!count(p.disputed)||!units(p.knownCostUnits)||(p.knownReceipts===0&&p.knownCostUnits!=='0'))throw Error('Invalid actual provider cost');providerGroups.add(key);providerCurrencies.add(p.currency);receipts+=p.knownReceipts+p.unknown+p.reconciling+p.disputed;}
 if(accounts>25000||receipts>25000||providerCurrencies.size>16||!Array.isArray(r.coverage)||r.coverage.length!==3)throw Error('Financial report exceeds its complete input budget');
 const expected=[['world_provider_receipts','known_receipts_and_pending_calls'],['author_generation_cost','known_receipts_and_pending_calls'],['player_media_cost','known_receipts_and_pending_calls']];
 for(let i=0;i<expected.length;i++){const c=closed(r.coverage[i],['family','state']);if(c.family!==expected[i]![0]||c.state!==expected[i]![1])throw Error('Invalid actual-cost coverage');}
 return structuredClone(r) as unknown as FinanceReportV1;
}
export const financeReportRemaining=(r:FinanceReportV1,start:number,now=performance.now()):number=>usageReportRemaining(r,start,now);
export class FinanceReportApi{
 readonly #transport:UsageAnalyticsApi;readonly #session:SessionManager;
 constructor(session:SessionManager,network:NetworkPort){this.#session=session;this.#transport=new UsageAnalyticsApi(session,network);}
 async read():Promise<FinanceReportV1>{const binding=this.#session.capture(),result=decodeFinanceReport(await this.#transport.financialSnapshot());this.#session.assertCurrent(binding);return result;}
}
