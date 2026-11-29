/** Author field declarations verified against the four explicit source formats.
 * Source identifiers, system results, unknown fields and story data have no mapping here.
 * Entries describe exact typed copies; structured media and dialogue adapters are separate.
 */
export type ImportTargetPath = readonly (string | number)[];
export const nestedBasics: Readonly<Record<string, ImportTargetPath>> = {
    name: ['displayName'], publicIntro: ['publicDescription'], gender: ['profile', 'gender'],
    occupation: ['profile', 'occupation'], age: ['profile', 'age'], tagline: ['profile', 'headline'],
    city: ['profile', 'city'], genreTags: ['profile', 'genreTags'], personalityTags: ['profile', 'personalityTags'],
};
export const nestedPersona: Readonly<Record<string, ImportTargetPath>> = {
    backgroundStory: ['portrayal', 'backgroundStory'], speakingStyle: ['portrayal', 'speakingStyle'],
    boundaries: ['portrayal', 'boundaries'], relationshipSetting: ['portrayal', 'relationshipSetting'],
};
export const flatWish: Readonly<Record<string, ImportTargetPath>> = {
    name: ['displayName'], bio: ['publicDescription'], role_identity: ['profile', 'occupation'],
    gender: ['profile', 'gender'], tagline: ['profile', 'headline'], city: ['profile', 'city'], age: ['profile', 'age'],
    theme_tags: ['profile', 'genreTags'], personality_tags: ['profile', 'personalityTags'],
    role_identity_en: ['profile', 'occupationEnglish'], apparent_age: ['profile', 'apparentAge'], is_human: ['profile', 'isHuman'],
    intimacy_level: ['portrayal', 'intimacyLevel'], relationship_mode: ['portrayal', 'relationshipMode'], narrative_mode: ['portrayal', 'narrativeMode'],
    image_prompt: ['creation', 'image', 'prompt'], image_model: ['creation', 'image', 'styleLabel'], live_image_prompt: ['creation', 'motion', 'prompt'],
    opening_background: ['portrayal', 'openingBackground'], background_story: ['portrayal', 'backgroundStory'],
    speaking_style: ['portrayal', 'speakingStyle'], boundary_topics: ['portrayal', 'boundaries'], relationship_setting: ['portrayal', 'relationshipSetting'],
};
export const flatJT: Readonly<Record<string, ImportTargetPath>> = {
    name: ['displayName'], public_intro: ['publicDescription'], gender: ['profile', 'gender'], occupation: ['profile', 'occupation'],
    age: ['profile', 'age'], tagline: ['profile', 'headline'], city: ['profile', 'city'], background_story: ['portrayal', 'backgroundStory'],
    speaking_style: ['portrayal', 'speakingStyle'], boundaries: ['portrayal', 'boundaries'], relationship_setting: ['portrayal', 'relationshipSetting'],
    'tags/genre': ['profile', 'genreTags'], 'tags/personality': ['profile', 'personalityTags'],
};
