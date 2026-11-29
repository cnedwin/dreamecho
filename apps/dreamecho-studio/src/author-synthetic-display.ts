// This host marker is presentation only. Core readiness, source rights and
// verified original receipts remain the authority for every generation action.
export function authorSyntheticDevelopmentDisplay():boolean {
  if(typeof document==='undefined')return false;
  const markers=document.querySelectorAll<HTMLMetaElement>('meta[name="dreamecho-author-synthetic"]');
  return markers.length===1&&markers[0]?.getAttribute('content')==='synthetic_fixture';
}
