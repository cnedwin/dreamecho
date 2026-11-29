import type {PerformanceGenerationController} from './performance-generation-controller.ts';
export function AuthorCapabilityConsent({controller,blocked,zh}:{controller:PerformanceGenerationController;blocked:boolean;zh:boolean}){
 if(!controller.productionSelected)return null;
 const c=controller.state.procurement,locked=blocked||!controller.canEditProcurement;
 return <fieldset disabled={locked}><legend>{zh?'生成与备选方案':'Generation and backup options'}</legend>
 <label><input type="checkbox" checked={c.allowBackup} onChange={e=>controller.editProcurement({allowBackup:e.target.checked,allowUncertainPrimaryBackup:false,maxGenerationCalls:e.target.checked?2:1,maxReadOnlyPollCalls:0})}/>{zh?'允许已报价的备选模型':'Allow quoted backup models'}</label>
 <label><input type="checkbox" disabled={!c.allowBackup} checked={c.allowUncertainPrimaryBackup} onChange={e=>controller.editProcurement({...c,allowUncertainPrimaryBackup:e.target.checked,maxGenerationCalls:Math.max(c.maxGenerationCalls,e.target.checked?2:1)})}/>{zh?'首个调用结果尚不确定时，允许一次备选调用':'Allow one backup call while the first outcome is uncertain'}</label>
 <label>{zh?'最多生成调用次数':'Maximum generation calls'}<input type="number" min={c.allowUncertainPrimaryBackup?2:1} max={c.allowUncertainPrimaryBackup?5:4} disabled={!c.allowBackup} value={c.maxGenerationCalls} onChange={e=>controller.editProcurement({...c,maxGenerationCalls:Number(e.target.value)})}/></label>
 <p>{zh?'这些选择会写入报价。备选调用不会额外收取钻石；确认报价前不会开始生成。':'These choices are frozen in the quote. Backup calls do not add diamond charges. Generation starts only after quote confirmation.'}</p>
 </fieldset>;
}
