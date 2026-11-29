import type {RetailTurnPhase} from './retail-turn-phase.ts';
export const replyLengths=[128,1024,2048] as const;
export type ReplyLength=typeof replyLengths[number];
export function isReplyLength(value:unknown):value is ReplyLength{return typeof value==='number'&&(replyLengths as readonly number[]).includes(value);}
export function replyLengthLocked(phase:RetailTurnPhase):boolean{return ['quoting','quote_unknown','review','confirming','accepted','unknown'].includes(phase);}
