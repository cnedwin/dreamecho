import {reserveMediaWorkingBytes} from './media.ts';
import type {SessionOwner} from './types.ts';

export type PortraitImageInfo=Readonly<{mime:'image/png'|'image/jpeg';width:number;height:number;pixels:number;logicalDecodedBytes:number}>;
export const portraitMaximumSourceBytes=4*1024*1024,portraitMaximumPixels=2*1024*1024,portraitMaximumDimension=2048;
function dimensions(mime:PortraitImageInfo['mime'],width:number,height:number,maxPixels:number):PortraitImageInfo{
 if(!Number.isSafeInteger(maxPixels)||maxPixels<1||maxPixels>portraitMaximumPixels||!Number.isSafeInteger(width)||!Number.isSafeInteger(height)||width<1||height<1||width>portraitMaximumDimension||height>portraitMaximumDimension||width*height>maxPixels)throw Error('Portrait decoded pixel budget');
 // One decoded RGBA plus one logical renderer texture; canvas backing is a
 // separate reservation owned by its renderer, all in the same owner pool.
 return Object.freeze({mime,width,height,pixels:width*height,logicalDecodedBytes:width*height*8});
}

/** No browser decoder is touched until this bounded immutable-byte header has
 * supplied real dimensions. SVG/GIF/WebP, arbitrary URLs and model code fail. */
export function inspectPortraitImage(bytes:Uint8Array,mime:string,maxPixels=portraitMaximumPixels):PortraitImageInfo{
 if(bytes.length<24||bytes.length>portraitMaximumSourceBytes)throw Error('Portrait source byte budget');
 const view=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength);
 if(mime==='image/png'){
  const signature=[137,80,78,71,13,10,26,10];if(signature.some((v,i)=>bytes[i]!==v)||view.getUint32(8)!==13||String.fromCharCode(...bytes.subarray(12,16))!=='IHDR'||bytes.length<33)throw Error('Invalid portrait PNG header');
  const depth=view.getUint8(24),colour=view.getUint8(25),allowed:Record<number,number[]>={0:[1,2,4,8,16],2:[8,16],3:[1,2,4,8],4:[8,16],6:[8,16]};
  if(!allowed[colour]?.includes(depth)||view.getUint8(26)!==0||view.getUint8(27)!==0||view.getUint8(28)>1)throw Error('Unsupported portrait PNG encoding');
  let offset=8,chunks=0,ended=false,sawData=false;
  while(offset+12<=bytes.length&&chunks++<4096){
   const length=view.getUint32(offset),type=String.fromCharCode(...bytes.subarray(offset+4,offset+8));
   if(length>bytes.length-offset-12)throw Error('Truncated portrait PNG');
   if(type==='acTL'||type==='fcTL'||type==='fdAT')throw Error('Animated portrait PNG needs a separate resource profile');
   if(type==='IHDR'&&offset!==8)throw Error('Duplicate portrait PNG dimensions');
   if(type==='IDAT')sawData=true;
   offset+=length+12;
   if(type==='IEND'){if(length!==0||offset!==bytes.length||!sawData)throw Error('Invalid portrait PNG ending');ended=true;break;}
  }
  if(!ended)throw Error('Portrait PNG chunk budget');return dimensions(mime,view.getUint32(16),view.getUint32(20),maxPixels);
 }
 if(mime!=='image/jpeg'||bytes[0]!==255||bytes[1]!==216)throw Error('Unsupported portrait image');
 // Inspect the entire bounded marker stream, including progressive scans,
 // before native decode. A later frame/DNL cannot replace pre-budgeted pixels.
 let offset=2,markers=0,scan=false,sawScan=false,frame:PortraitImageInfo|undefined;
 while(offset<bytes.length&&markers<2048){
  if(scan){
   while(offset<bytes.length){
    if(view.getUint8(offset)!==255){offset++;continue;}
    const prefix=offset;while(offset<bytes.length&&view.getUint8(offset)===255)offset++;
    if(offset>=bytes.length)throw Error('Truncated portrait JPEG scan');
    const code=view.getUint8(offset);
    if(code===0||code>=208&&code<=215){offset++;continue;}
    offset=prefix;scan=false;break;
   }
   if(scan)throw Error('Truncated portrait JPEG scan');
  }
  if(offset>=bytes.length||view.getUint8(offset++)!==255)throw Error('Invalid portrait JPEG marker');
  while(offset<bytes.length&&view.getUint8(offset)===255)offset++;
  if(offset>=bytes.length)break;
  const marker=view.getUint8(offset++);markers++;
  if(marker===217){if(!frame||!sawScan||offset!==bytes.length)throw Error('Invalid portrait JPEG ending');return frame;}
  if(marker===0||marker===216||marker===1||marker>=208&&marker<=215||marker===220||marker===222||marker===223)throw Error('Unsupported portrait JPEG structure');
  if(offset+2>bytes.length)break;
  const length=view.getUint16(offset);
  if(length<2||offset+length>bytes.length)throw Error('Truncated portrait JPEG');
  if(marker===192||marker===194){
   if(frame||sawScan||length<8)throw Error('Multiple portrait JPEG frames');
   const components=view.getUint8(offset+7);
   if(view.getUint8(offset+2)!==8||![1,3].includes(components)||length!==8+3*components)throw Error('Unsupported portrait JPEG frame');
   frame=dimensions('image/jpeg',view.getUint16(offset+5),view.getUint16(offset+3),maxPixels);
  }else if(marker>=192&&marker<=207&&![196,200,204].includes(marker))throw Error('Unsupported portrait JPEG frame');
  if(marker===218){if(!frame||length<6)throw Error('Portrait JPEG dimensions unavailable');const components=view.getUint8(offset+2);if(components<1||components>3||length!==6+2*components)throw Error('Unsupported portrait JPEG scan');scan=true;sawScan=true;}
  offset+=length;
 }
 throw Error('Portrait JPEG header budget');
}

export type PortraitBitmapResource=Readonly<{bitmap:ImageBitmap;info:PortraitImageInfo;dispose:()=>void}>;
export type PortraitBitmapDecoder=(blob:Blob,options:ImageBitmapOptions)=>Promise<ImageBitmap>;
export async function decodePortraitBitmap(owner:SessionOwner,bytes:Uint8Array<ArrayBuffer>,mime:string,maxPixels:number,assertActive:()=>void,decoder:PortraitBitmapDecoder=(blob,options)=>createImageBitmap(blob,options)):Promise<PortraitBitmapResource>{
 assertActive();const info=inspectPortraitImage(bytes,mime,maxPixels),release=reserveMediaWorkingBytes(owner,info.logicalDecodedBytes);let bitmap:ImageBitmap|undefined,transferred=false;
 try{assertActive();bitmap=await decoder(new Blob([bytes],{type:info.mime}),{imageOrientation:'none',premultiplyAlpha:'premultiply',colorSpaceConversion:'default'});assertActive();if(bitmap.width!==info.width||bitmap.height!==info.height)throw Error('Actual portrait dimensions changed');let held=true;const actual=bitmap;transferred=true;return Object.freeze({bitmap:actual,info,dispose:()=>{if(!held)return;held=false;actual.close();release();}});}finally{if(!transferred){bitmap?.close();release();}}
}
