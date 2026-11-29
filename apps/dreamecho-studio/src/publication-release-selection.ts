/** A displayed release review never authorizes another publication or purpose. */
export type WorldReleasePurposeDraft=Readonly<{privateUse:boolean;planning:boolean;legacy:boolean}>;
export const emptyWorldReleasePurpose:WorldReleasePurposeDraft=Object.freeze({privateUse:false,planning:false,legacy:false});
export function changeWorldReleasePurpose(current:WorldReleasePurposeDraft,field:keyof WorldReleasePurposeDraft,value:boolean):WorldReleasePurposeDraft {
 const next={...current,[field]:value};
 if(field==='legacy'&&value){next.privateUse=false;next.planning=false;}
 else if(field==='planning'&&value){next.privateUse=true;next.legacy=false;}
 else if(field==='privateUse'){if(value)next.legacy=false;else next.planning=false;}
 return Object.freeze(next);
}

/** Tokens fence late results and make rapid clicks share one in-flight read/write.
 * Invalidating display context does not imply that a sent command did not commit. */
export class PublicationReleaseBoundary {
 #active:object|null=null;
 begin():object|null{if(this.#active)return null;const token=Object.freeze({});this.#active=token;return token;}
 current(token:object):boolean{return this.#active===token;}
 finish(token:object):boolean{if(!this.current(token))return false;this.#active=null;return true;}
 invalidate():void{this.#active=null;}
}
