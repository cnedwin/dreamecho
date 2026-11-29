"""Fail-closed static import graph gate for the DreamEcho monorepo.

Python uses AST, JS/TS use TypeScript AST, and native Kotlin uses pinned compiler PSI.
Go uses a comment/string-aware grammar including grouped/renamed imports.
No application modules are imported or executed. Run language compilers separately.
"""
from __future__ import annotations

import argparse
import ast
import hashlib
from dataclasses import dataclass
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import xml.etree.ElementTree as ET


@dataclass(frozen=True)
class Import:
    name: str
    line: int
    level: int = 0
    members: tuple[str, ...] = ()


@dataclass(frozen=True)
class Token:
    kind: str
    value: str
    line: int


@dataclass(frozen=True)
class Owner:
    service: str
    module: str = ""
    layer: str = ""
    public: bool = False


def python_imports(source: str) -> list[Import]:
    tree = ast.parse(source)
    imports: list[Import] = []
    loaders = {"__import__"}
    importlib_aliases = {"importlib", "builtins"}
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for name in node.names:
                imports.append(Import(name.name, node.lineno))
                if name.name in {"importlib", "builtins"}:
                    importlib_aliases.add(name.asname or name.name)
        elif isinstance(node, ast.ImportFrom):
            imports.append(Import(node.module or "", node.lineno, node.level,
                                  tuple(name.name for name in node.names)))
            if node.module in {"importlib", "builtins"}:
                loaders.update(name.asname or name.name for name in node.names
                               if name.name in {"import_module", "__import__"})

    def is_loader(function: ast.expr) -> bool:
        return ((isinstance(function, ast.Name) and function.id in loaders)
                or (isinstance(function, ast.Attribute) and function.attr in {"import_module", "__import__"}
                    and isinstance(function.value, ast.Name) and function.value.id in importlib_aliases))

    # Straightforward callable renaming must not remove a dynamic-import edge.
    changed = True
    while changed:
        changed = False
        for node in ast.walk(tree):
            if isinstance(node, (ast.Assign, ast.AnnAssign)) and node.value is not None and is_loader(node.value):
                targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                for target in targets:
                    if isinstance(target, ast.Name) and target.id not in loaders:
                        loaders.add(target.id)
                        changed = True
    for node in ast.walk(tree):
        if not isinstance(node, ast.Call):
            continue
        if is_loader(node.func):
            if not node.args or not isinstance(node.args[0], ast.Constant) or not isinstance(node.args[0].value, str):
                imports.append(Import("<dynamic>", node.lineno))
            else:
                name = node.args[0].value
                # Relative import_module requires an explicit package and is resolved
                # conservatively through the source package when omitted.
                level = len(name) - len(name.lstrip("."))
                package = node.args[1] if len(node.args) > 1 else next((keyword.value for keyword in node.keywords if keyword.arg == "package"), None)
                if level and package is not None:
                    if isinstance(package, ast.Constant) and isinstance(package.value, str):
                        parts = package.value.split(".")
                        name = ".".join(parts[:len(parts) - level + 1] + [name.lstrip(".")])
                        level = 0
                    else:
                        name = "<dynamic>"
                imports.append(Import(name.lstrip("."), node.lineno, level))
    return imports


def lex(source: str, javascript: bool = False) -> list[Token]:
    """Tokenize syntax, excluding comments, strings and JS regular expressions.

    Template literal expressions are recursively tokenized so ${import(...)}
    remains an import edge; text within templates is never treated as code.
    """
    tokens: list[Token] = []
    size, index, line = len(source), 0, 1

    def quoted(start: int, quote: str) -> tuple[str, int]:
        pos = start + 1
        value = ""
        while pos < size:
            char = source[pos]
            if char == quote:
                return value, pos + 1
            if char == "\\" and quote != "`":
                pos += 1
                if pos >= size:
                    break
                char = source[pos]
                if char in "\\\"'`/":
                    value += char
                elif char in "nrtbfv":
                    value += {"n": "\n", "r": "\r", "t": "\t", "b": "\b", "f": "\f", "v": "\v"}[char]
                elif char == "x" or char == "u":
                    count = 2 if char == "x" else 4
                    raw = source[pos + 1:pos + 1 + count]
                    if len(raw) != count or not re.fullmatch("[0-9a-fA-F]+", raw):
                        raise ValueError("invalid string escape")
                    value += chr(int(raw, 16))
                    pos += count
                elif char == "\n":
                    pass
                else:
                    raise ValueError("unsupported string escape")
            else:
                value += char
            pos += 1
        raise ValueError("unterminated string")

    def template(start: int) -> tuple[list[Token], int]:
        nested: list[Token] = []
        pos = start + 1
        while pos < size:
            if source[pos] == "\\":
                pos += 2
            elif source[pos] == "`":
                return nested, pos + 1
            elif source.startswith("${", pos):
                begin, depth, cursor = pos + 2, 1, pos + 2
                while cursor < size and depth:
                    char = source[cursor]
                    if source.startswith("//", cursor):
                        end = source.find("\n", cursor)
                        cursor = size if end < 0 else end
                        continue
                    if source.startswith("/*", cursor):
                        end = source.find("*/", cursor + 2)
                        if end < 0:
                            raise ValueError("unterminated comment")
                        cursor = end + 2
                        continue
                    if char in "\"'":
                        _, cursor = quoted(cursor, char)
                        continue
                    if char == "`":
                        _, cursor = template(cursor)
                        continue
                    depth += (char == "{") - (char == "}")
                    cursor += 1
                if depth:
                    raise ValueError("unterminated template expression")
                offset = source[:begin].count("\n")
                nested.extend(Token(t.kind, t.value, t.line + offset)
                              for t in lex(source[begin:cursor - 1], True))
                pos = cursor
            else:
                pos += 1
        raise ValueError("unterminated template literal")

    while index < size:
        char = source[index]
        if char.isspace():
            line += char == "\n"
            index += 1
            continue
        if source.startswith("//", index):
            end = source.find("\n", index)
            index = size if end < 0 else end
            continue
        if source.startswith("/*", index):
            end = source.find("*/", index + 2)
            if end < 0:
                raise ValueError("unterminated comment")
            line += source[index:end + 2].count("\n")
            index = end + 2
            continue
        if char == "`" and javascript:
            nested, end = template(index)
            if nested:
                tokens.append(Token("template", "<template-expression>", line))
                tokens.extend(nested)
            else:
                value = source[index + 1:end - 1]
                tokens.append(Token("string", value, line))
            line += source[index:end].count("\n")
            index = end
            continue
        if char in "\"'`":
            value, end = quoted(index, char)
            tokens.append(Token("string", value, line))
            line += source[index:end].count("\n")
            index = end
            continue
        if javascript and char == "/" and (not tokens or tokens[-1].value in
                {"=", "(", "[", "{", ",", ":", ";", "!", "?", "return", "=>", "&&", "||", "??"}):
            pos, bracket = index + 1, False
            while pos < size:
                if source[pos] == "\\":
                    pos += 2
                    continue
                if source[pos] == "[":
                    bracket = True
                if source[pos] == "]":
                    bracket = False
                if source[pos] == "/" and not bracket:
                    pos += 1
                    while pos < size and source[pos].isalpha():
                        pos += 1
                    break
                if source[pos] == "\n":
                    raise ValueError("unterminated regular expression")
                pos += 1
            if pos >= size and source[size - 1] != "/":
                raise ValueError("unterminated regular expression")
            tokens.append(Token("regex", "<regex>", line))
            index = pos
            continue
        match = re.match(r"[A-Za-z_$][A-Za-z0-9_$]*", source[index:])
        if match:
            value = match.group()
            tokens.append(Token("identifier", value, line))
            index += len(value)
            continue
        two = source[index:index + 2]
        value = two if two in {"=>", "&&", "||", "??", "?."} else char
        tokens.append(Token("punctuation", value, line))
        index += len(value)
    return tokens


