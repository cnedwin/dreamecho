# Kotlin architecture gate implementation plan

**Goal:** Fail closed on native dependency violations using the locked Kotlin compiler PSI, without loading application code or an Android SDK.

**Architecture:** A bounded Java PSI extractor emits syntax facts. Its Python launcher verifies every parser dependency against fixed hashes. The existing architecture gate owns inventory, package and symbol resolution, layer policy, dependency graph and transitive checks. Syntax facts are deliberately conservative and do not claim FIR type inference.

**Scope:** Add the exact reviewed helper and launcher, architecture policy and regression tests, plus native verification/reporting integration. Frozen design documents and contract generation remain unchanged.

- [ ] Observe a real Kotlin domain-to-adapter regression fail against the old gate.
- [ ] Parse actual Kotlin with pinned compiler PSI, recursively including closures and interpolations; reject syntax errors and missing tooling.
- [ ] Register exact production roots, packages and generated route boundary; resolve aliases, stars, same-package and fully qualified references.
- [ ] Enforce native layer direction, pure dependencies, hard database/process/reflection prohibitions, and preserve Runtime rules.
- [ ] Exercise adversarial temporary Kotlin trees and the actual native production inventory through the real CLI.
- [ ] Run the existing architecture suite plus Kotlin cases and the native component gate; bind immutable evidence to source hashes and record limits.

Tool paths are explicit environment/CLI configuration. The existing downloaded compiler artifacts may be reused only after SHA256 verification; CI must install these same locked coordinates. No SDK agreement is accepted.
