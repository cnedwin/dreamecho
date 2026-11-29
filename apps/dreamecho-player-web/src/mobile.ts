/** Viewport and focus lifecycle only: these helpers never advance a story or submit a quote. */
const viewportOwners=new WeakMap<HTMLElement,()=>void>();
const dialogOwners=new WeakMap<Document,()=>void>();

export function canSubmitStoryText(text:string,composing:boolean,event:Readonly<{isComposing?:boolean;keyCode?:number}>={}):boolean{
  return !composing&&!event.isComposing&&event.keyCode!==229&&text.trim().length>0;
}

export function observePlayerViewport(win:Window,doc:Document,root:HTMLElement):()=>void{
  viewportOwners.get(root)?.();
  const properties=['--dreamecho-viewport-height','--dreamecho-viewport-top'];
  const previous=properties.map(name=>root.style.getPropertyValue(name));
  const priorKeyboard=root.getAttribute('data-dreamecho-keyboard');
  let active=true,frame:number|undefined,unfocusedHeight=win.innerHeight;
  const viewport=win.visualViewport;
  const update=()=>{
    if(!active)return;
    if(frame!==undefined)win.cancelAnimationFrame(frame);
    const layoutHeight=Number.isFinite(win.innerHeight)&&win.innerHeight>0?win.innerHeight:1;
    const unzoomed=!viewport||viewport.scale===1;
    const height=unzoomed&&viewport&&Number.isFinite(viewport.height)&&viewport.height>0?Math.min(viewport.height,layoutHeight):layoutHeight;
    const top=unzoomed&&viewport&&Number.isFinite(viewport.offsetTop)?Math.max(0,Math.min(viewport.offsetTop,layoutHeight-height)):0;
    const focused=doc.activeElement as HTMLElement|null;
    const editing=focused?.tagName==='INPUT'||focused?.tagName==='TEXTAREA'||focused?.isContentEditable===true;
    if(!editing)unfocusedHeight=layoutHeight;else unfocusedHeight=Math.max(unfocusedHeight,layoutHeight);
    const keyboard=editing&&unzoomed&&unfocusedHeight-height>100;
    root.style.setProperty(properties[0]!,`${Math.round(height)}px`);
    root.style.setProperty(properties[1]!,`${Math.round(top)}px`);
    root.setAttribute('data-dreamecho-keyboard',keyboard?'open':'closed');
    if(keyboard&&focused)frame=win.requestAnimationFrame(()=>{
      frame=undefined;
      if(active&&doc.activeElement===focused&&focused.isConnected)focused.scrollIntoView({block:'nearest',inline:'nearest',behavior:'instant'});
    });
  };
  for(const event of ['resize','orientationchange'])win.addEventListener(event,update);
  for(const event of ['resize','scroll'])viewport?.addEventListener(event,update);
  for(const event of ['focusin','focusout'])doc.addEventListener(event,update);
  const stop=()=>{
    if(!active)return;active=false;
    if(frame!==undefined)win.cancelAnimationFrame(frame);
    for(const event of ['resize','orientationchange'])win.removeEventListener(event,update);
    for(const event of ['resize','scroll'])viewport?.removeEventListener(event,update);
    for(const event of ['focusin','focusout'])doc.removeEventListener(event,update);
    properties.forEach((name,index)=>{const value=previous[index];if(value)root.style.setProperty(name,value);else root.style.removeProperty(name);});
    if(priorKeyboard===null)root.removeAttribute('data-dreamecho-keyboard');else root.setAttribute('data-dreamecho-keyboard',priorKeyboard);
    if(viewportOwners.get(root)===stop)viewportOwners.delete(root);
  };
  viewportOwners.set(root,stop);update();return stop;
}

export function containPlayerDialog(dialog:HTMLElement,doc:Document,onClose:()=>void,returnFocus:HTMLElement|null=doc.activeElement as HTMLElement|null):()=>void{
  dialogOwners.get(doc)?.();
  const overflow=doc.body.style.overflow;
  const previousTabIndex=dialog.getAttribute('tabindex');
  const shell=dialog.closest('.player-shell');
  const backgrounds=Array.from(shell?.children??[]).filter(element=>!element.contains(dialog)) as HTMLElement[];
  const priorInert=backgrounds.map(element=>element.inert);
  let active=true;
  const controls=()=>Array.from(dialog.querySelectorAll<HTMLElement>('button,a[href],input,textarea,select,[tabindex]')).filter(element=>
    !element.hasAttribute('disabled')&&element.getAttribute('aria-disabled')!=='true'&&element.tabIndex>=0&&element.getClientRects().length>0&&!element.closest('[hidden],[inert],[aria-hidden="true"]'));
  const focusFirst=()=>{const first=controls()[0];if(first)first.focus({preventScroll:true});else{dialog.setAttribute('tabindex','-1');dialog.focus({preventScroll:true});}};
  const focus=()=>{if(active&&!dialog.contains(doc.activeElement))focusFirst();};
  const key=(event:KeyboardEvent)=>{
    if(!active)return;
    if(event.isComposing||event.keyCode===229)return;
    if(event.key==='Escape'){event.preventDefault();onClose();return;}
    if(event.key!=='Tab')return;
    const items=controls(),first=items[0],last=items.at(-1);
    if(!first){event.preventDefault();focusFirst();return;}
    if(!dialog.contains(doc.activeElement)||(event.shiftKey&&doc.activeElement===first)||(!event.shiftKey&&doc.activeElement===last)){
      event.preventDefault();(event.shiftKey?last:first)?.focus({preventScroll:true});
    }
  };
  doc.body.style.overflow='hidden';backgrounds.forEach(element=>{element.inert=true;});
  doc.addEventListener('keydown',key);doc.addEventListener('focusin',focus);focusFirst();
  const stop=()=>{
    if(!active)return;active=false;doc.removeEventListener('keydown',key);doc.removeEventListener('focusin',focus);
    doc.body.style.overflow=overflow;backgrounds.forEach((element,index)=>{element.inert=priorInert[index]??false;});
    if(previousTabIndex===null)dialog.removeAttribute('tabindex');else dialog.setAttribute('tabindex',previousTabIndex);
    if(dialogOwners.get(doc)===stop)dialogOwners.delete(doc);
    if(returnFocus?.isConnected&&!returnFocus.inert&&!returnFocus.hasAttribute('disabled'))returnFocus.focus({preventScroll:true});
  };
  dialogOwners.set(doc,stop);return stop;
}
