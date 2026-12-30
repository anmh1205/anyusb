# W00 offline baseline

With the Go modules in a local module cache and Go 1.24+ on PATH, run:

    python3 tools/refactor/baseline/run.py /path/to/fresh-copy
    python3 tools/refactor/baseline/run.py /path/to/fresh-copy --mutation-control

Make two independent writable copies of the old commit named in fixture.json and run both. For comparisons, run the same harness against the clean detached candidate. The overlay adds one test file only for the duration of the command; it never replaces tracked source or writes to a device. Go dependency fetching is disabled. If a module is missing, restore the matching cache before repeating. Use isolated HOME, GOPATH and GOCACHE; keep these directories outside the measured tree.

The fixture represents two indistinguishable USB serial descriptors at different physical locations. A second inventory changes the host topology, device IDs and observed port. Rows go through the actual CLI list handler, the agent's HTTP handler, JSON decoding and import readiness computation; only USB observations and the in-process HTTP transport are simulated. The imports journey covers a ready port, driver missing, backend interruption and a renewed observation without a confirmed binding. A purposely false expected port must fail both cases. Separate real-socket tests are still required; this fixture cannot demonstrate IPC, a physical attach, COM/tty usability, PLC traffic, lease recovery, Windows, or any time-to-recovery claim.
