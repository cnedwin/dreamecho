"""Exact additive R30 view; no authoring, Runtime or V4 inverse is implicit."""
import copy
GENERATION_ADOPTION_DEFS=frozenset(['GenerationAdoptionCharacterTargetV1', 'GenerationAdoptionLocatedV1', 'GenerationAdoptionNotLocatedV1', 'GenerationAdoptionOriginalQueryV1', 'GenerationAdoptionOriginalResultV1', 'GenerationAdoptionReceiptV1', 'GenerationAdoptionRequestV1', 'GenerationAdoptionTargetV1', 'GenerationAdoptionWorldTargetV1'])
def without_generation_adoption_definitions(definitions):
 missing=GENERATION_ADOPTION_DEFS-definitions.keys()
 if missing:raise AssertionError('missing declared R30 definitions: '+repr(sorted(missing)))
 return copy.deepcopy({name:value for name,value in definitions.items()if name not in GENERATION_ADOPTION_DEFS})

GENERATION_ADOPTION_PATHS=(
 '/api/dreamecho/v1/generated-content-adoptions',
 '/api/dreamecho/v1/generated-content-adoption-original-queries',
)
def without_generation_adoption_public_operations(document):
 result=copy.deepcopy(document)
 for path in GENERATION_ADOPTION_PATHS:
  if path not in result['paths']:raise AssertionError('missing declared R30 path: '+path)
  del result['paths'][path]
 return result

_EXACT_STAGE_HASHES = {'GenerationAdoptionCharacterTargetV1': '2d19accfd35de123b54f48ebbbd3123425ddfc3c670ebcfa75d81f087c07c6a8', 'GenerationAdoptionLocatedV1': '1b7df61dd31c3f0b262e165693fd27683cddb35f079ace3c6e8f63ccf842355b', 'GenerationAdoptionNotLocatedV1': '09017c3f7b2c6d47817349a2f35d0f87fbfa97ee6e592e8e9859026a6294c027', 'GenerationAdoptionOriginalQueryV1': 'f73f4b601039d3aaf21443bd1d67dead314203a8d31565c9dd4d0905f82e17cf', 'GenerationAdoptionOriginalResultV1': '860eb58d9913f6a161e2e0b4c7b59e80c165cc1dd8ffff2f9e49918289df1bf6', 'GenerationAdoptionReceiptV1': '39d2aa459378e5eb9239bc0e78ff8146023059273126d8289d91d5f9f4ac8438', 'GenerationAdoptionRequestV1': 'dbc55b37711bc40f9fa588e638f09039ead43db7e1bacbaaa1c6329691e21a7e', 'GenerationAdoptionTargetV1': '445a383e3da4b17db03c192dd52d6d3e0eb6d555ca76c5a2461621757e4964d9', 'GenerationAdoptionWorldTargetV1': 'f9241f5c872fda36178341a4e3caf22d23fbdabea56ebc0142ec9966979ae784'}

def without_generation_adoption_exact_stage(definitions):
    """Invert only bodies from the independently recorded historical stage.

    Caller must first reverse all later changes; this guard does not prove
    full chronology or authorize deletion of unregistered definitions.
    """
    import hashlib
    import rfc8785
    for name, expected in _EXACT_STAGE_HASHES.items():
        if name not in definitions or hashlib.sha256(rfc8785.dumps(definitions[name])).hexdigest() != expected:
            raise AssertionError("historical stage body mismatch: " + name)
    return without_generation_adoption_definitions(definitions)
