import type {ExpressionCue,GestureCue,PresentationPlan,VoiceCue,AssetRef} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {SessionOwner} from '../../dreamecho-client-core/src/types.ts';
import type {PortraitImageHandle} from '../../dreamecho-client-core/src/portrait-performance-v1.ts';
import type {MediaHandle} from '../../dreamecho-client-core/src/media.ts';
import {reserveMediaWorkingBytes} from '../../dreamecho-client-core/src/media.ts';
import {staticCharacterStage} from './stage.ts';

export type PortraitRendererMode='static_portrait_v1'|'bounded_2d_v1';
export type AvatarDirection=Readonly<{expression?:Pick<ExpressionCue,'expression'|'intensity'>;gesture?:Pick<GestureCue,'gesture'|'intensity'|'cueId'>;focused:boolean}>;
export type AvatarRendererFacts=Readonly<{renderer:PortraitRendererMode;maximumFPS:24;facialRig:false;blink:false;lipSync:false;actualCubism:false;wardrobe:true}>;
export interface RendererAdapter{readonly facts:AvatarRendererFacts;apply(direction:AvatarDirection):void;draw(now:number):void;dispose():void;}
export interface AvatarAdapter{create(canvas:HTMLCanvasElement,image:PortraitImageHandle,mode:PortraitRendererMode,reducedMotion:boolean):RendererAdapter;}
export interface InputAdapter{selectOutfit(id:string,completeAvailableOutfits:readonly string[]):string;}
export interface AudioAdapter{readonly connected:boolean;sample():number;dispose():void;}
export const portraitInput:InputAdapter=Object.freeze({selectOutfit(id:string,available:readonly string[]){if(!/^de_assetbinding_[0-9a-hjkmnp-tv-z]{26}$/.test(id)||new Set(available).size!==available.length||available.length<1||available.length>2||!available.includes(id))throw Error('Outfit is absent from the complete original resource set');return id;}});

/** Fixed local implementation, no model parameter IDs, plugin URLs or script
 * dispatch. Unsupported facial motion is represented honestly in its facts. */
