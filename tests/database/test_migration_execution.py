"""Migration execution validates the complete reviewed bytes and actual DB state."""
import os
from pathlib import Path
import shutil
import sys
import tempfile
import unittest
import psycopg
ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT))
from scripts.dreamecho_db_check import prepare_plan,apply_migrations,read_applied,AlreadyApplied,MigrationPlanChanged


class MigrationExecutionTests(unittest.TestCase):
    def setUp(self): self.dsn=os.environ['DREAMECHO_DISPOSABLE_DATABASE_URL']

    def test_real_apply_entrypoint_rejects_second_application(self):
        with psycopg.connect(self.dsn) as db:
            plan=prepare_plan(db,ROOT)
            with self.assertRaises(AlreadyApplied): apply_migrations(db,ROOT,plan)
            self.assertEqual(read_applied(db),[(n,name,digest) for n,(name,digest) in enumerate(plan.files,1)])

    def test_changed_bytes_missing_final_and_extra_sql_reject_original_plan(self):
        for mutation in ('changed','missing-final','unrecognized'):
            with self.subTest(mutation=mutation),tempfile.TemporaryDirectory(prefix='storage-plan-',dir=ROOT/'work') as temp:
                copied=Path(temp)
                shutil.copytree(ROOT/'migrations',copied/'migrations')
                with psycopg.connect(self.dsn) as db:
                    plan=prepare_plan(db,copied)
                    final=sorted((copied/'migrations').glob('*.sql'))[-1]
                    if mutation=='changed': final.write_bytes(final.read_bytes()+b'\nSELECT 1;\n')
                    elif mutation=='missing-final': final.unlink()
                    else: (copied/'migrations'/'manual.sql').write_text('SELECT 1;',encoding='utf-8')
                    with self.assertRaises((MigrationPlanChanged,ValueError)): apply_migrations(db,copied,plan)
                    self.assertEqual(read_applied(db),[(n,name,digest) for n,(name,digest) in enumerate(plan.files,1)])

    def test_state_read_permission_error_does_not_become_empty_history(self):
        with psycopg.connect(self.dsn) as db:
            db.execute('SET LOCAL ROLE dreamecho_runtime')
            with self.assertRaises(psycopg.errors.InsufficientPrivilege): read_applied(db)

    def test_existing_dedicated_roles_cannot_be_reused_with_unsafe_privileges(self):
        # Run each actual migration's role guard against real PostgreSQL. Role
        # changes are transactional and are rolled back within this test.
        for filename, role in (
            ('0051_interaction_evidence.sql', 'dreamecho_interaction_inspector'),
            ('0063_publication_ugc.sql', 'dreamecho_publication_gate'),
        ):
            raw = (ROOT / 'migrations' / filename).read_text(encoding='utf-8')
            start = raw.index('DO $role_check$')
            end = raw.index('END $role_check$;', start) + len('END $role_check$;')
            guard = raw[start:end]
            with self.subTest(role=role, mutation='login'), psycopg.connect(self.dsn) as db:
                db.execute(guard)  # A correctly configured existing role is reusable.
                db.execute('ALTER ROLE ' + role + ' LOGIN')
                with self.assertRaises(psycopg.errors.RaiseException):
                    db.execute(guard)
                db.rollback()
            with self.subTest(role=role, mutation='unexpected-member'), psycopg.connect(self.dsn) as db:
                db.execute('CREATE ROLE dreamecho_role_guard_probe NOLOGIN')
                db.execute('GRANT ' + role + ' TO dreamecho_role_guard_probe')
                with self.assertRaises(psycopg.errors.RaiseException):
                    db.execute(guard)
                db.rollback()

    def test_publication_gate_cannot_create_functions_after_migration(self):
        # Ownership transfers temporarily need CREATE; that power must not
        # survive once all migrations commit.
        with psycopg.connect(self.dsn) as db:
            for schema in ('dreamecho_content', 'dreamecho_world', 'dreamecho_memory'):
                with self.subTest(schema=schema):
                    allowed = db.execute(
                        "SELECT has_schema_privilege('dreamecho_publication_gate', %s, 'CREATE')",
                        (schema,),
                    ).fetchone()[0]
                    self.assertFalse(allowed)


if __name__=='__main__': unittest.main()
