import {createContext,useContext,useEffect,useMemo,useState,useSyncExternalStore} from 'react';
import type {ReactNode} from 'react';
import {applyStudioDocumentLocale,createStudioLocaleStore,formatStudioDate,formatStudioNumber,translate} from './i18n-core.ts';
import type {StudioCatalog,StudioLocale,StudioLocaleStorage,StudioLocaleStore,StudioParams} from './i18n-core.ts';
export * from './i18n-core.ts';

type LocaleContextValue=Readonly<{locale:StudioLocale;setLocale:(locale:StudioLocale)=>void}>;
const LocaleContext=createContext<LocaleContextValue|null>(null);
export type StudioI18nProviderProps=Readonly<{children:ReactNode;store?:StudioLocaleStore;initialLocale?:StudioLocale;storage?:StudioLocaleStorage|null}>;

/** Locale never keys/remounts its children and never owns author/session state. */
export function StudioI18nProvider({children,store:provided,initialLocale,storage}:StudioI18nProviderProps){
 const [owned]=useState(()=>provided??createStudioLocaleStore({...(initialLocale===undefined?{}:{initialLocale}),...(storage===undefined?{}:{storage})}));const store=provided??owned;
 const locale=useSyncExternalStore(store.subscribe,store.getSnapshot,store.getServerSnapshot);
 useEffect(()=>{if(typeof document!=='undefined')applyStudioDocumentLocale(document,locale);},[locale]);
 const context=useMemo(()=>({locale,setLocale:store.setLocale}),[locale,store]);
 return <LocaleContext.Provider value={context}>{children}</LocaleContext.Provider>;
}
export function useStudioLocale():LocaleContextValue{const context=useContext(LocaleContext);if(!context)throw new Error('StudioI18nProvider is required');return context;}
export function useStudioI18n<C extends StudioCatalog>(catalog:C){
 const {locale,setLocale}=useStudioLocale();
 return useMemo(()=>({locale,setLocale,t:(key:keyof C&string,params?:StudioParams)=>translate(catalog,locale,key,params),formatNumber:(value:number|bigint,options?:Intl.NumberFormatOptions)=>formatStudioNumber(locale,value,options),formatDate:(value:Date|string|number,options?:Intl.DateTimeFormatOptions)=>formatStudioDate(locale,value,options)}),[catalog,locale,setLocale]);
}
