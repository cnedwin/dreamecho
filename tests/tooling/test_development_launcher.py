import unittest
from scripts import dreamecho_dev

class DevelopmentLauncherTests(unittest.TestCase):
    def test_author_synthetic_roles_are_fresh_distinct_and_postgres_bounded(self):
        nonce='b'*32
        execution,discovery=dreamecho_dev.author_execution_names(nonce)
        self.assertEqual(execution,'dreamecho_d1_author_exec_'+nonce)
        self.assertEqual(discovery,'dreamecho_d1_author_discovery_'+nonce)
        self.assertLessEqual(len(discovery),63)
        self.assertNotEqual(execution,dreamecho_dev.session_names(nonce)[1])
        with self.assertRaises(ValueError):dreamecho_dev.author_execution_names('old_database')

    def test_author_synthetic_policy_is_zero_price_no_subscriptions_and_real_schema_valid(self):
        import json
        from jsonschema import Draft202012Validator
        request=dreamecho_dev.author_synthetic_policy_request()
        admitted=json.loads((dreamecho_dev.ROOT/'services/dreamecho-core/cmd/api/testdata/author-synthetic-policy-request.json').read_text('utf-8'))
        self.assertEqual(request,admitted,'Python launcher drifted from the actual Go domain/configuration-tested fixture')
        schema=json.loads((dreamecho_dev.ROOT/'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'))
        errors=list(Draft202012Validator({'$ref':'#/$defs/CreatePerformancePolicyRequest',**schema}).iter_errors(request))
        self.assertEqual([(list(e.absolute_path),e.message) for e in errors],[])
        definition=request['definition']
        self.assertEqual({o['capability'] for o in definition['offers']},{'ugc_text','ugc_tags'})
        self.assertEqual(definition['subscriptions'],[])
        self.assertTrue(all(not m['enabled'] for m in definition['modes']))
        self.assertTrue(all(o['fixedDiamondUnits']=='0' and not o['requiredModeKeys'] and o['userSelectable'] for o in definition['offers']))
        self.assertTrue(all(m['providerProfileKey']=='dreamecho_local_synthetic' and m['providerModelKey']=='dreamecho_local_author_echo_v1' and m['providerCostUpperBound']=='0' and m['providerCostCurrency']=='USD' for m in definition['models']))

    @staticmethod
    def stage_plan():
        cues = [{'type':'scene','sequence':0,'cueId':'scene'}]
        for page,actor in enumerate(('actor-a','actor-b')):
            for kind in ('expression','gesture','dialogue'):
                cue={'type':kind,'sequence':len(cues),'cueId':actor+'-'+kind,
                     'startOffsetMs':page*3000,'durationMs':3000 if kind=='dialogue' else 0}
                if kind=='dialogue': cue.update(speakerCharacterId=actor,approvedText='Development fixture response.')
                else: cue.update(characterId=actor,intensity=67,**{kind:'smile' if kind=='expression' else 'nod'})
                cues.append(cue)
        return {'orderedCues':cues,'compatibilityRequirements':{'requiredCueKinds':['scene','dialogue','expression','gesture']}}

    def test_stage_fixture_verifier_counts_real_directions_without_changing_pages(self):
        self.assertEqual(dreamecho_dev.verify_static_stage_fixture(self.stage_plan()),
                         {'expressionCues':2,'gestureCues':2,'dialoguePages':2,'sameOffsetDecorations':True})

    def test_stage_fixture_verifier_rejects_missing_mismatched_and_retimed_directions(self):
        import copy
        for change in (
            lambda p:p['orderedCues'].pop(1),
            lambda p:p['orderedCues'][1].update(characterId='actor-b'),
            lambda p:p['orderedCues'][2].update(durationMs=1),
            lambda p:p['orderedCues'][4].update(startOffsetMs=9000),
            lambda p:p['orderedCues'][1].update(intensity=0.7),
            lambda p:p['orderedCues'][2].update(gesture='execute_script'),
            lambda p:p['compatibilityRequirements'].update(requiredCueKinds=['scene','dialogue']),
        ):
            with self.subTest(change=change):
                plan=copy.deepcopy(self.stage_plan())
                change(plan)
                with self.assertRaises(RuntimeError): dreamecho_dev.verify_static_stage_fixture(plan)

    def test_children_never_inherit_admin_or_external_provider_credentials(self):
        clean = dreamecho_dev.child_environment({'PATH': 'bin', 'SystemRoot': 'Windows',
            'DREAMECHO_TEST_DATABASE_URL': 'private-admin', 'PGPASSWORD': 'private-password',
            'DREAMECHO_JOB_DISCOVERY_DATABASE_URL':'private-discovery',
            'OPENAI_API_KEY': 'external-provider-key', 'AWS_SECRET_ACCESS_KEY': 'private-cloud'})
        self.assertEqual(clean['PATH'], 'bin')
        self.assertNotIn('DREAMECHO_TEST_DATABASE_URL', clean)
        self.assertNotIn('PGPASSWORD', clean)
        self.assertNotIn('DREAMECHO_JOB_DISCOVERY_DATABASE_URL',clean)
        self.assertNotIn('OPENAI_API_KEY', clean)
        self.assertNotIn('AWS_SECRET_ACCESS_KEY', clean)

    def test_cleanup_names_require_this_exact_fresh_uuid(self):
        value = 'a' * 32
        database, role = dreamecho_dev.session_names(value)
        self.assertEqual(database, 'dreamecho_d1_dev_' + value)
        self.assertEqual(role, 'dreamecho_d1_dev_login_' + value)
        self.assertEqual(dreamecho_dev.discovery_name(value),'dreamecho_d1_discovery_'+value)
        with self.assertRaises(ValueError):
            dreamecho_dev.session_names('../postgres')

    def test_client_identifiers_are_canonical_crockford(self):
        self.assertRegex(dreamecho_dev.identifier('clientmsg'), r'^de_clientmsg_[0-9a-hjkmnp-tv-z]{26}$')

    def test_studio_ports_are_explicit_separate_and_bounded(self):
        self.assertEqual(dreamecho_dev.development_ports(8082, 9092, True, 8084), (8082, 9092, 8084))
        self.assertEqual(dreamecho_dev.development_ports(8082, 9092, False, 8081), (8082, 9092))
        for ports in [(8082,9092,True,8082),(8082,9092,True,9092),(8082,9092,True,80),(8082,8082,False,8081)]:
            with self.assertRaises(ValueError):
                dreamecho_dev.development_ports(*ports)

    def test_dual_marker_binds_author_and_original_expiry(self):
        player = {'tenantId':'t','principalId':'p','membershipId':'m1','region':'local',
                  'sessionEpoch':1,'authorizationVersion':1,'expiresAt':'2030-01-01T00:00:00Z'}
        author = dict(player, principalId='a', membershipId='m2')
        original = dreamecho_dev.development_accounts_hash(player, author)
        self.assertNotEqual(original, dreamecho_dev.development_accounts_hash(player,dict(author,membershipId='m3')))
        for invalid in (player, dict(author,expiresAt='2030-01-02T00:00:00Z'),dict(author,tenantId='other')):
            with self.assertRaises(ValueError): dreamecho_dev.development_accounts_hash(player,invalid)
        import hashlib, rfc8785
        self.assertEqual(dreamecho_dev.development_accounts_hash(player,None),'sha256:'+hashlib.sha256(rfc8785.dumps(player)).hexdigest())

if __name__ == '__main__':
    unittest.main()
