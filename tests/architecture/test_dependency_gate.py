"""Behavior tests: real temporary source trees, real CLI, no source-text assertions."""
from __future__ import annotations

import json
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


REPO = Path(__file__).resolve().parents[2]
GATE = REPO / "scripts" / "dreamecho_architecture_check.py"


class DependencyGateTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        policy = REPO / "architecture-policy.json"
        if policy.exists():
            shutil.copyfile(policy, self.root / policy.name)

    def write(self, path, body):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(body, encoding="utf-8")

    def go(self, path, imports=()):
        body = 'package fixture\n'
        if imports:
            body += 'import (\n' + '\n'.join(imports) + '\n)\n'
        self.write("services/dreamecho-core/" + path + "/code.go", body)

    def generated_core_contract(self, body='package generated\nconst Identity="stable"\n'):
        path='services/dreamecho-core/platform/wire/generated/presentation.go'
        self.write(path,body)
        raw=(self.root/path).read_bytes()
        self.write('contracts/build-manifest.json',json.dumps({'generatedFiles':[{'path':path,'sha256':'sha256:'+hashlib.sha256(raw).hexdigest(),'byteLength':len(raw)}]}))
        self.go('internal/world/adapters', ['"dreamecho.local/core/platform/wire/generated"'])

    def test_generated_core_contract_is_exactly_manifest_bound(self):
        self.generated_core_contract()
        result,report=self.run_gate();self.assertEqual(result.returncode,0,report)
        self.assertTrue(any(edge['target'].endswith('wire/generated/presentation.go') for edge in report['edges']))

    def test_changed_or_extra_generated_go_cannot_hide_in_exclusion(self):
        self.generated_core_contract()
        self.write('services/dreamecho-core/platform/wire/generated/presentation.go','package generated\nconst Identity="tampered"\n')
        self.rejected('generated_contract_integrity')
        self.generated_core_contract()
        self.write('services/dreamecho-core/platform/wire/generated/hidden.go','package generated\n')
        self.rejected('generated_contract_integrity')

    def test_manifest_bound_generated_go_still_obeys_pure_contract_boundary(self):
        self.generated_core_contract('package generated\nimport "net/http"\n')
        self.rejected('domain_external_dependency')

    def test_native_verifier_tooling_boundary_is_an_exact_file(self):
        self.write('apps/dreamecho-player-native/tools/verify_native.py','from pathlib import Path\n')
        result,report=self.run_gate();self.assertEqual(result.returncode,0,report)
        self.write('apps/dreamecho-player-native/tools/other.py','from pathlib import Path\n')
        self.rejected('unknown_governed_path')

    def run_gate(self):
        report = self.root / "report.json"
        result = subprocess.run([sys.executable, str(GATE), "--root", str(self.root),
                                 "--json", str(report)], capture_output=True, text=True)
        self.assertTrue(report.exists(), "CLI must produce a JSON report: " + result.stderr)
        data = json.loads(report.read_text(encoding="utf-8"))
        return result, data

    def rejected(self, code):
        result, report = self.run_gate()
        self.assertNotEqual(result.returncode, 0, report)
        self.assertIn(code, {v["code"] for v in report["violations"]}, report)
        return report

    def test_valid_three_language_graph_and_decoy_text(self):
        self.go("internal/world/domain", ['"time"'])
        self.go("internal/world/ports", ['d "dreamecho.local/core/internal/world/domain"'])
        self.go("internal/world/application", ['"dreamecho.local/core/internal/world/ports"'])
        self.go("internal/world/application/facade", ['"dreamecho.local/core/internal/world/application"'])
        self.go("internal/interaction/application", ['_ "dreamecho.local/core/internal/world/application/facade"'])
        self.go("internal/world/adapters", ['"dreamecho.local/core/internal/world/application"'])
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/context/model.py", "from dataclasses import dataclass\n")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "from ..context import model as renamed\n# import psycopg\ntext = 'import sqlalchemy'\n")
        self.write("packages/dreamecho-client-core/package.json", '{"name":"@dreamecho/client-core"}')
        self.write("packages/dreamecho-client-core/src/index.ts", "export interface Session { id: string }\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "import type {Session as S} from '@dreamecho/client-core';\nconst x = `import('psycopg')`;\nconst r = /import('ignored')/;\n")
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)
        self.assertGreaterEqual(report["edgeCount"], 7)

    def test_go_domain_cannot_import_http_even_under_alias(self):
        self.go("internal/world/domain", ['innocent "net/http"'])
        self.rejected("domain_external_dependency")

    def test_core_application_cannot_import_database_drivers_under_alias(self):
        for name in ('database/sql', 'database/sql/driver', 'github.com/jackc/pgx/v5',
                     'github.com/jackc/pgx/v5/pgconn', 'github.com/jackc/pgx/v5/pgxpool'):
            with self.subTest(package=name):
                self.go('internal/operations/application/facade', ['harmless "' + name + '"'])
                self.rejected('application_database_dependency')

    def test_core_application_database_boundary_preserves_adapter_ownership(self):
        self.go('internal/operations/adapters/postgres', ['driver "github.com/jackc/pgx/v5/pgconn"'])
        self.go('internal/operations/application/facade', ['"encoding/json"'])
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)

    def test_platform_cannot_depend_on_business(self):
        self.go("internal/world/domain")
        self.go("platform/clock", ['"dreamecho.local/core/internal/world/domain"'])
        self.rejected("platform_business_dependency")

    def test_cross_module_adapter_cannot_hide_behind_alias(self):
        self.go("internal/world/adapters/postgres")
        self.go("internal/memory/application", ['readside "dreamecho.local/core/internal/world/adapters/postgres"'])
        self.rejected("cross_module_private_dependency")

    def test_cross_module_application_requires_explicit_facade(self):
        self.go("internal/world/application/private")
        self.go("internal/memory/application", ['"dreamecho.local/core/internal/world/application/private"'])
        self.rejected("cross_module_private_dependency")

    def test_runtime_cannot_import_database_library(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "import psycopg as harmless\n")
        self.rejected("runtime_database_dependency")

    def test_runtime_literal_dynamic_database_import_is_rejected(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "import importlib as loader\nloader.import_module('sqlalchemy.orm')\n")
        self.rejected("runtime_database_dependency")

    def test_nonliteral_python_import_fails_closed(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "from importlib import import_module as load\nload(input())\n")
        self.rejected("dynamic_import")

    def test_relative_python_crosses_into_private_core(self):
        self.write("services/dreamecho-core/internal/world/domain/code.py", "value = 1\n")
        self.write("services/dreamecho-core/internal/memory/application/use.py", "from ...world.domain import code as other\n")
        self.rejected("cross_module_private_dependency")

    def test_ports_cannot_import_application(self):
        self.go("internal/world/application")
        self.go("internal/world/ports", ['"dreamecho.local/core/internal/world/application"'])
        self.rejected("layer_dependency")

    def test_typescript_alias_cannot_reach_private_service(self):
        self.write("tsconfig.json", json.dumps({"compilerOptions": {"baseUrl": ".", "paths": {"@server/*": ["services/dreamecho-core/internal/*"]}}}))
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret = 1;\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "export {secret} from '@server/world/domain/private';\n")
        self.rejected("client_server_dependency")

    def test_relative_typescript_escape_to_work_is_rejected(self):
        self.write("work/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "import {secret} from '../../../work/private';\n")
        self.rejected("ungoverned_internal_dependency")

    def test_typescript_dynamic_import_is_an_edge(self):
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "const a = import('../../../services/dreamecho-core/internal/world/domain/private');\n")
        self.rejected("client_server_dependency")

    def test_typescript_template_expression_import_is_an_edge(self):
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "const a = `${import('../../../services/dreamecho-core/internal/world/domain/private')}`;\n")
        self.rejected("client_server_dependency")

    def test_import_cycle_is_detected(self):
        self.write("packages/dreamecho-client-core/src/a.ts", "import './b';\n")
        self.write("packages/dreamecho-client-core/src/b.ts", "export * from './a';\n")
        self.rejected("dependency_cycle")

    def test_module_cycle_via_separate_facades_is_detected(self):
        self.go("internal/world/application", ['"dreamecho.local/core/internal/memory/application/facade"'])
        self.go("internal/memory/application/facade")
        self.go("internal/memory/application", ['"dreamecho.local/core/internal/world/application/facade"'])
        self.go("internal/world/application/facade")
        self.rejected("module_dependency_cycle")

    def test_unknown_business_module_fails_closed(self):
        self.go("internal/random/domain")
        self.rejected("unknown_governed_path")

    def test_unknown_layer_fails_closed(self):
        self.go("internal/world/hidden")
        self.rejected("unknown_governed_path")

    def test_unresolvable_internal_import_is_reported(self):
        self.go("internal/world/application", ['"dreamecho.local/core/internal/memory/application/facade"'])
        self.rejected("unresolved_internal_import")

    def test_core_cannot_import_runtime(self):
        self.go("internal/world/adapters", ['"dreamecho_agent_runtime/execution"'])
        self.rejected("core_runtime_dependency")

    def test_archives_generated_vendors_and_tests_are_excluded(self):
        for path in ("work/code.py", "outputs/code.py", "tests/example.py", "packages/dreamecho-sdk-python/generated/code.py", "apps/dreamecho-player-web/node_modules/code.py", "services/dreamecho-core/vendor/code.py"):
            self.write(path, "import psycopg\n")
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)
        self.assertEqual(report["fileCount"], 0)

    def test_parse_error_fails_closed(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "from invalid ???\n")
        self.rejected("parse_error")

    def test_runtime_database_from_member_is_not_hidden(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "from django import db as storage\n")
        self.rejected("runtime_database_dependency")

    def test_inherited_typescript_alias_reaches_private_service(self):
        self.write("config/paths.json", json.dumps({"compilerOptions": {"baseUrl": "..", "paths": {"@hidden/*": ["services/dreamecho-core/internal/*"]}}}))
        self.write("apps/dreamecho-player-web/tsconfig.json", '{"extends":"../../config/paths.json"}')
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "import hidden = require('@hidden/world/domain/private');\n")
        self.rejected("client_server_dependency")

    def test_runtime_python_cycle_is_detected(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/context/a.py", "from . import b\n")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/context/b.py", "from . import a\n")
        self.rejected("dependency_cycle")

    def test_go_package_cycle_is_detected(self):
        self.go("platform/clock", ['"dreamecho.local/core/platform/id"'])
        self.go("platform/id", ['"dreamecho.local/core/platform/clock"'])
        self.rejected("dependency_cycle")

    def test_ports_cannot_import_generated_wire_types(self):
        self.write("services/dreamecho-core/internal/world/ports/code.ts", "import type {WireType} from '../../../../../packages/dreamecho-sdk-typescript/generated/types';\n")
        self.write("packages/dreamecho-sdk-typescript/generated/types.ts", "export interface WireType { id: string }\n")
        self.rejected("layer_dependency")

    def test_nonliteral_typescript_import_fails_closed(self):
        self.write("apps/dreamecho-player-web/src/main.ts", "const module = import(getModuleName());\n")
        self.rejected("dynamic_import")

    def test_missing_tsconfig_base_fails_closed(self):
        self.write("apps/dreamecho-player-web/tsconfig.json", '{"extends":"../../missing.json"}')
        self.write("apps/dreamecho-player-web/src/main.ts", "import x from '@hidden/private';\n")
        self.rejected("configuration_error")

    def test_file_url_import_cannot_escape_graph(self):
        self.write("apps/dreamecho-player-web/src/main.ts", "import secret from 'file:///private/server.ts';\n")
        self.rejected("filesystem_escape")

    def test_windows_absolute_import_cannot_escape_graph(self):
        self.write("apps/dreamecho-player-web/src/main.ts", "import secret from 'C:/private/server.ts';\n")
        self.rejected("filesystem_escape")

    def test_typescript_member_require_is_still_an_edge(self):
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "const secret = module.require('../../../services/dreamecho-core/internal/world/domain/private');\n")
        self.rejected("client_server_dependency")

    def test_renamed_python_dynamic_loader_is_still_checked(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "import importlib as tools\nload = tools.import_module\nload('psycopg')\n")
        self.rejected("runtime_database_dependency")

    def test_source_symlink_cannot_import_archived_code(self):
        self.write("work/archived/types.ts", "export const secret=1;\n")
        link = self.root / "packages/dreamecho-sdk-typescript/generated/types.ts"
        link.parent.mkdir(parents=True)
        try:
            link.symlink_to(self.root / "work/archived/types.ts")
        except (OSError, NotImplementedError):
            if os.name != "nt":
                self.skipTest("OS does not permit symlink creation")
            # NTFS directory junctions do not require Developer Mode/admin.
            # Remove only the empty fixture directory, then link to another
            # fixture directory. Cleanup unlinks the junction before temp cleanup.
            link.parent.rmdir()
            result = subprocess.run(["cmd", "/d", "/c", "mklink", "/J", str(link.parent),
                                     str(self.root / "work/archived")], capture_output=True,
                                    text=True, encoding="utf-8", errors="replace", creationflags=subprocess.CREATE_NO_WINDOW)
            if result.returncode:
                self.skipTest("OS does not permit symlinks or junctions: " + result.stderr)
            self.addCleanup(os.rmdir, link.parent)
        self.write("apps/dreamecho-player-web/src/main.ts", "import secret from '../../../packages/dreamecho-sdk-typescript/generated/types';\n")
        self.rejected("filesystem_escape")

    def test_unknown_renamed_orm_dependency_fails_closed(self):
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "import unfamiliar_storage_orm as innocent\n")
        self.rejected("runtime_unapproved_dependency")

    def test_explicitly_reviewed_runtime_dependency_is_allowed(self):
        policy_path = self.root / "architecture-policy.json"
        policy = json.loads(policy_path.read_text(encoding="utf-8"))
        policy["runtimeApprovedExternalImports"] = ["reviewed_model_sdk"]
        policy_path.write_text(json.dumps(policy), encoding="utf-8")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/model_adapters/provider.py", "from reviewed_model_sdk.client import Client as ModelClient\n")
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)

    def test_approved_sdk_prefix_cannot_authorize_similarly_named_orm(self):
        policy_path = self.root / "architecture-policy.json"
        policy = json.loads(policy_path.read_text(encoding="utf-8"))
        policy["runtimeApprovedExternalImports"] = ["reviewed_model_sdk"]
        policy_path.write_text(json.dumps(policy), encoding="utf-8")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/model_adapters/provider.py", "import reviewed_model_sdk_database as innocent\n")
        self.rejected("runtime_unapproved_dependency")

    def test_review_allowance_cannot_override_runtime_database_ban(self):
        policy_path = self.root / "architecture-policy.json"
        policy = json.loads(policy_path.read_text(encoding="utf-8"))
        policy["runtimeApprovedExternalImports"] = ["psycopg"]
        policy_path.write_text(json.dumps(policy), encoding="utf-8")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "import psycopg\n")
        self.rejected("runtime_database_dependency")

    def test_runtime_can_import_exact_known_local_sdk_package(self):
        self.write("packages/dreamecho-sdk-python/src/dreamecho_sdk/__init__.py", "class Proposal: pass\n")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "from dreamecho_sdk import Proposal\n")
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)
        self.assertEqual(report["edgeCount"], 1)

    def test_unknown_local_python_package_cannot_hide_in_sdk_directory(self):
        self.write("packages/dreamecho-sdk-python/src/renamed_orm/__init__.py", "class Database: pass\n")
        self.write("services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/run.py", "import renamed_orm as innocent\n")
        self.rejected("runtime_unapproved_dependency")

    def test_real_player_and_studio_source_graph_is_governed(self):
        for group, names in (("apps", ("dreamecho-player-web", "dreamecho-studio")),
                             ("packages", ("dreamecho-ui", "dreamecho-client-core", "dreamecho-presentation", "dreamecho-sdk-typescript"))):
            for name in names:
                shutil.copytree(REPO / group / name, self.root / group / name,
                                ignore=shutil.ignore_patterns("node_modules", "dist", "test", "tests"))
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)
        sources = {edge["source"] for edge in report["edges"]}
        self.assertIn("apps/dreamecho-studio/src/main.tsx", sources)
        self.assertTrue(any(edge["target"].endswith("base.css") for edge in report["edges"]))

    def test_tsx_text_is_not_code_but_import_in_expression_is_an_edge(self):
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-studio/src/main.tsx", "const a = <section>from nowhere import hidden<div>{import('../../../services/dreamecho-core/internal/world/domain/private')}</div></section>;\n")
        report = self.rejected("client_server_dependency")
        self.assertNotIn("parse_error", {v["code"] for v in report["violations"]})

    def test_client_assets_allow_only_own_app_and_shared_ui_scope(self):
        self.write("apps/dreamecho-player-web/src/main.tsx", "import './player.css'; import '../../../packages/dreamecho-ui/src/base.css'; import icon from './icon.svg'; const element=<div>from this story</div>;\n")
        self.write("apps/dreamecho-player-web/src/player.css", ".player{color:white}")
        self.write("packages/dreamecho-ui/src/base.css", ".brand{display:flex}")
        self.write("apps/dreamecho-player-web/src/icon.svg", '<svg xmlns="http://www.w3.org/2000/svg"/>')
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)
        self.assertEqual(report["edgeCount"], 3)

    def test_css_import_cannot_escape_into_unowned_work(self):
        self.write("work/private.css", ".secret{display:none}")
        self.write("apps/dreamecho-player-web/src/main.tsx", "import '../../../work/private.css';\n")
        self.rejected("ungoverned_internal_dependency")

    def test_css_import_cannot_cross_to_another_app(self):
        self.write("apps/dreamecho-studio/src/private.css", ".secret{display:none}")
        self.write("apps/dreamecho-player-web/src/main.tsx", "import '../../dreamecho-studio/src/private.css';\n")
        self.rejected("client_asset_scope")

    def test_css_resource_import_cannot_escape_the_governed_graph(self):
        self.write("apps/dreamecho-player-web/src/main.tsx", "import './player.css';\n")
        self.write("apps/dreamecho-player-web/src/player.css", "@import '../../../work/private.css';")
        self.write("work/private.css", ".secret{display:none}")
        self.rejected("asset_resource_dependency")

    def test_only_exact_vite_config_path_is_owned_as_client_tooling(self):
        self.write("apps/dreamecho-player-web/vite.config.ts", "import { defineConfig } from 'vite'; import react from '@vitejs/plugin-react'; export default defineConfig({ plugins:[react()] });\n")
        result, report = self.run_gate()
        self.assertEqual(result.returncode, 0, report)
        self.write("apps/dreamecho-player-web/unreviewed.config.ts", "export const x=1;\n")
        self.rejected("unknown_governed_path")

    def test_vite_config_cannot_import_server_implementation(self):
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export const secret=1;\n")
        self.write("apps/dreamecho-player-web/vite.config.ts", "import secret from '../../services/dreamecho-core/internal/world/domain/private';\n")
        self.rejected("client_server_dependency")

    def test_typescript_import_type_and_escaped_literals_remain_graph_edges(self):
        self.write("services/dreamecho-core/internal/world/domain/private.ts", "export interface Secret { id:string }\n")
        self.write("apps/dreamecho-player-web/src/main.ts", "type X = import('../../../services/dreamecho-core/internal/world/domain/priv\\u0061te').Secret;\n")
        self.rejected("client_server_dependency")

    def test_malformed_tsx_fails_closed(self):
        self.write("apps/dreamecho-studio/src/main.tsx", "const element = <div><span></div>;")
        self.rejected("parse_error")

    def test_pure_client_core_cannot_import_ui_styles(self):
        self.write("packages/dreamecho-client-core/src/index.ts", "import '../../dreamecho-ui/src/base.css';\n")
        self.write("packages/dreamecho-ui/src/base.css", ".brand{display:flex}")
        self.rejected("client_asset_scope")

    def test_asset_query_suffix_does_not_widen_static_asset_allowlist(self):
        self.write("apps/dreamecho-player-web/src/main.tsx", "import './player.css?raw';\n")
        self.write("apps/dreamecho-player-web/src/player.css", ".player{color:white}")
        self.rejected("unresolved_internal_import")

    def test_svg_cannot_load_external_resources_or_animate_them(self):
        self.write("apps/dreamecho-player-web/src/main.tsx", "import icon from './icon.svg';\n")
        self.write("apps/dreamecho-player-web/src/icon.svg", '<svg xmlns="http://www.w3.org/2000/svg"><image href="https://untrusted.invalid/a.png"/><animate attributeName="href" to="https://untrusted.invalid/b.png"/></svg>')
        self.rejected("asset_resource_dependency")

    def test_vite_external_tooling_dependency_needs_exact_allowlist_entry(self):
        self.write("apps/dreamecho-player-web/vite.config.ts", "import plugin from '@vitejs/plugin-react-unreviewed';\n")
        self.rejected("client_tooling_external_dependency")


if __name__ == "__main__":
    unittest.main()
