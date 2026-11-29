"""Run the hash-pinned Kotlin PSI parser, without loading application modules.
Set DREAMECHO_KOTLIN_JAVA_HOME to a JDK 21 directory and
DREAMECHO_KOTLIN_CACHE to either a Gradle user home or a Maven repository root.
The parser never downloads dependencies or accepts Android SDK terms.
"""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

BASE = Path(__file__).resolve().parent / "kotlin"
MAX_BYTES = 16 * 1024 * 1024


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("Duplicate JSON key")
        result[key] = value
    return result


def dependency_files(cache: Path) -> list[Path]:
    manifest = json.loads((BASE / "parser-dependencies.json").read_text("utf-8"), object_pairs_hook=unique_object)
    if manifest.get("schemaVersion") != "1" or manifest.get("parserVersion") != "kotlin-2.4.10-psi":
        raise ValueError("Invalid parser dependency manifest")
    if not isinstance(manifest.get("dependencies"), list) or not 1 <= len(manifest["dependencies"]) <= 16:
        raise ValueError("Invalid parser dependency inventory")
    files = []
    coordinates = set()
    for item in manifest["dependencies"]:
        if not isinstance(item, dict) or set(item) != {"group", "name", "version", "file", "sha256"} or not isinstance(item["sha256"], str) or not re.fullmatch("[0-9a-f]{64}", item["sha256"]):
            raise ValueError("Invalid parser dependency entry")
        group, name, version, filename = (item[key] for key in ("group", "name", "version", "file"))
        if any(not isinstance(value, str) or not value or "/" in value or "\\" in value or value in {".", ".."} for value in (group, name, version, filename)):
            raise ValueError("Invalid parser dependency coordinate")
        if filename != name + "-" + version + ".jar" or (group, name, version) in coordinates:
            raise ValueError("Duplicate or invalid parser dependency coordinate")
        coordinates.add((group, name, version))
        gradle = cache / "caches/modules-2/files-2.1" / group / name / version
        candidates = list(gradle.glob("*/" + filename)) if gradle.is_dir() else []
        maven = cache.joinpath(*group.split("."), name, version, filename)
        if maven.is_file():
            candidates.append(maven)
        # A duplicate cache copy is ambiguous even if one copy matches.
        if len(candidates) != 1 or not candidates[0].is_file():
            raise ValueError("Missing or ambiguous pinned parser dependency")
        path = candidates[0]
        if path.is_symlink() or any(parent.is_symlink() or parent.resolve() != parent.absolute() for parent in path.parents):
            raise ValueError("Parser dependency traverses a link")
        if hashlib.sha256(path.read_bytes()).hexdigest() != item["sha256"]:
            raise ValueError("Pinned parser dependency hash mismatch")
        files.append(path.resolve())
    if not files:
        raise ValueError("Empty parser dependency manifest")
    return files


