# DreamEcho development

Read the [local development guide](docs/getting-started.md), [coding standards](docs/engineering/coding-standards.md), and [project structure](docs/engineering/project-structure.md). Keep changes small and verify the affected entry points.

- Preserve Core-only writes, cognition isolation, once-only dispatch, RECONCILING, separate ledgers, and erasure lineage. Recovery retains the original operation identities.
- Preserve frozen design bytes and the existing migration sequence. Source contracts own the generated SDK and schema outputs.
- Use the pinned toolchain and lockfiles, including the PostgreSQL version in toolchain.json. Install JavaScript packages with lifecycle scripts disabled.
- Use the existing architecture, contract, and behavior checks. Report executed tests, failures, and pending acceptance separately.
- Keep local transfer archives, credentials, private discussion, databases, and third-party audit originals outside the public project. Local development uses a disposable loopback database and fixture providers.
