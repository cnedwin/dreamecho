"""Exact inverse of the two 2026-11-04 capability protocol additions.

Historical test projection only: never a runtime decoder or an authorization.
Provenance: media-generation/package-03/schema-definitions.json, byte SHA-256
3dd7247adcbb4df91391339d4cec6a2ca36946e869f4490396f9616f8e5df69a.
Root integration records register 13 AUTHOR definitions then six independent
execution-audit definitions, with all prior definitions unchanged. These static
JCS digests are derived from that source, not from the current live schema.
This reverses only these registered layers; all older/later unknown content
remains visible to the historical baseline assertions.
"""
from copy import deepcopy
import hashlib
import rfc8785

CAPABILITY_PROTOCOL_LAYERS = ({'CapabilityExecutionResolutionBindingV2': '415654b66a0efac22c1f23e5f2f0c1c7658cb3d0bbf0e53d6ce9effc2a04cdb0',
  'CapabilityExecutionResolutionConfigV2': 'd37712fc7cb68f646b0904c4666c480371b700e650676571d94e5a3bbb4672d0',
  'CapabilityExecutionResolutionEnvelopeV2': '75094d2b4795ab018a85ac67b560571d1ae6d048015f7d41f3428731b8b014d1',
  'CapabilityExecutionResolutionEvidenceV2': '3da3c41e6b90eeb0c21546b20b4147969556fbfc82a11ae86bb376688e0cc139',
  'CapabilityExecutionResolutionLookupV2': '0b84523f35f065c6ff0f5dcd8d8b93ad199a615ce65b63fd17c08602ecc86ad1',
  'CapabilityExecutionResolutionRegistryV2': '9391fe5b12f4fb8caebd92546ff573fc5587ad3f0462fa371f2399cf37b75704'},
 {'AuthorCapabilityBackendV2': '7a4dda51c807a6b75ca8e806618c4440ae12f1afb05773b566b84ead815bc63d',
  'AuthorCapabilityFirstDispatchV2': '887b8c6654ddcdf2536ea8b54f62eb1a3a5d7eea20cc00640416905c403ea00a',
  'AuthorCapabilityFrozenQuoteV2': '16212df868666ca13ee38ee8ed22fe562c3aa1594f3061ae7d14b56e15a66d13',
  'AuthorCapabilityInitialRuntimeDeploymentV2': '93b018cdfd5418787bce73f98fba8817ef66fcb4afcdabeb3ebc075faf22e269',
  'AuthorCapabilityObservationV2': 'd7db881ced1702ea249f86326b2183ee61966bd1466e2143311e9ec38dc4b043',
  'AuthorCapabilityRuntimeBindingV2': 'c9675e94ea8d8210d17311e5f533420e094e3314c5e6e51288f2d02a9b0f8905',
  'AuthorCapabilityRuntimeDeploymentV2': '51b32eaef39bc56683657b1a14604a28689dbee7a8535b6cb508009d61a4a21f',
  'AuthorCapabilityTextAuthorizationV2': '03315bc7775bdd531079c55ca7317bfe7a6fcc6711f8e65b8dac9d433f2109df',
  'AuthorCapabilityTextExecutionNoCandidateV2': '42f3d17c280a0a9ef7df4092633a7f4e5d2d4527385ef0e0bcd176e31752d81f',
  'AuthorCapabilityTextExecutionProposedV2': 'd01693acec008ee0e8393c5fd7c6178550be5584c7659b8662ca87b841919320',
  'AuthorCapabilityTextExecutionRequestV2': '817adc67d8f46dc79bbbc0a34ca2ec35e6fc81c5b56175687d63e16cef34e124',
  'AuthorCapabilityTextExecutionResultV2': '1b3e842e5ea68f822b107e75af7d5cb3dcd1c869ed38ffed6c19ff42dacc97f0',
  'AuthorCapabilityTextResultBindingV2': 'b4da0a1e46492e4540cedc340942c48532abc2265baef2cfdadda0592359b324'})


def restore_pre_capability_protocol_definitions(definitions):
    audit, author = CAPABILITY_PROTOCOL_LAYERS
    if audit.keys() & definitions.keys() and not author.keys() & definitions.keys():
        raise AssertionError('execution audit layer requires the earlier AUTHOR layer')
    # Validate every present layer before copying/removing anything.
    for layer in CAPABILITY_PROTOCOL_LAYERS:
        present = layer.keys() & definitions.keys()
        if not present:
            continue
        if present != layer.keys():
            raise AssertionError('partial capability protocol inventory')
        for name, expected in layer.items():
            if hashlib.sha256(rfc8785.dumps(definitions[name])).hexdigest() != expected:
                raise AssertionError('edited capability protocol definition: ' + name)
    result = deepcopy(definitions)
    for layer in CAPABILITY_PROTOCOL_LAYERS:
        for name in layer:
            result.pop(name, None)
    return result
