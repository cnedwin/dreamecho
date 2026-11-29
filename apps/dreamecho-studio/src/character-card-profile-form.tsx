import {characterBaseFields,characterCardFieldsFor,characterCardFormat,isFullCharacterCard} from './character-card-editor.ts';
import {CardSectionFields,type CharacterCardFormProps} from './character-card-fields.tsx';
import {useStudioI18n} from './i18n.tsx';
import {characterCatalog} from './character-i18n.ts';
export function CharacterCardProfileForm(props:CharacterCardFormProps){const {t}=useStudioI18n(characterCatalog);return <div className="character-card-section"><h3>{t('section.public')}</h3><p className="muted">{t('section.publicNote')}</p><CardSectionFields {...props} fields={characterBaseFields}/>{isFullCharacterCard(props.definition)&&<details open={['v3','v4','v5'].includes(characterCardFormat(props.definition))}><summary>{t('section.profile')}</summary><p className="muted">{t('section.profileNote')}</p><CardSectionFields {...props} fields={{profile:characterCardFieldsFor(props.definition).profile!}}/></details>}</div>;}
