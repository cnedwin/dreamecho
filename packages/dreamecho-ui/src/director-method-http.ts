import type {ClientCapabilities,DirectorGuidanceReadResultV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {SessionManager,type NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import {decodeDirectorGuidance,directorMethodLeaseMs,directorMethodProtocol,type DirectorGuidanceTarget} from './director-method.ts';
import {canonicalJson} from './fingerprint.ts';
import {frozenPlaytest,readPrivateJson} from './private-playtest.ts';
import {sessionNetwork} from './session-network.ts';
import {newId} from './api.ts';

export type DirectorGuidanceRead=Readonly<{result:DirectorGuidanceReadResultV1;expiresAt:number;monotonicExpiresAt:number}>;
export class DirectorGuidanceHttp{
 #session:SessionManager;#network:NetworkPort;#now:()=>number;#monotonic:()=>number;
 constructor(session:SessionManager,network:NetworkPort,options:{now?:()=>number;monotonic?:()=>number}={}){const u=new URL(network.baseUrl);if(!['http:','https:'].includes(u.protocol)||u.username||u.password||u.search||u.hash||u.pathname!=='/')throw Error('Invalid Director guidance origin');this.#session=session;this.#network=sessionNetwork(session,network);this.#now=options.now??Date.now;this.#monotonic=options.monotonic??(()=>performance.now());}
 async read(target:DirectorGuidanceTarget,capabilities:ClientCapabilities):Promise<DirectorGuidanceRead>{
  if(!/^de_instance_[0-9a-hjkmnp-tv-z]{26}$/.test(target.instanceId)||!/^de_branch_[0-9a-hjkmnp-tv-z]{26}$/.test(target.branchId)||!Number.isSafeInteger(target.worldRevision)||target.worldRevision<0)throw Error('Invalid Director guidance target');
  const t=frozenPlaytest(target),caps=frozenPlaytest(capabilities),binding=this.#session.capture(),controller=new AbortController(),release=this.#session.trackAbort(binding,controller),started=this.#monotonic(),timer=setTimeout(()=>controller.abort(),this.#network.timeoutMs??15000);
  try{const r=await this.#network.fetch(new URL(`/api/dreamecho/v1/world-instances/${t.instanceId}/branches/${t.branchId}/director-guidance-queries`,this.#network.baseUrl),{method:'POST',headers:{Authorization:this.#session.authorization(binding),'Content-Type':'application/json','X-DreamEcho-Request-Id':newId('request')},body:canonicalJson({protocol:directorMethodProtocol,clientCapabilities:caps}),signal:controller.signal});this.#session.assertCurrent(binding);if(r.status!==200||!r.headers.get('cache-control')?.toLowerCase().includes('no-store')){void r.body?.cancel().catch(()=>{});throw Error('Public Director guidance is unavailable');}const raw=await readPrivateJson(r);this.#session.assertCurrent(binding);const result=await decodeDirectorGuidance(raw,t,binding,caps,this.#now());this.#session.assertCurrent(binding);if(result.kind!=='ready')return {result,expiresAt:0,monotonicExpiresAt:0};const remaining=directorMethodLeaseMs(result.lease)-(this.#monotonic()-started),expiresAt=Math.min(Date.parse(result.lease.expiresAt),Date.parse(result.admission.expiresAt),Date.parse(t.entry.lease.expiresAt),this.#now()+remaining);if(remaining<=0||expiresAt<=this.#now())return {result:{kind:'unavailable',instanceId:t.instanceId,branchId:t.branchId,reason:'source_unavailable'},expiresAt:0,monotonicExpiresAt:0};return {result,expiresAt,monotonicExpiresAt:this.#monotonic()+Math.max(0,expiresAt-this.#now())};
  }finally{clearTimeout(timer);release();}
 }
}
