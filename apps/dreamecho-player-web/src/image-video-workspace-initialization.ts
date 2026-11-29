import {ImageVideoExecutionClient} from '../../../packages/dreamecho-ui/src/image-video-execution.ts';
import {ImageVideoOriginalJournal} from '../../../packages/dreamecho-ui/src/image-video-original-journal.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import type {ImageVideoPlayerSourceV2} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';

type Cue=NonNullable<NonNullable<PlayerState['playback']>['dialogue']>;
export async function initializeImageVideoWorkspace(runtime:PlayerRuntime,plan:PlayerState['plan'],cue:Cue|null|undefined,allowCreate:boolean,isLive:()=>boolean, fingerprint:typeof jsonFingerprint=jsonFingerprint, storage:()=>Storage=()=>window.sessionStorage){
 const binding=runtime.session.capture();
 const current=()=>{if(!isLive())return false;try{runtime.session.assertCurrent(binding);return true;}catch{return false;}};
 const source:ImageVideoPlayerSourceV2|null=allowCreate&&plan&&cue?{kind:'world_committed',world:{sourceRunId:plan.runId,planId:plan.planId,deliveryHash:await fingerprint(plan),dialogueCueId:cue.cueId,speakerCharacterId:cue.speakerCharacterId}}:null;
 if(!current())return null;
 const account=await runtime.api.getCustomerPerformanceAccountState();if(!current())return null;
 const journal=new ImageVideoOriginalJournal(storage(),{apiBaseUrl:runtime.network.baseUrl,role:'PLAYER',principalId:binding.principalId,ownerScopeHash:account.body.ownerScopeHash});
 const client=new ImageVideoExecutionClient(runtime.session,runtime.network,'PLAYER',account.body.ownerScopeHash,journal);
 return {client,account,source,current};
}
