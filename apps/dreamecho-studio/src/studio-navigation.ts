/** Pairing is resolved by the trusted host, without exposing either credential. */
export function playerPreviewHref(connected:boolean):string|undefined{
  return connected?'/_dreamecho/development/open-player-preview':undefined;
}
