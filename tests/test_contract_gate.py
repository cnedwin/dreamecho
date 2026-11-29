"""Reference graph tests; contract acceptance itself uses JSON Schema validators."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class ContractGateTests(unittest.TestCase):
    def gate(self):
        path = ROOT / 'scripts/dreamecho_contracts.py'
        self.assertTrue(path.exists(), 'Contract reference gate is not implemented')
        spec = importlib.util.spec_from_file_location('dreamecho_contracts', path)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        return module

    def test_local_reference_graph_accepts_cycles_but_rejects_missing_pointer(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'contracts').mkdir()
            a = root / 'contracts/a.json'
            b = root / 'contracts/b.json'
            a.write_text(json.dumps({'$ref': 'b.json#/$defs/Thing'}))
            b.write_text(json.dumps({'$defs': {'Thing': {'$ref': 'a.json'}}}))
            gate = self.gate()
            self.assertGreater(gate.check_references(root, [a, b]), 0)
            a.write_text(json.dumps({'$ref': 'b.json#/$defs/Missing'}))
            with self.assertRaisesRegex(ValueError, 'pointer'):
                gate.check_references(root, [a, b])

    def test_reference_escape_and_network_are_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'contracts').mkdir()
            path = root / 'contracts/a.json'
            for ref in ('https://untrusted.invalid/schema.json', '../outside.json'):
                path.write_text(json.dumps({'$ref': ref}))
                with self.subTest(ref=ref), self.assertRaises(ValueError):
                    self.gate().check_references(root, [path])

    def test_scalar_example_documents_do_not_become_schema_identities(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'contracts').mkdir()
            schema = root / 'contracts/schema.json'
            reference = root / 'contracts/reference.json'
            example = root / 'contracts/example.json'
            schema.write_text(json.dumps({'$id': 'urn:dreamecho:scalar-example', '$defs': {'Thing': {'type': 'object'}}}))
            reference.write_text(json.dumps({'$ref': 'schema.json#/$defs/Thing'}))
            for value in (None, False, True, 0, 17, 1.5, 'literal $id and $ref text', [], ['$id', None, False], [{'nested': {'$ref': 'schema.json#/$defs/Thing'}}]):
                example.write_text(json.dumps(value))
                with self.subTest(value=value):
                    expected = 2 if isinstance(value, list) and value and isinstance(value[0], dict) else 1
                    self.assertEqual(self.gate().check_references(root, [schema, reference, example]), expected)

    def test_duplicate_schema_identity_is_still_rejected_among_scalar_examples(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'contracts').mkdir()
            paths = [root / 'contracts' / name for name in ('first.json', 'second.json', 'scalar.json')]
            for path, value in zip(paths, ({'$id': 'urn:dreamecho:duplicate'}, {'$id': 'urn:dreamecho:duplicate'}, None)):
                path.write_text(json.dumps(value))
            with self.assertRaisesRegex(ValueError, 'duplicate schema identity'):
                self.gate().check_references(root, paths)

    def test_anonymous_security_alternative_is_rejected(self):
        gate = self.gate()
        for requirements in ([{}], [{'principalBearer': []}, {}], [], [{'serviceBearer': []}]):
            with self.subTest(requirements=requirements), self.assertRaises(ValueError):
                gate.check_security('/api/dreamecho/v1/action-quotes', requirements)
        gate.check_security('/api/dreamecho/v1/action-quotes', [{'principalBearer': []}])
        with self.assertRaises(ValueError):
            gate.check_security('/internal/dreamecho/v1/run-proposals', [{'serviceBearer': []}])


    def author_operation(self):
        from copy import deepcopy
        document = json.loads((ROOT / 'contracts/generated/runtime.openapi.json').read_text('utf-8'))
        return deepcopy(document['paths']['/internal/dreamecho/v1/author-text-executions']['post'])

    def test_author_body_protocol_requires_both_transport_factors_and_exact_binding(self):
        gate = self.gate()
        uri = '/internal/dreamecho/v1/author-text-executions'
        operation = self.author_operation()
        gate.check_security(uri, operation['security'], method='post', operation=operation)
        for requirements in ([{}], [], [{'serviceBearer': []}], [{'mutualTLS': []}],
                             [{'serviceBearer': [], 'mutualTLS': [], 'runCapability': []}],
                             [{'serviceBearer': [], 'mutualTLS': []}, {}],
                             [{'serviceBearer': ['unapproved'], 'mutualTLS': []}]):
            with self.subTest(requirements=requirements), self.assertRaises(ValueError):
                gate.check_security(uri, requirements, method='post', operation=operation)

    def test_author_exception_cannot_apply_to_world_or_unbound_operation(self):
        from copy import deepcopy
        gate = self.gate()
        uri = '/internal/dreamecho/v1/author-text-executions'
        operation = self.author_operation()
        for mutate in (
            lambda op: op.__setitem__('operationId', 'dreamechoExecuteRuntime'),
            lambda op: op['requestBody'].__setitem__('required', False),
            lambda op: op['requestBody']['content']['application/json'].__setitem__('schema', {'$ref': '#/components/schemas/RuntimeExecutionRequest'}),
            lambda op: op.__setitem__('parameters', [{'name': 'X-DreamEcho-Capability'}]),
            lambda op: op['x-dreamecho-policy'].__setitem__('authorization', 'unverified browser assertion'),
            lambda op: op['x-dreamecho-policy'].__setitem__('defaultCLIEnabled', True),
            lambda op: op['x-dreamecho-policy'].__setitem__('publicRoute', True),
            lambda op: op['x-dreamecho-policy'].__setitem__('D0ProductionReadiness', True),
        ):
            changed = deepcopy(operation); mutate(changed)
            with self.subTest(changed=changed.get('operationId')), self.assertRaises(ValueError):
                gate.check_security(uri, changed['security'], method='post', operation=changed)
        for method in ('get', None):
            with self.subTest(method=method), self.assertRaises(ValueError):
                gate.check_security(uri, operation['security'], method=method, operation=operation)
        for path in ('/internal/dreamecho/v1/run-proposals', uri + '/unapproved'):
            with self.subTest(path=path), self.assertRaises(ValueError):
                gate.check_security(path, operation['security'], method='post', operation=operation)
        with self.assertRaises(ValueError):
            gate.check_security(uri, operation['security'])


if __name__ == '__main__':
    unittest.main()
