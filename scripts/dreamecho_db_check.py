"""Apply canonical SQL and run real DB tests in a newly created loopback scratch DB.

This never migrates the supplied database. It creates and finally drops only its own
random dreamecho_d0_test_* database. The explicit flag is mandatory.
"""
from __future__ import annotations
import argparse
from dataclasses import dataclass
import json
import hashlib
import os
from pathlib import Path
import sys
import unittest
import uuid


sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
from scripts.dreamecho_migration_inventory import canonical_migrations
from scripts.dreamecho_test_result import report_result


class AlreadyApplied(RuntimeError):
    pass


class MigrationPlanChanged(RuntimeError):
    pass


@dataclass(frozen=True)
class ApprovedMigrationPlan:
    target: tuple
    files: tuple


def database_identity(db):
    return tuple(db.execute("SELECT current_database(),oid::text,(SELECT system_identifier::text FROM pg_control_system()) FROM pg_database WHERE datname=current_database()").fetchone())


def migration_bytes(root):
    return tuple((p.name,hashlib.sha256(p.read_bytes()).hexdigest()) for p in canonical_migrations(root))


def prepare_plan(db,root):
    # Progress is deliberately separate from immutable ordered migration identity.
    return ApprovedMigrationPlan(database_identity(db),migration_bytes(root))


def read_applied(db):
    # Catalog absence in a fresh scratch DB is distinct from a failed state read.
    # Permission/network/SQL errors propagate; they never become an empty plan.
    if db.execute("SELECT to_regclass('public.dreamecho_schema_migrations')").fetchone()[0] is None:
        return []
    return db.execute('SELECT sequence,name,sha256 FROM public.dreamecho_schema_migrations ORDER BY sequence').fetchall()


def apply_migrations(db,root,approved):
    if database_identity(db)!=approved.target or migration_bytes(root)!=approved.files:
        raise MigrationPlanChanged('Reviewed target or full ordered migration bytes changed')
    state=read_applied(db)
    expected=[(n,name,digest) for n,(name,digest) in enumerate(approved.files,1)]
    if state:
        if state==expected:
            raise AlreadyApplied('This complete migration plan has already been applied')
        raise MigrationPlanChanged('Database history differs from the reviewed complete plan; no SQL applied')
    db.execute('CREATE TABLE IF NOT EXISTS public.dreamecho_schema_migrations(sequence integer PRIMARY KEY,name text UNIQUE NOT NULL,sha256 text NOT NULL)')
    for n,(name,digest) in enumerate(approved.files,1):
        # Re-read and verify original bytes immediately before each execution.
        raw=(root/'migrations'/name).read_bytes()
        if hashlib.sha256(raw).hexdigest()!=digest:
            raise MigrationPlanChanged('Migration changed immediately before execution')
        db.execute(raw.decode('utf-8-sig'))
        db.execute('INSERT INTO public.dreamecho_schema_migrations VALUES (%s,%s,%s)',(n,name,digest))
        print('Applied '+name)
    if migration_bytes(root)!=approved.files:
        raise MigrationPlanChanged('Complete migration inventory changed before commit')


def main() -> int:
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--dsn',help='Dedicated loopback PostgreSQL admin DSN; prefer environment to avoid shell history')
    parser.add_argument('--allow-disposable-database',action='store_true')
    parser.add_argument('--baseline-red',action='store_true',help='Run acceptance tests before applying SQL (expected failure, development evidence only)')
    args=parser.parse_args()
    if not args.allow_disposable_database:
        parser.error('--allow-disposable-database is required; no database was touched')
    dsn=args.dsn or os.environ.get('DREAMECHO_TEST_DATABASE_URL')
    if not dsn:
        parser.error('Provide DREAMECHO_TEST_DATABASE_URL for a dedicated local PostgreSQL cluster')
    try:
        import psycopg
        from psycopg import sql
        from psycopg.conninfo import conninfo_to_dict,make_conninfo
    except ImportError:
        print('psycopg is required; install the pinned tooling dependencies',file=sys.stderr)
        return 2
    options=conninfo_to_dict(dsn)
    if options.get('host') not in ('localhost','127.0.0.1','::1') or options.get('hostaddr',options.get('host')) not in ('localhost','127.0.0.1','::1'):
        parser.error('Only an explicit loopback host is accepted; remote/default/service DSNs are refused')
    if 'service' in options:
        parser.error('Service DSNs are refused; use an explicit dedicated loopback DSN')
    dbname='dreamecho_d0_test_'+uuid.uuid4().hex
    root=Path(__file__).resolve().parents[1]
    created=False
    try:
        with psycopg.connect(dsn,autocommit=True) as admin:
            if admin.info.server_version < 170000:
                raise RuntimeError('PostgreSQL 17 or newer is required')
            admin.execute(sql.SQL('CREATE DATABASE {}').format(sql.Identifier(dbname)))
            created=True
        scratch=make_conninfo(dsn,dbname=dbname)
        print('Created dedicated disposable PostgreSQL database (credentials withheld).')
        if not args.baseline_red:
            with psycopg.connect(scratch) as db:
                approved=prepare_plan(db,root)
                apply_migrations(db,root,approved)
                db.commit()
                # Run the actual public apply entrypoint again against committed state.
                try:
                    apply_migrations(db,root,approved)
                except AlreadyApplied:
                    db.rollback()
                    print('Actual second apply rejected before SQL by complete migration history.')
                else:
                    raise RuntimeError('Migration second application was unexpectedly accepted')
        os.environ['DREAMECHO_DISPOSABLE_DATABASE_URL']=scratch
        suite=unittest.defaultTestLoader.discover(str(root/'tests'/'database'),pattern='test_*.py')
        result=unittest.TextTestRunner(verbosity=2).run(suite)
        summary=report_result(result)
        print('DREAMECHO_TEST_RESULT='+json.dumps(summary,sort_keys=True))
        return {'PASS':0,'PARTIAL':2,'FAIL':1}[summary['status']]
    except Exception as exc:
        # Do not render connection exceptions, which can contain connection details.
        print('Database verification failed: '+type(exc).__name__,file=sys.stderr)
        if hasattr(exc,'diag') and exc.diag.message_primary:
            print(exc.diag.message_primary,file=sys.stderr)
        elif isinstance(exc,RuntimeError):
            print(str(exc),file=sys.stderr)
        return 1
    finally:
        os.environ.pop('DREAMECHO_DISPOSABLE_DATABASE_URL',None)
        if created:
            with psycopg.connect(dsn,autocommit=True) as admin:
                admin.execute(sql.SQL('DROP DATABASE {} WITH (FORCE)').format(sql.Identifier(dbname)))
            print('Dropped only the database created by this verification run.')


if __name__=='__main__':
    raise SystemExit(main())
