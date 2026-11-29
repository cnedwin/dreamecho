/** A receipt preserves the original world; renewing its display lease only reads current authority. */
export function ApprovedAccessNotice({opened,hasAccess,busy,locale,onRefresh}:Readonly<{opened:boolean;hasAccess:boolean;busy:boolean;locale:string;onRefresh:()=>void}>){
 if(!opened||hasAccess)return null;
 const zh=locale.toLowerCase().startsWith('zh');
 return <section className="approved-experiment" aria-label={zh?'故事访问权':'Story access'}><p role="status">{zh?'当前故事读取权已到期。刷新后继续；原世界、输入和原操作仍然保留。':'Story read access has expired. Refresh to continue; your original world, input and operation are preserved.'}</p><button type="button" disabled={busy} onClick={onRefresh}>{zh?'刷新故事访问权':'Refresh story access'}</button></section>;
}