def go_imports(source: str) -> list[Import]:
    tokens = lex(source)
    imports: list[Import] = []
    index = 0
    while index < len(tokens):
        token = tokens[index]
        if token.kind != "identifier" or token.value != "import":
            index += 1
            continue
        index += 1
        grouped = index < len(tokens) and tokens[index].value == "("
        index += grouped
        while index < len(tokens):
            current = tokens[index]
            if grouped and current.value == ")":
                index += 1
                break
            if current.value == ";":
                index += 1
                continue
            if current.kind == "identifier" or current.value == ".":
                index += 1  # optional rename / blank / dot alias
                if index >= len(tokens):
                    raise ValueError("import alias without string")
                current = tokens[index]
            if current.kind != "string":
                raise ValueError("Go import must have a literal path")
            imports.append(Import(current.value, current.line))
            index += 1
            if not grouped:
                break
        else:
            if grouped:
                raise ValueError("unterminated grouped Go import")
    return imports


def typescript_imports_batch(sources: dict[Path, str]) -> dict[Path, tuple[list[Import], str | None]]:
    """One compiler process parses the batch without loading application code."""
    if not sources:
        return {}
    helper = Path(__file__).with_name("dreamecho_typescript_imports.mjs")
    result = subprocess.run(["node", str(helper)],
                            input=json.dumps([{"path": str(path), "source": text}
                                              for path, text in sources.items()]),
                            capture_output=True, text=True, encoding="utf-8", timeout=30,
                            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    if result.returncode:
        raise ValueError("TypeScript compiler AST helper failed: " + result.stderr.strip()[:1000])
    parsed = json.loads(result.stdout)
    if not isinstance(parsed, list) or len(parsed) != len(sources):
        raise ValueError("TypeScript compiler AST returned an invalid batch")
    output = {}
    for item in parsed:
        path = Path(item["path"])
        if path not in sources or path in output:
            raise ValueError("TypeScript compiler AST returned an unexpected source")
        output[path] = ([Import(edge["name"], edge["line"]) for edge in item["imports"]], item["error"])
    return output


class Gate:
    def __init__(self, root: Path, policy: dict):
        self.root, self.policy = root.resolve(), policy
        self.files: dict[Path, Owner] = {}
        self.violations: list[dict] = []
        self.edges: list[dict] = []
        self.graph: dict[str, set[str]] = {}
        self.module_graph: dict[str, set[str]] = {}
        self.aliases: dict[Path, dict[str, tuple[list[str], Path]]] = {}
        self.package_aliases: dict[str, Path] = {}
        self.python_roots = [self.root]
        self.import_count = 0
        self.kotlin_facts: dict[Path, dict] = {}
        self.kotlin_symbols: dict[str, set[Path]] = {}
        self.kotlin_symbol_kinds: dict[str, set[str]] = {}
        self.kotlin_packages: dict[str, set[Path]] = {}
        self.kotlin_external: dict[str, set[str]] = {}

    def rel(self, path: Path) -> str:
        try:
            return path.relative_to(self.root).as_posix()
        except ValueError:
            return str(path)

    def violation(self, code: str, path: Path | str, detail: str, line: int = 0, target: str = ""):
        self.violations.append({"code": code, "source": self.rel(path) if isinstance(path, Path) else path,
                                "line": line, "import": target, "message": detail})

    def owner(self, path: Path) -> Owner | None:
        rel = self.rel(path)
        if rel in self.policy.get("nativeToolingFiles", []):
            return Owner("tooling", layer="tooling")
        if rel in self.policy.get("reviewedToolingFiles", []):
            return Owner("tooling", layer="tooling")
        for scope in self.policy.get("nativeProductionRoots", []):
            base = scope["path"] + "/"
            if rel.startswith(base):
                if path.suffix != ".kt":
                    return None
                tail = rel[len(base):].split("/")
                package = scope["package"].split(".")
                if tail[:len(package)] != package:
                    return None
                rest = tail[len(package):]
                layer = scope.get("layer") or (rest[0] if len(rest) >= 2 else "")
                if layer not in scope.get("layers", [scope.get("layer")]):
                    return None
                return Owner("native", "dreamecho-player-native", layer)
        if path.suffix == ".kt":
            return None  # Kotlin business source has only the declared native owners.
        parts = rel.split("/")
        core, runtime = self.policy["coreService"], self.policy["runtimeService"]
        if rel.startswith(core + "/"):
            tail = rel[len(core) + 1:].split("/")
            if tail[0] == "platform" and len(tail) >= 2:
                return Owner("core", layer="platform")
            if tail[0] == "cmd" and len(tail) >= 3 and tail[1] in {"api", "worker"}:
                return Owner("core", layer="bootstrap")
            if len(tail) >= 4 and tail[0] == "internal" and tail[1] in self.policy["businessModules"] and tail[2] in self.policy["businessLayers"]:
                return Owner("core", tail[1], tail[2], tail[2] == "contracts" or tail[2:4] == ["application", "facade"])
            return None
        if rel.startswith(runtime + "/src/" + self.policy["runtimePackage"] + "/"):
            tail = rel.split("/src/", 1)[1].split("/")[1:]
            if (len(tail) == 1 and tail[0] in {"__init__.py", "__main__.py"}) or tail[0] in self.policy["runtimeComponents"]:
                return Owner("runtime", layer="runtime")
            return None
        if parts[0] == "apps" and len(parts) >= 4 and parts[1] in self.policy["apps"] and parts[2] == "src":
            return Owner("client", parts[1], "client")
        if parts[0] == "apps" and len(parts) == 3 and parts[1] in self.policy["apps"] and parts[2] in self.policy.get("appToolingFiles", []):
            return Owner("client", parts[1], "tooling")
        if parts[0] == "packages" and len(parts) >= 4 and parts[1] in self.policy["packages"] and parts[2] == "src":
            return Owner("package", parts[1], "package")
        if parts[0] == "scripts" and len(parts) == 2:
            return Owner("tooling", layer="tooling")
        return None

    def excluded(self, path: Path) -> bool:
        return (any(path.as_posix().startswith(scope + "/") for scope in self.policy.get("nativeNonProductionRoots", []))
                or any(part in self.policy["excludedDirectories"] for part in path.parts)
                or path.name.endswith(("_test.go", ".test.ts", ".spec.ts", ".test.tsx", ".spec.tsx")))

    def inventory(self):
        for name in self.policy["governedRoots"]:
            base = self.root / name
            if not base.exists():
                continue
            if base.resolve() != base.absolute():
                self.violation("filesystem_escape", base, "Governed roots may not be symbolic links or junctions")
                continue
            for parent, directories, filenames in os.walk(base, followlinks=False):
                current = Path(parent)
                for directory in list(directories):
                    child = current / directory
                    if directory in self.policy["excludedDirectories"]:
                        if any(child.is_relative_to(self.root / scope["path"]) for scope in self.policy.get("nativeProductionRoots", [])):
                            self.violation("native_inventory_exclusion", child, "A reserved excluded directory cannot hide Kotlin production source")
                        directories.remove(directory)
                    elif child.is_symlink() or child.resolve() != child.absolute():
                        self.violation("filesystem_escape", child, "Governed source directories may not be symbolic links or junctions")
                        directories.remove(directory)
                for filename in sorted(filenames):
                    path = current / filename
                    unsupported_native = (self.rel(path).startswith("apps/dreamecho-player-native/")
                                          and (path.suffix == ".java" or path.suffix == ".kts" and "/src/main/" in self.rel(path)))
                    unsupported_tooling = (self.rel(path).startswith("scripts/kotlin/") and path.suffix == ".java"
                                           and self.rel(path) not in self.policy.get("reviewedToolingFiles", []))
                    if (path.suffix not in self.policy["sourceExtensions"] + self.policy.get("clientAssetExtensions", [])
                            and self.rel(path) not in self.policy.get("reviewedToolingFiles", []) and not unsupported_native and not unsupported_tooling) or self.excluded(path.relative_to(self.root)):
                        continue
                    if path.is_symlink() or path.resolve() != path.absolute():
                        self.violation("filesystem_escape", path, "Governed source may not be a symbolic link")
                        continue
                    owner = self.owner(path)
                    if unsupported_native:
                        owner = None
                    if path.suffix in self.policy.get("clientAssetExtensions", []) and not any(
                            path.is_relative_to(self.root / scope) for scope in self.policy.get("clientAssetRoots", [])):
                        owner = None
                    if owner is None:
                        self.violation("unknown_governed_path", path, "Source has no declared component/layer in architecture-policy.json")
                    else:
                        self.files[path] = owner
        # Source roots are explicit package boundaries, not sys.path guesses.
        for base in (self.root / "services", self.root / "packages"):
            if base.exists():
                for package in sorted(base.iterdir()):
                    if (package / "src").is_dir():
                        self.python_roots.append(package / "src")
        self.python_roots.append(self.root / self.policy["coreService"] / "internal")
        self.generated_core_contracts()
        self.read_aliases()
        for scope in self.policy.get("nativeProductionRoots", []):
            base = self.root / scope["path"]
            if base.is_dir() and not any(path.is_relative_to(base) for path in self.files):
                self.violation("native_inventory_empty", base, "An existing native production root cannot have an empty governed inventory")

    def generated_core_contracts(self):
        """Admit only exact manifest-bound generated Go contracts, then parse them.

        Generated files cannot become an exclusion hole: undeclared files,
        changed bytes, links and impure imports fail independently of codegen.
        """
        for name in self.policy.get("generatedCoreContractRoots", []):
            expected = self.policy["coreService"] + "/platform/wire/generated"
            base = self.root / name
            if name != expected:
                self.violation("configuration_error", base, "Generated Core contract root needs an exact reviewed boundary")
                continue
            if not base.exists():
                continue
            try:
                manifest = self.root / "contracts/build-manifest.json"
                if base.resolve() != base or manifest.resolve() != manifest:
                    raise ValueError("Generated contract path traverses a link")
                data = json.loads(manifest.read_text("utf-8"))
                entries = {}
                for entry in data["generatedFiles"]:
                    path = entry["path"]
                    if not isinstance(path, str):
                        raise ValueError("Invalid generated file path")
                    if path.startswith(name + "/"):
                        if path in entries:
                            raise ValueError("Duplicate generated contract entry")
                        entries[path] = entry
                actual = set()
                for path in base.rglob("*"):
                    if path.is_symlink() or path.resolve() != path:
                        raise ValueError("Generated contract contains a link")
                    if path.is_file():
                        actual.add(self.rel(path))
                if not entries or len(entries) > 128 or actual != set(entries):
                    raise ValueError("Generated contract inventory differs from its manifest")
                for rel, entry in entries.items():
                    path = self.root / rel
                    if not path.is_relative_to(base) or path.suffix != ".go" or path.resolve() != path:
                        raise ValueError("Generated contract is outside the exact Go boundary")
                    raw = path.read_bytes()
                    if len(raw) != entry["byteLength"] or "sha256:" + hashlib.sha256(raw).hexdigest() != entry["sha256"]:
                        raise ValueError("Generated contract bytes differ from the manifest")
                    self.files[path] = Owner("core", layer="contracts", public=True)
            except (ValueError, KeyError, TypeError, OSError) as exc:
                self.violation("generated_contract_integrity", base, str(exc))

    def read_aliases(self):
        for base in [self.root] + sorted({self.root / self.rel(path).split("/")[0] / self.rel(path).split("/")[1]
                                         for path in self.files if self.rel(path).startswith(("apps/", "packages/"))}):
            package_json = base / "package.json"
            if package_json.exists():
                try:
                    package = json.loads(package_json.read_text(encoding="utf-8-sig"))
                    if isinstance(package.get("name"), str):
                        self.package_aliases[package["name"]] = base
                except (ValueError, OSError) as exc:
                    self.violation("configuration_error", package_json, str(exc))
        configs = {ancestor / "tsconfig.json" for source in self.files
                   for ancestor in [source.parent, *source.parent.parents]
                   if ancestor.is_relative_to(self.root) and (ancestor / "tsconfig.json").exists()}
        for config in sorted(configs):
            try:
                self.aliases[config.parent] = self.tsconfig(config, set())[1]
            except (ValueError, OSError, TypeError) as exc:
                self.violation("configuration_error", config, str(exc))

    def tsconfig(self, config: Path, active: set[Path]) -> tuple[Path, dict]:
        config = Path(os.path.abspath(config))
        if not config.is_relative_to(self.root) or config.resolve() != config:
            raise ValueError("tsconfig inheritance escapes repository or traverses a link")
        if config in active:
            raise ValueError("tsconfig inheritance cycle")
        active = active | {config}
        # JSONC comments/trailing commas are removed only outside strings.
        source = config.read_text(encoding="utf-8-sig")
        clean = re.sub(r'("(?:\\.|[^"\\])*"|/\*[\s\S]*?\*/|//[^\r\n]*)',
                       lambda m: m.group() if m.group().startswith('"') else "", source)
        clean = re.sub(r",\s*([}\]])", r"\1", clean)
        data = json.loads(clean)
        base_url, aliases = config.parent, {}
        extends = data.get("extends", [])
        if isinstance(extends, str):
            extends = [extends]
        for parent in extends:
            if not parent.startswith("."):
                raise ValueError("Only explicit local tsconfig extends paths are supported")
            parent_path = config.parent / parent
            if not parent_path.suffix:
                parent_path = parent_path.with_suffix(".json")
            base_url, inherited = self.tsconfig(parent_path, active)
            aliases.update(inherited)
        compiler = data.get("compilerOptions", {})
        if "baseUrl" in compiler:
            base_url = config.parent / compiler["baseUrl"]
        if "paths" in compiler:
            aliases = {}
            for alias, targets in compiler["paths"].items():
                if not isinstance(targets, list) or not all(isinstance(target, str) for target in targets):
                    raise ValueError("tsconfig paths targets must be arrays of strings")
                aliases[alias] = (targets, base_url)
        return base_url, aliases

    def candidates(self, base: Path, language: str) -> list[Path]:
        base = Path(os.path.abspath(base))
        if language == ".go":
            return sorted(p for p in self.files if p.parent == base and p.suffix == ".go")
        if language == ".py":
            options = [base.with_suffix(".py"), base / "__init__.py"]
        else:
            options = [base]
            if base.suffix in {".js", ".mjs", ".cjs"}:
                options += [base.with_suffix(ext) for ext in (".ts", ".tsx", ".mts", ".cts")]
            if not base.suffix:
                options += [Path(str(base) + ext) for ext in (".ts", ".tsx", ".js", ".jsx", ".d.ts", ".mjs", ".cjs")]
                options += [base / ("index" + ext) for ext in (".ts", ".tsx", ".js", ".jsx", ".d.ts")]
        existing = [p for p in options if p.is_file()]
        if existing:
            return existing[:1]
        if language == ".py" and base.is_dir():
            return sorted(p for p in self.files if p.parent == base and p.suffix == ".py")
        return []

    def resolve(self, source: Path, item: Import) -> tuple[bool, list[Path], str]:
        name, language = item.name, source.suffix
        if "\\" in name or "\x00" in name:
            return True, [], "Import path contains unsupported separator or NUL"
        if name.startswith(("file:", "data:")) or re.match(r"^[A-Za-z]:", name):
            return True, [], "File/data URL and drive-qualified imports are outside the governed module graph"
        bases: list[Path] = []
        internal = False
        if language == ".go":
            prefix = self.policy["coreGoModule"]
            if name == prefix or name.startswith(prefix + "/"):
                internal = True
                bases.append(self.root / self.policy["coreService"] / name[len(prefix):].lstrip("/"))
            elif name.startswith((".", "/")):
                internal = True
                bases.append(source.parent / name)
            elif name.startswith(("dreamecho", "@dreamecho/")):
                internal = True
        elif language == ".py":
            if item.level:
                base = source.parent
                for _ in range(item.level - 1):
                    base = base.parent
                bases = [base / name.replace(".", "/")]
                internal = True
            else:
                bases = [base / name.replace(".", "/") for base in self.python_roots]
                internal = name.startswith(("dreamecho_", "services.", "packages.", "apps.", "scripts."))
            resolved: list[Path] = []
            for base in bases:
                # from X import Y may name a submodule, or a member of X.
                children = [p for member in item.members if member != "*" for p in self.candidates(base / member, language)]
                found = children or self.candidates(base, language)
                if found:
                    resolved.extend(found)
                    internal = True
            if resolved:
                for target in resolved:
                    if not target.is_relative_to(self.root) or target.resolve() != target:
                        return True, [], "Import path escapes repository or traverses a symbolic link/junction"
                return True, sorted(set(resolved)), ""
        else:
            if name.startswith((".", "/")):
                bases, internal = [source.parent / name], True
            else:
                matches = []
                scopes = [scope for scope in self.aliases if source.is_relative_to(scope)]
                aliases = self.aliases[max(scopes, key=lambda scope: len(scope.parts))] if scopes else {}
                for alias, (targets, base) in aliases.items():
                    if "*" in alias:
                        before, after = alias.split("*", 1)
                        if name.startswith(before) and name.endswith(after):
                            middle = name[len(before):len(name) - len(after) if after else None]
                            matches.append((len(before) + len(after), [base / target.replace("*", middle) for target in targets]))
                    elif alias == name:
                        matches.append((len(alias) + 10000, [base / target for target in targets]))
                if matches:
                    bases, internal = max(matches, key=lambda pair: pair[0])[1], True
                else:
                    for alias, base in sorted(self.package_aliases.items(), key=lambda pair: -len(pair[0])):
                        if name == alias or name.startswith(alias + "/"):
                            tail = name[len(alias):].lstrip("/")
                            bases = [base / "src" / (tail or "index"), base / tail]
                            internal = True
                            break
                    internal |= name.startswith("@dreamecho/")
        targets: list[Path] = []
        for base in bases:
            target = Path(os.path.abspath(base))
            if not target.is_relative_to(self.root):
                return True, [], "Import path escapes repository root"
            if target.resolve() != target:
                return True, [], "Import path traverses a symbolic link or junction"
            targets.extend(self.candidates(target, language))
        if any(target.resolve() != target for target in targets):
            return True, [], "Import target is a symbolic link or junction"
        return internal, sorted(set(targets)), ""

    def boundary(self, source: Path, target: Path, item: Import):
        source_owner, target_owner = self.files[source], self.files.get(target)
        if target_owner is None:
            # Generated contracts are a permitted explicit shared boundary.
            rel = self.rel(target)
            if "/generated/" in rel and rel.startswith("packages/dreamecho-sdk-") and target.suffix in self.policy["sourceExtensions"]:
                target_owner = Owner("package", rel.split("/")[1], "contracts", True)
            else:
                self.violation("ungoverned_internal_dependency", source, "Import resolves outside governed source: " + rel, item.line, item.name)
                return
        if target.suffix in self.policy.get("clientAssetExtensions", []):
            shared = target.is_relative_to(self.root / self.policy["sharedClientAssetRoot"])
            same_owner = source_owner.service == target_owner.service and source_owner.module == target_owner.module
            importer_allowed = any(source.is_relative_to(self.root / scope) for scope in self.policy["clientAssetRoots"])
            if not importer_allowed or source_owner.service not in {"client", "package"} or not (same_owner or shared):
                self.violation("client_asset_scope", source, "Client assets must belong to the importing app/package or the shared UI source root", item.line, item.name)
        if source_owner.service in {"client", "package"} and target_owner.service in {"core", "runtime"}:
            self.violation("client_server_dependency", source, "Client/shared package imports server implementation: " + self.rel(target), item.line, item.name)
        if source_owner.service == "core" and target_owner.service == "runtime":
            self.violation("core_runtime_dependency", source, "Core may use Runtime contracts, not Runtime implementation", item.line, item.name)
        if source_owner.service == "runtime" and target_owner.service == "core":
            self.violation("runtime_core_dependency", source, "Runtime may use scoped wire contracts, not Core implementation", item.line, item.name)
        if source_owner.service == "runtime" and source.suffix == ".py" and target_owner.service == "package":
            known_package = any(target.is_relative_to(base / package)
                                for base in self.python_roots if base.name == "src"
                                for package in self.policy["localPythonPackages"])
            if not known_package:
                self.violation("runtime_unapproved_dependency", source, "Runtime may import only the exact declared local Python packages", item.line, item.name)
        if source_owner.layer == "platform" and target_owner.module and target_owner.service == "core":
            self.violation("platform_business_dependency", source, "Platform cannot import business modules", item.line, item.name)
        if source_owner.module and target_owner.module and source_owner.service == target_owner.service == "core" and source_owner.module != target_owner.module:
            if not target_owner.public:
                self.violation("cross_module_private_dependency", source, "Cross-module import must use application/facade or contracts: " + self.rel(target), item.line, item.name)
            self.module_graph.setdefault(source_owner.module, set()).add(target_owner.module)
        if source_owner.service == "core" and source_owner.layer in self.policy["allowedLayerImports"]:
            allowed = self.policy["allowedLayerImports"][source_owner.layer]
            if target_owner.service != "core" or target_owner.layer not in allowed:
                self.violation("layer_dependency", source, source_owner.layer + " may import only " + ", ".join(allowed), item.line, item.name)

    def external(self, source: Path, item: Import, internal: bool):
        owner = self.files[source]
        name = item.name
        names = [name] + [name + "." + member for member in item.members]
        if owner.service == "client" and owner.layer == "tooling" and not internal and name not in self.policy.get("appToolingExternalImports", []):
            self.violation("client_tooling_external_dependency", source, "App tooling dependency requires an exact reviewed allowlist entry", item.line, name)
        if owner.service == "runtime" and any(candidate == prefix or candidate.startswith(prefix + ".") or candidate.startswith(prefix + "/")
                for candidate in names for prefix in self.policy["runtimeDatabaseImports"]):
            self.violation("runtime_database_dependency", source, "Runtime cannot import a database/ORM driver", item.line, name)
        if owner.service == "runtime" and not internal:
            top = name.split(".", 1)[0]
            approved = any(name == package or name.startswith(package + ".") or name.startswith(package + "/")
                           for package in self.policy["runtimeApprovedExternalImports"])
            standard = source.suffix == ".py" and top in sys.stdlib_module_names
            if not standard and not approved:
                self.violation("runtime_unapproved_dependency", source, "Third-party Runtime dependency needs explicit review in architecture-policy.json", item.line, name)
        if owner.service == "core" and name.startswith((self.policy["runtimePackage"], "@dreamecho/agent-runtime")):
            self.violation("core_runtime_dependency", source, "Core cannot depend on Runtime implementation", item.line, name)
        if owner.service == "core" and owner.layer == "application" and source.suffix == ".go" and any(
                name == prefix or name.startswith(prefix + "/")
                for prefix in self.policy["coreApplicationDatabaseImports"]):
            self.violation("application_database_dependency", source, "Database driver details belong to adapters, not application policy decisions", item.line, name)
        if internal or owner.layer not in {"domain", "ports", "contracts"}:
            return
        pure = False
        if source.suffix == ".py":
            top = name.split(".", 1)[0]
            pure = top in sys.stdlib_module_names and top not in self.policy["impurePythonStandardImports"]
        elif source.suffix == ".go":
            top = name.split("/", 1)[0]
            pure = "." not in top and top not in self.policy["impureGoStandardImports"] and not name.startswith("C")
        if not pure:
            self.violation("domain_external_dependency", source, owner.layer + " may depend only on pure standard library and declared local domain types", item.line, name)

    def check_import(self, source: Path, item: Import):
        self.import_count += 1
        if item.name == "<dynamic>":
            self.violation("dynamic_import", source, "Non-literal dynamic imports cannot be verified", item.line, item.name)
            return
        internal, targets, error = self.resolve(source, item)
        self.external(source, item, internal)
        if error:
            self.violation("filesystem_escape", source, error, item.line, item.name)
        if internal and not targets and not error:
            self.violation("unresolved_internal_import", source, "Internal import does not resolve to a governed source file", item.line, item.name)
        for target in targets:
            self.boundary(source, target, item)
            edge = {"source": self.rel(source), "target": self.rel(target), "import": item.name, "line": item.line}
            self.edges.append(edge)
            self.graph.setdefault(edge["source"], set()).add(edge["target"])

    @staticmethod
    def kotlin_prefix(name: str, prefix: str) -> bool:
        return name == prefix or name.startswith(prefix + ".")

    def kotlin_batch(self, sources: dict[Path, str]):
        """Read actual compiler PSI facts. Missing tools never mean an empty graph."""
        if not sources:
            return
        records = [{"path": str(path), "sha256": "sha256:" + hashlib.sha256(value.encode("utf-8")).hexdigest(), "source": value}
                   for path, value in sources.items()]
        helper = Path(__file__).with_name("dreamecho_kotlin_imports.py")
        result = subprocess.run([sys.executable, str(helper)], input=json.dumps({"schemaVersion": "1", "sources": records}),
                                capture_output=True, text=True, encoding="utf-8", timeout=90,
                                creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        if result.returncode:
            raise ValueError("Kotlin PSI helper failed; configure the locked JDK and parser cache explicitly")
        if len(result.stdout) > 16 * 1024 * 1024:
            raise ValueError("Kotlin PSI output exceeds its bound")
        data = json.loads(result.stdout)
        if (not isinstance(data, dict) or set(data) != {"schemaVersion", "parserVersion", "sources"}
                or data["schemaVersion"] != "1" or data["parserVersion"] != "kotlin-2.4.10-psi"
                or not isinstance(data["sources"], list) or len(data["sources"]) != len(records)):
            raise ValueError("Invalid Kotlin PSI inventory")
        expected = {r["path"]: r["sha256"] for r in records}
        for fact in data["sources"]:
            if not isinstance(fact, dict) or set(fact) != {"path", "sha256", "package", "imports", "declarations", "references", "error"}:
                raise ValueError("Invalid Kotlin PSI source record")
            path = Path(fact["path"])
            if str(path) not in expected or path in self.kotlin_facts or fact["sha256"] != expected[str(path)]:
                raise ValueError("Kotlin PSI source hash/inventory mismatch")
            if not isinstance(fact["package"], str):
                raise ValueError("Invalid Kotlin package")
            for collection, keys in (("imports", {"name", "alias", "star", "line", "column"}),
                                     ("declarations", {"name", "kind", "line", "column"}),
                                     ("references", {"name", "kind", "line", "column", "bound", "called"})):
                if not isinstance(fact[collection], list):
                    raise ValueError("Invalid Kotlin PSI facts")
                for item in fact[collection]:
                    if (not isinstance(item, dict) or set(item) != keys or not isinstance(item["name"], str)
                            or type(item["line"]) is not int or item["line"] < 1
                            or type(item["column"]) is not int or item["column"] < 1):
                        raise ValueError("Invalid Kotlin PSI location")
                    if collection == "imports" and (item["alias"] is not None and not isinstance(item["alias"], str) or type(item["star"]) is not bool):
                        raise ValueError("Invalid Kotlin import")
                    if collection != "imports" and not isinstance(item["kind"], str):
                        raise ValueError("Invalid Kotlin PSI node kind")
                    if collection == "references" and (type(item["bound"]) is not bool or type(item["called"]) is not bool):
                        raise ValueError("Invalid Kotlin lexical binding")
            self.kotlin_facts[path] = fact
            if fact["error"] is not None:
                error = fact["error"]
                if not isinstance(error, dict) or set(error) != {"code", "line", "column"} or type(error["line"]) is not int:
                    raise ValueError("Invalid Kotlin syntax error record")
                self.violation("parse_error", path, "Kotlin PSI rejected source syntax", error.get("line", 0))
                continue
            scope = next(scope for scope in self.policy["nativeProductionRoots"] if path.is_relative_to(self.root / scope["path"]))
            relative = path.parent.relative_to(self.root / scope["path"]).as_posix().replace("/", ".")
            if fact["package"] != relative:
                self.violation("native_package_path", path, "Kotlin package must match its declared physical source path")
            self.kotlin_packages.setdefault(fact["package"], set()).add(path)
            for declaration in fact["declarations"]:
                name = fact["package"] + "." + declaration["name"]
                self.kotlin_symbols.setdefault(name, set()).add(path)
                self.kotlin_symbol_kinds.setdefault(name, set()).add(declaration["kind"])

    def kotlin_generated(self, source: Path, item: Import) -> bool:
        for contract in self.policy.get("nativeGeneratedContracts", []):
            if not self.kotlin_prefix(item.name, contract["symbol"]):
                continue
            try:
                generator, canonical = self.root / contract["generator"], self.root / contract["input"]
                if (generator.resolve() != generator or canonical.resolve() != canonical
                        or "sha256:" + hashlib.sha256(generator.read_bytes()).hexdigest() != contract["generatorSha256"]):
                    raise ValueError("Generated route generator is not the reviewed source")
                api = json.loads(canonical.read_text("utf-8"))
                if not isinstance(api["paths"], dict) or not api["paths"]:
                    raise ValueError("Missing canonical route inventory")
                if any(re.fullmatch(r"/api/dreamecho/v[1-9][0-9]*/[^/?#\s][^?#\s]*", name) is None for name in api["paths"]):
                    raise ValueError("Invalid canonical route namespace")
            except (OSError, ValueError, KeyError, TypeError):
                self.violation("native_generated_integrity", source, "Generated route boundary requires the exact reviewed generator and canonical API", item.line, item.name)
                return True
            if "contracts" not in self.policy["nativeAllowedLayerImports"][self.files[source].layer]:
                self.violation("native_layer_dependency", source, "Native layer cannot import generated route contracts", item.line, item.name)
            return True
        return False

    def kotlin_dependency(self, source: Path, name: str, line: int, star: bool = False):
        owner = self.files[source]
        self.import_count += 1
        item = Import(name, line)
        if name.startswith(("dreamecho", "services.", "com.dreamecho.core", "com.dreamecho.runtime")):
            self.violation("client_server_dependency", source, "Native may use Core wire contracts, never Core/Runtime implementation", line, name)
        internal = name.startswith("com.dreamecho.")
        if self.kotlin_generated(source, item):
            return
        if internal:
            candidates = set(self.kotlin_packages.get(name, set())) if star else set()
            if star:
                for symbol, targets in self.kotlin_symbols.items():
                    if symbol.startswith(name + "."):
                        candidates.update(targets)
            if not star:
                parts = name.split(".")
                for size in range(len(parts), 0, -1):
                    if targets := self.kotlin_symbols.get(".".join(parts[:size])):
                        candidates = targets
                        break
            if not candidates:
                self.violation("unresolved_internal_import", source, "Kotlin reference has no governed production declaration", line, name)
            for target in sorted(candidates):
                target_owner = self.files[target]
                if target_owner.layer not in self.policy["nativeAllowedLayerImports"][owner.layer]:
                    self.violation("native_layer_dependency", source, owner.layer + " cannot depend on " + target_owner.layer, line, name)
                if target != source:
                    edge = {"source": self.rel(source), "target": self.rel(target), "import": name, "line": line}
                    self.edges.append(edge)
                    self.graph.setdefault(edge["source"], set()).add(edge["target"])
            return
        self.kotlin_external.setdefault(self.rel(source), set()).add(name)
        if any(self.kotlin_prefix(name, prefix) for prefix in self.policy["nativeForbiddenImports"]):
            self.violation("native_forbidden_dependency", source, "Database, filesystem, process and reflection dependencies are prohibited in this native slice", line, name)
        allowed = self.policy["nativePureExternalImports"] + self.policy["nativeExternalImports"][owner.layer]
        if not any(self.kotlin_prefix(name, prefix) for prefix in allowed):
            self.violation("native_external_dependency", source, "Native dependency requires an explicit layer-specific policy approval", line, name)

    def check_kotlin(self):
        for source, fact in sorted(self.kotlin_facts.items()):
            if fact["error"] is not None:
                continue
            aliases: dict[str, set[str]] = {}
            for directive in fact["imports"]:
                self.kotlin_dependency(source, directive["name"], directive["line"], directive["star"])
                if not directive["star"]:
                    aliases[directive["alias"] or directive["name"].split(".")[-1]] = {directive["name"]}
            for directive in fact["imports"]:
                if not directive["star"]:
                    continue
                prefix = directive["name"] + "."
                for symbol in self.kotlin_symbols:
                    if symbol.startswith(prefix) and "." not in symbol[len(prefix):]:
                        aliases.setdefault(symbol[len(prefix):], set()).add(symbol)
                for symbol in self.policy["nativeExternalStarSymbols"].get(directive["name"], []):
                    aliases.setdefault(symbol, set()).add(prefix + symbol)
            checked = set()
            for reference in fact["references"]:
                name = reference["name"]
                namespaces = {"com", "java", "javax", "android", "androidx", "kotlin", "kotlinx", "org", "io", "dreamecho", "services"}
                if reference["kind"] == "name" and name in namespaces:
                    continue  # Components of a qualified AST reference are not dependencies by themselves.
                if (reference["kind"] in self.policy["nativeForbiddenReferenceKinds"]
                        or any(member in name.split(".") for member in self.policy["nativeForbiddenMembers"])):
                    self.violation("native_forbidden_dependency", source, "Reflective class/member access requires a separate reviewed adapter", reference["line"], name)
                    continue
                if reference["kind"] == "selector":
                    continue  # Its complete qualified receiver expression is checked separately.
                head, _, tail = name.partition(".")
                if head in aliases:
                    if len(aliases[head]) != 1:
                        self.violation("native_ambiguous_reference", source, "Kotlin reference has multiple conservatively imported declarations", reference["line"], name)
                        continue
                    name = next(iter(aliases[head])) + ("." + tail if tail else "")
                elif head in self.policy["nativeDefaultReferences"]:
                    if not tail and head in {"System", "Runtime", "Class", "ClassLoader"}:
                        continue
                    name = self.policy["nativeDefaultReferences"][head] + ("." + tail if tail else "")
                elif head in self.policy["nativeDefaultIoFunctions"]:
                    name = "kotlin.io." + name
                elif (fact["package"] + "." + head in self.kotlin_symbols
                        and (reference["bound"] or reference["called"] or reference["kind"] == "type" or not tail
                             or self.kotlin_symbol_kinds[fact["package"] + "." + head] <= {"object", "class", "property"})):
                    name = fact["package"] + "." + name
                elif head not in namespaces:
                    if "." not in name:
                        if ((reference["called"] or reference["kind"] == "callable") and not reference["bound"]
                                and head not in self.policy["nativePureDefaultRoots"]):
                            self.violation("native_unresolved_call", source, "Unbound default callable requires an explicit pure declaration/import approval", reference["line"], name)
                        continue
                    if (reference["bound"] or reference["called"] and head in self.policy["nativePureDefaultRoots"]
                            or any(self.kotlin_prefix(name, member) for member in self.policy["nativePureDefaultMembers"])):
                        continue
                    # An unknown package must not masquerade as a local object.
                    # PSI lexical binding is scoped; no global identifier guesses.
                identity = (name, reference["line"])
                if identity not in checked:
                    checked.add(identity)
                    self.kotlin_dependency(source, name, reference["line"])
        # Check source reachability, including helper/typealias chains, separately
        # from file cycles. External JAR implementation behavior is not claimed.
        for source, owner in self.files.items():
            if owner.service != "native" or owner.layer not in {"domain", "ports", "application"}:
                continue
            start = self.rel(source)
            pending, seen = list(self.graph.get(start, ())), {start}
            while pending:
                target = pending.pop()
                if target in seen:
                    continue
                seen.add(target)
                target_owner = self.files.get(self.root / target)
                if target_owner and target_owner.layer in {"adapters", "ui"}:
                    self.violation("native_transitive_dependency", source, "Pure native source reaches an adapter/UI through its dependency closure", target=target)
                pending.extend(self.graph.get(target, ()))

    def check_asset(self, source: Path, content: str):
        """Static client assets cannot introduce an untracked resource dependency.

        Styles are imported through governed TS modules, rather than nested
        @import/resource URLs. Fragment paint references remain local to SVG.
        Escaped CSS identifiers fail closed instead of bypassing token checks.
        """
        def css(text: str):
            tokens = lex(text)
            for index, token in enumerate(tokens):
                following = tokens[index + 1:]
                resource = (token.value == "@" and following and following[0].value.lower() == "import")
                escaped = token.kind == "punctuation" and token.value == "\\"
                url = token.kind == "identifier" and token.value.lower() == "url" and following and following[0].value == "("
                fragment = url and len(following) > 1 and (following[1].value == "#" or following[1].kind == "string" and following[1].value.startswith("#"))
                if resource or escaped or url and not fragment:
                    self.violation("asset_resource_dependency", source,
                                   "Nested CSS resource imports/URLs and escaped identifiers require a separately reviewed asset adapter",
                                   token.line)
        if source.suffix == ".css":
            css(content)
            return
        root = ET.fromstring(content)
        for element in root.iter():
            tag = element.tag.rsplit("}", 1)[-1].lower()
            if tag in {"script", "foreignobject", "animate", "animatetransform", "animatemotion", "set", "discard"}:
                self.violation("asset_resource_dependency", source, "SVG executable content is not a static client asset")
            if tag == "style":
                css(element.text or "")
            for key, value in element.attrib.items():
                name = key.rsplit("}", 1)[-1].lower()
                if name.startswith("on") or name in {"href", "src"} and not value.startswith("#"):
                    self.violation("asset_resource_dependency", source, "SVG event handlers and external resource references are forbidden")
                if name == "style" or "url(" in value.lower():
                    css(value)

    def cycles(self, graph: dict[str, set[str]], code: str):
        # Tarjan SCC detects both direct cycles and disconnected/module cycles.
        indices: dict[str, int] = {}
        lows: dict[str, int] = {}
        stack: list[str] = []
        active: set[str] = set()

        def visit(node: str):
            indices[node] = lows[node] = len(indices)
            stack.append(node)
            active.add(node)
            for target in sorted(graph.get(node, ())):
                if target not in indices:
                    visit(target)
                    lows[node] = min(lows[node], lows[target])
                elif target in active:
                    lows[node] = min(lows[node], indices[target])
            if lows[node] == indices[node]:
                component = []
                while True:
                    member = stack.pop()
                    active.remove(member)
                    component.append(member)
                    if member == node:
                        break
                if len(component) > 1 or node in graph.get(node, set()):
                    self.violation(code, node, "Dependency cycle component: " + ", ".join(sorted(component)))

        for node in sorted(graph):
            if node not in indices:
                visit(node)

    def run(self) -> dict:
        self.inventory()
        source_text: dict[Path, str] = {}
        for source in sorted(self.files):
            try:
                source_text[source] = source.read_text(encoding="utf-8-sig")
            except (ValueError, SyntaxError, OSError) as exc:
                self.violation("parse_error", source, str(exc))
        typed_sources = {path: text for path, text in source_text.items()
                         if path.suffix in self.policy["sourceExtensions"] and path.suffix not in {".py", ".go", ".kt"}}
        try:
            self.kotlin_batch({path: text for path, text in source_text.items() if path.suffix == ".kt"})
            self.check_kotlin()
        except (ValueError, KeyError, TypeError, OSError, subprocess.TimeoutExpired) as exc:
            self.violation("configuration_error", "scripts/dreamecho_kotlin_imports.py", str(exc))
        try:
            typed_imports = typescript_imports_batch(typed_sources)
        except (ValueError, KeyError, TypeError, OSError, subprocess.TimeoutExpired) as exc:
            typed_imports = {}
            self.violation("configuration_error", "scripts/dreamecho_typescript_imports.mjs", str(exc))
        for source, content in source_text.items():
            try:
                if source.suffix in {".kt", ".java"}:
                    continue  # Kotlin was parsed as a complete batch; exact Java tooling is compiled by its launcher.
                if source.suffix in {".css", ".svg"}:
                    self.check_asset(source, content)
                    continue
                if source.suffix in {".py", ".go"}:
                    imports = (python_imports if source.suffix == ".py" else go_imports)(content)
                elif source in typed_imports:
                    imports, error = typed_imports[source]
                    if error:
                        raise ValueError(error)
                else:
                    continue  # The failed compiler batch already failed this gate closed.
                for item in imports:
                    self.check_import(source, item)
            except (ValueError, SyntaxError, OSError, ET.ParseError) as exc:
                self.violation("parse_error", source, str(exc))
        self.cycles(self.graph, "dependency_cycle")
        self.cycles(self.module_graph, "module_dependency_cycle")
        self.violations.sort(key=lambda value: (value["source"], value["line"], value["code"], value["import"]))
        return {"status": "FAIL" if self.violations else "PASS", "policyVersion": self.policy["version"],
                "fileCount": len(self.files), "importCount": self.import_count, "edgeCount": len(self.edges),
                "violations": self.violations, "edges": self.edges,
                "kotlin": {"parser": "kotlin-2.4.10-psi", "fileCount": len(self.kotlin_facts),
                           "tooling": [{"path": name, "sha256": "sha256:" + hashlib.sha256((Path(__file__).resolve().parents[1] / name).read_bytes()).hexdigest()}
                                       for name in ("scripts/dreamecho_kotlin_imports.py", "scripts/kotlin/parser-dependencies.json", "scripts/kotlin/DreamEchoKotlinBootstrap.java", "scripts/kotlin/DreamEchoKotlinPsi.java")],
                           "sources": [{"path": self.rel(path), "sha256": fact["sha256"]} for path, fact in sorted(self.kotlin_facts.items())]},
                "limitations": ["Static import graph only; does not prove runtime authorization or SQL behavior.",
                                "Go uses a lexical import grammar; TypeScript AST parses syntax, but separate compiler/type checks remain required.",
                                "Kotlin PSI uses conservative syntax/declaration resolution, not FIR type inference or dynamic dispatch; approved external artifacts are trusted boundaries.",
                                "Non-literal dynamic imports are rejected; arbitrary reflective execution/eval is outside this gate."]}


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--json", type=Path, dest="json_path")
    args = parser.parse_args(argv)
    try:
        policy = json.loads((args.root / "architecture-policy.json").read_text(encoding="utf-8-sig"))
        report = Gate(args.root, policy).run()
    except (OSError, ValueError, KeyError, TypeError) as exc:
        report = {"status": "FAIL", "fileCount": 0, "importCount": 0, "edgeCount": 0, "edges": [],
                  "violations": [{"code": "configuration_error", "source": "architecture-policy.json", "line": 0, "import": "", "message": str(exc)}]}
    if args.json_path:
        args.json_path.parent.mkdir(parents=True, exist_ok=True)
        args.json_path.write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"Architecture {report['status']}: {report['fileCount']} files, {report['importCount']} imports, {report['edgeCount']} resolved edges, {len(report['violations'])} violations")
    for violation in report["violations"]:
        print(f"{violation['source']}:{violation['line']} [{violation['code']}] {violation['message']} ({violation['import']})")
    return 1 if report["violations"] else 0


if __name__ == "__main__":
    raise SystemExit(main())
