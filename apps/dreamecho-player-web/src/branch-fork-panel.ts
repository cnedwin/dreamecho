import {createElement as h,useEffect,useLayoutEffect,useMemo,useRef,useState,useSyncExternalStore} from 'react';
import {BranchForkController} from './branch-fork.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';

export function BranchForkPanel({runtime,state}:{runtime:PlayerRuntime;state:PlayerState}){
 const controller=useMemo(()=>state.mode==='connected'?new BranchForkController(runtime.session,runtime.network):null,[runtime,state.sessionGeneration,state.mode]);
 const snapshot=useSyncExternalStore(fn=>controller?controller.subscribe(fn):()=>{},()=>controller?.state??null),[cutoff,setCutoff]=useState('');
 const scope=state.mode==='connected'&&state.world?{instanceId:state.world.instanceId,branchId:runtime.activeBranchId!,worldRevision:runtime.activeWorldRevision}:null;
 useLayoutEffect(()=>{controller?.observe(scope);},[controller,scope?.instanceId,scope?.branchId,scope?.worldRevision]);
 const mount=useRef<{controller:BranchForkController|null}|null>(null);
 useEffect(()=>{const own={controller};mount.current=own;return()=>queueMicrotask(()=>{if(mount.current===own||mount.current?.controller!==controller)controller?.dispose();});},[controller]);
 if(!controller||!snapshot||!scope)return null;
 const busy=state.busy||runtime.hasUnresolvedQuote||!!state.quote||!!state.operation&&!['committed','aborted','disposed'].includes(state.operation.state),value=cutoff===''?scope.worldRevision:Number(cutoff),valid=Number.isSafeInteger(value)&&value>=0&&value<=scope.worldRevision;
 const notices={ready:'选择一个已保存事件，创建独立剧情分支。',creating:'正在创建分支…',unknown:'结果尚未确认。请检查原创建请求，保留原分支和原请求。',created:'分支已保存，可以进入继续故事。',history_unavailable:'这个历史事件没有精确存档，暂时不能分叉。可以选择之后保存的事件。',conflict:'原分支进度已变化或原请求冲突。请刷新当前分支后重新选择。',unavailable:'当前无法创建分支，请重新检查授权与进度。',disposed:''};
 return h('details',{className:'branch-fork-panel'},h('summary',null,'分支存档'),h('p',null,`当前分支事件 ${scope.worldRevision}`),h('p',{role:'status'},notices[snapshot.reason]),
  snapshot.original?h('p',null,`原创建位置：事件 ${snapshot.original.request.forkAtEventSequence}`):h('label',null,'从事件创建',h('input',{type:'number',min:0,max:scope.worldRevision,step:1,value:cutoff,placeholder:String(scope.worldRevision),disabled:busy||snapshot.phase==='creating',onChange:(event:{currentTarget:{value:string}})=>setCutoff(event.currentTarget.value)})),
  snapshot.phase==='unknown'?h('button',{type:'button',disabled:busy,onClick:()=>void controller.retry()},'检查原创建结果'):snapshot.phase==='created'&&snapshot.result?h('button',{type:'button',disabled:busy,onClick:()=>void runtime.useTimelineBranch(snapshot.result!)},'进入这个分支'):snapshot.phase==='rejected'?h('button',{type:'button',disabled:busy,onClick:()=>controller.resetRejected()},'重新选择分叉位置'):h('button',{type:'button',disabled:busy||!valid||snapshot.phase==='creating',onClick:()=>void controller.create(value)},'保存新分支'),
  snapshot.original?h('details',null,h('summary',null,'原创建请求'),h('pre',null,JSON.stringify(snapshot.original,null,2))):null);
}
