import {useStudioI18n} from './i18n.tsx';
import {mainCatalog} from './main-i18n.ts';
export function StudioLanguageSwitcher(){const {locale,setLocale,t}=useStudioI18n(mainCatalog);return <label className="studio-language-switch"><span>{t('Interface language')}</span><select aria-label={t('Interface language')} value={locale} onChange={event=>{const value=event.currentTarget.value;if(value==='en-US'||value==='zh-CN')setLocale(value);}}><option value="en-US">English</option><option value="zh-CN">简体中文</option></select></label>;}
