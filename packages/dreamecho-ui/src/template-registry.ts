import type {ContentDefinition,GameplayComponentAssemblyV1,GameplayComponentCatalogV1,GameplayComponentReferenceV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {canonicalJson,jsonFingerprint} from './fingerprint.ts';

// This leaf copy/freeze deliberately has no private-entry/revision dependency.
// Draft readers import this registry, so importing private-playtest here would
// cycle back through content-revisions to content-drafts.
function frozenPlaytest<T>(value:T):T{const copy=JSON.parse(canonicalJson(value));const freeze=(v:unknown):void=>{if(v&&typeof v==='object'){Object.values(v).forEach(freeze);Object.freeze(v);}};freeze(copy);return copy;}

export const gameplayRegistryProtocol='dreamecho.gameplay_components.v1' as const;
const version='1.0.0' as const;
const handlers={
 'builtin.story':{projection:'scene_catalog_v1',capability:'content.scene_catalog.v1'},
 'builtin.public_choices':{projection:'public_choices_v1',capability:'world.public_choices.v1'},
 'builtin.relationships':{projection:'relationship_effects_v1',capability:'world.relationship_effects.v1'},
 'builtin.scene_transitions':{projection:'scene_transitions_v1',capability:'world.public_scene_transition.v1'},
 'builtin.inventory':{projection:'inventory_v1',capability:'world.inventory.v1'},
 'builtin.exploration':{projection:'exploration_v1',capability:'world.exploration.v1'},
}as const;
type HandlerID=keyof typeof handlers;
const all=Object.keys(handlers).sort() as HandlerID[];
const templates={
 'builtin.branching_story':{required:['builtin.public_choices','builtin.scene_transitions','builtin.story'],allowed:['builtin.public_choices','builtin.relationships','builtin.scene_transitions','builtin.story']},
 'builtin.exploration_story':{required:['builtin.exploration','builtin.story'],allowed:['builtin.exploration','builtin.inventory','builtin.relationships','builtin.story']},
 'builtin.narrative_story':{required:['builtin.story'],allowed:['builtin.public_choices','builtin.relationships','builtin.story']},
 'builtin.sandbox_story':{required:['builtin.story'],allowed:all},
}as const;
const same=(a:unknown,b:unknown)=>canonicalJson(a)===canonicalJson(b);
function check(v:unknown):asserts v{if(!v)throw Error('Gameplay component configuration is unavailable or inconsistent');}
function closed(v:unknown,keys:readonly string[]):Record<string,unknown>{check(v&&typeof v==='object'&&!Array.isArray(v)&&Object.getPrototypeOf(v)===Object.prototype);const o=v as Record<string,unknown>;check(Object.keys(o).length===keys.length&&keys.every(k=>Object.hasOwn(o,k)));return o;}
const hash=(v:unknown):v is string=>typeof v==='string'&&/^sha256:[0-9a-f]{64}$/.test(v);
async function implementationHash(id:HandlerID):Promise<string>{const h=handlers[id],bytes=await crypto.subtle.digest('SHA-256',new TextEncoder().encode([gameplayRegistryProtocol,id,version,h.projection,h.capability].join('\n')));return 'sha256:'+Array.from(new Uint8Array(bytes),v=>v.toString(16).padStart(2,'0')).join('');}

export async function decodeGameplayComponentCatalog(value:unknown):Promise<GameplayComponentCatalogV1>{
 const c=frozenPlaytest(value) as GameplayComponentCatalogV1;closed(c,['schemaVersion','protocol','registryVersion','registryHash','components','templates','externalCodePolicy']);
 check(c.schemaVersion==='1'&&c.protocol===gameplayRegistryProtocol&&c.registryVersion===version&&hash(c.registryHash)&&Array.isArray(c.components)&&c.components.length===all.length&&Array.isArray(c.templates)&&c.templates.length===4);
 check(same(c.externalCodePolicy,{execution:'installed_deterministic_handlers',remoteScripts:false,publicInstallation:false,authority:'core_rules_only'}));
 for(const [index,d]of c.components.entries()){
  closed(d,['componentId','version','implementationHash','providerKind','configurationProjection','requiredCapabilities']);const id=all[index]!;
  check(d.componentId===id&&d.version===version&&d.providerKind==='builtin'&&d.configurationProjection===handlers[id].projection&&same(d.requiredCapabilities,[handlers[id].capability])&&d.implementationHash===await implementationHash(id));
 }
 for(const [index,t]of c.templates.entries()){
  closed(t,['templateId','version','requiredComponentIds','allowedComponentIds']);const id=Object.keys(templates).sort()[index] as keyof typeof templates;
  check(t.templateId===id&&t.version===version&&same(t.requiredComponentIds,templates[id].required)&&same(t.allowedComponentIds,templates[id].allowed));
 }
 const {registryHash,...body}=c;check(await jsonFingerprint(body)===registryHash);return c;
}

/** Projection handlers are closed data selectors. No field is an expression,
 * URL, script, grant, candidate or instruction to change a running world. */
export function gameplayComponentProjections(d:ContentDefinition):Readonly<Record<string,unknown>>{
 check(d.scenes.length>0);const sorted=[...d.scenes].sort((a,b)=>a.sceneId<b.sceneId?-1:a.sceneId>b.sceneId?1:0),g=d.worldAuthoring?.gameplay;
 const result:Record<string,unknown>={'builtin.story':{entrySceneId:d.entrySceneId??d.scenes[0]!.sceneId,scenes:sorted.map(s=>({sceneId:s.sceneId,characterIds:[...s.characterIds].sort()}))}};
 const choices=sorted.filter(s=>s.authoredChoices?.length).map(s=>({sceneId:s.sceneId,authoredChoices:s.authoredChoices}));
 const consequences=sorted.filter(s=>s.authoredChoiceConsequences?.length).map(s=>({sceneId:s.sceneId,authoredChoiceConsequences:s.authoredChoiceConsequences}));
 const transitions=sorted.filter(s=>s.authoredSceneTransitions?.length).map(s=>({sceneId:s.sceneId,authoredSceneTransitions:s.authoredSceneTransitions}));
 const rules=[...(g?.relationshipRules??[])].sort((a,b)=>a.ruleId<b.ruleId?-1:a.ruleId>b.ruleId?1:0);
 if(choices.length)result['builtin.public_choices']=choices;
 if(consequences.length||rules.length)result['builtin.relationships']={authoredChoiceConsequences:consequences,relationshipRules:rules};
 if(transitions.length)result['builtin.scene_transitions']=transitions;
 if(g?.items.length)result['builtin.inventory']=[...g.items].sort((a,b)=>a.itemId<b.itemId?-1:a.itemId>b.itemId?1:0);
 if(g?.hotspots.length)result['builtin.exploration']=[...g.hotspots].sort((a,b)=>a.hotspotId<b.hotspotId?-1:a.hotspotId>b.hotspotId?1:0);
 return result;
}

export function validateGameplayAssemblyShape(value:unknown):GameplayComponentAssemblyV1{
 const a=value as GameplayComponentAssemblyV1;closed(a,['schemaVersion','protocol','registryVersion','registryHash','templateId','templateVersion','components','requiredCapabilities']);
 check(a.schemaVersion==='1'&&a.protocol===gameplayRegistryProtocol&&a.registryVersion===version&&hash(a.registryHash)&&Object.hasOwn(templates,a.templateId)&&a.templateVersion===version&&Array.isArray(a.components)&&a.components.length>=1&&a.components.length<=6&&Array.isArray(a.requiredCapabilities));
 let last='';for(const r of a.components){closed(r,['componentId','version','implementationHash','configurationHash']);check(Object.hasOwn(handlers,r.componentId)&&r.componentId>last&&r.version===version&&hash(r.implementationHash)&&hash(r.configurationHash));last=r.componentId;}
 const caps=a.components.map(r=>handlers[r.componentId as HandlerID].capability).sort();check(same(caps,a.requiredCapabilities));return a;
}

export async function validateGameplayAssemblyConfiguration(d:ContentDefinition,catalog?:GameplayComponentCatalogV1):Promise<void>{
 if(!d.componentAssembly)return;
 const a=validateGameplayAssemblyShape(d.componentAssembly),projections=gameplayComponentProjections(d),ids=Object.keys(projections).sort(),template=templates[a.templateId as keyof typeof templates];
 check(same(ids,a.components.map(r=>r.componentId))&&template.required.every(id=>ids.includes(id))&&ids.every(id=>(template.allowed as readonly string[]).includes(id)));
 if(catalog)check(a.registryVersion===catalog.registryVersion&&a.registryHash===catalog.registryHash);
 for(const r of a.components)check(await implementationHash(r.componentId as HandlerID)===r.implementationHash&&await jsonFingerprint(projections[r.componentId])===r.configurationHash);
}

/** Explicit author adoption seals current local rule data; it invokes no Core
 * write. The existing save/CAS and exact-version playtest remain separate. */
export async function bindGameplayTemplate(d:ContentDefinition,catalogInput:GameplayComponentCatalogV1,templateId:string):Promise<ContentDefinition>{
 const source=frozenPlaytest(d),catalog=await decodeGameplayComponentCatalog(catalogInput),template=catalog.templates.find(t=>t.templateId===templateId);check(template);
 const projections=gameplayComponentProjections(source),ids=Object.keys(projections).sort();check(template.requiredComponentIds.every(id=>ids.includes(id))&&ids.every(id=>template.allowedComponentIds.includes(id)));
 const components:GameplayComponentReferenceV1[]=[],capabilities:string[]=[];
 for(const id of ids){const descriptor=catalog.components.find(c=>c.componentId===id);check(descriptor);components.push({componentId:id,version:descriptor.version,implementationHash:descriptor.implementationHash,configurationHash:await jsonFingerprint(projections[id])});capabilities.push(...descriptor.requiredCapabilities);}
 const assembly:GameplayComponentAssemblyV1={schemaVersion:'1',protocol:gameplayRegistryProtocol,registryVersion:catalog.registryVersion,registryHash:catalog.registryHash,templateId:template.templateId,templateVersion:template.version,components,requiredCapabilities:[...new Set(capabilities)].sort() as GameplayComponentAssemblyV1['requiredCapabilities']};
 const next={...source,componentAssembly:assembly};await validateGameplayAssemblyConfiguration(next,catalog);return next;
}

