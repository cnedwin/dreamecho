import type {PlayerState} from './runtime.ts';
type Observers={ids:readonly string[];names:Readonly<Record<string,string>>;tenantId?:string};
export function selectMemoryObservers(state:PlayerState,branchId:string|null,principalId:string|null,monotonicNow:number):Observers{
 const empty:Observers={ids:[],names:{}};if(state.mode!=='connected'||!state.world||!branchId)return empty;
 const approved=state.approvedExperiment;
 if(approved){const entry=approved.entry;if(!entry||approved.monotonicExpiresAt<=monotonicNow||entry.binding.scope.instanceId!==state.world.instanceId||entry.binding.scope.branchId!==branchId||entry.binding.principalId!==principalId)return empty;return {ids:entry.outputAudience.participantCharacterIds,names:Object.fromEntries(entry.projection.characters.map(c=>[c.characterId,c.displayName])),tenantId:entry.binding.scope.tenantId};}
 const entry=state.privatePlaytest?.entry,ids=entry?.outputAudience.participantCharacterIds??(state.plan?.audience.kind==='public_scene'?state.plan.audience.participantCharacterIds:[]);return {ids,names:Object.fromEntries((entry?.projection.characters??[]).map(c=>[c.characterId,c.displayName])),...(entry?{tenantId:entry.binding.scope.tenantId}:{})};
}
