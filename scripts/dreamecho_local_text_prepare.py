"""Default-off scratch registration and actual Core quote preparation; no worker."""
from __future__ import annotations
import argparse
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import uuid

TEST_NAME = "TestPrepareLocalPlayerTextRegistrationAndQuote"
ROOT = Path(__file__).resolve().parents[1]
FIELDS = {"schemaVersion", "namespace", "auditLogin", "coreLogin", "logicalModelKey", "registry", "authorization", "quoteMaxOutputTokens", "maxActors", "totalSupplierUpperBoundMinor", "retailDiamondUnits"}
REGISTRY = {"reference", "tenantId", "region", "physicalBindingHash", "endpointBindingHash", "authorizationVersion", "isCurrent", "active", "executionLogin", "deploymentKind", "capabilities", "runtimeServiceKey", "runtimeDeploymentKey", "runtimeDeploymentRevision", "runtimeAuthenticationKey", "runtimeAuthenticationKeyVersion", "workerId", "writerId", "authorityIdentityHash", "providerProfileKey", "providerProfileVersion", "providerModelKey", "credentialReferenceKey", "credentialReferenceGeneration", "runtimeProtocolKey", "runtimeProtocolVersion", "maxInFlight", "auditOperationId", "auditHash"}
AUTH = {"authorizationId", "revision", "configurationHash", "isCurrent", "active", "authorizationVersion", "document"}
DOC = {"authorizationId", "physicalBindingHash", "providerIdentity", "providerProfileKey", "providerModelKey", "executionLogin", "workerId", "writerId", "authorityIdentityHash", "maxOutputTokens", "supplierCurrency", "supplierUpperBoundMinor"}

def closed(value, keys):
    if type(value) is not dict or set(value) != keys:
        raise ValueError("closed explicit manifest required")

def integer(value, minimum, maximum):
    if type(value) is not int or not minimum <= value <= maximum:
        raise ValueError("explicit bounded integer required")

def identity_plan(namespace):
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,39}", namespace):
        raise ValueError("namespace invalid")
    suffix = hashlib.sha256((TEST_NAME + namespace).encode()).hexdigest()[:26]
    return {"tenantId": "de_tenant_"+suffix, "principalId": "de_principal_"+suffix, "region": "coordinator-integration"}

