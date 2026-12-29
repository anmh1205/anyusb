# Report templates

## T1 · Writer

Use `python3 docs/refactor/job.py report ID` with the assigned ID during the active wave. Keep ID and BASE exactly. Fill CHANGES with the observed issue and owned paths, TESTS with command, observed result and artifact, GAPS with missing checks, NEXT with integration call and expected input. Each field occupies one line. Add detailed evidence below. READY requires a real working slice and a meaningful regression. Otherwise leave BLOCKED. Save to `../reports/ID.md`.

## T2 · Integration

Review every READY report and diff. Check that evidence matches the active base. Follow 01 in full. Record fixture, expected and actual, build SHA, platform and failed control for each scope. Use `report Gxxx` after the final edit and preserve HEAD. Only mark PASS after testing that HEAD. Record the next handoff or the exact blocker. If later changes alter HEAD, regenerate the report and retest before done.

For a contract decision, record previous input and output, new behavior, affected consumers, migration, reversal procedure and the failing compatibility test. Escalate a change to published behavior instead of hiding it behind a green fixture.
