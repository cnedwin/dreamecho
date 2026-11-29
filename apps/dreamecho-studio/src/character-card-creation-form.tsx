import {characterCardFieldsFor,characterCardFormat,isFullCharacterCard} from './character-card-editor.ts';
import {CardSectionFields,type CharacterCardFormProps} from './character-card-fields.tsx';
import {useStudioI18n} from './i18n.tsx';
import {characterCatalog} from './character-i18n.ts';
export function CharacterCardCreationForm(props:CharacterCardFormProps){const {t}=useStudioI18n(characterCatalog);if(!isFullCharacterCard(props.definition))return null;const fields=characterCardFieldsFor(props.definition);return <details className="character-card-section" open={characterCardFormat(props.definition)==='v3'}><summary>{t('section.creation')}</summary><p className="muted">{t('section.creationNote')}</p><CardSectionFields {...props} fields={{creation:fields.creation!,distribution:fields.distribution!}}/></details>;}
