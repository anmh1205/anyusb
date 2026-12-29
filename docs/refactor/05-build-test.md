# Build and verification

Go 1.24+. Race checks require cgo and a suitable compiler. Follow M0 and relevant ADRs. Record separate native Windows and Linux results. Explicit approval is required before driver installation, firewall or network changes. Use local fixtures and approved lab devices only. No active PLC operation or unattended reattach. Keep UNVERIFIED for missing hardware.

## Per wave

Use a clean, detached build clone of the exact candidate. Resolve pinned dependencies with the repository's documented method inside an isolated environment. Review scripts before execution. Run applicable commands below in order from its root. Provide the local fixture services before an integration command. Run native-only lanes on the required platform. Record OS, tools and revisions. Use `git diff --check BASE HEAD` with the actual wave base. Re-run after every gate fix.

```sh
go build ./agent/cmd/anyusbd ./cli
go test ./... && go vet ./...
test -z "$(gofmt -l agent cli web)"
go test -race ./agent/mesh ./agent/esp
```

## Evidence policy

Required for a wave are the build and regression suite for touched boundaries, each writer proof and the integrated scenario in [06](06-dot.md). A missing required lane blocks that gate. Explicitly optional hardware, account or platform cells remain UNVERIFIED and cannot justify a release claim. Record failure, skip reason, runner needed and next command separately. No public service calls.

Measure time to correct device, attach-to-function delay, recovery time, duplicate owners, dropped serial bytes, unexpected resets and local recovery by device and host/import pair.

Capture a failing control before the change, a successful result after it and a fresh-input repeat. Retain sanitized raw output and input digests under `../reports`. Review tracked generated files separately. Never overwrite a user's existing install.
