# Capability ledger

All rows are proposed deltas to verify against existing code. Preserve an already working implementation and add regression coverage. An open task is not proof that a feature is absent.

| Card | Change to verify | Acceptance by |
|---|---|---|
| [A101](jobs/dot-1.md) | Separate physical identity, interface and current address. Report ambiguous twins with enough topology for deliberate selection. | G101 |
| [A102](jobs/dot-1.md) | Return structured inventory errors, driver and function binding details. Include the native tool version and localized hints. | G101 |
| [A103](jobs/dot-1.md) | Explain kernel support, virtual controller, permissions, imported bus and tty mapping independently. | G101 |
| [A104](jobs/dot-1.md) | Report host and importer prerequisites separately with read-only checks and effect preview. Distinguish WSL from native Linux. | G101 |
| [A105](jobs/dot-1.md) | Describe CDC, HID, debug and vendor functions as children of one transferable unit. Show capability and risk individually. | G101 |
| [A201](jobs/dot-2.md) | Separate uncertain renewal from confirmed loss. Use bounded recovery within valid ownership and stop at the lease fence. | G102 |
| [A202](jobs/dot-2.md) | Show scoped owner, reason, requested duration and explicit return request. Keep permission and lease decisions separate. | G102 |
| [A203](jobs/dot-2.md) | Reconcile local identity and last confirmed importer after sleep, reboot or re-enumeration. Require confirmation for changed descriptors. | G102 |
| [A204](jobs/dot-2.md) | Record step timestamps and separate transport, function and client states. Mask identifiers in exported timelines. | G102 |
| [A205](jobs/dot-2.md) | Reconcile detach, unexport, driver rebind and local availability as separate steps. Offer a bounded retry of the failed step. | G102 |
| [A301](jobs/dot-3.md) | Map unit to active COM or tty and application lock. Provide a non-writing port check, reconnect instructions and port change notice. | G103 |
| [A302](jobs/dot-3.md) | Warn about exclusive input loss, required fallback and driver conflicts. Limit checks to device metadata. | G103 |
| [A303](jobs/dot-3.md) | Separate native probe, vendor driver, approved debug service and target readiness for ST-Link, J-Link and CMSIS-DAP candidates. | G103 |
| [A304](jobs/dot-3.md) | Split manifest validation, target match, segment plan, progress, verification and post-boot checks. Mark uncertain writes and require inspection. | G103 |
| [A305](jobs/dot-3.md) | Separate observation from ownership. Release idle readers, bound buffers and synchronize close with outstanding reads. | G103 |
| [A401](jobs/dot-4.md) | Present only valid modes with owner, effect, current readiness, safe stop and one recommended recovery action. | G699 |
| [A402](jobs/dot-4.md) | Report startup phase, matched agent version, busy local endpoint and retry with a local diagnostic preview. | G699 |
| [A403](jobs/dot-4.md) | Generate an opt-in case file with role, OS, versions, step timings, native error and actions already tried. Preview redactions. | G699 |
| [A404](jobs/dot-4.md) | Inventory shipped helpers per OS and architecture. Preserve user configuration and show migration or rollback on mismatch. | G699 |
| [A405](jobs/dot-4.md) | Create a versioned compatibility ledger with stock-tool control, reconnect trials, function result and hardware evidence link. | G699 |
