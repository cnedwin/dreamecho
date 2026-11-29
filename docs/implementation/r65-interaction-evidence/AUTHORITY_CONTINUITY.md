# Required independent history / attachment proof

Inspection construction requires InspectionAuthorityConfig.CurrentAuthorityCheck. The real Core coordinator's CheckInspectionAuthority method reuses its existing authority and independent verifier, including actual database attachment/history continuity. Nil checks fail construction. Entry and response tail both recheck that proof inside the authenticated UOW; body materialization and canonical validation occur before the tail check. OPERATOR/source rows from an old restored database cannot self-certify current authority.

The API composition adds the final constructor argument `core.InspectionAuthorityConfig{CurrentAuthorityCheck: coordinator.CheckInspectionAuthority}`. No SQL policy, observer scope, source permission or Runtime access is widened. Necessary compile-only checking does not verify real restore failures; centralized PostgreSQL restore/revocation tests remain required.
