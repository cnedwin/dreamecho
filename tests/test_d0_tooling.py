"""Behavior tests for deterministic generation, not product acceptance."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
import os
import subprocess

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('dreamecho_generate', ROOT / 'scripts/dreamecho_generate.py')


class GeneratorTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.gen = None
        if SPEC and SPEC.loader and Path(SPEC.origin).exists():
            cls.gen = importlib.util.module_from_spec(SPEC)
            SPEC.loader.exec_module(cls.gen)

    def tool(self):
        self.assertIsNotNone(self.gen, 'D0 generator is not implemented')
        return self.gen

    def test_types_preserve_optional_and_discriminated_union(self):
        gen = self.tool()
        schema = {'$defs': {
            'Say': {'type': 'object', 'additionalProperties': False,
                    'required': ['type', 'text'], 'properties': {
                        'type': {'const': 'say'}, 'text': {'type': 'string'},
                        'locale': {'type': 'string'}}},
            'Intent': {'oneOf': [{'$ref': '#/$defs/Say'}, {'type': 'boolean'}]}}}
        ts, py = gen.render_types(schema)
        self.assertIn('locale?: string', ts)
        self.assertIn('Say | boolean', ts)
        generated = {'__name__': 'dreamecho_test_generated'}
        exec(compile(py, '<generated>', 'exec'), generated)
        self.assertEqual(generated['Say'].__required_keys__, {'type', 'text'})
        self.assertEqual(generated['Say'].__optional_keys__, {'locale'})

    def test_unsupported_schema_fails_instead_of_any(self):
        with self.assertRaisesRegex(ValueError, 'unsupported'):
            self.tool().render_types({'$defs': {'Bad': {'type': 'object', 'patternProperties': {'.*': {'type': 'string'}}}}})

    def test_openapi_bundle_resolves_canonical_defs(self):
        gen = self.tool()
        root = {'$defs': {'Name': {'type': 'string'}}}
        doc = {'components': {'schemas': {'Name': {'$ref': '../json-schema/dreamecho.schema.json#/$defs/Name'}}}, 'paths': {}}
        bundled = gen.bundle_openapi(doc, root)
        self.assertEqual(bundled['components']['schemas']['Name'], {'type': 'string'})
        self.assertEqual(doc['components']['schemas']['Name']['$ref'], '../json-schema/dreamecho.schema.json#/$defs/Name')

    def test_migration_plan_binds_last_item_order_bytes_and_target(self):
        gen = self.tool()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'migrations').mkdir()
            (root / 'migrations/0001_first.sql').write_bytes(b'SELECT 1;\n')
            (root / 'migrations/0002_second.sql').write_bytes(b'SELECT 2;\n')
            plan = gen.migration_plan(root, 'test-db')
            other = gen.migration_plan(root, 'other-db')
            self.assertNotEqual(plan['planId'], other['planId'])
            (root / 'migrations/0002_second.sql').write_bytes(b'SELECT 3;\n')
            self.assertNotEqual(plan['planId'], gen.migration_plan(root, 'test-db')['planId'])
            (root / 'migrations/0002_second.sql').unlink()
            self.assertNotEqual(plan['planId'], gen.migration_plan(root, 'test-db')['planId'])
            ordered = list(reversed(plan['orderedMigrations']))
            self.assertNotEqual(plan['planId'], gen.digest_json({'targetDatabaseIdentity': 'test-db', 'orderedMigrations': ordered}))

    def test_migration_inventory_rejects_unexecuted_sql_and_gaps(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'migrations').mkdir()
            (root / 'migrations/0001_first.sql').write_text('SELECT 1;')
            manual = root / 'migrations/manual.sql'
            manual.write_text('SELECT 2;')
            with self.assertRaises(ValueError):
                self.tool().migration_plan(root, 'test-db')
            manual.unlink()
            (root / 'migrations/0003_third.sql').write_text('SELECT 3;')
            with self.assertRaises(ValueError):
                self.tool().migration_plan(root, 'test-db')

    def test_generated_inventory_rejects_extra_and_changed_file(self):
        gen = self.tool()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            outputs = {'contracts/generated/a.json': b'{}\n'}
            gen.check_or_write(root, outputs, write=True)
            gen.check_or_write(root, outputs, write=False)
            (root / 'contracts/generated/a.json').write_bytes(b'[]\n')
            with self.assertRaises(ValueError):
                gen.check_or_write(root, outputs, write=False)
            gen.check_or_write(root, outputs, write=True)
            (root / 'contracts/generated/extra.json').write_bytes(b'{}\n')
            with self.assertRaisesRegex(ValueError, 'extra'):
                gen.check_or_write(root, outputs, write=False)

    def test_generated_path_escape_is_rejected_before_write(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'repo'
            root.mkdir()
            outside = Path(tmp) / 'outside.json'
            outside.write_bytes(b'keep')
            with self.assertRaisesRegex(ValueError, 'escape'):
                self.tool().check_or_write(root, {'../outside.json': b'changed'}, write=True)
            self.assertEqual(outside.read_bytes(), b'keep')

    def test_arbitrary_files_cannot_hide_under_python_cache_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            outputs = {'contracts/generated/a.json': b'{}\n'}
            gen = self.tool()
            gen.check_or_write(root, outputs, write=True)
            hidden = root / 'contracts/generated/__pycache__/hidden.json'
            hidden.parent.mkdir()
            hidden.write_text('{}')
            with self.assertRaisesRegex(ValueError, 'extra'):
                gen.check_or_write(root, outputs, write=False)

    def test_changed_frozen_file_fails_before_generated_writes(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            doc = root / 'outputs/DreamEcho-Architecture-20261030/00.md'
            doc.parent.mkdir(parents=True)
            doc.write_text('original')
            entry = self.tool().file_entry(root, doc)
            manifest = root / 'docs/architecture/frozen-design-manifest.json'
            manifest.parent.mkdir(parents=True)
            manifest.write_text(json.dumps({'files': [entry]}))
            generated = root / 'contracts/generated/a.json'
            generated.parent.mkdir(parents=True)
            generated.write_bytes(b'keep')
            doc.write_text('changed')
            with self.assertRaisesRegex(ValueError, 'frozen design changed'):
                self.tool().build(root, write=True)
            self.assertEqual(generated.read_bytes(), b'keep')

    def test_generated_junction_cannot_redirect_writes(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'repo'
            (root / 'contracts').mkdir(parents=True)
            outside = Path(tmp) / 'outside'
            outside.mkdir()
            destination = outside / 'a.json'
            destination.write_bytes(b'keep')
            link = root / 'contracts/generated'
            if os.name == 'nt':
                result = subprocess.run(['cmd', '/c', 'mklink', '/J', str(link), str(outside)], capture_output=True)
                self.assertEqual(result.returncode, 0, result.stderr)
            else:
                link.symlink_to(outside, target_is_directory=True)
            try:
                with self.assertRaisesRegex(ValueError, 'link|junction'):
                    self.tool().check_or_write(root, {'contracts/generated/a.json': b'changed'}, write=True)
                self.assertEqual(destination.read_bytes(), b'keep')
            finally:
                if os.name == 'nt':
                    os.rmdir(link)
                else:
                    link.unlink()


if __name__ == '__main__':
    unittest.main()
