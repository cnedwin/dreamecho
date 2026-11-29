import type {GameplayComponentCatalogV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {SessionManager,type NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import {readPrivateJson} from './private-playtest.ts';
import {sessionNetwork} from './session-network.ts';
import {newId} from './api.ts';
import {decodeGameplayComponentCatalog} from './template-registry.ts';

export class GameplayComponentRegistryHttp{
 #session:SessionManager;#network:NetworkPort;
 constructor(session:SessionManager,network:NetworkPort){const u=new URL(network.baseUrl);if(!['http:','https:'].includes(u.protocol)||u.username||u.password||u.search||u.hash||u.pathname!=='/')throw Error('Invalid component catalog origin');this.#session=session;this.#network=sessionNetwork(session,network);}
 async read():Promise<GameplayComponentCatalogV1>{const binding=this.#session.capture(),controller=new AbortController(),release=this.#session.trackAbort(binding,controller),timer=setTimeout(()=>controller.abort(),this.#network.timeoutMs??15000);try{
  const r=await this.#network.fetch(new URL('/api/dreamecho/v1/content-component-catalog',this.#network.baseUrl),{method:'GET',headers:{Authorization:this.#session.authorization(binding),'X-DreamEcho-Request-Id':newId('request')},signal:controller.signal});this.#session.assertCurrent(binding);if(r.status!==200||!r.headers.get('cache-control')?.toLowerCase().includes('no-store')){void r.body?.cancel().catch(()=>{});throw Error('Installed gameplay component catalog is unavailable');}const value=await readPrivateJson(r);this.#session.assertCurrent(binding);const catalog=await decodeGameplayComponentCatalog(value);this.#session.assertCurrent(binding);return catalog;
 }finally{clearTimeout(timer);release();}}
}
