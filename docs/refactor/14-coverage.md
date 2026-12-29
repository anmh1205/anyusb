# Support matrix and rollback

Test a known-good input, a near miss and an interruption for each row independently. Record version, environment, result, proof, recovery and remaining limits. Never extrapolate across cells. Rows start UNVERIFIED unless a matching dated record is attached.

| Context | Required split | Recovery to demonstrate |
|---|---|---|
| Machines | Windows↔Linux, Windows↔Windows, Linux↔Linux, WSL separate | Record both OS versions and rebind at the original host |
| Serial | CDC, vendor COM, USB-RS485, PLC candidate | Reopen the correct port without a device write |
| Debug | ST-Link, J-Link, CMSIS-DAP, CDC composite | Separate probe enumeration from target evidence |
| Input | HID, vendor-specific, composite input | Retain local fallback and avoid capture |
| Host job | Physical ESP serial, monitor, native import conflict | Resolve exclusive ownership before a new request |
| Transport | LAN, approved private overlay, loss, resume, daemon restart | Return to one confirmed owner |
| Future | Android host candidate, isochronous audio and video, storage | Keep unsupported until consent, integrity and performance evidence exist |

## Rollback rehearsal

Retain a baseline package and copies of non-secret settings. Drain the simulated lease, confirm importer detach and original host function, then roll back the agent in a disposable profile. An ambiguous physical owner requires manual inspection.

Compare the saved state to the restored state and list any irreversible effect. If the comparison fails, stop the rollout and preserve the original with an actionable support case.
