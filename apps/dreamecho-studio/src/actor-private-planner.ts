export const actorPublicInstructionCodes=['ACKNOWLEDGE','ASK_PUBLIC_QUESTION','DECLINE_POLITELY','EXPRESS_CAUTION','OFFER_PUBLIC_HELP'] as const;
export type ActorPublicInstructionCode=typeof actorPublicInstructionCodes[number];
export type ActorPrivateConfiguration=Readonly<{
 schemaVersion:'1';characterId:string;revision:number;mode:'disabled'|'private_then_public';
 privateModelKey:string;publicModelKey:string;privateReadConsent:boolean;privatePlanningConsent:boolean;
 publicInstructionDisclosure:readonly ActorPublicInstructionCode[];allowPublicOnly:boolean;
}>;
export type ActorPrivateConfigurationRequest=Readonly<{schemaVersion:'1';releaseHash:string;configuration:ActorPrivateConfiguration;declaration:'i_authorize_finite_public_instructions'}>;
export type ActorPrivateConfigurationReceipt=Readonly<{schemaVersion:'1';operationId:string;releaseHash:string;configurationHash:string;configuration:ActorPrivateConfiguration;state:'saved'}>;

export function actorPrivateConfigurationValid(c:ActorPrivateConfiguration):boolean{
 if(!c||c.schemaVersion!=='1'||typeof c.characterId!=='string'||!/^de_character_[0-9a-hjkmnp-tv-z]{26}$/.test(c.characterId)||c.revision!==1||typeof c.privateReadConsent!=='boolean'||typeof c.privatePlanningConsent!=='boolean'||typeof c.allowPublicOnly!=='boolean'||!Array.isArray(c.publicInstructionDisclosure)||c.publicInstructionDisclosure.length>5)return false;
 if(typeof c.privateModelKey!=='string'||typeof c.publicModelKey!=='string'||!/^([a-z][a-z0-9_]{0,63})?$/.test(c.privateModelKey)||!/^([a-z][a-z0-9_]{0,63})?$/.test(c.publicModelKey))return false;
 if(new Set(c.publicInstructionDisclosure).size!==c.publicInstructionDisclosure.length||c.publicInstructionDisclosure.some(x=>!actorPublicInstructionCodes.includes(x)))return false;
 if(c.mode==='disabled')return true;
 return c.mode==='private_then_public'&&c.privateReadConsent&&c.privatePlanningConsent&&c.publicInstructionDisclosure.length>0&&/^[a-z][a-z0-9_]{0,63}$/.test(c.privateModelKey)&&/^[a-z][a-z0-9_]{0,63}$/.test(c.publicModelKey);
}

// This acknowledgement is local form state, never permission to send. Actual
// AUTHOR/release/role/source checks are repeated by Core and its database gate.
export function actorPrivateConfigurationRequest(releaseHash:string,c:ActorPrivateConfiguration):ActorPrivateConfigurationRequest{
 if(!/^sha256:[0-9a-f]{64}$/.test(releaseHash)||!actorPrivateConfigurationValid(c))throw new Error('DREAMECHO_ACTOR_PRIVATE_CONFIGURATION_INVALID');
 return {schemaVersion:'1',releaseHash,configuration:{...c,publicInstructionDisclosure:[...c.publicInstructionDisclosure]},declaration:'i_authorize_finite_public_instructions'};
}
