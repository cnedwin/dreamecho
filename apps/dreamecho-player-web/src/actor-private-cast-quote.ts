import {decodePerformanceRetailQuote} from '../../../packages/dreamecho-ui/src/performance-quotes.ts';
import {parsePerformanceAccountJson} from '../../../packages/dreamecho-ui/src/performance-accounts.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';

const verified=Symbol('DreamEcho verified actor cast quote');
type Obj=Record<string,unknown>;
type Stage=Readonly<{stage:'private_planner'|'public_realizer';modelKey:string}>;
type Member=Readonly<{actorCharacterId:string;stages:readonly Stage[]}>;
export type ActorPrivateCastAcceptance=Readonly<{actorPrivateCastPlanHash:string;priceAcceptance:Readonly<{kind:'performance_quote';quoteId:string;quoteTag:string;priceVersion:string;taskHash:string}>}>;
export type ActorPrivateCastQuoteReview=Readonly<{
 [verified]:true;identity:string;instanceId:string;branchId:string;ownerScopeHash:string;inputHash:string;quoteId:string;planHash:string;expiresAt:string;
 chargeUnits:string;normalCallLimit:number;extraCallLimit:number;supplierCurrency:string;supplierPoolMinor:number;extraSupplierPoolMinor:number;
 actors:readonly Member[];acceptance:ActorPrivateCastAcceptance;
}>;
export type ActorPrivateCastQuoteBinding=Readonly<{instanceId:string;branchId:string;ownerScopeHash:string;inputHash:string;expectedWorldRevision:number;characterIds:readonly string[]}>;
function invalid():never{throw Error('DREAMECHO_ACTOR_PRIVATE_QUOTE_INVALID');}
function object(v:unknown):Obj{if(!v||typeof v!=='object'||Array.isArray(v))invalid();return v as Obj;}

/** Raw bounded JSON avoids accessors/mutation across asynchronous parent hashing.
 * Shared V2 decoder MUST include the owned strict World procurement validator.
 * The server-frozen sidecar is compared to every actual parent/child field. */
export async function decodeActorPrivateCastQuoteReview(quoteJSON:string,frozenJSON:string,binding:ActorPrivateCastQuoteBinding):Promise<ActorPrivateCastQuoteReview>{
 const expected={...binding,characterIds:[...binding.characterIds].sort()};
 if(!/^de_instance_[0-9a-hjkmnp-tv-z]{26}$/.test(expected.instanceId)||!/^de_branch_[0-9a-hjkmnp-tv-z]{26}$/.test(expected.branchId)||!/^sha256:[0-9a-f]{64}$/.test(expected.inputHash)||expected.characterIds.length<1||expected.characterIds.length>16||new Set(expected.characterIds).size!==expected.characterIds.length)invalid();
 const frozen=object(parsePerformanceAccountJson(frozenJSON,65536)),raw=parsePerformanceAccountJson(quoteJSON,65536);
 if(Object.keys(frozen).sort().join(',')!=='kind,plan,planHash'||frozen.kind!=='world_actor_cast')invalid();
 const quote=await decodePerformanceRetailQuote(raw,{ownerScopeHash:expected.ownerScopeHash,role:'PLAYER'}),terms=object(quote.terms),task=object(terms.task),purpose=object(task.purpose),p=object(terms.procurement);
 if(terms.schemaVersion!=='2'||p.kind!=='world_actor_cast'||purpose.kind!=='world_turn'||purpose.branchId!==expected.branchId||purpose.expectedWorldRevision!==expected.expectedWorldRevision||task.inputHash!==expected.inputHash)invalid();
 const child={...p};delete child.kind;
 const plan={...child,quoteId:quote.metadata.quoteId,quoteHash:quote.metadata.contentHash,scopeHash:terms.ownerScopeHash,inputHash:task.inputHash,userChargeUnits:quote.terms.price.chargeUnits,expiresAt:quote.metadata.expiresAt};
 if(canonicalJson(frozen.plan)!==canonicalJson(plan)||frozen.planHash!==await jsonFingerprint(plan))invalid();
 const actors=(p.actors as Array<{actorCharacterId:string;stages:Array<Stage>}>).map(a=>Object.freeze({actorCharacterId:a.actorCharacterId,stages:Object.freeze(a.stages.map(s=>Object.freeze({stage:s.stage,modelKey:s.modelKey})))}));
 if(canonicalJson(actors.map(a=>a.actorCharacterId).sort())!==canonicalJson(expected.characterIds))invalid();
 const acceptance=Object.freeze({actorPrivateCastPlanHash:frozen.planHash as string,priceAcceptance:Object.freeze({kind:'performance_quote' as const,quoteId:quote.metadata.quoteId,quoteTag:quote.metadata.etag,priceVersion:quote.terms.price.priceVersion,taskHash:await jsonFingerprint(task)})});
 return Object.freeze({[verified]:true as const,identity:expected.instanceId+':'+expected.branchId+':'+quote.metadata.quoteId+':'+frozen.planHash,instanceId:expected.instanceId,branchId:expected.branchId,ownerScopeHash:expected.ownerScopeHash,inputHash:expected.inputHash,quoteId:quote.metadata.quoteId,planHash:frozen.planHash as string,expiresAt:quote.metadata.expiresAt,chargeUnits:quote.terms.price.chargeUnits,normalCallLimit:p.normalCallLimit as number,extraCallLimit:p.extraCallLimit as number,supplierCurrency:p.supplierCurrency as string,supplierPoolMinor:p.supplierPoolMinor as number,extraSupplierPoolMinor:p.extraSupplierPoolMinor as number,actors:Object.freeze(actors),acceptance});
}
export function actorPrivateCastQuoteCurrent(v:ActorPrivateCastQuoteReview,now=Date.now()):boolean{return Boolean(v?.[verified]&&Number.isFinite(now)&&Number.isFinite(Date.parse(v.expiresAt))&&now<Date.parse(v.expiresAt));}
