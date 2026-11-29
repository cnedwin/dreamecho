"""Real PostgreSQL acceptance tests. Every test uses a non-owner NOBYPASSRLS role.

Removing RLS, composite keys, immutable triggers, deferred closure, ledger balance,
DAG locking or dispatch fencing makes the corresponding behavioral test fail.
"""
import os
import hashlib
import re
import unittest
import uuid
import threading
import time
from contextlib import contextmanager

import psycopg


def ident(symbol):
    """Deterministic typed fixture IDs, using canonical lower Crockford26 tokens."""
    if re.fullmatch(r"de_[a-z][a-z0-9]*_[0-9a-hjkmnp-tv-z]{26}",symbol):
        return symbol
    kind=symbol.split("_",2)[1]
    return "de_"+kind+"_"+hashlib.sha256(symbol.encode()).hexdigest()[:26]


class FixtureConnection:
    """Expand symbolic fixture IDs in SQL literals and bound values, never in DDL."""
    def __init__(self,connection): self.connection=connection
    def execute(self,query,params=None):
        query=re.sub(r"'de_([a-z][a-z0-9]*)_([a-z0-9_]+)'",lambda m:"'"+ident(m.group()[1:-1])+"'",query)
        if params is not None:
            params=tuple(ident(v) if isinstance(v,str) and v.startswith("de_") else v for v in params)
        return self.connection.execute(query,params)


class StorageTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.dsn = os.environ["DREAMECHO_DISPOSABLE_DATABASE_URL"]

    def setUp(self):
        self.tag = uuid.uuid4().hex[:12]
        self.tenant = "de_tenant_" + self.tag
        self.principal = "de_principal_" + self.tag
        self.instance = "de_instance_" + self.tag
        self.branch = "de_branch_" + self.tag
        self.turn = "de_turn_" + self.tag
        self.run = "de_run_" + self.tag
        self.observer = "de_character_" + self.tag
        for field in ("tenant","principal","instance","branch","turn","run","observer"):
            setattr(self,field,ident(getattr(self,field)))
        self.scope = (self.tenant, self.principal, "test-region", self.instance, self.branch)
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_identity.principals VALUES (%s,%s,%s)", self.scope[:3])
            c.execute("INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES (%s,%s,%s,%s)", self.scope[:4])
            c.execute("INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES (%s,%s,%s,%s,%s)", self.scope)
            c.execute("INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,proof_expires_at,history_scope_hash,dispatch_budget_scope_hash,old_writer_fenced,ready) VALUES (%s,%s,%s,1,'local-cluster','scratch-db','test-core','SAME_AUTHORITY_CONTINUOUS',%s,now()+interval '1 hour',%s,%s,true,true)", (*self.scope[:3],"sha256:"+"a"*64,"sha256:"+"a"*64,"sha256:"+"a"*64))
            c.execute("INSERT INTO dreamecho_memory.governance_controls(tenant_id,principal_id,region,instance_id,branch_id,read_ready,generation_ready,journal_digest) VALUES (%s,%s,%s,%s,%s,true,true,%s)",(*self.scope,"sha256:"+"0"*64))
            c.execute("INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s)", (*self.scope,self.turn,self.run,"sha256:"+"a"*64,"de_commit_"+self.tag))
            c.execute("INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,%s,%s)", (*self.scope,self.turn,self.run))
            c.execute("INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,%s,%s)", (*self.scope,self.turn,self.run))

    @contextmanager
    def db(self, *, principal=None, tenant=None, observer=None, context=True, role="dreamecho_core"):
        with psycopg.connect(self.dsn) as c:
            c.execute("SET LOCAL ROLE " + role)  # role is internal test constant
            if context:
                vals = {"tenant_id":tenant or self.tenant,"principal_id":principal or self.principal,"region":"test-region","instance_id":self.instance,"branch_id":self.branch,"observer_id":observer or self.observer}
                for k,v in vals.items():
                    c.execute("SELECT set_config(%s,%s,true)", ("dreamecho."+k,v))
            yield FixtureConnection(c)

    def source(self, c, name, observer=None):
        c.execute("INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,source_kind,content_hash) VALUES (%s,%s,%s,%s,%s,%s,%s,'message',%s)", (*self.scope,"de_source_"+name+self.tag,observer or self.observer,"sha256:"+"b"*64))
        return ident("de_source_"+name+self.tag)

    def test_roles_are_nonowner_nobypass_and_runtime_has_no_business_access(self):
        with self.db() as c:
            row=c.execute("SELECT rolsuper,rolbypassrls,rolcanlogin FROM pg_roles WHERE rolname=current_user").fetchone()
            self.assertEqual(row,(False,False,False))
            owner=c.execute("SELECT tableowner FROM pg_tables WHERE schemaname='dreamecho_memory' AND tablename='sources'").fetchone()[0]
            self.assertNotEqual(owner,"dreamecho_core")
        with self.assertRaises(psycopg.errors.InsufficientPrivilege):
            with self.db(role="dreamecho_runtime") as c: c.execute("SELECT * FROM dreamecho_interaction.turns")

    def test_all_tenant_tables_force_rls(self):
        with psycopg.connect(self.dsn) as c:
            rows=c.execute("SELECT n.nspname,c.relname,c.relrowsecurity,c.relforcerowsecurity FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname LIKE 'dreamecho_%' AND c.relkind='r' AND EXISTS(SELECT 1 FROM pg_attribute a WHERE a.attrelid=c.oid AND a.attname='tenant_id')").fetchall()
            self.assertGreater(len(rows),35)
            self.assertTrue(all(r[2] and r[3] for r in rows),rows)

    def test_rls_fails_closed_without_context_and_across_tenant_principal_observer(self):
        with self.db() as c: self.source(c,"private")
        for context in ({"context":False},{"tenant":"de_tenant_other"},{"principal":"de_principal_other"},{"observer":"de_character_other"}):
            with self.db(**context) as c:
                self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.sources").fetchone()[0],0)
        with self.assertRaises(psycopg.errors.InsufficientPrivilege):
            with self.db(context=False) as c: c.execute("INSERT INTO dreamecho_identity.principals VALUES (%s,%s,%s)", self.scope[:3])

    def test_object_context_and_composite_fk_reject_cross_branch(self):
        with self.db() as c:
            c.execute("SELECT set_config('dreamecho.branch_id','de_branch_other',true)")
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_interaction.turns").fetchone()[0],0)
        with self.assertRaises(psycopg.errors.ForeignKeyViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,%s,%s)", (*self.scope,"de_turn_absent","de_run_absent"))

    def test_turn_run_and_commit_identity_are_stable(self):
        for field,val in (("run_id","de_run_changed"),("commit_key","de_commit_changed"),("input_fingerprint","sha256:"+"c"*64)):
            with self.assertRaises(psycopg.errors.CheckViolation):
                with self.db() as c: c.execute("UPDATE dreamecho_interaction.turns SET "+field+"=%s WHERE turn_id=%s",(val,self.turn))
        with self.assertRaises(psycopg.errors.UniqueViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s)", (*self.scope,"de_turn_another",self.run,"sha256:"+"a"*64,"de_commit_other"))

    def prepare(self,c):
        attempt="de_attempt_"+self.tag
        c.execute("INSERT INTO dreamecho_memory.manifests(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,turn_id,run_id,context_hash,sealed) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,true)",(*self.scope,"de_manifest_"+self.tag,self.turn,self.run,"sha256:"+"b"*64))
        c.execute("INSERT INTO dreamecho_interaction.prepared_commits(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id,commit_key,proposal_digest,candidate_ref,source_manifest_id) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)",(*self.scope,self.turn,self.run,attempt,"de_commit_"+self.tag,"sha256:"+"b"*64,"de_candidate_"+self.tag,"de_manifest_"+self.tag))
        c.execute("UPDATE dreamecho_interaction.turn_controls SET active_commit_attempt_id=%s WHERE turn_id=%s",(attempt,self.turn))
        return ident(attempt)

    def action_quote(self,c,units,*,scope=None,turn=None,run=None):
        """Create D1's exact immutable price acceptance for legacy D0 fixtures."""
        scope=scope or self.scope
        turn,run=turn or self.turn,run or self.run
        fingerprint="sha256:"+"a"*64
        version="sha256:"+"b"*64
        binding="\n".join((*scope,"TURN",scope[4],fingerprint,"CREDIT",version,str(units)))
        digest="sha256:"+hashlib.sha256(binding.encode()).hexdigest()
        c.execute("INSERT INTO dreamecho_commerce.action_quotes(tenant_id,principal_id,region,instance_id,branch_id,quote_id,action_type,target_id,action_fingerprint,currency,price_version,credit_units,issued_at,expires_at,binding_hash) VALUES(%s,%s,%s,%s,%s,'de_quote_test','TURN',%s,%s,'CREDIT',%s,%s,now()-interval '1 minute',now()+interval '1 hour',%s)",(*scope,scope[4],fingerprint,version,units,digest))
        c.execute("UPDATE dreamecho_commerce.action_quotes SET accepted_turn_id=%s,accepted_run_id=%s WHERE quote_id='de_quote_test'",(turn,run))

    def test_prepared_semantics_immutable_and_one_active(self):
        with self.db() as c: attempt=self.prepare(c)
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_interaction.prepared_commits SET expected_fence=2 WHERE commit_attempt_id=%s",(attempt,))
        with self.assertRaises(psycopg.errors.UniqueViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_interaction.prepared_commits SELECT tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,'de_attempt_other',commit_key,proposal_digest,plan_revision,expected_world_revision,expected_fence,expected_authority_generation,candidate_ref,source_manifest_id,status FROM dreamecho_interaction.prepared_commits WHERE commit_attempt_id=%s",(attempt,))

    def test_unknown_open_cannot_release_reservation(self):
        with self.db() as c:
            self.funded_accounts(c)
            self.action_quote(c,5)
            c.execute("INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,'CREDIT',5,5,'de_quote_test')",(*self.scope,self.turn,self.run,"de_reservation_"+self.tag,"de_account_user"+self.tag))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_commerce.reservations SET held_units=0,released_units=5 WHERE reservation_id=%s",("de_reservation_"+self.tag,))

    def test_terminal_requires_receipt_and_no_held_reservation(self):
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_interaction.turn_controls SET business_outcome='ABORTED' WHERE turn_id=%s",(self.turn,))
        with self.db() as c:
            c.execute("UPDATE dreamecho_interaction.turn_controls SET business_outcome='ABORTED',execution_fence=2 WHERE turn_id=%s",(self.turn,))
            c.execute("UPDATE dreamecho_interaction.runs SET execution_status='CANCELED' WHERE run_id=%s",(self.run,))
            c.execute("INSERT INTO dreamecho_interaction.abort_decision_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id,commit_key,reason,release_operation_id,closed_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,'CANCELED','de_release_test',2)",(*self.scope,self.turn,self.run,"de_abort_"+self.tag,"de_commit_"+self.tag))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id,commit_key,input_fingerprint,proposal_digest,commit_attempt_id,world_revision_after,user_settlement_id) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,'de_attempt_missing',1,'de_settlement_test')",(*self.scope,self.turn,self.run,"de_receipt_"+self.tag,"de_commit_"+self.tag,"sha256:"+"a"*64,"sha256:"+"b"*64))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("DELETE FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=%s",(self.turn,))

    def funded_accounts(self,c):
        for name,negative in (("user",False),("clearing",True)):
            c.execute("INSERT INTO dreamecho_commerce.accounts(tenant_id,principal_id,region,account_id,currency,allow_negative) VALUES (%s,%s,%s,%s,'CREDIT',%s)",(*self.scope[:3],"de_account_"+name+self.tag,negative))
        txn="de_ledger_"+self.tag
        c.execute("INSERT INTO dreamecho_commerce.ledger_transactions(tenant_id,principal_id,region,transaction_id,currency,operation_key) VALUES (%s,%s,%s,%s,'CREDIT',%s)",(*self.scope[:3],txn,"de_mint_"+self.tag))
        for i,(name,units) in enumerate((("user",10),("clearing",-10))):
            c.execute("INSERT INTO dreamecho_commerce.ledger_entries(tenant_id,principal_id,region,transaction_id,entry_id,account_id,currency,units) VALUES (%s,%s,%s,%s,%s,%s,'CREDIT',%s)",(*self.scope[:3],txn,"de_entry_"+str(i)+self.tag,"de_account_"+name+self.tag,units))

    def test_ledger_balanced_deferred_immutable_and_exact_units(self):
        with self.db() as c: self.funded_accounts(c)
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_commerce.ledger_transactions(tenant_id,principal_id,region,transaction_id,currency,operation_key) VALUES (%s,%s,%s,'de_tx_unbalanced','CREDIT',%s)",(*self.scope[:3],self.tag))
        for amount in ("0.5","1000000000000000000"):
            with self.assertRaises(psycopg.errors.CheckViolation):
                with self.db() as c: c.execute("SELECT %s::dreamecho_commerce.credit_units",(amount,))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_commerce.ledger_entries SET units=0 WHERE tenant_id=%s",(self.tenant,))

    def test_dispatch_consumption_fenced_once_and_sent_unknown_never_reset(self):
        dispatch="de_dispatch_"+self.tag
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,1)",(*self.scope,self.turn,self.run,dispatch,"de_provider_"+self.tag,"sha256:"+"a"*64))
            self.assertEqual(c.execute("SELECT dreamecho_operations.consume_dispatch(%s)",(dispatch,)).fetchone()[0],ident("de_provider_"+self.tag))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("SELECT dreamecho_operations.consume_dispatch(%s)",(dispatch,))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_operations.dispatch_authorizations SET status='AUTHORIZED',consumed_at=NULL WHERE dispatch_id=%s",(dispatch,))
        with self.db() as c: c.execute("UPDATE dreamecho_operations.dispatch_authorizations SET status='UNKNOWN' WHERE dispatch_id=%s",(dispatch,))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_operations.dispatch_authorizations SET status='AUTHORIZED' WHERE dispatch_id=%s",(dispatch,))

    def test_source_dag_rejects_cycle_and_manifest_members_have_scope(self):
        with self.db() as c:
            a,b,d=(self.source(c,n) for n in ("a","b","d"))
            for parent,child in ((a,b),(b,d)):
                c.execute("INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*self.scope,parent,child))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*self.scope,d,a))
        with self.assertRaises(psycopg.errors.ForeignKeyViolation):
            with self.db() as c: c.execute("INSERT INTO dreamecho_memory.manifest_sources(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,source_id,source_revision) VALUES (%s,%s,%s,%s,%s,'de_manifest_missing',%s,1)",(*self.scope,a))

    def test_provider_unknown_cannot_be_zero_and_duplicate_item_rejected(self):
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,usage_receipt_id,provider_call_id,provider_item_id,cost_state,currency,amount_units) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,'de_call_test','item','UNKNOWN','USD',0)",(*self.scope,self.turn,self.run,"de_usage_"+self.tag))


    def test_stale_fence_and_unproven_authority_block_dispatch(self):
        for fence in (0,2):
            with self.assertRaises(psycopg.errors.CheckViolation):
                with self.db() as c:
                    dispatch="de_dispatch_stale"+str(fence)+self.tag
                    c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)",(*self.scope,self.turn,self.run,dispatch,"de_call_"+str(fence)+self.tag,"sha256:"+"a"*64,fence))
                    c.execute("SELECT dreamecho_operations.consume_dispatch(%s)",(dispatch,))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE tenant_id=%s",(self.tenant,))
                c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_dispatch_noproof','de_call_noproof',%s,1)",(*self.scope,self.turn,self.run,"sha256:"+"a"*64))
                c.execute("SELECT dreamecho_operations.consume_dispatch('de_dispatch_noproof')")

    def test_private_body_blocked_by_ancestor_tombstone(self):
        with self.db() as c:
            parent=self.source(c,"ancestor")
            child=self.source(c,"derivative")
            for source in (parent,child):
                c.execute("INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,observer_id,body) VALUES (%s,%s,%s,%s,%s,%s,1,%s,'private test body')",(*self.scope,source,self.observer))
            c.execute("INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*self.scope,parent,child))
        with self.db() as c:
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.source_bodies").fetchone()[0],2)
            c.execute("INSERT INTO dreamecho_memory.tombstones(tenant_id,principal_id,region,instance_id,branch_id,tombstone_id,source_id,source_revision,intake_cutoff,deletion_epoch) VALUES (%s,%s,%s,%s,%s,'de_tombstone_test',%s,1,now(),1)",(*self.scope,parent))
        with self.db() as c:
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.source_bodies").fetchone()[0],0)

    def test_committed_settlement_has_receipt_world_outbox_and_no_held_funds(self):
        with self.db() as c:
            self.funded_accounts(c)
            attempt=self.prepare(c)
            self.action_quote(c,5)
            c.execute("INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_reservation_commit',%s,'CREDIT',5,5,'de_quote_test')",(*self.scope,self.turn,self.run,"de_account_user"+self.tag))
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_commerce.ledger_transactions(tenant_id,principal_id,region,transaction_id,currency,operation_key) VALUES (%s,%s,%s,'de_tx_capture','CREDIT',%s)",(*self.scope[:3],"capture"+self.tag))
            for n,units in (("user",-3),("clearing",3)):
                c.execute("INSERT INTO dreamecho_commerce.ledger_entries(tenant_id,principal_id,region,transaction_id,entry_id,account_id,currency,units) VALUES (%s,%s,%s,'de_tx_capture',%s,%s,'CREDIT',%s)",(*self.scope[:3],"de_entry_capture"+n+self.tag,"de_account_"+n+self.tag,units))
            c.execute("UPDATE dreamecho_commerce.reservations SET held_units=0,captured_units=3,released_units=2,capture_transaction_id='de_tx_capture' WHERE turn_id=%s",(self.turn,))
            c.execute("INSERT INTO dreamecho_commerce.receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id,reservation_id,transaction_id,capture_operation,captured_units) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_settlement_test','de_reservation_commit','de_tx_capture','TURN_CAPTURE',3)",(*self.scope,self.turn,self.run))
            c.execute("INSERT INTO dreamecho_commerce.user_settlements(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,settlement_id,captured_units,released_units,transaction_id) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_settlement_test',3,2,'de_tx_capture')",(*self.scope,self.turn,self.run))
            c.execute("UPDATE dreamecho_interaction.prepared_commits SET status='COMMITTED' WHERE commit_attempt_id=%s",(attempt,))
            c.execute("UPDATE dreamecho_interaction.turn_controls SET business_outcome='COMMITTED' WHERE turn_id=%s",(self.turn,))
            c.execute("UPDATE dreamecho_interaction.runs SET execution_status='COMMITTED' WHERE run_id=%s",(self.run,))
            c.execute("UPDATE dreamecho_world.branches SET revision=1,active_turn_id=NULL WHERE branch_id=%s",(self.branch,))
            c.execute("INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id,event_sequence,event_kind,turn_id,run_id,world_revision) VALUES (%s,%s,%s,%s,%s,'de_event_committed',1,'TURN_COMMITTED',%s,%s,1)",(*self.scope,self.turn,self.run))
            c.execute("INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_outbox_commit','dreamecho.world.event_committed.v1',1,1,1)",(*self.scope,self.turn,self.run))
            c.execute("INSERT INTO dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id,commit_key,input_fingerprint,proposal_digest,commit_attempt_id,world_revision_after,user_settlement_id) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_receipt_commit',%s,%s,%s,%s,1,'de_settlement_test')",(*self.scope,self.turn,self.run,"de_commit_"+self.tag,"sha256:"+"a"*64,"sha256:"+"b"*64,attempt))
        with self.db() as c:
            self.assertEqual(c.execute("SELECT held_units,captured_units,released_units FROM dreamecho_commerce.reservations WHERE turn_id=%s",(self.turn,)).fetchone(),(0,3,2))
            self.assertEqual(c.execute("SELECT business_outcome FROM dreamecho_interaction.turn_controls WHERE turn_id=%s",(self.turn,)).fetchone()[0],"COMMITTED")

    def test_terminal_held_reservation_and_direct_hold_tampering_rejected(self):
        with self.db() as c:
            self.funded_accounts(c)
            self.action_quote(c,5)
            c.execute("INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_reservation_held',%s,'CREDIT',5,5,'de_quote_test')",(*self.scope,self.turn,self.run,"de_account_user"+self.tag))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("UPDATE dreamecho_interaction.turn_controls SET business_outcome='ABORTED',execution_fence=2 WHERE turn_id=%s",(self.turn,))
                c.execute("UPDATE dreamecho_interaction.runs SET execution_status='CANCELED' WHERE run_id=%s",(self.run,))
                c.execute("INSERT INTO dreamecho_interaction.abort_decision_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id,commit_key,reason,release_operation_id,closed_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_abort_held',%s,'CANCELED','de_release_held',2)",(*self.scope,self.turn,self.run,"de_commit_"+self.tag))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_commerce.account_holds SET held_units=0 WHERE tenant_id=%s",(self.tenant,))

    def test_projection_envelope_uses_wire_string_version_and_rejects_untyped_body(self):
        with self.db() as c:
            self.assertTrue(c.execute("SELECT dreamecho_operations.rich_envelope(%s::jsonb)",('{"schemaVersion":"1","body":{}}',)).fetchone()[0])
            self.assertFalse(c.execute("SELECT dreamecho_operations.rich_envelope(%s::jsonb)",('{"schemaVersion":1,"body":{}}',)).fetchone()[0])
            self.assertFalse(c.execute("SELECT dreamecho_operations.rich_envelope(%s::jsonb)",('{"schemaVersion":"1","body":{},"arbitrary":true}',)).fetchone()[0])


    def test_shared_wallet_reservations_across_branches_cannot_overdraw(self):
        with self.db() as c:
            self.funded_accounts(c)
            self.action_quote(c,8)
            c.execute("INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_reservation_first',%s,'CREDIT',8,8,'de_quote_test')",(*self.scope,self.turn,self.run,"de_account_user"+self.tag))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                branch=ident('de_branch_second'+self.tag)
                turn=ident('de_turn_second'+self.tag)
                run=ident('de_run_second'+self.tag)
                scope=(*self.scope[:4],branch)
                c.execute("SELECT set_config('dreamecho.branch_id',%s,true)",(branch,))
                c.execute("INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES (%s,%s,%s,%s,%s)",scope)
                c.execute("INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,'de_commit_second')",(*scope,turn,run,"sha256:"+"a"*64))
                c.execute("INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*scope,turn,run))
                c.execute("INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*scope,turn,run))
                self.action_quote(c,8,scope=scope,turn=turn,run=run)
                c.execute("INSERT INTO dreamecho_commerce.reservations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,reservation_id,account_id,currency,reserved_units,held_units,quote_id) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_reservation_second',%s,'CREDIT',8,8,'de_quote_test')",(*scope,turn,run,"de_account_user"+self.tag))

    def test_dispatch_budget_persists_and_cannot_reset(self):
        for i in range(4):
            with self.db() as c:
                dispatch=ident('de_dispatch_budget'+str(i)+self.tag)
                c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,1)",(*self.scope,self.turn,self.run,dispatch,'de_call_budget'+str(i)+self.tag,'sha256:'+'a'*64))
                c.execute("SELECT dreamecho_operations.consume_dispatch(%s)",(dispatch,))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_dispatch_exhausted','de_call_exhausted',%s,1)",(*self.scope,self.turn,self.run,'sha256:'+'a'*64))
                c.execute("SELECT dreamecho_operations.consume_dispatch('de_dispatch_exhausted')")
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_interaction.turn_controls SET normal_calls_used=0 WHERE turn_id=%s",(self.turn,))

    def test_concurrent_opposite_dag_edges_cannot_write_skew(self):
        with self.db() as c:
            a=self.source(c,'concurrenta')
            b=self.source(c,'concurrentb')
        started=threading.Event()
        finished=threading.Event()
        result=[]
        pid=[]
        def opposite():
            try:
                with self.db() as c:
                    c.execute("SET LOCAL statement_timeout='5s'")
                    pid.append(c.connection.info.backend_pid)
                    started.set()
                    c.execute("INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*self.scope,b,a))
            except Exception as exc:
                result.append(type(exc))
            finally:
                finished.set()
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) VALUES (%s,%s,%s,%s,%s,%s,%s)",(*self.scope,a,b))
            worker=threading.Thread(target=opposite,daemon=True)
            worker.start()
            self.assertTrue(started.wait(2))
            deadline=time.monotonic()+2
            blocked=False
            with psycopg.connect(self.dsn) as observer:
                while time.monotonic()<deadline:
                    blocked=observer.execute("SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=%s AND NOT granted)",(pid[0],)).fetchone()[0]
                    if blocked: break
                    finished.wait(0.02)
            self.assertTrue(blocked,'second DAG writer must wait on shared scope lock')
        self.assertTrue(finished.wait(5))
        worker.join(timeout=1)
        self.assertEqual(result,[psycopg.errors.CheckViolation])

    def test_governance_journal_requires_contiguous_digest_chain(self):
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_memory.governance_journal(tenant_id,principal_id,region,instance_id,branch_id,sequence,operation_id,operation_kind,previous_digest,effect_digest,governance_epoch) VALUES (%s,%s,%s,%s,%s,1,'de_governance_first','REVOKE',%s,%s,1)",(*self.scope,'sha256:'+'0'*64,'sha256:'+'a'*64))
            self.assertEqual(c.execute("SELECT journal_head,governance_epoch FROM dreamecho_memory.governance_controls").fetchone(),(1,1))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_memory.governance_journal(tenant_id,principal_id,region,instance_id,branch_id,sequence,operation_id,operation_kind,previous_digest,effect_digest,governance_epoch) VALUES (%s,%s,%s,%s,%s,3,'de_governance_gap','REVOKE',%s,%s,2)",(*self.scope,'sha256:'+'a'*64,'sha256:'+'b'*64))

    def test_duplicate_provider_item_rejects_conflicting_amount(self):
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_dispatch_cost','de_call_cost',%s,1)",(*self.scope,self.turn,self.run,'sha256:'+'a'*64))
            c.execute("SELECT dreamecho_operations.consume_dispatch('de_dispatch_cost')")
            c.execute("INSERT INTO dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,usage_receipt_id,provider_call_id,provider_item_id,cost_state,currency,amount_units) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_usage_first','de_call_cost','same-item','KNOWN','USD',3)",(*self.scope,self.turn,self.run))
        with self.assertRaises(psycopg.errors.UniqueViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,usage_receipt_id,provider_call_id,provider_item_id,cost_state,currency,amount_units) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_usage_conflict','de_call_cost','same-item','KNOWN','USD',7)",(*self.scope,self.turn,self.run))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("UPDATE dreamecho_commerce.provider_usage_receipts SET amount_units=7 WHERE usage_receipt_id='de_usage_first'")


    def test_committed_ledger_transaction_rejects_late_balanced_pair(self):
        with self.db() as c: self.funded_accounts(c)
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                for name,units in (('user',5),('clearing',-5)):
                    c.execute("INSERT INTO dreamecho_commerce.ledger_entries(tenant_id,principal_id,region,transaction_id,entry_id,account_id,currency,units) VALUES (%s,%s,%s,%s,%s,%s,'CREDIT',%s)",(*self.scope[:3],'de_ledger_'+self.tag,'de_entry_late'+name+self.tag,'de_account_'+name+self.tag,units))

    def test_story_profile_cache_hidden_after_manifest_source_tombstone(self):
        with self.db() as c:
            source=self.source(c,'profilecache')
            c.execute("UPDATE dreamecho_memory.governance_controls SET learning_enabled=true")
            c.execute("INSERT INTO dreamecho_memory.manifests(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,turn_id,run_id,context_hash) VALUES (%s,%s,%s,%s,%s,'de_manifest_profile',%s,%s,%s)",(*self.scope,self.turn,self.run,'sha256:'+'a'*64))
            c.execute("INSERT INTO dreamecho_memory.manifest_sources(tenant_id,principal_id,region,instance_id,branch_id,manifest_id,source_id,source_revision) VALUES (%s,%s,%s,%s,%s,'de_manifest_profile',%s,1)",(*self.scope,source))
            c.execute("UPDATE dreamecho_memory.manifests SET sealed=true WHERE manifest_id='de_manifest_profile'")
            c.execute("INSERT INTO dreamecho_memory.profile_views(tenant_id,principal_id,region,instance_id,branch_id,view_id,view_kind,observer_id,purpose,manifest_id,profile_revision,source_watermark,deletion_epoch,suppression_epoch,projection) VALUES (%s,%s,%s,%s,%s,'de_view_story','STORY_PERSONA',%s,'personalization','de_manifest_profile',1,0,0,0,%s::jsonb)",(*self.scope,self.observer,'{"schemaVersion":"1","body":{"private":"cache"}}'))
        with self.db() as c:
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.profile_views").fetchone()[0],1)
            c.execute("INSERT INTO dreamecho_memory.tombstones(tenant_id,principal_id,region,instance_id,branch_id,tombstone_id,source_id,source_revision,intake_cutoff,deletion_epoch) VALUES (%s,%s,%s,%s,%s,'de_tombstone_profile',%s,1,now(),1)",(*self.scope,source))
        with self.db() as c: self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.profile_views").fetchone()[0],0)

    def test_blocked_story_source_cannot_be_reactivated_by_unfiltered_update(self):
        with self.db() as c: self.source(c,'norevive')
        with self.db() as c: c.execute("UPDATE dreamecho_memory.sources SET lifecycle='BLOCKED'")
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_memory.sources SET lifecycle='ACTIVE'")

    def test_inserted_turn_cannot_inflate_original_call_budget(self):
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES (%s,%s,%s,%s,%s,'de_turn_inflated','de_run_inflated',%s,'de_commit_inflated')",(*self.scope,'sha256:'+'a'*64))
                c.execute("INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,'de_turn_inflated','de_run_inflated')",self.scope)
                c.execute("INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,normal_call_limit,extra_call_limit) VALUES (%s,%s,%s,%s,%s,'de_turn_inflated','de_run_inflated',99,99)",self.scope)


    def test_outbox_sequence_cannot_repeat_in_another_attempt(self):
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_event_sequencefirst','dreamecho.interaction.progress.v1',1,1,1)",(*self.scope,self.turn,self.run))
        with self.assertRaises(psycopg.errors.UniqueViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_event_sequencesecond','dreamecho.interaction.progress.v1',1,1,2)",(*self.scope,self.turn,self.run))

    def test_provider_receipt_rejects_absent_and_cross_turn_call(self):
        with self.assertRaises(psycopg.errors.ForeignKeyViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,usage_receipt_id,provider_call_id,provider_item_id,cost_state,currency,amount_units) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_usage_absent','de_call_absent','absent','KNOWN','USD',3)",(*self.scope,self.turn,self.run))
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,expected_fence) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_dispatch_scope','de_call_scope',%s,1)",(*self.scope,self.turn,self.run,'sha256:'+'a'*64))
        with self.assertRaises(psycopg.errors.ForeignKeyViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES (%s,%s,%s,%s,%s,'de_turn_otherbill','de_run_otherbill',%s,'de_commit_otherbill')",(*self.scope,'sha256:'+'a'*64))
                c.execute("INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,'de_turn_otherbill','de_run_otherbill')",self.scope)
                c.execute("INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES (%s,%s,%s,%s,%s,'de_turn_otherbill','de_run_otherbill')",self.scope)
                c.execute("INSERT INTO dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,usage_receipt_id,provider_call_id,provider_item_id,cost_state,currency,amount_units) VALUES (%s,%s,%s,%s,%s,'de_turn_otherbill','de_run_otherbill','de_usage_cross','de_call_scope','cross','KNOWN','USD',3)",self.scope)


    def test_open_turn_rejects_committed_world_and_outbox_effects(self):
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id,event_sequence,event_kind,turn_id,run_id,world_revision) VALUES (%s,%s,%s,%s,%s,'de_event_open',1,'TURN_COMMITTED',%s,%s,1)",(*self.scope,self.turn,self.run))
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_operations.outbox(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id,event_type,schema_version,sequence,attempt) VALUES (%s,%s,%s,%s,%s,%s,%s,'de_event_opencommit','dreamecho.world.event_committed.v1',1,1,1)",(*self.scope,self.turn,self.run))


    def test_idempotency_identity_cannot_repeat_after_region_change(self):
        with self.db() as c:
            operation,key=c.execute("SELECT operation_type,idempotency_key FROM dreamecho_interaction.turns WHERE turn_id=%s",(self.turn,)).fetchone()
        other_scope=(self.tenant,self.principal,'second-authorized-region',self.instance,self.branch)
        with self.assertRaises(psycopg.errors.UniqueViolation):
            with self.db() as c:
                c.execute("SELECT set_config('dreamecho.region','second-authorized-region',true)")
                c.execute("INSERT INTO dreamecho_identity.principals VALUES (%s,%s,%s)",other_scope[:3])
                c.execute("INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES (%s,%s,%s,%s)",other_scope[:4])
                c.execute("INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES (%s,%s,%s,%s,%s)",other_scope)
                c.execute("INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key,operation_type,idempotency_key) VALUES (%s,%s,%s,%s,%s,'de_turn_relocated','de_run_relocated',%s,'de_commit_relocated',%s,%s)",(*other_scope,'sha256:'+'a'*64,operation,key))


if __name__ == "__main__":
    unittest.main()
