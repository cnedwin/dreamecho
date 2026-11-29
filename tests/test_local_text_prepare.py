"""Offline refusal tests; never connect to a DB or provider."""
import copy
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from scripts import dreamecho_local_text_prepare as p

class LocalTextPrepareSafety(unittest.TestCase):
 def manifest(self):
  r={k:"reference_only" for k in p.REGISTRY}
  r.update(p.identity_plan("batch_test"));r.pop("principalId")
  h="sha256:"+"a"*64
  r.update(reference={"deploymentId":"de_deployment_"+"0"*26,"revision":1,"configurationHash":h},physicalBindingHash=h,endpointBindingHash=h,authorityIdentityHash=h,auditHash=h,executionLogin="de_d1_text_exec",providerProfileKey="local_deepseek",providerModelKey="deepseek-flash",deploymentKind="protocol_fixture",capabilities=["chat_text"],active=True,isCurrent=True)
  d={k:r[k] for k in ["physicalBindingHash","executionLogin","providerProfileKey","providerModelKey","workerId","writerId","authorityIdentityHash"]}
  d.update(authorizationId="de_worldtextauth_"+"0"*26,providerIdentity="http-text:"+"b"*64,maxOutputTokens=128,supplierCurrency="USD",supplierUpperBoundMinor=2)
  return dict(schemaVersion="1",namespace="batch_test",auditLogin="local_test_admin",coreLogin="de_fixture_core",logicalModelKey="chat_text_quick_chat_model",registry=r,authorization=dict(authorizationId=d["authorizationId"],revision=1,configurationHash=h,isCurrent=True,active=True,authorizationVersion=1,document=d),quoteMaxOutputTokens=128,maxActors=3,totalSupplierUpperBoundMinor=6,retailDiamondUnits="7")
 def load(self,m):
  with tempfile.TemporaryDirectory() as d:
   f=Path(d)/"manifest.json";f.write_text(json.dumps(m),encoding="utf-8");return p.load_manifest(f)
 def test_disabled_before_manifest_import_or_database(self):
  with patch.object(p,"load_manifest",side_effect=AssertionError("must not read")):
   with self.assertRaises(ValueError):p.main([])
 def test_enabled_still_refuses_before_reading_or_connecting(self):
  with patch.object(p,"load_manifest",side_effect=AssertionError("must not read")):
   with self.assertRaisesRegex(ValueError,"cluster LOGIN"):p.main(["--enabled"])
 def test_complete_metadata_only_manifest_is_admitted_for_later_database_hash_check(self):
  m,h=self.load(self.manifest());self.assertEqual(m["registry"]["providerModelKey"],"deepseek-flash");self.assertTrue(h.startswith("sha256:"))
 def test_unknown_or_credential_body_rejected(self):
  for location in ["root","registry","document"]:
   m=self.manifest();target=m if location=="root" else m["registry"] if location=="registry" else m["authorization"]["document"];target["apiKey"]="not-a-real-key"
   with self.subTest(location=location),self.assertRaises(ValueError):self.load(m)
 def test_scope_binding_price_and_number_negatives(self):
  mutations=[lambda m:m["registry"].update(tenantId="de_tenant_"+"1"*26),lambda m:m["authorization"]["document"].update(providerModelKey="other"),lambda m:m.update(totalSupplierUpperBoundMinor=5),lambda m:m.update(maxActors=True),lambda m:m.update(quoteMaxOutputTokens=1.5),lambda m:m["authorization"].update(active=False),lambda m:m["authorization"]["document"].update(supplierCurrency=""),lambda m:m.update(retailDiamondUnits="8"),lambda m:m.update(coreLogin=m["auditLogin"]),lambda m:m.update(coreLogin=m["registry"]["executionLogin"]),lambda m:m.update(coreLogin="postgres")]
  for mutate in mutations:
   m=self.manifest();mutate(m)
   with self.subTest(mutate=mutate),self.assertRaises(ValueError):self.load(m)
 def test_duplicate_keys_and_missing_hashes_rejected(self):
  with tempfile.TemporaryDirectory() as d:
   f=Path(d)/"bad.json";f.write_text('{"schemaVersion":"1","schemaVersion":"1"}')
   with self.assertRaises(ValueError):p.load_manifest(f)
  m=self.manifest();m["authorization"]["configurationHash"]=""
  with self.assertRaises(ValueError):self.load(m)
 def test_marker_created_only_after_committed_migrations_and_identity_check(self):
  events=[]
  class Result:
   def fetchone(self): return (42,43,'audit','audit')
  class DB:
   def execute(self, sql, *args): events.append(sql); return Result()
   def commit(self): events.append('COMMIT')
  def plan(db,root): events.append('PLAN'); return 'plan'
  def apply(db,root,approved): events.append('MIGRATE')
  p.initialize_owned_scratch(DB(),42,43,'audit','n','h',plan,apply)
  self.assertLess(events.index('MIGRATE'),events.index('COMMIT'))
  self.assertLess(events.index('COMMIT'),events.index('CREATE SCHEMA dreamecho_fixture_control'))
  self.assertEqual(events[-1],'COMMIT')
 def test_migration_failure_never_creates_marker(self):
  events=[]
  class Result:
   def fetchone(self): return (42,43,'audit','audit')
  class DB:
   def execute(self,sql,*args): events.append(sql); return Result()
   def commit(self): events.append('COMMIT')
  def fail(*args): raise RuntimeError('migration failed')
  with self.assertRaises(RuntimeError): p.initialize_owned_scratch(DB(),42,43,'audit','n','h',lambda *args:None,fail)
  self.assertNotIn('CREATE SCHEMA dreamecho_fixture_control',events)
 def test_changed_identity_after_migration_never_creates_marker(self):
  events=[]
  class DB:
   def execute(self,sql,*args):
    events.append(sql)
    class Result:
     def fetchone(self): return (42,43,'audit','audit') if len(events)==1 else (42,44,'audit','audit')
    return Result()
   def commit(self): events.append('COMMIT')
  with self.assertRaisesRegex(ValueError,'identity changed'): p.initialize_owned_scratch(DB(),42,43,'audit','n','h',lambda *args:None,lambda *args:None)
  self.assertNotIn('CREATE SCHEMA dreamecho_fixture_control',events)
