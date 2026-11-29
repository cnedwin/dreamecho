import {useEffect,useRef,useState} from 'react';
import type {ImageVideoExecutionClient,ImageVideoReceipt} from '../../../packages/dreamecho-ui/src/image-video-execution.ts';

type RecoveryView={client:ImageVideoExecutionClient;items:ImageVideoReceipt[];cursor:string|null;busy:boolean;message:string};
const empty=(client:ImageVideoExecutionClient):RecoveryView=>({client,items:[],cursor:null,busy:false,message:''});
export function PlayerImageVideoAccountRecovery({client,pending}:{client:ImageVideoExecutionClient;pending:boolean}){
 const [view,setView]=useState<RecoveryView>(()=>empty(client));
 const current=useRef(client),mounted=useRef(false);current.current=client;
 useEffect(()=>{mounted.current=true;setView(empty(client));const unsubscribe=client.subscribeCleared(()=>{if(mounted.current&&current.current===client)setView(empty(client));});return()=>{mounted.current=false;unsubscribe();};},[client]);
 function valid(){if(!mounted.current||current.current!==client)return false;try{client.assertCurrent();return true;}catch{return false;}}
 function update(fn:(v:RecoveryView)=>RecoveryView){if(!valid())return;setView(v=>valid()&&v.client===client?fn(v):v);}
 let active=false;try{client.assertCurrent();active=true;}catch{/* Cleared sessions never display their prior data. */}
 const shown=active&&view.client===client?view:empty(client);
 async function list(more:boolean){if(!valid())return;update(v=>({...v,busy:true,message:''}));try{const page=await client.discoverOriginals(10,more?shown.cursor:null);update(v=>({...v,items:more?[...v.items,...page.originals]:page.originals,cursor:page.nextBeforeOperationId,message:!page.originals.length?'未找到更多已接收任务；这不能确定其他任务的状态。 / No more admitted operations found; other operations may still be unknown.':''}));}catch{update(v=>({...v,message:'暂时无法读取账号任务，请稍后重试。 / Account operations are unavailable; try again later.'}));}finally{update(v=>({...v,busy:false}));}}
 async function recover(id:string){if(!valid())return;update(v=>({...v,busy:true,message:''}));try{const result=await client.recoverDiscoveredOriginal(id);update(v=>({...v,message:result.kind==='not_located'?'暂未定位原任务，请继续查询。 / Original not located yet; inspect again later.':'原任务已恢复，请在下方查看状态。 / Original restored; inspect its status below.'}));}catch{update(v=>({...v,message:'恢复或查询暂不可用；若已保存原任务，请在下方继续查询。 / Recovery or inspection is unavailable; inspect the retained original below.'}));}finally{update(v=>({...v,busy:false}));}}
 return <section aria-label="账号任务恢复 / Account operation recovery"><h3>从账号恢复任务 / Recover an account operation</h3><p>列表仅用于查找原任务；媒体访问仍需单独授权。 / This list locates originals; media access requires separate authorization.</p><button type="button" disabled={!active||shown.busy} onClick={()=>void list(false)}>查询账号任务 / Find account operations</button>{shown.items.length>0&&<ul>{shown.items.map(item=><li key={item.operationId}><span>{item.operationId} · {item.state} · {item.acceptedAt}</span> <button type="button" disabled={shown.busy||pending} onClick={()=>void recover(item.operationId)}>恢复此原任务 / Recover original</button></li>)}</ul>}{shown.cursor&&<button type="button" disabled={shown.busy} onClick={()=>void list(true)}>加载更多 / Load more</button>}{shown.message&&<p role="status">{shown.message}</p>}</section>;
}
