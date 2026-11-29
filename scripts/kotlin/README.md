# DreamEcho Kotlin PSI architecture parser

The offline architecture gate requires a JDK 21 and the eight exact artifacts in
`parser-dependencies.json`. The parser uses the Kotlin 2.4.10 compiler's real PSI;
it does not import, compile or execute application modules. Java compilation is
limited to the two exact reviewed tooling sources in this directory.

CI must install a JDK 21 using its reviewed Java setup action, then explicitly
prepare a Maven-layout cache and configure these two environment variables:

```bash
python scripts/dreamecho_kotlin_bootstrap.py --cache "$RUNNER_TEMP/dreamecho-kotlin-parser"
export DREAMECHO_KOTLIN_JAVA_HOME="$JAVA_HOME"
export DREAMECHO_KOTLIN_CACHE="$RUNNER_TEMP/dreamecho-kotlin-parser"
python scripts/dreamecho_kotlin_bootstrap.py --cache "$DREAMECHO_KOTLIN_CACHE" --verify-only
python -m unittest discover -s tests/architecture -v
python scripts/dreamecho_architecture_check.py --root . --json work/architecture.json
```

For an existing native Gradle installation, the same variables can point to its
JDK and Gradle user-home cache. Every fixed coordinate and SHA256 is checked on
every invocation; the gate never downloads, skips missing tools or accepts SDK
terms. No machine-specific path or credential is part of the configuration.

Artifact installation uses the publisher's [Maven Central distribution](https://repo.maven.apache.org/maven2/).
Compiler coordinates, transitive runtime versions and Apache-2.0 license were
checked against the downloaded publisher POM and existing Gradle verification
metadata. SHA256 values are copied from those already resolved artifacts, not
downloaded checksum text. Kotlin's [compiler documentation](https://kotlinlang.org/docs/command-line.html)
describes the published compiler distribution. Dependency licenses remain with
their artifacts; this tooling does not require Android SDK installation.

Syntax errors, tool/byte-budget failures, changed JARs and inconsistent source
inventories close the gate. PSI facts include aliases, star imports, types,
qualified references, lexical binding/call roles and expressions inside closures/interpolation. Unbound bare calls and callable references require an explicitly
reviewed pure built-in, import or declaration; default IO cannot hide behind
Kotlin's implicit imports. Selectors are distinguished from standalone global
references. Production lambdas use explicit parameters where inference would
make their receiver ambiguous. Non-inner nested classes cannot inherit an
enclosing instance or local receiver; singleton members retain static scope. Resolution
uses conservative production declaration indices; it does not claim FIR type
inference, dynamic dispatch, or detection of SQL sent through a generic approved
network client. Approved external artifacts remain explicit trust boundaries.
