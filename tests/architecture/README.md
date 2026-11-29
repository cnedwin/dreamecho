# Dependency gate fixtures

Run `python -m unittest discover -s tests/architecture -v` and
`python scripts/dreamecho_architecture_check.py --root . --json work/architecture.json`.
Use the project's selected Python executable if `python` is not on PATH.

The tests materialize independent, hand-written Go, Python and TypeScript/TSX trees
in temporary directories and invoke the actual CLI. They assert exit status,
resolved import edges and specific policy violation codes. Comments, ordinary
strings and regular-expression decoys must pass; real renamed, relative,
dynamic and aliased imports must fail at their actual boundaries.

Covered boundaries include layer direction, ports purity, platform isolation,
cross-module facade access, Core/Runtime separation, client/server separation,
unknown paths and imports, Runtime database prohibition, reviewed third-party
allowance, dependency cycles, inherited TS aliases, absolute paths, and NTFS
junctions/symlinks. The actual current Player/Studio source graph is also copied
into an isolated fixture. No legacy source is a fixture or an implementation input.

Third-party Runtime packages require an exact explicit policy approval. An
approved Runtime SDK requires a reviewed policy change; a known database/ORM import remains prohibited even if
it appears on the approval list. Local Python packages are exactly
`dreamecho_agent_runtime` and `dreamecho_sdk` and must resolve to declared source.

This verifies static dependency structure, not executable business behavior.
JavaScript, TypeScript, JSX and TSX imports are parsed in one batch by the
installed pinned TypeScript compiler AST through
`scripts/dreamecho_typescript_imports.mjs`. Application modules are read as data
and are never imported or executed. This covers declarations, re-exports,
import-equals, import types, literal dynamic imports and module.require while
distinguishing JSX text, regexes, comments and template text from executable
expressions. Syntax errors fail closed. Go still uses a comment/string-aware
import grammar; separate compilation and type checking remain required. Non-literal
dynamic imports fail closed; arbitrary reflective execution/eval, runtime
authorization and SQL sent through a general network client are outside this
gate. Generated contract sources are verified by the separate deterministic
generator and are excluded from graph scanning. Native production Kotlin is
parsed separately by the pinned Kotlin 2.4.10 compiler PSI. See
`scripts/kotlin/README.md` for explicit JDK/cache installation; missing tools
are failures, never skipped coverage.

Policy version 2 adds exact `vite.config.ts` ownership under declared apps and
an explicit Vite tooling dependency allowlist. These configuration files retain
client/server dependency checks; other app-root configuration source is still
unowned and fails closed.

Only `.css` and `.svg` assets inside declared Player/Studio/shared UI source
roots are governed assets. Imports may target the same owning client source or
the shared UI source boundary. Pure client state/presentation/SDK packages do
not gain a UI asset dependency. Queries such as `?raw`, assets under work/server
paths and cross-app assets are not exempted. Nested CSS `@import`, resource URLs,
escaped CSS identifiers, executable SVG/animation and external SVG resources
fail closed; SVG-local fragment paint references are allowed. Additional asset
loaders require an explicit reviewed policy extension rather than an exclusion.

Policy version 3 declares exact Kotlin production roots, package-to-path binding
and domain/ports/application/adapters/UI direction. Actual PSI fixtures cover
aliases, stars, same-package declarations, FQ references, type aliases, closures,
interpolation, scoped receivers and non-inner nested-class barriers. Unknown
qualified roots cannot masquerade as local objects or default Kotlin functions.
Ambiguous implicit lambda receivers require explicit parameters. Reflection,
process and database dependencies retain hard prohibitions independent of the
external approval list. Existing Runtime policies run independently and are not
broadened. The two Java parser helpers are exact reviewed tooling files; extra
Java helpers or native production Java do not gain an exclusion.

Generated native routes are a single named contract boundary backed by the
reviewed generator hash and canonical OpenAPI. Build/generated output is not
business source and cannot introduce another accepted contract symbol. Kotlin
PSI resolution is conservative and does not replace separate compilation,
FIR type inference, external artifact review or runtime security tests.
