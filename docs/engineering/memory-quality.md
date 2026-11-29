# Memory quality engineering boundary

Use the closed MemoryQualityDatasetV1 and MemoryQualityCapturesV1 formats with scripts/dreamecho_memory_quality.py --dataset <labels.json> --captures <captures.json> --output <new-report.json>. The tool performs no network/database access. Its report always says provided_artifacts_unverified, productAcceptance NOT_EVALUATED, semanticUnderstanding NOT_MEASURED. A human_review_recorded annotation value is recorded input metadata, not a cryptographic or human-review attestation.

Metrics compare actual structured source references, complete EvidenceComponents, profile subject/facet/typed-value expectations, duplicate identities and missing captures. They do not search for a sentence substring or accept a model self-score. A missing condition or counterexample fails the whole expected group. Repeated projections of one fact do not inflate recall. Ratios are left as exact integer counts.

The current canonical examples and scorer tests are synthetic structure/unit fixtures, never real-DB evidence. Concentrated verification must separately collect permitted actual Core artifacts through the real storage/authorization path, retain capture provenance, record independent human labels across Chinese/English/Japanese/Korean, and assess semantic correctness/calibration. No such quality result is claimed by this source increment.

Hard tool budgets:8MiB label file,32MiB capture file,100cases,250000 parsed nodes,64 depth. Duplicate keys/nonfinite numbers/overlap/duplicate case or capture identities are rejected; errors omit private input bodies. No provider execution, publication, model training or cross-account database read is authorized by the evaluator.

New test sources NOT_RUN until concentrated verification.