def run(request: dict) -> dict:
    if not isinstance(request, dict) or set(request) != {"schemaVersion", "sources"} or request["schemaVersion"] != "1":
        raise ValueError("Invalid parser request")
    sources = request["sources"]
    if not isinstance(sources, list) or not 1 <= len(sources) <= 4096:
        raise ValueError("Invalid parser source inventory")
    paths = set()
    for item in sources:
        if not isinstance(item, dict) or set(item) != {"path", "source", "sha256"} or any(not isinstance(item[key], str) for key in item):
            raise ValueError("Invalid parser source")
        if not item["path"].endswith(".kt") or item["path"] in paths or len(item["source"].encode("utf-8")) > 1024 * 1024:
            raise ValueError("Invalid parser source identity")
        paths.add(item["path"])
        if item["sha256"] != "sha256:" + hashlib.sha256(item["source"].encode("utf-8")).hexdigest():
            raise ValueError("Parser source hash mismatch")
    java_value, cache_value = os.environ.get("DREAMECHO_KOTLIN_JAVA_HOME"), os.environ.get("DREAMECHO_KOTLIN_CACHE")
    if not java_value or not cache_value:
        raise ValueError("Explicit DREAMECHO_KOTLIN_JAVA_HOME and DREAMECHO_KOTLIN_CACHE are required")
    java_home, cache = Path(java_value).resolve(), Path(cache_value).resolve()
    java = java_home / "bin" / ("java.exe" if os.name == "nt" else "java")
    if not java.is_file() or not cache.is_dir():
        raise ValueError("Explicit installed JDK 21 and parser cache are required")
    payload = json.dumps(request, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    if len(payload) > MAX_BYTES:
        raise ValueError("Parser batch exceeds its byte budget")
    env = dict(os.environ)
    for name in ("JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "CLASSPATH"):
        env.pop(name, None)
    files = dependency_files(cache)
    # An empty string means the current directory to Java, not an empty graph.
    # A fresh empty directory keeps unrelated application classes off this path.
    with tempfile.TemporaryDirectory(prefix="dreamecho-kotlin-classpath-") as empty_classpath:
        result = subprocess.run([str(java), "-Xmx512m", "-Djava.awt.headless=true", "--class-path", empty_classpath, str(BASE / "DreamEchoKotlinBootstrap.java"), str(BASE / "DreamEchoKotlinPsi.java"), *map(str, files)], input=payload, capture_output=True, timeout=45, env=env, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    if result.returncode:
        # Compiler errors may contain source text. Do not echo them into gates.
        raise ValueError("Kotlin PSI parser failed")
    if len(result.stdout) > 32 * 1024 * 1024:
        raise ValueError("Kotlin PSI parser output exceeds its byte budget")
    output = json.loads(result.stdout.decode("utf-8"), object_pairs_hook=unique_object)
    if not isinstance(output, dict) or set(output) != {"schemaVersion", "parserVersion", "sources"} or output["schemaVersion"] != "1" or output["parserVersion"] != "kotlin-2.4.10-psi":
        raise ValueError("Invalid Kotlin PSI parser envelope")
    inventory = output["sources"]
    if not isinstance(inventory, list) or len(inventory) != len(sources) or {item.get("path") for item in inventory if isinstance(item, dict)} != paths:
        raise ValueError("Kotlin PSI parser source inventory mismatch")
    expected = {item["path"]: item for item in sources}
    def position(item):
        return all(type(item.get(key)) is int and 0 < item[key] <= 2 * 1024 * 1024 for key in ("line", "column"))
    for item in inventory:
        if set(item) != {"path", "sha256", "package", "imports", "declarations", "references", "error"} or item["sha256"] != expected[item["path"]]["sha256"] or not isinstance(item["package"], str):
            raise ValueError("Kotlin PSI parser source binding mismatch")
        for category in ("imports", "declarations", "references"):
            facts = item[category]
            if not isinstance(facts, list) or len(facts) > 100000:
                raise ValueError("Kotlin PSI parser fact inventory mismatch")
            for fact in facts:
                keys = {"name", "line", "column", "alias", "star"} if category == "imports" else {"name", "kind", "line", "column"} | ({"bound", "called"} if category == "references" else set())
                if not isinstance(fact, dict) or set(fact) != keys or not isinstance(fact["name"], str) or not fact["name"] or len(fact["name"]) > 4096 or not position(fact):
                    raise ValueError("Invalid Kotlin PSI parser fact")
                if category == "imports":
                    if type(fact["star"]) is not bool or fact["alias"] is not None and (not isinstance(fact["alias"], str) or not fact["alias"]):
                        raise ValueError("Invalid Kotlin PSI import fact")
                elif fact["kind"] not in ({"typealias", "object", "class", "function", "property", "declaration"} if category == "declarations" else {"type", "qualified", "name", "selector", "callable", "class-literal"}):
                    raise ValueError("Invalid Kotlin PSI reference kind")
                if category == "references" and (type(fact["bound"]) is not bool or type(fact["called"]) is not bool):
                    raise ValueError("Invalid Kotlin PSI lexical binding")
        error = item["error"]
        if error is not None and (not isinstance(error, dict) or set(error) != {"code", "line", "column"} or error["code"] != "syntax_error" or not position(error)):
            raise ValueError("Invalid Kotlin PSI syntax diagnostic")
    return output


def main() -> int:
    try:
        raw = sys.stdin.buffer.read(MAX_BYTES + 1)
        if len(raw) > MAX_BYTES:
            raise ValueError("Parser input exceeds its byte budget")
        output = run(json.loads(raw.decode("utf-8"), object_pairs_hook=unique_object))
        sys.stdout.write(json.dumps(output, ensure_ascii=False, separators=(",", ":")) + "\n")
        return 0
    except (OSError, ValueError, KeyError, TypeError, subprocess.TimeoutExpired):
        print("Kotlin PSI parser unavailable or invalid", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
