/** Current Core gameplay metadata. Never execution or pricing authority. */
export type PlayerGameplayState=Readonly<{schemaVersion:'1';instanceId:string;branchId:string;worldRevision:number;sceneId:string;presentCharacterIds:readonly string[];items:readonly Readonly<{itemId:string;quantity:number}>[];hotspots:readonly Readonly<{hotspotId:string;sceneId:string}>[];decisions:readonly Readonly<{decisionPointId:string;availableOptionIds:readonly string[]}>[];turnInProgress:boolean;expiresAt:string}>;
const id=(v:unknown,kind:string):v is string=>typeof v==='string'&&new RegExp(`^de_${kind}_[0-9a-hjkmnp-tv-z]{26}$`).test(v);
const counter=(v:unknown):v is number=>Number.isSafeInteger(v)&&Number(v)>=0;
const object=(v:unknown,keys:string[]):Record<string,unknown>=>{if(!v||typeof v!=='object'||Array.isArray(v)||Object.keys(v).length!==keys.length||keys.some(k=>!Object.hasOwn(v,k)))throw Error('Invalid current gameplay state');return v as Record<string,unknown>;};
export function decodePlayerGameplayState(value:unknown,branchId:string,now=Date.now()):PlayerGameplayState{
 const v=object(value,['schemaVersion','instanceId','branchId','worldRevision','sceneId','presentCharacterIds','items','hotspots','decisions','turnInProgress','expiresAt']);
 if(v.schemaVersion!=='1'||!id(v.instanceId,'instance')||v.branchId!==branchId||!id(v.branchId,'branch')||!counter(v.worldRevision)||!id(v.sceneId,'scene')||typeof v.turnInProgress!=='boolean'||typeof v.expiresAt!=='string'||!/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(v.expiresAt)||!Number.isFinite(Date.parse(v.expiresAt))||Date.parse(v.expiresAt)<=now||Date.parse(v.expiresAt)>now+31_000)throw Error('Invalid gameplay scope or expiry');
 const array=(a:unknown,max:number):unknown[]=>{if(!Array.isArray(a)||a.length>max)throw Error('Invalid gameplay collection');return a;};
 const characters=array(v.presentCharacterIds,128);if(characters.some(x=>!id(x,'character'))||new Set(characters).size!==characters.length)throw Error('Invalid gameplay roster');
 const items=array(v.items,1024),hotspots=array(v.hotspots,1024),decisions=array(v.decisions,128);
 const unique=(values:unknown[],key:string)=>{if(new Set(values.map(v=>(v as Record<string,unknown>)[key])).size!==values.length)throw Error('Repeated gameplay identity');};
 for(const x of items){const item=object(x,['itemId','quantity']);if(!id(item.itemId,'item')||!counter(item.quantity)||item.quantity<1)throw Error('Invalid carried item');}unique(items,'itemId');
 for(const x of hotspots){const h=object(x,['hotspotId','sceneId']);if(!id(h.hotspotId,'item')||h.sceneId!==v.sceneId)throw Error('Invalid visible hotspot');}unique(hotspots,'hotspotId');
 for(const x of decisions){const d=object(x,['decisionPointId','availableOptionIds']),options=array(d.availableOptionIds,128);if(!id(d.decisionPointId,'decisionpoint')||options.some(v=>!id(v,'option'))||new Set(options).size!==options.length)throw Error('Invalid available decision');}unique(decisions,'decisionPointId');
 const detached=structuredClone(v);const freeze=(x:unknown):void=>{if(x&&typeof x==='object'){Object.values(x).forEach(freeze);Object.freeze(x);}};freeze(detached);return detached as unknown as PlayerGameplayState;
}