export class CanvasPortraitRenderer implements RendererAdapter{
 readonly facts:AvatarRendererFacts;#canvas:HTMLCanvasElement;#context:CanvasRenderingContext2D|null=null;#image:PortraitImageHandle;#active=true;#release:()=>void;#expired:()=>void=()=>{};#direction:AvatarDirection={focused:false};#gestureId='';#gestureStarted=0;#frame=0;#last=Number.NEGATIVE_INFINITY;
 constructor(owner:SessionOwner,canvas:HTMLCanvasElement,image:PortraitImageHandle,mode:PortraitRendererMode,reducedMotion:boolean,width=320,height=480,pixelRatio=1){
  if(!image.active||!Number.isFinite(width)||!Number.isFinite(height)||width<1||height<1||!Number.isFinite(pixelRatio)||pixelRatio<1||pixelRatio>2||(mode!=='static_portrait_v1'&&mode!=='bounded_2d_v1'))throw Error('Portrait renderer unavailable');const w=Math.max(1,Math.min(512,Math.floor(width*pixelRatio))),h=Math.max(1,Math.min(768,Math.floor(height*pixelRatio)));this.#release=reserveMediaWorkingBytes(owner,w*h*8);this.#canvas=canvas;this.#image=image;this.facts=Object.freeze({renderer:reducedMotion?'static_portrait_v1':mode,maximumFPS:24,facialRig:false,blink:false,lipSync:false,actualCubism:false,wardrobe:true});
  try{canvas.width=w;canvas.height=h;const context=canvas.getContext('2d',{alpha:true});if(!context)throw Error('Portrait canvas unavailable');this.#context=context;this.#expired=image.subscribeExpired(()=>this.dispose());this.draw(performance.now());}catch(e){canvas.width=0;canvas.height=0;this.#release();throw e;}
 }
 apply(direction:AvatarDirection):void{if(!this.#active)return;staticCharacterStage(direction.expression,direction.gesture);if(direction.gesture&&!/^de_cue_[0-9a-hjkmnp-tv-z]{26}$/.test(direction.gesture.cueId))throw Error('Gesture lacks its original approved cue');this.#direction=structuredClone(direction);const id=direction.gesture?.cueId??'';if(id!==this.#gestureId){this.#gestureId=id;this.#gestureStarted=performance.now();}this.draw(performance.now());if(this.facts.renderer==='bounded_2d_v1'&&id)this.#animate();}
 #animate(){if(this.#frame||!this.#active)return;this.#frame=requestAnimationFrame(now=>{this.#frame=0;if(!this.#active)return;if(document.visibilityState==='hidden'){this.dispose();return;}if(now-this.#last>=1000/this.facts.maximumFPS)this.draw(now);if(now-this.#gestureStarted<1600)this.#animate();});}
 draw(now:number):void{if(!this.#active)return;if(!this.#image.active){this.dispose();return;}if(!Number.isFinite(now)||now<0)throw Error('Invalid local presentation clock');const c=this.#context;if(!c)return;const w=this.#canvas.width,h=this.#canvas.height;this.#last=now;c.clearRect(0,0,w,h);c.save();try{const fit=Math.min(w/this.#image.width,h/this.#image.height),iw=this.#image.width*fit,ih=this.#image.height*fit;let x=w/2,y=h/2;const gesture=this.#direction.gesture;if(this.facts.renderer==='bounded_2d_v1'&&gesture&&now>=this.#gestureStarted&&now-this.#gestureStarted<1600){const phase=(now-this.#gestureStarted)/800*Math.PI*2,strength=gesture.intensity/100;if(gesture.gesture==='nod')y+=Math.sin(phase)*Math.min(8,h*.02)*strength;if(gesture.gesture==='shake_head')x+=Math.sin(phase)*Math.min(10,w*.03)*strength;}c.translate(x,y);c.drawImage(this.#image.bitmap,-iw/2,-ih/2,iw,ih);}finally{c.restore();}}
 dispose():void{if(!this.#active)return;this.#active=false;if(this.#frame)cancelAnimationFrame(this.#frame);this.#frame=0;this.#expired?.();this.#context?.clearRect(0,0,this.#canvas.width,this.#canvas.height);this.#canvas.width=0;this.#canvas.height=0;this.#release();}
}

/** Cubism is not a renderer label for a plain image. No licensed SDK/model
 * package has been installed/configured in this repository; report fallback. */
export function selectPortraitRenderer(requested:readonly string[],reducedMotion:boolean):Readonly<{selected:PortraitRendererMode;actualCubism:false;fallback:'static_portrait'|'none'}>{if(reducedMotion||requested.includes('live2d_cubism_v1'))return{selected:'static_portrait_v1',actualCubism:false,fallback:'static_portrait'};if(requested.includes('bounded_2d_v1'))return{selected:'bounded_2d_v1',actualCubism:false,fallback:'none'};return{selected:'static_portrait_v1',actualCubism:false,fallback:'none'};}

// This adapter observes only an actual leased original voice element. The V1
// image renderer does not claim a facial rig or turn amplitude into World facts.
export class LeasedVoiceActivityAdapter implements AudioAdapter{
 #element:HTMLMediaElement;#lease:MediaHandle;#analyser:AnalyserNode;#data:Uint8Array<ArrayBuffer>;#live=true;#release:()=>void;#expired:()=>void=()=>{};#releaseMeter:()=>void;
 constructor(owner:SessionOwner,element:HTMLMediaElement,lease:MediaHandle,plan:PresentationPlan,cue:VoiceCue,ref:AssetRef,meter:AnalyserNode,releaseMeter:()=>void=()=>{}){
  if(!lease.active||element.src!==lease.url||cue.asset.assetId!==ref.assetId||cue.asset.assetVersion!==ref.assetVersion||!plan.orderedCues.some(c=>c.type==='voice'&&c.cueId===cue.cueId&&JSON.stringify(c)===JSON.stringify(cue))||plan.audience.kind!=='public_scene'||!plan.audience.participantCharacterIds.includes(cue.characterId))throw Error('Voice activity needs its actual approved leased element');
  if(!meter||!Number.isSafeInteger(meter.fftSize)||meter.fftSize<32||meter.fftSize>2048)throw Error('Actual leased voice graph meter unavailable');this.#element=element;this.#lease=lease;this.#analyser=meter;this.#releaseMeter=releaseMeter;this.#release=reserveMediaWorkingBytes(owner,meter.fftSize);this.#data=new Uint8Array(meter.fftSize);this.#expired=lease.subscribeExpired(()=>this.dispose());}
 get connected(){if(this.#live&&!this.#lease.active)this.dispose();return this.#live;}
 sample():number{if(!this.connected||this.#element.paused||this.#element.ended||this.#analyser.context.state!=='running')return 0;this.#analyser.getByteTimeDomainData(this.#data);let sum=0;for(const x of this.#data){const v=(x-128)/128;sum+=v*v;}return Math.max(0,Math.min(1,Math.sqrt(sum/this.#data.length)));}
 dispose():void{if(!this.#live)return;this.#live=false;this.#expired?.();this.#data.fill(0);try{this.#releaseMeter();}finally{this.#release();}}
}