def load_manifest(path):
    raw = path.read_bytes()
    if not 1 <= len(raw) <= 65536:
        raise ValueError("manifest budget exceeded")
    def pairs(items):
        out = {}
        for key, value in items:
            if key in out: raise ValueError("duplicate manifest key")
            out[key] = value
        return out
    def no_float(value): raise ValueError("noninteger manifest number")
    m=json.loads(raw.decode("utf-8"),object_pairs_hook=pairs,parse_float=no_float,parse_constant=no_float)
    closed(m,FIELDS);closed(m["registry"],REGISTRY);closed(m["authorization"],AUTH)
    r,a=m["registry"],m["authorization"];d=a["document"];closed(d,DOC)
    closed(r["reference"],{"deploymentId","revision","configurationHash"})
    if m["schemaVersion"] != "1" or not re.fullmatch(r"[a-z][a-z0-9_]{0,62}",m["auditLogin"]): raise ValueError("manifest identity invalid")
    if not re.fullmatch(r"de_[a-z0-9_]{1,60}",m["coreLogin"]) or m["coreLogin"] in (m["auditLogin"],r["executionLogin"]): raise ValueError("independent explicit Core login required")
    plan=identity_plan(m["namespace"])
    if r["tenantId"] != plan["tenantId"] or r["region"] != plan["region"]: raise ValueError("explicit fixture scope mismatch")
    if m["logicalModelKey"] != "chat_text_quick_chat_model": raise ValueError("fixture model alias must match existing quick-chat route")
    if r["providerModelKey"] != "deepseek-flash" or r["deploymentKind"] != "protocol_fixture" or r["capabilities"] != ["chat_text"]: raise ValueError("explicit local text deployment required")
    for k in ["executionLogin","physicalBindingHash","providerProfileKey","providerModelKey","workerId","writerId","authorityIdentityHash"]:
        if d[k] != r[k]: raise ValueError("authorization/registry mismatch")
    if a["authorizationId"] != d["authorizationId"]: raise ValueError("authorization identity mismatch")
    for x in [a,r]:
        if x["active"] is not True or x["isCurrent"] is not True: raise ValueError("new current active registration required")
    integer(a["revision"],1,1);integer(a["authorizationVersion"],1,1)
    integer(m["quoteMaxOutputTokens"],1,32768);integer(d["maxOutputTokens"],m["quoteMaxOutputTokens"],32768)
    integer(d["supplierUpperBoundMinor"],1,9007199254740991);integer(m["maxActors"],1,3)
    integer(m["totalSupplierUpperBoundMinor"],d["supplierUpperBoundMinor"]*m["maxActors"],9007199254740991)
    if not re.fullmatch(r"[A-Z]{3,8}",d["supplierCurrency"]): raise ValueError("explicit currency required")
    if not re.fullmatch(r"[1-9][0-9]{0,5}",m["retailDiamondUnits"]) or int(m["retailDiamondUnits"]) > 7: raise ValueError("fixture local credit bound exceeded")
    if not re.fullmatch(r"http-text:[0-9a-f]{64}",d["providerIdentity"]): raise ValueError("provider identity invalid")
    for value in [r["physicalBindingHash"],r["endpointBindingHash"],r["authorityIdentityHash"],r["auditHash"],r["reference"]["configurationHash"],a["configurationHash"]]:
        if not re.fullmatch(r"sha256:[0-9a-f]{64}",value): raise ValueError("explicit hash required")
    return m,"sha256:"+hashlib.sha256(raw).hexdigest()

def initialize_owned_scratch(db, oid, owner, audit_login, nonce, manifest_hash, prepare_plan, apply_migrations):
    def check_identity():
        row = db.execute("SELECT d.oid,d.datdba,session_user,current_user FROM pg_database d WHERE d.datname=current_database()").fetchone()
        if row != (oid,owner,audit_login,audit_login): raise ValueError("scratch database or audit identity changed")
    check_identity()
    # Migration 0003 scans dreamecho_* tables as migration owner. The private
    # audit marker must therefore be created only after the migration commit.
    apply_migrations(db,ROOT,prepare_plan(db,ROOT))
    db.commit()
    check_identity()
    db.execute("CREATE SCHEMA dreamecho_fixture_control")
    db.execute("CREATE TABLE dreamecho_fixture_control.text_owner(database_oid oid NOT NULL,owner_oid oid NOT NULL,nonce text NOT NULL,manifest_hash text NOT NULL,consumed boolean NOT NULL DEFAULT false)")
    db.execute("INSERT INTO dreamecho_fixture_control.text_owner VALUES(%s,%s,%s,%s,false)",(oid,owner,nonce,manifest_hash))
    db.commit()

