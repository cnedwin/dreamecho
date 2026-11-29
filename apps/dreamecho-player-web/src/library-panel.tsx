import {useState} from 'react';
import type {PlayerRuntime,PlayerState} from './runtime.ts';
import {previewDefinition} from '../../../packages/dreamecho-ui/src/preview.ts';
import {UGCCreationPanel} from './ugc-creation-panel.tsx';

export function PlayerLibraryPanel({runtime,state,onChat}:{runtime:PlayerRuntime;state:PlayerState;onChat:()=>void}){
 const [query,setQuery]=useState(''),[selected,setSelected]=useState<string|null>(null),[grant,setGrant]=useState('');
 const entry=state.privatePlaytest?.entry,projection=entry?.projection,characters=projection?.characters??(state.mode==='preview'?previewDefinition.characters:[]);
 const story=projection as unknown as {worldStory?:{background:string;playerIdentity:string;rules:string;opening:{narration:string;suggestions:readonly string[]}};scenes?:readonly {sceneId:string;title:string;description:string}[]}|undefined;
 const suggestions=story?.worldStory?.opening.suggestions??[];
 const filtered=characters.filter(c=>`${c.displayName} ${c.publicDescription}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())),detail=characters.find(c=>c.characterId===selected);
 return <div className="player-library"><p className="library-kicker">DREAMECHO 实验故事库</p>
  <UGCCreationPanel runtime={runtime} connected={state.mode==='connected'}/><h3>{projection?.title??(state.mode==='preview'?previewDefinition.title:'打开授权剧场')}</h3><p>{projection?.synopsis??(state.mode==='preview'?previewDefinition.synopsis:'从Studio已有试玩链接进入，或输入现有授权编号。')}</p>
  {state.mode==='connected'&&!state.world&&<form className="library-entry" onSubmit={e=>{e.preventDefault();if(/^de_playtestgrant_[0-9a-hjkmnp-tv-z]{26}$/.test(grant))void runtime.selectPrivatePlaytest(grant);}}><label>现有剧场授权<input value={grant} autoComplete="off" onChange={e=>setGrant(e.target.value.trim())} placeholder="de_playtestgrant_…" maxLength={64}/></label><button type="submit" disabled={state.busy||!/^de_playtestgrant_[0-9a-hjkmnp-tv-z]{26}$/.test(grant)}>读取剧场</button></form>}
  {story?.worldStory&&<details><summary>故事背景与玩家身份</summary><p>{story.worldStory.background}</p><h4>你的身份</h4><p>{story.worldStory.playerIdentity}</p><h4>世界规则</h4><p>{story.worldStory.rules}</p></details>}
  {characters.length>0&&<><label className="library-search">搜索角色<input value={query} onChange={e=>setQuery(e.target.value)} placeholder="名字或公开介绍" maxLength={128}/></label><div className="library-grid">{filtered.map(c=><button key={c.characterId} className={selected===c.characterId?'selected':''} onClick={()=>setSelected(c.characterId)}><span className="library-avatar">{[...c.displayName][0]??'◇'}</span><strong>{c.displayName}</strong><p>{c.publicDescription}</p></button>)}</div>{!filtered.length&&<p>没有匹配的角色。</p>}</>}
  {detail&&<article className="library-detail"><h3>{detail.displayName}</h3><p>{detail.publicDescription}</p><button className="primary" onClick={onChat}>{state.world?'回到剧场聊天':'查看剧场入口'}</button></article>}
  {story?.scenes&&<details><summary>剧场场景 · {story.scenes.length}</summary>{story.scenes.map(s=><article key={s.sceneId}><h4>{s.title}</h4><p>{s.description}</p></article>)}</details>}
  {suggestions.length>0&&<details><summary>开场提示</summary>{suggestions.map((s,n)=><p key={n}>{s}</p>)}</details>}
  {state.mode==='connected'&&characters.length===0&&<p className="muted">当前没有可读角色。读取现有剧场授权后，可浏览该剧场允许公开的完整角色阵容。</p>}
 </div>;
}

export function ResumeStoryPanel({runtime,state}:{runtime:PlayerRuntime;state:PlayerState}){
 const [instance,setInstance]=useState(''),[run,setRun]=useState('');
 return <details className="resume-story"><summary>恢复已保存的世界与回合</summary><p>使用原世界和原回合编号重新读取进度。私有剧场请先恢复已有授权和原创建回执。</p><form onSubmit={e=>{e.preventDefault();void runtime.resumeWorld(instance,run);}}><label>世界编号<input value={instance} onChange={e=>setInstance(e.target.value.trim())} autoComplete="off" maxLength={64}/></label><label>原回合编号<input value={run} onChange={e=>setRun(e.target.value.trim())} autoComplete="off" maxLength={64}/></label><button type="submit" disabled={state.busy||!/^de_instance_[0-9a-hjkmnp-tv-z]{26}$/.test(instance)||!/^de_run_[0-9a-hjkmnp-tv-z]{26}$/.test(run)}>读取原进度</button></form></details>;
}
