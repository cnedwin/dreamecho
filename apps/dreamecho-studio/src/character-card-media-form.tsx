import {characterCardFieldsFor,characterCardFormat,isFullCharacterCard} from './character-card-editor.ts';
import {CardSectionFields,type CharacterCardFormProps} from './character-card-fields.tsx';
import {useStudioI18n} from './i18n.tsx';
import {characterCatalog} from './character-i18n.ts';
export function CharacterCardMediaForm(props:CharacterCardFormProps){const {t}=useStudioI18n(characterCatalog);if(!isFullCharacterCard(props.definition))return null;return <details className="character-card-section" open={characterCardFormat(props.definition)==='v3'}><summary>{t('section.media')}</summary><p className="muted">{t('section.mediaNote')}</p><CardSectionFields {...props} fields={{media:characterCardFieldsFor(props.definition).media!}}/></details>;}
