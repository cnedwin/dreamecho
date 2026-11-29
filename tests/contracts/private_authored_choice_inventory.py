"""Exact inverse of the nine approved old-slot changes; not behavior proof."""
import copy

CHOICE_DEFS={'ContentChoiceOptionV1','ContentChoiceTemplateV1','PrivatePlaytestCompilerPolicyV2','SupportedPrivatePlaytestCompilerPolicy','PublicPlaytestSceneV2','PrivatePlaytestCompatibilityRequirementsV2','PublicPlaytestProjectionV2','SupportedPublicPlaytestProjection'}


def restore_pre_choice_definitions(definitions):
    from tests.contracts.private_public_consequence_inventory import restore_pre_consequence_definitions
    result=restore_pre_consequence_definitions(definitions)
    for name in CHOICE_DEFS:
        result.pop(name,None)
    additions={
        ('ContentScene','authoredChoices'):{'type':'array','items':{'$ref':'#/$defs/ContentChoiceTemplateV1'},'minItems':0,'maxItems':1},
        ('ClientCapabilities','supportedPrivatePlaytestPolicies'):{'type':'array','items':{'$ref':'#/$defs/SupportedPrivatePlaytestCompilerPolicy'},'minItems':1,'maxItems':2,'uniqueItems':True},
        ('QuoteAction','privatePlaytestCompilerPolicy'):{'$ref':'#/$defs/SupportedPrivatePlaytestCompilerPolicy'},
        ('CreateTurnRequest','privatePlaytestCompilerPolicy'):{'$ref':'#/$defs/SupportedPrivatePlaytestCompilerPolicy'},
    }
    for (name,field),value in additions.items():
        props=result[name]['properties']
        if field in props:
            if props[field]!=value or field in result[name]['required']:
                raise AssertionError('unapproved choice slot change: '+name+'.'+field)
            del props[field]
    for name in ('PrivatePlaytestVersionMetadata','PrivatePlaytestContentVersionInput'):
        prop=result[name]['properties']['compilerPolicy']
        if prop=={'$ref':'#/$defs/SupportedPrivatePlaytestCompilerPolicy'}:
            result[name]['properties']['compilerPolicy']={'$ref':'#/$defs/PrivatePlaytestCompilerPolicy'}
        elif prop!={'$ref':'#/$defs/PrivatePlaytestCompilerPolicy'}:
            raise AssertionError('unapproved compiler policy slot: '+name)
    for name in ('PrivatePlaytestEntryAvailable','PlaytestContextProjection'):
        prop=result[name]['properties']['projection']
        if prop=={'$ref':'#/$defs/SupportedPublicPlaytestProjection'}:
            result[name]['properties']['projection']={'$ref':'#/$defs/PublicPlaytestProjection'}
        elif prop!={'$ref':'#/$defs/PublicPlaytestProjection'}:
            raise AssertionError('unapproved projection slot: '+name)
    descriptor=result['PrivatePlaytestDescriptorAvailable']['properties']
    previous={'$ref':'#/$defs/PrivatePlaytestCompatibilityRequirements'}
    supported={
        'oneOf':[previous,{'$ref':'#/$defs/PrivatePlaytestCompatibilityRequirementsV2'}],
        'x-dreamecho-policy':{
            'requirementsByCompilerPolicy':{
                'dreamecho.private_playtest.public_projection.v1':'#/$defs/PrivatePlaytestCompatibilityRequirements',
                'dreamecho.private_playtest.public_projection.v2':'#/$defs/PrivatePlaytestCompatibilityRequirementsV2',
            },
            'binding':'Must exactly match the requirements selected by grant.version.compilerPolicy; the structural oneOf alone does not prove this cross-field binding.',
            'validationOwner':'Core response assembly and strict SDK semantic decoder.',
        },
    }
    if descriptor['compatibilityRequirements']==supported:
        descriptor['compatibilityRequirements']=previous
    elif descriptor['compatibilityRequirements']!=previous:
        raise AssertionError('unapproved descriptor compatibility slot')
    return result
