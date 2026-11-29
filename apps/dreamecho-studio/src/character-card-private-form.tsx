import {characterCardFieldsFor,characterCardFormat,isFullCharacterCard} from './character-card-editor.ts';
import {CardSectionFields,type CharacterCardFormProps} from './character-card-fields.tsx';
import {useStudioI18n} from './i18n.tsx';
import {characterCatalog} from './character-i18n.ts';
export function CharacterCardPrivateForm(props:CharacterCardFormProps){const {t}=useStudioI18n(characterCatalog);if(!isFullCharacterCard(props.definition))return null;const fields=characterCardFieldsFor(props.definition);return <details className="character-card-section" open={characterCardFormat(props.definition)==='v3'}><summary>{t('section.private')}</summary><p className="muted">{t('section.privateNote')}</p><CardSectionFields {...props} fields={{portrayal:fields.portrayal!,knowledge:fields.knowledge!}}/></details>;}