def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--enabled",action="store_true")
    parser.add_argument("--identity-plan",metavar="NAMESPACE")
    parser.add_argument("--manifest",type=Path)
    parser.add_argument("--receipt",type=Path)
    parser.add_argument("--keep-database",action="store_true")
    args=parser.parse_args(argv)
    if args.identity_plan:
        print(json.dumps(identity_plan(args.identity_plan)));return 0
    if not args.enabled: raise ValueError("disabled: explicit --enabled required")
    # The current HTTP quote fixture creates cluster-wide LOGIN roles.  Its
    # cleanup cannot survive interruption, so it is not safe for this entry.
    raise ValueError("disabled: quote fixture creates cluster LOGIN roles")
    if args.manifest is None or not args.manifest.is_absolute() or args.receipt is None or not args.receipt.is_absolute(): raise ValueError("absolute manifest and receipt paths required")
    receipt=args.receipt.resolve()
    if not receipt.is_relative_to((ROOT/"work").resolve()) or receipt.exists() or not receipt.parent.is_dir(): raise ValueError("new receipt inside existing workspace work directory required")
    manifest,manifest_hash=load_manifest(args.manifest)
    # Import/connect only after the default-off and closed manifest barriers.
    import psycopg
    from psycopg import sql
    from psycopg.conninfo import conninfo_to_dict,make_conninfo
    from scripts.dreamecho_db_check import prepare_plan,apply_migrations
    dsn=os.environ.get("DREAMECHO_LOCAL_TEXT_PREPARE_ADMIN_DSN","")
    info=conninfo_to_dict(dsn)
    if not dsn or info.get("hostaddr") or info.get("service") or info.get("dbname") != "postgres" or not ipaddress.ip_address(info.get("host","")).is_loopback: raise ValueError("literal loopback postgres administration target required")
    name="dreamecho_d1_text_prepare_"+uuid.uuid4().hex;nonce=uuid.uuid4().hex+uuid.uuid4().hex
    with psycopg.connect(dsn,autocommit=True) as admin:
        login,can_audit=admin.execute("SELECT session_user,(SELECT rolsuper FROM pg_roles WHERE rolname=session_user) OR pg_has_role(session_user,'dreamecho_migration_owner','MEMBER')").fetchone()
        if login != manifest["auditLogin"] or not can_audit: raise ValueError("explicit audited infrastructure identity required")
        admin.execute(sql.SQL("CREATE DATABASE {}").format(sql.Identifier(name)))
        oid,owner=admin.execute("SELECT oid,datdba FROM pg_database WHERE datname=%s",(name,)).fetchone()
        ok=False
        try:
            target=make_conninfo(dsn,dbname=name)
            with psycopg.connect(target) as db:
                if db.execute("SELECT count(*) FROM pg_namespace WHERE nspname NOT IN ('pg_catalog','information_schema','public') AND nspname NOT LIKE 'pg_toast%%' AND nspname NOT LIKE 'pg_temp%%'").fetchone()[0] != 0: raise ValueError("new database is not empty")
                initialize_owned_scratch(db,oid,owner,login,nonce,manifest_hash,prepare_plan,apply_migrations)
            env=os.environ.copy();env.update({"DREAMECHO_CORE_TEST_DATABASE_URL":target,"DREAMECHO_LOCAL_TEXT_PREPARE_ENABLED":"1","DREAMECHO_LOCAL_TEXT_PREPARE_MANIFEST":str(args.manifest),"DREAMECHO_LOCAL_TEXT_PREPARE_RECEIPT":str(receipt),"DREAMECHO_LOCAL_TEXT_PREPARE_NONCE":nonce,"GOMAXPROCS":"2","GOFLAGS":"-p=1"})
            command=[sys.executable,"-X","utf8",str(ROOT/"work/d1_run_go.py"),"-C","services/dreamecho-core","test","-tags","integration","./internal/operations/adapters/postgres","-run","^"+TEST_NAME+"$","-count=1"]
            result=subprocess.run(command,cwd=ROOT,env=env,capture_output=True,timeout=240)
            if result.returncode != 0: raise ValueError("isolated Core preparation failed; no acceptance claimed")
            ok=True
            print(json.dumps({"status":"PREPARED_NO_WORKER_NO_SEND","database":name,"oid":oid,"ownerOid":owner,"receipt":str(receipt),"retained":args.keep_database}))
        finally:
            if not (ok and args.keep_database):
                actual=admin.execute("SELECT oid,datdba FROM pg_database WHERE datname=%s",(name,)).fetchone()
                if actual != (oid,owner): raise ValueError("database identity changed: refuse cleanup")
                admin.execute(sql.SQL("DROP DATABASE {} WITH (FORCE)").format(sql.Identifier(name)))
    return 0

if __name__ == "__main__":
    sys.path.insert(0,str(ROOT))
    try: raise SystemExit(main())
    except Exception:
        print("Local text preparation refused or failed; no remote call or acceptance claimed.",file=sys.stderr)
        raise SystemExit(2)
