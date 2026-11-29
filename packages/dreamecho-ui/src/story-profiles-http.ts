import type {StoryProfilesReadResultV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {SessionManager,type NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import {newId} from './api.ts';
import {canonicalJson} from './fingerprint.ts';
import {readPrivateJson} from './private-playtest.ts';
import {sessionNetwork} from './session-network.ts';
import {decodeStoryProfiles,storyProfilesLeaseMs,storyProfilesProtocol,storyProfilesTarget,type StoryProfilesTarget} from './story-profiles.ts';

export type StoryProfilesRead=Readonly<{result:StoryProfilesReadResultV1;expiresAt:number;monotonicExpiresAt:number}>;
export class StoryProfilesHttp{
 #session:SessionManager;#network:NetworkPort;#now:()=>number;#mono:()=>number;
 constructor(session:SessionManager,network:NetworkPort,options:{now?:()=>number;monotonic?:()=>number}={}){const url=new URL(network.baseUrl);if(!['http:','https:'].includes(url.protocol)||url.username||url.password||url.search||url.hash||url.pathname!=='/')throw Error('Invalid story profile origin');this.#session=session;this.#network=sessionNetwork(session,network);this.#now=options.now??Date.now;this.#mono=options.monotonic??(()=>performance.now());}
 async read(target:StoryProfilesTarget):Promise<StoryProfilesRead>{
  const t=storyProfilesTarget(target),binding=this.#session.capture(),controller=new AbortController(),release=this.#session.trackAbort(binding,controller),started=this.#mono(),timer=setTimeout(()=>controller.abort(),this.#network.timeoutMs??15000);
  try{const response=await this.#network.fetch(new URL(`/api/dreamecho/v1/world-instances/${t.instanceId}/branches/${t.branchId}/story-profile-queries`,this.#network.baseUrl),{method:'POST',headers:{Authorization:this.#session.authorization(binding),'Content-Type':'application/json','X-DreamEcho-Request-Id':newId('request')},body:canonicalJson({protocol:storyProfilesProtocol,observerCharacterId:t.observerCharacterId}),signal:controller.signal});this.#session.assertCurrent(binding);if(response.status!==200||!response.headers.get('cache-control')?.toLowerCase().includes('no-store')){void response.body?.cancel().catch(()=>{});throw Error('Story profiles are unavailable');}const value=await readPrivateJson(response);this.#session.assertCurrent(binding);const result=await decodeStoryProfiles(value,t,binding);this.#session.assertCurrent(binding);if(result.kind!=='ready')return {result,expiresAt:0,monotonicExpiresAt:0};const elapsed=this.#mono()-started,remaining=storyProfilesLeaseMs(result.lease)-elapsed;const expiresAt=Math.min(Date.parse(result.lease.expiresAt),this.#now()+remaining);if(!Number.isFinite(elapsed)||elapsed<0||remaining<=0||expiresAt<=this.#now())return {result:{kind:'unavailable',instanceId:t.instanceId,branchId:t.branchId,observerCharacterId:t.observerCharacterId,reason:'source_unavailable'},expiresAt:0,monotonicExpiresAt:0};return {result,expiresAt,monotonicExpiresAt:this.#mono()+Math.max(0,expiresAt-this.#now())};}
  finally{clearTimeout(timer);release();}
 }
}
