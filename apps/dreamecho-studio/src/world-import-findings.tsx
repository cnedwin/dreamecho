import {useEffect,useId,useState} from 'react';
import type {DreamEchoWorldImportFinding} from './world-import-preview.ts';
import {useStudioI18n} from './i18n.tsx';
import {worldImportFindingsCatalog,worldImportFindingCodeText} from './world-import-findings-i18n.ts';
import './world-import-findings.css';

type Filter='all'|'problems';
const pageSize=20,maximumFindings=512;

/** Pure navigation over the complete report; evidence strings/objects are never rewritten. */
export function worldImportFindingPage(findings:readonly DreamEchoWorldImportFinding[],filter:Filter,requestedPage:number){
 const counts={total:findings.length,mapped:0,unsupported:0,error:0};
 for(const finding of findings)counts[finding.disposition]++;
 const selected=filter==='all'?findings:findings.filter(finding=>finding.disposition!=='mapped');
 const exceeded=findings.length>maximumFindings,pageCount=exceeded?1:Math.max(1,Math.ceil(selected.length/pageSize));
 const pageIndex=Math.max(0,Math.min(pageCount-1,Number.isFinite(requestedPage)?Math.floor(requestedPage):0));
 const rows=exceeded?[]:selected.slice(pageIndex*pageSize,(pageIndex+1)*pageSize);
 return{counts,filteredCount:selected.length,exceeded,pageCount,pageIndex,rows,start:rows.length?pageIndex*pageSize+1:0,end:rows.length?pageIndex*pageSize+rows.length:0};
}

/** Read-only React text: no URL fetch/link, source cache, draft adoption or save state. */
export function WorldImportFindings({findings}:{findings:readonly DreamEchoWorldImportFinding[]}){
 const {t,locale,formatNumber}=useStudioI18n(worldImportFindingsCatalog),id=useId();
 const [filter,setFilter]=useState<Filter>('all'),[index,setIndex]=useState(0);
 useEffect(()=>{setIndex(0);setFilter('all');},[findings]);
 const page=worldImportFindingPage(findings,filter,index);
 const pointer=(value:string)=><><code>{value===''?'""':value}</code>{value===''&&<span className="world-finding-root">{t('root')}</span>}</>;
 return <section className="world-import-findings" aria-labelledby={`${id}-title`}><h3 id={`${id}-title`}>{t('title')}</h3>
  <dl className="world-findings-counts">{(['total','mapped','unsupported','error'] as const).map(kind=><div key={kind}><dt>{t(kind)}</dt><dd>{formatNumber(page.counts[kind])}</dd></div>)}</dl>
  <div className="world-findings-filters" role="group" aria-label={t('filters')}>{(['all','problems'] as const).map(value=><button type="button" key={value} aria-pressed={filter===value} onClick={()=>{setFilter(value);setIndex(0);}}>{t(value)}</button>)}</div>
  {page.exceeded?<p role="status">{t('exceeded')}</p>:<><p className="world-findings-showing" aria-live="polite">{t('showing',{start:page.start,end:page.end,total:page.filteredCount})}</p>
   {page.rows.length?<ol className="world-findings-list" start={page.start}>{page.rows.map(finding=><li key={finding.pointer}><article className={`world-finding-row world-finding-${finding.disposition}`}>
    <strong className="world-finding-status">{t(finding.disposition)}</strong><dl>
     <div><dt>{t('pointer')}</dt><dd>{pointer(finding.pointer)}</dd></div>
     <div><dt>{t('raw')}</dt><dd><pre>{finding.raw}</pre></dd></div>
     <div><dt>{t('targets')}</dt><dd>{finding.targets.length?<ul>{finding.targets.map(target=><li key={target}>{pointer(target)}</li>)}</ul>:<><code>[]</code><span className="world-finding-root">{t('noTargets')}</span></>}</dd></div>
     <div><dt>{t('code')}</dt><dd><code>{finding.code===null?'null':finding.code}</code><p>{worldImportFindingCodeText(locale,finding.code)}</p></dd></div>
    </dl>
   </article></li>)}</ol>:<p>{t(filter==='problems'?'noProblems':'empty')}</p>}
   <nav className="world-findings-pages" aria-label={t('pages')}><button type="button" disabled={page.pageIndex===0} onClick={()=>setIndex(page.pageIndex-1)}>{t('previous')}</button><span>{t('page',{page:page.pageIndex+1,pages:page.pageCount})}</span><button type="button" disabled={page.pageIndex>=page.pageCount-1} onClick={()=>setIndex(page.pageIndex+1)}>{t('next')}</button></nav>
  </>}
 </section>;
}
