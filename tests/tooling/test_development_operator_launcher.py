import hashlib
import unittest
from unittest.mock import patch
from io import BytesIO
import json
import rfc8785
from scripts import dreamecho_dev as dev


class DevelopmentOperatorLauncherTests(unittest.TestCase):
    def accounts(self):
        p = {'tenantId':'t','principalId':'p','membershipId':'mp','region':'local','expiresAt':'2030-01-01T00:00:00Z','sessionEpoch':1,'authorizationVersion':1}
        return p, dict(p, principalId='a', membershipId='ma'), dict(p, principalId='o', membershipId='mo')

    def test_operator_ports_are_explicit_third_separate_and_bounded(self):
        self.assertEqual(dev.development_ports(8080,9090,True,8081,True,8082),(8080,9090,8081,8082))
        self.assertEqual(dev.development_ports(8080,9090,True,8081,False,80),(8080,9090,8081))
        for args in [(8080,9090,False,8081,True,8082),(8080,9090,True,8081,True,8080),(8080,9090,True,8081,True,9090),(8080,9090,True,8081,True,8081),(8080,9090,True,8081,True,80)]:
            with self.assertRaises(ValueError): dev.development_ports(*args)

    def test_triple_marker_has_explicit_v2_and_exact_original_operator(self):
        p,a,o = self.accounts()
        expected = 'sha256:'+hashlib.sha256(rfc8785.dumps({'kind':'dreamecho.development.accounts.v2','player':p,'author':a,'operator':o})).hexdigest()
        self.assertEqual(dev.development_accounts_hash(p,a,o),expected)
        self.assertEqual(dev.development_accounts_hash(p,a,None),dev.development_accounts_hash(p,a))
        self.assertNotEqual(expected,dev.development_accounts_hash(p,a))
        self.assertNotEqual(expected,dev.development_accounts_hash(p,a,dict(o,membershipId='new')))
        for bad in [p,a,dict(o,expiresAt='2030-01-02T00:00:00Z'),dict(o,tenantId='foreign')]:
            with self.assertRaises(ValueError): dev.development_accounts_hash(p,a,bad)
        with self.assertRaises(ValueError): dev.development_accounts_hash(p,None,o)

    def test_legacy_hashes_remain_identical(self):
        p,a,_ = self.accounts()
        for author,value in [(None,p),(a,{'kind':'dreamecho.development.accounts.v1','player':p,'author':a})]:
            self.assertEqual(dev.development_accounts_hash(p,author),'sha256:'+hashlib.sha256(rfc8785.dumps(value)).hexdigest())

    def test_parent_operator_secrets_are_not_inherited(self):
        self.assertNotIn('DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON',dev.child_environment({'DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON':'secret'}))

    def test_operations_bootstrap_is_closed_and_role_specific(self):
        value = {'kind':'operations','principalId':'de_principal_'+'o'*26,'sessionEpoch':1,'accessToken':'de_local_'+'a'*40}
        def response(v):
            return BytesIO(('<script>window.__DREAMECHO_STUDIO_DEVELOPMENT__='+json.dumps(v)+';</script>').encode())
        with patch.object(dev,'urlopen',return_value=response(value)):
            self.assertEqual(dev.read_operations_bootstrap('http://127.0.0.1:8082'),value)
        for invalid in [dict(value,kind='authoring'),dict(value,kind='player'),dict(value,contentHash='sha256:'+'a'*64)]:
            with patch.object(dev,'urlopen',return_value=response(invalid)):
                with self.assertRaises(RuntimeError):dev.read_operations_bootstrap('http://127.0.0.1:8082')


if __name__ == '__main__': unittest.main()
