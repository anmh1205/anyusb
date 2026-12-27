<!-- Vendored from anylabvn `sdk/go/anylab` (contract v1.0.0, branch
story/platform-integration @ 95810e8) so this public repo builds without an
external dependency; the contract test vectors live under testdata/. Keep
this copy in sync when the contract moves. -->

# anylab (Go)

Thin client-side SDK for the AnyLab platform contract v1. Stdlib only — no
third-party dependencies. Verification of licenses, activation grants and
release manifests is fully offline; the device-login client takes an injected
`*http.Client`.

- Spec: `docs/platform-contract/v1/`
- Vectors: `docs/platform-contract/v1/testdata/` (shared with the TypeScript SDK)

## Verify a license document (offline)

```go
keyring, err := anylab.NewKeyring([]anylab.PublicKeyEntry{
    {KeyID: "anylab-license-2026-01", PublicKey: "<32 raw bytes, base64>"},
})
verdict := anylab.VerifyLicense(document, keyring, time.Now())
license, _ := anylab.LicenseOf(verdict)
```

Verdict statuses: `valid`, `expired`, `not_yet_valid`, `unknown_key`,
`bad_signature`, `malformed`.

## Import an offline activation grant

```go
verdict := anylab.VerifyActivationGrant(grantFile, keyring, anylab.GrantOptions{
    ExpectedNonce:       request.Nonce,
    ExpectedFingerprint: fingerprint,
})
```

## Check for updates

```go
verdict := anylab.VerifyReleaseManifest(manifest, keyring)
artifact := verdict.Release.Artifacts[0]
ok, reason := anylab.VerifyArtifact(artifact, downloadedBytes, keyring)
```

## Device login (CLI / desktop / extension)

```go
client := &anylab.DeviceAuthClient{BaseURL: "https://api.anylab.vn", ClientID: "your-client-id"}
start, _ := client.Start(ctx)
tokens, _ := client.AwaitApproval(ctx, start)
```

Store tokens in the operating system credential store — contract section 02.

## The `anylab` command

`cmd/anylab` is the opt-in adapter CLI (`anylab login`, `activate --key`,
`activate --request-file` / `--grant-file`, `devices --license`,
`deactivate --activation`, `heartbeat`, `license`, `update --check`). Nothing
runs until one of these commands is invoked; `--endpoint` defaults to
`http://127.0.0.1:8080`.

Device login uses the public client id `anylab-cli`, which the platform
server registers in its default seed (`ANYLAB_CLIENTS`). A deployment that
registers a product-specific client id must add it to `ANYLAB_CLIENTS` and
update `clientID` in `cmd/anylab/main.go` to match.

## Tests

```sh
go test ./...
```

The suite runs the shared vectors (signed by the TypeScript generator, proving
both canonical forms agree byte for byte) plus runtime keypair round-trips;
the device-flow test binds to the loopback interface only.
