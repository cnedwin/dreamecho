"""Exact inverse for only the nine private AUTHOR business-exclusion definitions."""
from copy import deepcopy
import hashlib
import rfc8785
AUTHOR_BUSINESS_CLOSURE_DEFINITION_HASHES = {'AuthorRuntimeBusinessCauseV1': 'sha256:3558b69bb8341452d5cd4ab14cc793379f9cd420bafa541388b058c75a39f40f', 'AuthorRuntimeBusinessDeadlineCauseV1': 'sha256:27693fb02d03daed3d1d51c8ff18d1f4acf74f5000255f7262859b8986141774', 'AuthorRuntimeBusinessDispatchClaimV1': 'sha256:64f976005d3c130f2e98ff15d5db1d5902b54a91c6c6f0f9f7dd71b013c49ba8', 'AuthorRuntimeBusinessExclusionBodyV1': 'sha256:be533f19ea7860518cb064191522c909b8783ae15eedae936169210e613a2c73', 'AuthorRuntimeBusinessExclusionV1': 'sha256:4c83e94ee01a4772427cd5e24c2c6224f14fbe68ca70dd6fb57ed210af3ba8ed', 'AuthorRuntimeBusinessSourceCauseV1': 'sha256:5d16cd8448bed26b5b924baa1c76ca8a7c58cbed346c9fef789d78505fcccf05', 'AuthorRuntimeBusinessTaskClaimV1': 'sha256:e0cf072c2032e0c97f0c90a915eb317c9e6446aa9bf375f930fe6f191089687e', 'AuthorRuntimeBusinessUserCauseV1': 'sha256:9fe18aafc0225f157762a1a0b9b1b1f8a7888d5bc0ccaa1a64a0a2c66fd46ded', 'AuthorRuntimeBusinessWorkerV1': 'sha256:dca84eca7e930e3e382c9678c527c1f01fdda0ba49bdf6744d1e67091e87aedf'}
AUTHOR_BUSINESS_CLOSURE_NAMES=frozenset(AUTHOR_BUSINESS_CLOSURE_DEFINITION_HASHES)
def restore_pre_author_business_closure_definitions(definitions):
    for name,expected in AUTHOR_BUSINESS_CLOSURE_DEFINITION_HASHES.items():
        if name not in definitions or 'sha256:'+hashlib.sha256(rfc8785.dumps(definitions[name])).hexdigest()!=expected:
            raise AssertionError('exact registered AUTHOR business definition changed: '+name)
    result=deepcopy(definitions)
    for name in AUTHOR_BUSINESS_CLOSURE_NAMES:del result[name]
    return result
