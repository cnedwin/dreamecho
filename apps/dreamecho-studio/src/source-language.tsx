import {useStudioI18n} from './i18n.tsx';

const catalog={
 source:{en:'Source language',zh:'作品来源语言'},
 status:{en:'Story: {language} · static 2D',zh:'作品：{language} · 静态二维'},
 english:{en:'English (United States)',zh:'英语（美国）'},
 chinese:{en:'Chinese (Simplified, China)',zh:'简体中文（中国）'}
} as const;

function useSourceLanguage(sourceLocale:string){
 const {locale,t}=useStudioI18n(catalog);
 let name=sourceLocale;
 if(sourceLocale==='en-US')name=t('english');
 else if(sourceLocale==='zh-CN')name=t('chinese');
 else{try{name=new Intl.DisplayNames([locale],{type:'language'}).of(sourceLocale)??sourceLocale;}catch{/* Keep the exact source tag when no display name exists. */}}
 return {name,t};
}

export function SourceLanguageStatus({sourceLocale}:{sourceLocale:string}){
 const {name,t}=useSourceLanguage(sourceLocale);
 return <span data-source-locale={sourceLocale}>{t('status',{language:name})}</span>;
}

export function SourceLanguageField({sourceLocale}:{sourceLocale:string}){
 const {name,t}=useSourceLanguage(sourceLocale);
 return <label>{t('source')}<select disabled value={sourceLocale}><option value={sourceLocale}>{name}</option></select></label>;
}
