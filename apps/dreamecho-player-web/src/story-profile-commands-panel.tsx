import {useEffect,useMemo,useRef,useState,useSyncExternalStore} from 'react';
import type {MemoryRecord,SourceRef,StoryProfileCommandRequestV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {StoryProfileCommandsHttp,storyCommandQuery,type StoryCommandScope} from '../../../packages/dreamecho-ui/src/story-profile-commands.ts';
import {PlayerMemoryHttp} from '../../../packages/dreamecho-ui/src/player-memory-controls.ts';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {StoryProfileCommandsController,pendingStoryProfileCommands} from './story-profile-commands.ts';
import type {StoryProfilesController} from './story-profiles.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';
import './story-profile-commands.css';
type Candidate={record:MemoryRecord;primary?:SourceRef;purpose?:'story_generation'|'character_response'};

function StatementForm({controller,relationship}:{controller:StoryProfileCommandsController;relationship:boolean}){
 const view=useSyncExternalStore(controller.subscribe,()=>controller.state),[statement,setStatement]=useState(''),[reviewed,setReviewed]=useState(false),[action,setAction]=useState<StoryProfileCommandRequestV1['action']>(relationship?'relationship_feedback':'correct');
 const mounted=useRef<{controller:StoryProfileCommandsController}|null>(null);useEffect(()=>{const owner={controller};mounted.current=owner;return()=>queueMicrotask(()=>{if(mounted.current===owner||mounted.current?.controller!==controller)controller.dispose();});},[controller]);
 const edit=()=>{controller.clearReview();setReviewed(false);};
 return <div className="story-statement-form"><p>{relationship?'你的反馈将作为你确实表达过的故事陈述保存，供角色以后参考。角色的情绪、信任和关系数值不会直接改变。':'“明确”表示你确实表达或确认过这段故事陈述。它不证明故事中的事情已经发生，也不会成为账号资料。'}</p>{!relationship&&<label>这次表达<select disabled={controller.locked} value={action} onChange={e=>{edit();setAction(e.target.value as typeof action);}}><option value="correct">我想补充或更正自己的表述</option><option value="confirm">我确认下面这些话是我的表述</option></select></label>}<label>请完整写下你现在要表达的话<textarea value={statement} maxLength={640} disabled={controller.locked} onChange={e=>{edit();setStatement(e.target.value);}} rows={4}/></label><small>{[...statement].length} / 320 字。原结论不会被自动复制到这里。</small><label className="story-statement-ack"><input type="checkbox" checked={reviewed} disabled={controller.locked} onChange={e=>{controller.clearReview();setReviewed(e.target.checked);}}/>我已读过上面的完整陈述，希望将它作为我对这个角色的故事表达保存。</label><button type="button" disabled={controller.locked||!reviewed||!statement.trim()||[...statement].length>320} onClick={()=>void controller.review(action,statement)}>核对来源并审阅陈述</button>{view.phase==='review'&&view.original&&<div className="story-statement-review"><strong>本次将保存你亲自提交的完整陈述</strong><blockquote>{view.original.request.statement}</blockquote><p>旧的对话、时间、反例与限制保留为原记录。新陈述使用独立来源。</p><button type="button" className="primary" onClick={()=>void controller.submit()}>确认提交这段陈述</button></div>}{view.notice&&<p role="status">{view.notice}</p>}{view.phase==='unknown'&&<button type="button" onClick={()=>void controller.recover()}>检查同一原提交</button>}{view.original&&['unknown','recovering'].includes(view.phase)&&<details><summary>原提交恢复引用</summary><pre>{JSON.stringify({scope:view.original.scope,...view.original.query},null,2)}</pre><p>未找到原记录不等于没有保存；核对前不要生成新提交。</p></details>}{view.receipt&&<p>已保存{view.receipt.resultKind==='relationship_feedback'?'你的关系印象反馈':'你的明确故事陈述'}，可重新读取记忆查看。</p>}</div>;
}

export function StoryProfileCommandComposer({runtime,scope,worldRevision,candidates,title}:{runtime:PlayerRuntime;scope:StoryCommandScope;worldRevision:number;candidates:readonly Candidate[];title:string}){
 const [selection,setSelection]=useState(''),[controller,setController]=useState<StoryProfileCommandsController|null>(null),[notice,setNotice]=useState(''),version=useRef(0),http=useMemo(()=>new StoryProfileCommandsHttp(runtime.session,runtime.network),[runtime]);
 useEffect(()=>()=>{version.current++;},[]);useEffect(()=>()=>controller?.dispose(),[controller]);
 const select=async(index:string)=>{const v=++version.current;controller?.dispose();setController(null);setSelection(index);setNotice('');const candidate=candidates[Number(index)];if(!candidate||index==='')return;try{const binding=runtime.session.capture();let primary=candidate.primary,purpose=candidate.purpose;
   if(!primary||!purpose){const sourceApi=new PlayerMemoryHttp(runtime.session,runtime.network);for(const ref of candidate.record.sourceManifest.sources){const source=await sourceApi.readSource({...scope,memoryId:candidate.record.memoryId,observerCharacterId:candidate.record.observerCharacterId},{schemaVersion:'1',observerCharacterId:candidate.record.observerCharacterId,source:ref});runtime.session.assertCurrent(binding);if(v!==version.current)return;if(source.kind==='available'&&(source.purpose==='story_generation'||source.purpose==='character_response')){primary=source.primarySource;purpose=source.purpose;break;}}}
   if(!primary||!purpose)throw Error('current_source_unavailable');const query=await storyCommandQuery(scope,candidate.record,primary,purpose,worldRevision);runtime.session.assertCurrent(binding);if(v!==version.current)return;setController(new StoryProfileCommandsController(runtime.session,http,scope,query));
  }catch{if(v===version.current)setNotice('当前原记录或来源不可核对，请重新读取记忆后再决定。');}};
 if(!candidates.length)return null;
 return <section className="story-profile-command-composer" aria-label={title}><h3>{title}</h3><label>选择你要回应的原记录<select value={selection} onChange={e=>void select(e.target.value)}><option value="">选择原记录</option>{candidates.map(({record},index)=><option key={record.memoryId} value={String(index)}>{record.layer==='l4_semantic'?(record.fact.subjectKind==='player_persona'?'剧情身份结论':'角色视角结论'):'关系印象'} · {new Date(record.recordedAt).toLocaleString()}</option>)}</select></label>{notice&&<p role="status">{notice}</p>}{controller&&<StatementForm key={selection} controller={controller} relationship={candidates[Number(selection)]?.record.layer==='l5_relationship'}/>}</section>;
}

export function StoryProfileCommandsSection({runtime,profiles}:{runtime:PlayerRuntime;profiles:StoryProfilesController}){
 const read=useSyncExternalStore(profiles.subscribe,()=>profiles.state),value=read.value;if(!value)return null;const s=value.snapshot;
 const candidates=s.evidence.filter(v=>v.memory.layer==='l4_semantic').map(v=>{const record=v.memory as MemoryRecord;if(record.layer!=='l4_semantic'||record.fact.subjectKind==='real_user')throw Error('Invalid story view');return {record,primary:record.sourceManifest.sources.find(ref=>ref.sourceId===v.primarySourceId)!,purpose:record.fact.purpose as 'story_generation'|'character_response'};});
 return <StoryProfileCommandComposer key={value.snapshotHash} runtime={runtime} scope={s.scope} worldRevision={s.worldRevision} candidates={candidates} title="明确表达与故事画像更正"/>;
}

export function StoryRelationshipFeedbackSection({runtime,state,records,observerCharacterId}:{runtime:PlayerRuntime;state:PlayerState;records:readonly MemoryRecord[];observerCharacterId:string}){
 const tenant=state.privatePlaytest?.entry?.binding.scope.tenantId??state.approvedExperiment?.entry?.binding.scope.tenantId??state.displayEntry?.binding.scope.tenantId??records.find(record=>record.layer==='l5_relationship'&&record.observerCharacterId===observerCharacterId&&record.scope.instanceId===state.world?.instanceId&&record.scope.branchId===runtime.activeBranchId)?.scope.tenantId;
 if(state.mode!=='connected'||!state.world||!runtime.activeBranchId||!tenant)return null;
 const scope={tenantId:tenant,instanceId:state.world.instanceId,branchId:runtime.activeBranchId},candidates=records.filter(record=>record.layer==='l5_relationship'&&record.lifecycle==='active'&&record.observerCharacterId===observerCharacterId).map(record=>({record}));
 return <StoryProfileCommandComposer key={canonicalJson({scope,observerCharacterId,worldRevision:runtime.activeWorldRevision,records:candidates.map(v=>[v.record.memoryId,v.record.revision])})} runtime={runtime} scope={scope} worldRevision={runtime.activeWorldRevision} candidates={candidates} title="对关系印象提供明确反馈"/>;
}

export function StoryProfilePendingCommandsSection({runtime,state,observerCharacterId}:{runtime:PlayerRuntime;state:PlayerState;observerCharacterId:string}){
 const [selected,setSelected]=useState<StoryProfileCommandsController|null>(null),[refresh,setRefresh]=useState(0),pending=state.world&&runtime.activeBranchId?pendingStoryProfileCommands(runtime.session,state.world.instanceId,runtime.activeBranchId,observerCharacterId):[];
 useEffect(()=>{setSelected(null);return()=>selected?.dispose();},[state.sessionGeneration,state.world?.instanceId,runtime.activeBranchId,observerCharacterId]);
 useEffect(()=>()=>selected?.dispose(),[selected]);
 const o=selected?.state.original,receipt=selected?.state.receipt,bound=!!state.world&&((o?.scope.instanceId===state.world.instanceId&&o.scope.branchId===runtime.activeBranchId&&o.request.observerCharacterId===observerCharacterId)||(receipt?.scope.instanceId===state.world.instanceId&&receipt.scope.branchId===runtime.activeBranchId&&receipt.observerCharacterId===observerCharacterId));
 if(!pending.length&&!bound)return null;
 return <section className="story-profile-command-composer" data-refresh={refresh}><h3>待核对的故事陈述</h3><p>即使原结论已经不可读，也可以核对同一原提交的回执。未找到不证明没有保存。</p>{pending.map(o=><button type="button" key={o.query.idempotencyKey} onClick={()=>{selected?.dispose();setSelected(new StoryProfileCommandsController(runtime.session,new StoryProfileCommandsHttp(runtime.session,runtime.network),o.scope,o.request));setRefresh(v=>v+1);}}>核对原提交 · {o.query.idempotencyKey.slice(-6)}</button>)}{selected&&bound&&<StatementForm controller={selected} relationship={selected.state.original?.request.action==='relationship_feedback'}/>}</section>;
}

