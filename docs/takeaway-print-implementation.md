# Takeaway agent BAR — implementation and offline acceptance

30 November 2026. Source implementation only; **NOT DEPLOYED / NOT PRACTICALLY ACCEPTED**.

## Scope and review

Loyverse start `2c184a8`, branch `feature/automatic-private-orders-issue8`, PR [#12](https://github.com/Jmschuitmaker-YAK/loyverse-online-ordering/pull/12). OpenResto start `8bdf943bcf313ab3fcf3273578c89e93ee2764ee`, branch `feature/takeaway-print-contract`; [OpenResto PR #21](https://github.com/Jmschuitmaker-YAK/openresto/pull/21), implementation `a85ca627`; Loyverse implementation `6c1388a`. All recent PR12 comments, including the independent A/B acceptance contract, applied. The earlier architecture recommendation remains historical evidence, superseded for implementation status by this report.

Shared mode/contract: `takeaway-agent-bar-v1`, [producer contract](takeaway-print-v1.md), identical fictional fixture in both repositories. No parallel order queue, printer service, agent registration or authentication system.

## IMPLEMENTED / OFFLINE TESTED

- Explicit new-order opt-in only. Native customer queries/creation/attachment and automatic residents discount are absent in the new mode. Existing customer/discount flows remain for historical payloads; order294 is never converted. New mode requires zero discount and explicitly null customer before Save and after independent receipt readback. Fresh product, price, tax, modifier, table/editor and journal guards remain; normal Save(false), once. Native comment contains pickup and WEB reference only, no structured contact fields.
- Checkout freezes the complete printable customer/items/modifiers snapshot. Exact selected signed modifier prices come from validated source identities, never label parsing. Woo receives the verified final table/receipt/native result, with BAR technical delivery tracked separately. Simulated orders cannot publish. Unconfirmed native orders cannot publish. Print errors/uncertainty are visible and stop new automatic starts.
- Print-only recovery reads the pending snapshot from the existing CONFIRMED queue result. Restart before HTTP, lost enqueue acknowledgment, offline server and later agent status use the same immutable identity/document. No native port is imported in this recovery module; no second Save/reopen/payment/delete.
- OpenResto adds a disabled-by-default, restaurant/source/pinned-key/scope-bound producer API using existing API-key auth and the existing PrintJobs store. No fake Booking. Atomic identity+payload hash supports concurrent replay, conflict on changed data and retained minimal tombstones. Terminal contact text is cleared; existing reservation retention/reprint stays separate.
- Complete Dutch BAR text includes AFHALEN, pickup/created time, table/order, name/email/phone, all items/options/notes, quantities, EUR totals and packing checkboxes. No payment-status workflow. Printable ASCII plus existing Western accents only; unsupported controls/Unicode and oversized data fail closed, never silently truncated. Amounts use cents, signed option adjustments, zero automatic discount.
- Deadline min(native verification+15min,pickup+15min). Both server expiry paths redact and prevent late delivery; optional agent deadline checked before connect and first write. Existing agent journal retains pre-byte retry versus partial-write/uncertain protection. TCP sent is not physical paper proof.

## Offline evidence

- Python full suite:206 passed, including12 focused agent-mode/client tests.
- JavaScript:105 passed.
- OpenResto focused server/API/auth/audit/printing/migration regression:136 passed,0 failed. Includes existing reservation tests, producer authorization, concurrent replay, retention, both expiry paths, additive upgrade and shared complete fixture.
- Go agent14 tests with race detection and go vet passed; fake printer/TLS only, no physical socket. Existing transport/lease/journal tests plus deadline and complete-receipt lost-ACK tests.
- Isolated real WordPress/Woo HPOS:51 legacy assertions and16 agent-mode assertions passed, zero native/provider writes. All52 owned sandbox tables removed; remaining0. Existing owner DB was not the test target.
- PHP plugin syntax and five frontend locale JSONs valid. No full frontend bundle build or full unrelated OpenResto suite claimed.
- Historical customer viewport fixture also failed on baseline HEAD. Updated the simulated attachment observation to the already accepted Build423 contract; production validation was not weakened.

Raw logs remain ignored under `private/print-agent-audit/`; only fictional fixture and source/docs are uploaded.

## Final runtime observations / NOT VERIFIED

Existing printer service active/running, PID1341,0 restarts; deployed binary SHA256 `2e0d974019cb7665117458ec2827036d7e308fb6a95bbee8dd11dd56392438c9`. No service restart, pairing, credential read/rotation, new agent, production API offer or physical output in this task. All46 protected files, including22 table-QR baseline files, unchanged. Automatic private processing false; protected new-mode WP constant not defined in deployed environment. New producer key/config not provisioned. Source is not equivalent to deployed acceptance.

Order294 remains RECONCILIATION_REQUIRED/FENCED; no retry/reset/cancellation or native mutation. Existing customers, receipts, payments, tables, preparation routing, reservations, public site/Gloria/table-QR unchanged. Private preview retained. No unattended writer enabled.

## Deployment / rollback / next acceptance

Review both linked PRs independently before deployment. Preserve existing DB backup and agent binary/config/journal. Apply additive server migration and deploy API with producer disabled. Upgrade the existing single agent in place through its established deployment procedure; do not re-pair it. Verify existing reservation path separately at deployment. Provision one scoped producer key via existing owner key administration and protected host key file mode0600; bind its exact key ID/restaurant/source on server. Key contents never enter git, browser or logs.

Only after review, configure protected WP constant `EIL_AFHALEN_HANDOFF_MODE='takeaway-agent-bar-v1'` and host `~/.config/eilanderij-takeaway/bar-print.json` (server/source/keyFile per contract), with automatic processing still OFF. A separate owner-authorized action is needed for294 pre-Save cancellation; retain its original payload/digest/evidence. Do not bypass its FIFO fence to run the new test.

One freshly authorized Kitchen-only owner checkout, automatic ON solely for bounded test: fresh product source; unique new identity; explicit null customer/0discount before/after; exactly1 Save(false); independent receipt+modifier/tax/table verification; pending BAR proof; one agent job; owner observes complete paper and correct KDS without contact. No duplicate full native bill. Stop on uncertainty, reconcile only affected side. Afterwards automatic OFF, no receipt cleanup by automation. This practical test is NOT EXECUTED here.

Rollback: disable automatic starts, disable server producer and remove new-mode opt-in for future orders; preserve existing new-mode pending/result evidence and print tombstones. Do not retry native orders or restore an old DB over new identities. Roll back source to the recorded starting commits only after resolving in-flight work. Additive columns can remain; migration Down intentionally refuses destructive tombstone removal. Existing reservation binary can be restored only while takeaway producer is disabled and new jobs safely fenced/settled; never leave pending takeaway jobs to an old agent lacking deadline checks. No credentials, journal or reservation data are reset.

**IMPLEMENTED / OFFLINE TESTED — INDEPENDENT REVIEW AND AUTHORIZED PRACTICAL ACCEPTANCE REQUIRED. NOT READY FOR LIVE.**

Final hardening in producer PR: all seven legacy mutating-resume paths reject agent mode; read-only reconciliation retained. GitHub CI caught one TSX formatting line; corrected and all changed frontend/locale files pass repository Prettier3.10.0. Migration safety, OpenAPI drift, Android tests and route manifest also passed in CI; full CI is reported separately on the PR.
