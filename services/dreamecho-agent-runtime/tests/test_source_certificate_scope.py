"""Source dependency certificates and the scope admission gate are distinct."""
from copy import deepcopy
import unittest
import test_working_input as support
from dreamecho_agent_runtime.context import CanonicalValidator

class SourceCertificateTests(unittest.TestCase):
    def test_current_source_certificate_need_not_equal_scope_gate(self):
        step=support.working_step()
        source=step.current_working_intent['source']
        source['governanceRevision']['scopeRevision']+=1
        manifest=step.execution_source_manifest
        manifest['sources']=[deepcopy(source) if ref['sourceId']==source['sourceId'] else ref for ref in manifest['sources']]
        manifest['manifestHash']=support.jcs_hash({k:v for k,v in manifest.items() if k!='manifestHash'})
        step.sent_dispatch['sourceManifest']=deepcopy(manifest)
        for grant in step.capability_grants:grant['sourceVersion']=manifest['manifestHash']
        support.reseal(step.context_pack,step.current_working_intent,manifest,step.sent_dispatch)
        engine=support.execution.RuntimeExecutor(provider=support.model_adapters.DeterministicFixtureProvider(),
            validator=CanonicalValidator(support.ROOT/'contracts/json-schema/dreamecho.schema.json'),
            now=lambda:support.NOW,verifier=support.ExplicitTestVerifier(),development_mode=True)
        result=engine.execute([step])
        self.assertEqual(result.status,'proposed',result.error_code)

if __name__=='__main__':unittest.main()
