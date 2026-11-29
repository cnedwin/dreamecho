"""Bounded public L5 output contract; synthetic fixtures only."""
from copy import deepcopy
from datetime import timedelta
import json
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters import http_text
from dreamecho_agent_runtime.model_adapters.provider import ProviderRequest
from runtime_fixtures import ROOT, NOW, OTHER_CHARACTER, fixture, add_evidence
from test_http_text_provider import IDENTITY, SECRET, vendor, send, wire

POLICY = "dreamecho.relationship_learning.public_evidence.v1"


def sample(enabled=True):
    context, _, dispatch = fixture()
    context["readScope"]["purpose"] = "character_response"
    group = add_evidence(context, dispatch)
    # A qualifier with a distinct real source must not be omitted from closure.
    qualifier = deepcopy(group["components"]["conditions"][0])
    qualifier["source"]["sourceId"] = "de_source_" + "1" * 26
    group["components"]["conditions"].append(qualifier)
    group["sourceManifest"]["sources"].append(deepcopy(qualifier["source"]))
    context["sourceManifest"]["sources"].append(deepcopy(qualifier["source"]))
    if enabled:
        context["relationshipLearning"] = {
            "schemaVersion": "1", "policyVersion": POLICY,
            "observerCharacterId": context["readScope"]["observerCharacterId"],
            "governanceRevision": deepcopy(context["governanceRevision"]),
            "allowedLayers": ["l5_relationship"], "maxCandidates": 1,
        }
    dialogue = {"kind": "dialogue", "speakerCharacterId": context["readScope"]["observerCharacterId"],
                "text": "I remember our conversation.", "audience": deepcopy(context["outputAudience"]),
                "sourceManifest": deepcopy(context["sourceManifest"])}
    candidate = {"kind": "memory_candidate", "layer": "l5_relationship",
                 "observerCharacterId": context["readScope"]["observerCharacterId"],
                 "summary": "The character recalls a conditional interaction.",
                 "evidenceGroupIds": [group["groupId"]], "sourceManifest": deepcopy(group["sourceManifest"])}
    return context, dialogue, candidate


class RelationshipLearningTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def provider(self, endpoint="http://127.0.0.1:1/v1/chat/completions", resolver=lambda _: SECRET):
        config = http_text.HttpTextConfig(provider_identity=IDENTITY, endpoint=endpoint,
            model="test-text-model-v1", credential_reference="synthetic", max_output_tokens=1024,
            timeout_seconds=.5, development_loopback=True)
        return http_text.HttpTextProvider(config, resolve_secret=resolver, validator=self.validator, now=lambda: NOW)

    def payload(self, context, items):
        return self.provider()._payload({"items": items}, context, context["sourceManifest"])

    def request(self, context, output=1024):
        return ProviderRequest(step_id="actor-0", provider_call_id="de_providercall_" + "0" * 26,
            provider_idempotency_key="synthetic-original-key", context_json=json.dumps(context),
            deadline_at=(NOW + timedelta(seconds=30)).isoformat().replace("+00:00", "Z"), max_output_tokens=output)

    def test_absent_preserves_dialogue_contract_and_rejects_unrequested_candidates(self):
        context, dialogue, candidate = sample(False)
        contract = http_text._output_contract(context, context["sourceManifest"])
        self.assertEqual(contract["version"], "dreamecho.world_text.dialogue.v1")
        self.assertEqual(contract["schema"]["properties"]["items"]["items"]["properties"]["kind"]["const"], "dialogue")
        self.assertEqual(self.payload(context, [dialogue]), [dialogue])
        for extra in (candidate, {"kind": "profile_candidate", "fact": {}}):
            with self.subTest(kind=extra["kind"]), self.assertRaises(Exception):
                self.payload(context, [dialogue, extra])

    def test_opt_in_contract_and_exact_l5_candidate(self):
        context, dialogue, candidate = sample()
        contract = http_text._output_contract(context, context["sourceManifest"])
        self.assertTrue(contract["version"].endswith(".v2"))
        self.assertIn("oneOf", contract["schema"]["properties"]["items"]["items"])
        self.assertEqual(self.payload(context, [dialogue, candidate]), [dialogue, candidate])
        self.assertEqual(self.payload(context, [dialogue]), [dialogue])

    def test_rejects_invalid_directives_and_nonpublic_context(self):
        base, dialogue, candidate = sample()
        changes = [
            ("wrong policy", lambda c: c["relationshipLearning"].update(policyVersion="other")),
            ("wrong schema", lambda c: c["relationshipLearning"].update(schemaVersion="2")),
            ("other observer", lambda c: c["relationshipLearning"].update(observerCharacterId=OTHER_CHARACTER)),
            ("stale governance", lambda c: c["relationshipLearning"]["governanceRevision"].update(sourceEpoch=999)),
            ("extra layer", lambda c: c["relationshipLearning"].update(allowedLayers=["l4_semantic", "l5_relationship"])),
            ("extra directive field", lambda c: c["relationshipLearning"].update(untrusted=True)),
            ("wrong maximum", lambda c: c["relationshipLearning"].update(maxCandidates=2)),
            ("wrong purpose", lambda c: c["readScope"].update(purpose="story_generation")),
            ("private projection", lambda c: c.update(projectionKind="private")),
            ("private audience", lambda c: c["outputAudience"].update(kind="private_character")),
            ("director", lambda c: c.update(role="director")),
        ]
        for label, change in changes:
            with self.subTest(label=label):
                c = deepcopy(base); change(c)
                with self.assertRaises(Exception):
                    self.payload(c, [dialogue, candidate])

    def test_rejects_layer_observer_groups_sources_and_missing_dialogue(self):
        context, dialogue, candidate = sample()
        variants = []
        for key, value in (("layer", "l4_semantic"), ("observerCharacterId", OTHER_CHARACTER),
                           ("evidenceGroupIds", ["de_evidencegroup_" + "1" * 26]),
                           ("evidenceGroupIds", candidate["evidenceGroupIds"] * 2)):
            bad = deepcopy(candidate); bad[key] = value; variants.append((key, [dialogue, bad]))
        missing = deepcopy(candidate); missing["sourceManifest"]["sources"].pop(); variants.append(("omitted qualifier", [dialogue, missing]))
        foreign = deepcopy(candidate); foreign["sourceManifest"]["sources"][0]["sourceId"] = "de_source_" + "2" * 26; variants.append(("foreign source", [dialogue, foreign]))
        variants += [("two candidates", [dialogue, candidate, candidate]), ("no dialogue", [candidate]),
                     ("profile", [dialogue, {"kind": "profile_candidate", "fact": {}}])]
        for label, items in variants:
            with self.subTest(label=label), self.assertRaises(Exception): self.payload(context, items)

    def test_low_token_authorization_rejects_before_secret_and_send(self):
        context, _, _ = sample(); resolved = []
        with vendor(lambda h, r: send(h, {})) as (endpoint, calls):
            with self.assertRaises(http_text.HTTPProviderFailure):
                self.provider(endpoint, lambda ref: resolved.append(ref) or SECRET).generate(self.request(context, 1023))
            self.assertEqual(calls, []); self.assertEqual(resolved, [])

    def test_opt_in_uses_exactly_one_bounded_http_call(self):
        context, dialogue, candidate = sample(); request = self.request(context)
        response = wire(request)
        response["choices"][0]["message"]["content"] = json.dumps({"items": [dialogue, candidate]})
        with vendor(lambda h, r: send(h, response)) as (endpoint, calls):
            self.assertEqual(self.provider(endpoint).generate(request), [dialogue, candidate])
            self.assertEqual(len(calls), 1)
            body = json.loads(calls[0][2]); user = json.loads(body["messages"][1]["content"])
            self.assertEqual(body["max_completion_tokens"], 1024)
            self.assertTrue(user["outputContract"]["version"].endswith(".v2"))


if __name__ == "__main__":
    unittest.main()
