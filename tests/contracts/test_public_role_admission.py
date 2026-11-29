"""Executable role-declaration checks; no database authorization claim."""
import json
from pathlib import Path
import unittest

from scripts.dreamecho_contracts import check_public_role, check_security

ROOT = Path(__file__).resolve().parents[2]


class PublicRoleAdmission(unittest.TestCase):
    def test_every_current_public_operation_has_a_supported_actual_role(self):
        document = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())
        for path, item in document['paths'].items():
            for operation in item.values():
                with self.subTest(path=path, operation=operation['operationId']):
                    check_public_role(path, operation)

    def test_role_cannot_be_missing_inferred_or_an_unvalidated_list(self):
        for value in (None, '', 'ADMIN', 'AUTHOR_OR_OPERATOR', ['AUTHOR', 'OPERATOR'], True):
            with self.subTest(role=value), self.assertRaises(ValueError):
                check_public_role('/api/dreamecho/v1/synthetic-role-check', {'x-dreamecho-required-role': value})
        with self.assertRaises(ValueError):
            check_public_role('/api/dreamecho/v1/synthetic-role-check', {})

    def test_internal_signed_service_protocol_does_not_borrow_a_user_role(self):
        check_public_role('/internal/dreamecho/v1/player-tts-executions', {})

    def test_new_api_versions_do_not_bypass_role_declaration(self):
        for version in ('v2', 'v3', 'v12'):
            path = f'/api/dreamecho/{version}/synthetic-role-check'
            with self.subTest(version=version):
                with self.assertRaises(ValueError):
                    check_public_role(path, {})
                with self.assertRaises(ValueError):
                    check_public_role(path, {'x-dreamecho-required-role': 'ADMIN'})
                check_public_role(path, {'x-dreamecho-required-role': 'AUTHOR'})

    def test_new_internal_versions_cannot_inherit_public_bearer_policy(self):
        for version in ('v2', 'v3', 'v12'):
            path = f'/internal/dreamecho/{version}/synthetic-execution'
            for security in ([{'principalBearer': []}], [{'serviceBearer': []}],
                             [{'serviceBearer': [], 'mutualTLS': []}]):
                with self.subTest(version=version, security=security), self.assertRaises(ValueError):
                    check_security(path, security)
            check_security(path, [{'serviceBearer': [], 'mutualTLS': [], 'runCapability': []}])
