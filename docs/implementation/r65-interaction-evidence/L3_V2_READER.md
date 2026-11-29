# Explicit L3 V2 reader dependency

Status: CODE_IMPLEMENTED_NOT_INTEGRATION_VERIFIED.

Depends on A0053 exact EpisodicMemoryV2 / MemoryRecord append proposal SHA256 c03a287b035f16daafced64ac53389688c4c7f706fb651904062fe85cea0024f. Legacy EpisodicMemory remains unchanged. V2 adds only required schemaVersion="2" and required unique evidenceGroups (1–32).

Runtime explicitly validates legacy L3 with EpisodicMemory and V2 with EpisodicMemoryV2, rejects other version values, and requires every V2 group to be present as a whole, selected, receipted group in the same context. Existing private observer/audience/source checks remain in force. The public theatre path does not receive PrivateActor bootstrap data.

Player MemoryReview uses a separate closed V2 branch with exact required fields and bounded typed group IDs. Legacy L3 keyset remains closed; other layers do not gain schemaVersion or extra fields. No truth, semantic confirmation or account inference is added by reading a V2 record.

Necessary checks only: Python source compilation and TypeScript --noEmit. Centralized PostgreSQL, GUI and boundary tests remain deferred. Canonical/derived integration is owned by Root and excluded from this source commit.
