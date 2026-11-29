"""Account preferences must not acquire a world/branch identity or story evidence."""
import unittest
import psycopg
import test_storage as storage
ident=storage.ident


class AccountPreferenceTests(unittest.TestCase):
    setUpClass=classmethod(storage.StorageTests.setUpClass.__func__)
    setUp=storage.StorageTests.setUp
    db=storage.StorageTests.db
    source=storage.StorageTests.source

    def preference(self,c):
        c.execute("INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,learning_enabled,read_ready) VALUES (%s,%s,%s,true,true)",self.scope[:3])
        c.execute("INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash) VALUES (%s,%s,%s,'de_source_account','EXPLICIT_SETTING',%s)",(*self.scope[:3],'sha256:'+'b'*64))
        c.execute("INSERT INTO dreamecho_memory.account_preference_facts(tenant_id,principal_id,region,fact_id,source_id,source_revision,facet,purpose,value_kind,text_value,evidence_status) VALUES (%s,%s,%s,'de_fact_preference','de_source_account',1,'language','personalization','TEXT','zh-TW','EXPLICIT_SETTING')",self.scope[:3])
        c.execute("INSERT INTO dreamecho_memory.account_preference_views(tenant_id,principal_id,region,view_id,purpose,suppression_epoch,profile_revision) VALUES (%s,%s,%s,'de_view_preference','personalization',0,1)",self.scope[:3])
        c.execute("INSERT INTO dreamecho_memory.account_view_facts(tenant_id,principal_id,region,view_id,fact_id) VALUES (%s,%s,%s,'de_view_preference','de_fact_preference')",self.scope[:3])
        c.execute("UPDATE dreamecho_memory.account_preference_views SET sealed=true,projection=%s::jsonb WHERE view_id='de_view_preference'",('{"schemaVersion":"1","body":{"language":"zh-TW"}}',))

    def test_account_preference_survives_two_distinct_story_scopes(self):
        with self.db() as c: self.preference(c)
        for number in (1,2):
            with self.db() as c:
                instance=ident('de_instance_actual'+str(number)+self.tag)
                branch=ident('de_branch_actual'+str(number)+self.tag)
                c.execute("SELECT set_config('dreamecho.instance_id',%s,true)",(instance,))
                c.execute("SELECT set_config('dreamecho.branch_id',%s,true)",(branch,))
                c.execute("INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES (%s,%s,%s,%s)",(*self.scope[:3],instance))
                c.execute("INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES (%s,%s,%s,%s,%s)",(*self.scope[:3],instance,branch))
                self.assertEqual(c.execute("SELECT text_value FROM dreamecho_memory.account_preference_facts").fetchall(),[('zh-TW',)])
                self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.account_preference_views").fetchone()[0],1)
        with self.db() as c:
            c.execute("SELECT set_config('dreamecho.instance_id','',true)")
            c.execute("SELECT set_config('dreamecho.branch_id','',true)")
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.account_preference_views").fetchone()[0],1)

    def test_story_roleplay_source_cannot_be_account_preference_evidence(self):
        with self.db() as c: source=self.source(c,'roleplay')
        with self.assertRaises(psycopg.errors.ForeignKeyViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_memory.account_preference_facts(tenant_id,principal_id,region,fact_id,source_id,source_revision,facet,purpose,value_kind,text_value,evidence_status) VALUES (%s,%s,%s,'de_fact_bad',%s,1,'language','personalization','TEXT','invented','USER_CLAIMED')",(*self.scope[:3],source))

    def test_account_preferences_hidden_from_another_principal_and_missing_context(self):
        with self.db() as c: self.preference(c)
        for kw in ({'principal':'de_principal_other'},{'context':False}):
            with self.db(**kw) as c:
                for table in ('account_sources','account_preference_facts','account_preference_views'):
                    self.assertEqual(c.execute('SELECT count(*) FROM dreamecho_memory.'+table).fetchone()[0],0)

    def test_account_suppression_blocks_old_view_and_rebuilding_old_fact(self):
        with self.db() as c: self.preference(c)
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_memory.account_suppressions(tenant_id,principal_id,region,suppression_id,facet,purpose,source_id) VALUES (%s,%s,%s,'de_suppression_account','language','personalization','de_source_account')",self.scope[:3])
        with self.db() as c:
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.account_preference_views").fetchone()[0],0)
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.account_preference_facts").fetchone()[0],0)
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c:
                c.execute("INSERT INTO dreamecho_memory.account_preference_views(tenant_id,principal_id,region,view_id,purpose,suppression_epoch,profile_revision) VALUES (%s,%s,%s,'de_view_rebuild','personalization',1,2)",self.scope[:3])
                c.execute("INSERT INTO dreamecho_memory.account_view_facts(tenant_id,principal_id,region,view_id,fact_id) VALUES (%s,%s,%s,'de_view_rebuild','de_fact_preference')",self.scope[:3])


    def test_account_source_and_facts_fail_closed_when_governance_not_ready(self):
        with self.db() as c: self.preference(c)
        with self.db() as c: c.execute("UPDATE dreamecho_memory.account_governance SET read_ready=false")
        with self.db() as c:
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.account_sources").fetchone()[0],0)
            self.assertEqual(c.execute("SELECT count(*) FROM dreamecho_memory.account_preference_facts").fetchone()[0],0)

    def test_account_source_erasure_clears_body_and_cannot_reactivate(self):
        with self.db() as c:
            c.execute("INSERT INTO dreamecho_memory.account_governance(tenant_id,principal_id,region,read_ready) VALUES (%s,%s,%s,true)",self.scope[:3])
            c.execute("INSERT INTO dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,source_kind,content_hash,private_body) VALUES (%s,%s,%s,'de_source_erased','ACCOUNT_INPUT',%s,'erase this private body')",(*self.scope[:3],'sha256:'+'a'*64))
            c.execute("UPDATE dreamecho_memory.account_sources SET lifecycle='ERASED'")
        with psycopg.connect(self.dsn) as admin:
            self.assertIsNone(admin.execute("SELECT private_body FROM dreamecho_memory.account_sources WHERE tenant_id=%s",(self.tenant,)).fetchone()[0])
        with self.assertRaises(psycopg.errors.CheckViolation):
            with self.db() as c: c.execute("UPDATE dreamecho_memory.account_sources SET lifecycle='ACTIVE'")


if __name__=='__main__': unittest.main()
