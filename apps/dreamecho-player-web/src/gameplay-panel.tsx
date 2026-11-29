import {useEffect,useState} from 'react';
import type {PlayerIntent,Wallet} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type {PlayerGameplayState} from '../../../packages/dreamecho-ui/src/player-gameplay.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';

/** Buttons use committed visible facts from Core; template initial state is not availability. */
export function GameplayPanel({runtime,state,disabled,onIntent}:{runtime:PlayerRuntime;state:PlayerState;disabled:boolean;onIntent:(intent:PlayerIntent)=>void}){
 const [game,setGame]=useState<PlayerGameplayState|null>(null),[wallet,setWallet]=useState<Wallet|null>(null),[notice,setNotice]=useState(''),[refresh,setRefresh]=useState(0),[target,setTarget]=useState('');
 const world=state.world,entry=state.privatePlaytest?.entry??state.approvedExperiment?.entry;
 const approved=state.approvedExperiment?.entry;const templates=approved&&'authoredChoices'in approved.projection.scene?approved.projection.scene.authoredChoices:[];
 useEffect(()=>{setGame(null);setWallet(null);setTarget('');if(state.mode!=='connected'||!world||(state.privatePlaytest||state.approvedExperiment)&&!entry)return;const binding=runtime.session.capture();let live=true;let timer:ReturnType<typeof setTimeout>|undefined;
  const release=runtime.session.trackDisposal(binding,()=>{live=false;clearTimeout(timer);setGame(null);setWallet(null);});
  void Promise.all([runtime.api.getPlayerGameplayState(runtime.activeBranchId!),runtime.api.wallet()]).then(([view,funds])=>{runtime.session.assertCurrent(binding);if(!live)return;if(view.instanceId!==world.instanceId||view.worldRevision!==runtime.activeWorldRevision){setNotice('世界进度已变化，请刷新当前回合。');return;}setGame(view);setWallet(funds);setNotice('');timer=setTimeout(()=>{if(live){setGame(null);setNotice('刷新场景，查看当前可执行操作。');}},Math.max(0,Date.parse(view.expiresAt)-Date.now()));}).catch(()=>{if(live)setNotice('暂时无法读取场景操作，请刷新原世界状态。');});return()=>{live=false;clearTimeout(timer);release();};
 },[runtime,state.mode,state.sessionGeneration,world?.instanceId,world?.revision,state.timelineBranch?.branchId,state.timelineBranch?.worldRevision,entry,state.operation?.state,refresh]);
 if(!world||state.mode!=='connected')return null;const locked=disabled||!!game?.turnInProgress||!!state.approvedExperiment&&!approved;
 const name=(id:string)=>entry?.projection.characters.find(c=>c.characterId===id)?.displayName??'在场角色';
 return <section className="player-gameplay" aria-label="场景操作"><div className="gameplay-heading"><strong>场景与道具</strong><button type="button" disabled={state.busy} onClick={()=>setRefresh(n=>n+1)}>刷新</button></div>
  {wallet&&<p className="gameplay-wallet">实验额度 <strong>{wallet.availableUnits}</strong> · 原回合预留 {wallet.heldUnits}</p>}{notice&&<p role="status">{notice}</p>}
  {game&&<><p className="gameplay-roster">当前在场 {game.presentCharacterIds.map(name).join(' · ')}{game.turnInProgress?' · 回合处理中':''}</p>
   {approved&&game.decisions.map(decision=>{const template=templates.find(c=>c.decisionPointId===decision.decisionPointId);return template?<div className="gameplay-actions" aria-label="当前故事选择" key={decision.decisionPointId}>{template.options.filter(o=>decision.availableOptionIds.includes(o.optionId)).map(o=><button key={o.optionId} disabled={locked} onClick={()=>onIntent({type:'choose',decisionPointId:decision.decisionPointId,optionId:o.optionId})}>{o.label}</button>)}</div>:null;})}
   {game.hotspots.length>0&&<div className="gameplay-actions" aria-label="可调查地点">{game.hotspots.map((h,n)=><button key={h.hotspotId} disabled={locked} onClick={()=>onIntent({type:'explore',sceneId:h.sceneId,hotspotId:h.hotspotId})}>调查点 {n+1}</button>)}</div>}
   {game.items.length>0&&<><label className="gameplay-target">道具对象<select value={target} disabled={locked} onChange={e=>setTarget(e.target.value)}><option value="">由场景规则决定</option>{game.presentCharacterIds.map(id=><option key={id} value={id}>{name(id)}</option>)}</select></label><div className="gameplay-actions" aria-label="当前携带道具">{game.items.map((item,n)=><button key={item.itemId} disabled={locked} onClick={()=>onIntent({type:'use_item',itemId:item.itemId,...(target?{targetCharacterId:target}:{})})}>使用道具 {n+1} · ×{item.quantity}</button>)}</div></>}
   {!game.hotspots.length&&!game.items.length&&<p className="muted">当前没有可调查地点或携带道具。你可以继续对话，或选择故事中的选项。</p>}
   <small>每次操作先显示服务器报价，确认后由世界规则判定并推进。</small></>}
 </section>;
}
