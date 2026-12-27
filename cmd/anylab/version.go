package main

// version is the AnyUSB release version reported by `anylab update --check`.
// scripts/build.ps1 stamps it from desktop/package.json with
// -ldflags "-X main.version=x.y.z"; the default matches the current release
// so a plain `go build ./cmd/anylab` reports the real version too.
var version = "0.2.2"
