import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
const go=readFileSync(new URL('../../../services/dreamecho-core/internal/operations/adapters/composition/development_approved_handoff.go',import.meta.url),'utf8');
const script=go.match(/const approvedPlayerEntryScript = `([^`]+)`/)[1];
function landing(hash){const a={hidden:true,href:''},message={textContent:''},location={hash,pathname:'/_dreamecho/development/approved-player-entry'},calls=[];vm.runInNewContext(script,{URLSearchParams,location,history:{replaceState:(...v)=>calls.push(v)},document:{getElementById:id=>id==='enter'?a:message}});return {a,message,calls};}
test('approved fragment stays exact for separate player click',()=>{const fragment='#dreamecho-approved-story?schemaVersion=1&authorPrincipalId=de_principal_'+ '1'.repeat(26)+'&publicationId=de_publication_'+ '2'.repeat(26)+'&publicationHash=sha256%3A'+ 'a'.repeat(64)+'&locale=en-US';const r=landing(fragment);assert.equal(r.a.href,'/'+fragment);assert.equal(r.a.hidden,false);assert.equal(r.calls.length,0);});
test('unknown or oversized fragment is removed',()=>{for(const f of ['#not-approved?token=secret','#dreamecho-approved-story?'+ 'x'.repeat(1024)]){const r=landing(f);assert.equal(r.a.hidden,true);assert.equal(r.calls[0][2],'/_dreamecho/development/approved-player-entry');assert.match(r.message.textContent,/Invalid/);}});
test('release uses approved player route rather than public preview',()=>{const panel=readFileSync(new URL('../src/publication-world-release-panel.tsx',import.meta.url),'utf8');assert.match(panel,/open-approved-player/);assert.doesNotMatch(panel,/playerPreviewHref/);});
