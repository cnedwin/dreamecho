"""Exact inverse of independently sourced template and Director schema layers.

Sources: work/full-code-wave/templates/schema-additions.json (SHA256 cd11d35016a4e00794a58267eba9458c4ceb7abe97bacc0ca433f306fd2f06fa)
and work/full-code-wave/director/schema-additions.json (SHA256 e40131bc71d324b24f97dbbd94bc5e7745a827b30fddabaab733f337ce799aa8).
The prepare-contracts.py scripts describe optional property additions. The
before state is absence, not an arbitrary overwritten property value.
"""
import copy
import hashlib
import json

DEFINITION_HASHES = {'director': {'DirectorActionSlotV1': 'c548d867f157ebc0bcf95c8602f397309728e1d8d5fb9d4011ae45fb3fc89427',
              'DirectorCandidateV1': 'ab0a7e0a5ff5289acfa2f25630b6dafc3ec54c7bb588fea9509632093b59bc62',
              'DirectorConfigurationV1': '4464764471a62e3e51fbbe00a2191ce632ab341b9c7f67e4afb39961231915ce',
              'DirectorGuidancePlanV1': 'c38dc63a4916bbecc17656eacfab7127b4178e6681466ef7aab26b7b3d72a8c6',
              'DirectorGuidanceReadQueryV1': '19f93c046038414257b9fd5c37caba5f3f29aea4f83d168abf5eae40cf19a658',
              'DirectorGuidanceReadResultV1': '469e5269c59eff4693364d9eddac4b259368fc098c48953d32942105e456daa0',
              'DirectorGuidanceReadyV1': '4bfac9360ff5651b6232428c83366ce615c317bbbd7cad3a5ab633117603f212',
              'DirectorGuidanceUnavailableV1': 'c9f2c86c5ffc0b26d76455c3cb3019e3eb53b068f4963f8e0c29cfd4e3645068',
              'DirectorIntentCandidateV1': '9143f3119d79bc1e133d661dd2b9e46a9c5a2cabf0bedfea7317a2649e1c34e1',
              'DirectorMethodBudgetV1': '3cd58796887cd446c82c589cbdc7dca1e8f47b4ef85d61f04f5c809893691a07',
              'DirectorMethodDefinitionV1': '4f0fcd9b925f14cf98c23a8a2e511115b46cf7702e24ca343fadd796ff4ae199',
              'DirectorMethodPublicInputV1': 'c6a91e20dfe8c49dfb6482ae3156f65338403fa656729cabbf9e62be9cefd023',
              'DirectorPromptCandidateV1': '29034293e51c3f15ebdf6d230c55e0e020b1683091d488164356a65cde33912c',
              'DirectorPromptV1': '0d72291b9958115ff6eb5c1d299842378ca526d358fe4f91d233952c283f61d1',
              'DirectorProposalV1': '2a38e4e506d49cd298abca7c3a0d42708d29c6fc6c5f385c6917daaafee50aa5',
              'DirectorPublicSceneV1': '4f98267c56adc8adc97ef20a5adb4002a52c78c0a3e0c612ee658be5610308e8',
              'DirectorStageCandidateV1': '0df1a6a7922cd9fd120b8764fb15cf5d7e9ad2b1c2b68bf9c78cc1642e9ae87f'},
 'template': {'GameplayComponentAssemblyV1': '33604b78b510190c0a5a30c6a7feebe4fbb5c6d9cd692b85cbbd098ac32e0d8a',
              'GameplayComponentCatalogV1': '935f63fb92d94b3c447fd557f3d223e09e3c58b83e76d23a593574dffc2fe750',
              'GameplayComponentDescriptorV1': '9aaa9056e412faf20b9c8bcc970505d1059050a672beefe5c5621657eb74d63b',
              'GameplayComponentReferenceV1': '5aa6e7bef8f42e33e9c331548f617eae2205c79204c339ea4e2eef2e84efa4e9',
              'GameplayExternalCodePolicyV1': '54df27d9c2d33e33d1ee5fc09de169afbf7cdb4927477b43ab390d6f2de02bde',
              'GameplayTemplateDescriptorV1': '23545820b255146ce0f4d64136114fc5ca9b48b9028b2e779dd988d518ad5e33'}}

SLOTS = {
    'template': [('ContentDefinition', 'componentAssembly', {'$ref': '#/$defs/GameplayComponentAssemblyV1'})],
    'director': [('ContentDefinition', 'directorConfiguration', {'$ref': '#/$defs/DirectorConfigurationV1'}),
                 ('PublicPlaytestWorldStoryV5', 'directorConfiguration', {'$ref': '#/$defs/DirectorConfigurationV1'})],
}

def _digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode('utf-8')).hexdigest()

def _properties(definitions, name):
    try:
        props = definitions[name]['properties']
        if not isinstance(props, dict):
            raise TypeError
        return props
    except (KeyError, TypeError):
        raise AssertionError('missing layer property parent ' + name) from None

def _state(definitions, layer):
    expected = DEFINITION_HASHES[layer]
    present = set(expected).intersection(definitions)
    slots = [(_properties(definitions, name), key, value) for name, key, value in SLOTS[layer]]
    if not present and all(key not in props for props, key, _ in slots):
        return 'before'
    if present != set(expected):
        raise AssertionError('partial or missing ' + layer + ' definitions')
    for name, expected_hash in expected.items():
        if _digest(definitions[name]) != expected_hash:
            raise AssertionError('changed ' + layer + ' definition ' + name)
    for props, key, value in slots:
        if key not in props or _digest(props[key]) != _digest(value):
            raise AssertionError('changed or missing ' + layer + ' property ' + key)
    return 'after'

def restore_pre_template_director_definitions(definitions):
    """Return an independent pre-layer view; reject partial, edited, or out-of-order layers."""
    template = _state(definitions, 'template')
    director = _state(definitions, 'director')
    if template == 'before' and director == 'after':
        raise AssertionError('director layer exists without template layer')
    result = copy.deepcopy(definitions)
    for layer, state in [('director', director), ('template', template)]:
        if state == 'after':
            for name, key, _ in SLOTS[layer]:
                del _properties(result, name)[key]
            for name in DEFINITION_HASHES[layer]:
                del result[name]
    return result
