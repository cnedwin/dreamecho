"""Strict definitions inverse for the sourced retail display lease layer.

Increment SHA256 7a8d7880ab92ff08a5e4a2502678d7637a0eb2bb9a09e1117bc9a431d40d98fb;
applied-source receipt SHA256 f860f103d313fa5c6f2aa423af2c428704879471b25a01eb1fee7fc488691791.
This definitions-only inverse does not undo OpenAPI headers or prove chronology.
"""
import copy
import hashlib
import json

DEFINITION_HASHES = {'RetailCheckoutDeadlineV1': '22eeb6ad95076f79b057743723b1d6054c47fd4bf253f06fbcea4d59596e0e00',
 'RetailDisplayLeaseHeaderV1': '00c6c895562f5f461bbe43a4d525af12c91c3a1a6e0ee9372f2f74f9f3531507',
 'RetailDisplayLeaseV1': 'b2332d9851cb380d4037c7fbbe698007e1ec7e07ba1ff835ec883d6262e91076'}
BEFORE_EVIDENCE = {'additionalProperties': False,
 'properties': {'amountMinor': {'pattern': '^(0|[1-9][0-9]{0,17})$', 'type': 'string'},
                'binding': {'$ref': '#/$defs/RetailPurchaseBindingV1'},
                'checkoutUrl': {'maxLength': 2048, 'type': 'string'},
                'commandId': {'maxLength': 128, 'type': 'string'},
                'eventId': {'pattern': '^[A-Za-z0-9_.:-]{1,128}$', 'type': 'string'},
                'expiresAt': {'$ref': '#/$defs/UtcTimestamp'},
                'invoiceId': {'maxLength': 128, 'type': 'string'},
                'issuedAt': {'$ref': '#/$defs/UtcTimestamp'},
                'issuer': {'pattern': '^[A-Za-z0-9_.:-]{1,128}$', 'type': 'string'},
                'keyId': {'pattern': '^[A-Za-z0-9_.:-]{1,128}$', 'type': 'string'},
                'kind': {'enum': ['checkout', 'invoice_paid', 'refund', 'revoked', 'cancelled', 'unpaid'],
                         'type': 'string'},
                'originalInvoiceId': {'maxLength': 128, 'type': 'string'},
                'periodEnd': {'oneOf': [{'const': '', 'type': 'string'}, {'$ref': '#/$defs/UtcTimestamp'}]},
                'periodStart': {'oneOf': [{'const': '', 'type': 'string'}, {'$ref': '#/$defs/UtcTimestamp'}]},
                'refundId': {'maxLength': 128, 'type': 'string'},
                'schemaVersion': {'const': '1', 'type': 'string'},
                'subscriptionId': {'maxLength': 128, 'type': 'string'}},
 'required': ['schemaVersion',
              'kind',
              'issuer',
              'keyId',
              'binding',
              'commandId',
              'eventId',
              'invoiceId',
              'subscriptionId',
              'originalInvoiceId',
              'refundId',
              'periodStart',
              'periodEnd',
              'amountMinor',
              'checkoutUrl',
              'issuedAt',
              'expiresAt'],
 'type': 'object'}
AFTER_EVIDENCE_HASH = '42fd92d3082dd3ebf371ab861caa8f9be00d5fd489e778b6356e8ff42765f205'

def _digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode('utf-8')).hexdigest()

def restore_pre_retail_display_definitions(definitions):
    """Return independent pre-layer view, rejecting missing or edited evidence."""
    present = set(DEFINITION_HASHES).intersection(definitions)
    if 'RetailEvidenceV1' not in definitions:
        raise AssertionError('missing RetailEvidenceV1')
    evidence_hash = _digest(definitions['RetailEvidenceV1'])
    if not present and evidence_hash == _digest(BEFORE_EVIDENCE):
        return copy.deepcopy(definitions)
    if present != set(DEFINITION_HASHES):
        raise AssertionError('partial retail display definitions')
    for name, expected in DEFINITION_HASHES.items():
        if _digest(definitions[name]) != expected:
            raise AssertionError('changed retail display definition ' + name)
    if evidence_hash != AFTER_EVIDENCE_HASH:
        raise AssertionError('changed RetailEvidenceV1')
    result = copy.deepcopy(definitions)
    result['RetailEvidenceV1'] = copy.deepcopy(BEFORE_EVIDENCE)
    for name in DEFINITION_HASHES:
        del result[name]
    return result
