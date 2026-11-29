import{useSyncExternalStore}from'react';
import type{PerformanceGenerationController}from'./performance-generation-controller.ts';
import{useStudioI18n,type StudioCatalog}from'./i18n.tsx';
import{canonicalJson}from'../../../packages/dreamecho-ui/src/fingerprint.ts';
const catalog={
 save:{en:'Adopt and save a new version',zh:'采用并保存新版本'},
 note:{en:'Only this reviewed field is replaced. Other editor fields are saved together. No new generation or charge; this does not publish.',zh:'只替换已核对的当前字段，其它编辑内容一并保存。不会再次生成或扣费，也不会发布。'},
 idle:{en:'Review the candidate before saving it with its source lineage.',zh:'请先检查候选内容，再连同来源血缘保存。'},
 saving:{en:'Saving the adoption original…',zh:'正在保存采用原记录…'},
 unknown:{en:'The adoption outcome is unresolved. Inspect the exact original; no new write or purchase is sent automatically.',zh:'采用结果仍未确定。请核验原记录，不会自动重写或重新购买。'},
 saved:{en:'Adoption saved. The receipt is metadata only. Load the saved version explicitly to refresh the editor.',zh:'已保存采用记录。回执只含元数据，请明确读取已保存版本来更新编辑器。'},
 rejected:{en:'Adoption could not be confirmed. Preserve local edits; inspect the original or review the current version.',zh:'无法确认采用结果。保留本地编辑，请核验原记录或检查当前版本。'},
 recover:{en:'Inspect adoption original',zh:'核验采用原记录'},load:{en:'Load saved version',zh:'读取已保存版本'},original:{en:'Adoption recovery reference',zh:'采用恢复引用'},
}as const satisfies StudioCatalog;
export function GenerationAdoptionActions({controller,connected}:{controller:PerformanceGenerationController;connected:boolean}){
 const{t}=useStudioI18n(catalog),state=useSyncExternalStore(controller.subscribe,()=>controller.state,()=>controller.state);
 const blocked=!connected||state.reading||state.adoptionStatus==='saving'||['disposed','forbidden'].includes(state.phase);
 return <section aria-label={t('save')}><p>{t('note')}</p><p role="status">{t(state.adoptionStatus)}</p>
  <div className="generation-actions">
   {state.candidate&&<button type="button" className="primary" disabled={blocked||!controller.canAdoptAndSave} onClick={()=>void controller.adoptAndSave()}>{t('save')}</button>}
   {state.adoptionOriginal&&<button type="button" disabled={blocked} onClick={()=>void controller.recoverAdoption()}>{t('recover')}</button>}
   {state.adoptionReceipt&&<button type="button" disabled={blocked||!controller.canLoadAdoptedVersion} onClick={()=>void controller.loadAdoptedVersion()}>{t('load')}</button>}
  </div>
  {state.adoptionOriginal&&<details><summary>{t('original')}</summary><pre>{canonicalJson(state.adoptionOriginal)}</pre></details>}
 </section>;
}
