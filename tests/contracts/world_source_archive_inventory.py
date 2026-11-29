"""Definitions-only projection of the source archive portion of the frozen V5 patch.

Source SHA256: 316909afa5d8b3445e4ab28d4cb720ae9acfe1abff9fb046e12fcbbeb4e355a1.
This is a partial projection, not an asserted historical intermediate state.
"""
import copy
import hashlib
import json

DEFINITION_HASHES = {
    'WorldSourceArchiveInputV1': '1ce32afa1f9318eb74d58dd6e0297dc91459773e2fa5ade75ecc51f724156e0a',
    'WorldSourceArchiveMetadataV1': '50e915fab1441cd875f88e23c49891bbb2001df12ffee7af3c56ac88537bd8f5',
    'WorldSourceArchiveReadQueryV1': '5f8b9de6d75f21413a9b9a72e4b1a67cd2b5140f6ab8b6e3fffcd14417ecffb9',
    'WorldSourceArchiveAvailableV1': '014364fbde5d49cea21cd6dbb92c0273a5a606e60f580470510264e132510a97',
    'WorldSourceArchiveUnavailableV1': '0dc1d675907528a62785984bca27716a9fa08215f88c0fa971a83de8ce483b6e',
    'WorldSourceArchiveNoneV1': 'df45965625a3824e44296a45c35fcb9b7454500407582158ba6cac66b0012f25',
    'WorldSourceArchiveSnapshotV1': 'ec1977280bcb611be035d09e2783017545b585a859eb48d9af589106d198369f',
    'WorldSourceArchiveErasureRequestV1': 'c09bab3aeffdf467300df91233d7cbf393b38ba3d28d9a2d4e32aa5aaca91d86',
    'WorldSourceArchiveErasureV1': '80dd0152d0e3b8fa8708a637bc4eaaf8e7632a49dd88b109e694976b631efe61',
}
SLOT = {'$ref': '#/$defs/WorldSourceArchiveInputV1'}


def _digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False,
                                     separators=(',', ':'), allow_nan=False).encode('utf-8')).hexdigest()


def _refs(value):
    if isinstance(value, dict):
        for key, child in value.items():
            if key == '$ref' and isinstance(child, str):
                yield child
            yield from _refs(child)
    elif isinstance(value, list):
        for child in value:
            yield from _refs(child)


def restore_pre_world_source_archive_definitions(definitions):
    """Return independent projection, refusing edited/partial layers and dangling refs."""
    try:
        props = definitions['CreateContentPackageRequest']['properties']
        if not isinstance(props, dict):
            raise TypeError
    except (KeyError, TypeError):
        raise AssertionError('missing CreateContentPackageRequest properties') from None
    required = definitions['CreateContentPackageRequest'].get('required', [])
    if not isinstance(required, list) or 'worldSourceArchive' in required:
        raise AssertionError('changed source archive required status')
    present = set(DEFINITION_HASHES) & definitions.keys()
    has_slot = 'worldSourceArchive' in props
    if not present and not has_slot:
        removed_refs = {'#/$defs/' + name for name in DEFINITION_HASHES}
        for owner, value in definitions.items():
            if removed_refs.intersection(_refs(value)):
                raise AssertionError('remaining source archive reference in ' + owner)
        return copy.deepcopy(definitions)
    if present != set(DEFINITION_HASHES) or not has_slot:
        raise AssertionError('partial world source archive projection')
    for name, expected in DEFINITION_HASHES.items():
        if _digest(definitions[name]) != expected:
            raise AssertionError('changed world source archive definition ' + name)
    if props['worldSourceArchive'] != SLOT:
        raise AssertionError('changed world source archive property')
    result = copy.deepcopy(definitions)
    del result['CreateContentPackageRequest']['properties']['worldSourceArchive']
    for name in DEFINITION_HASHES:
        del result[name]
    removed_refs = {'#/$defs/' + name for name in DEFINITION_HASHES}
    for owner, value in result.items():
        if removed_refs.intersection(_refs(value)):
            raise AssertionError('remaining source archive reference in ' + owner)
    return result
