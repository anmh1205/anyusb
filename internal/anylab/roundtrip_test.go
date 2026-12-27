package anylab

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

// runtimeSigner generates a fresh keypair per test — the contract's rule that
// no private key is ever committed.
type runtimeSigner struct {
	pubBase64 string
	private   ed25519.PrivateKey
}

func newRuntimeSigner(t *testing.T) runtimeSigner {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return runtimeSigner{pubBase64: base64.StdEncoding.EncodeToString(pub), private: priv}
}

func (s runtimeSigner) keyring(t *testing.T) *Keyring {
	t.Helper()
	ring, err := NewKeyring([]PublicKeyEntry{{KeyID: TestKeyID, PublicKey: s.pubBase64}})
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

func (s runtimeSigner) envelope(t *testing.T, schema, payloadKey string, payload map[string]any) []byte {
	t.Helper()
	canonical, err := canonicalize(payload)
	if err != nil {
		t.Fatal(err)
	}
	signature := ed25519.Sign(s.private, canonical)
	envelope := map[string]any{
		"schema":    schema,
		"signature": base64.StdEncoding.EncodeToString(signature),
		payloadKey:  payload,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func num(n int64) json.Number { return json.Number(strconv.FormatInt(n, 10)) }

func TestLicenseRoundTrip(t *testing.T) {
	signer := newRuntimeSigner(t)
	keyring := signer.keyring(t)

	payload := map[string]any{
		"id":         "lic_01JTEST0000000000000000000",
		"product":    "unbrick",
		"plan":       "free",
		"subject":    map[string]any{"type": "account", "id": "user_01JTEST"},
		"issued_at":  "2026-12-27T00:00:00Z",
		"not_before": nil,
		"expires_at": nil,
		"grace_days": num(0),
		"seat_limit": num(3),
		"entitlements": []any{
			map[string]any{"code": "unbrick.profiles", "limit": nil},
		},
		"options": map[string]any{"offline_activation": true},
		"signing": map[string]any{"alg": "Ed25519", "key_id": TestKeyID},
	}
	document := signer.envelope(t, LicenseSchema, "license", payload)

	verdict := VerifyLicense(document, keyring, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if verdict.Status != StatusValid {
		t.Fatalf("expected valid, got %s (%s)", verdict.Status, verdict.Reason)
	}
	license, _ := LicenseOf(verdict)
	if license.Product != "unbrick" || license.SeatLimit == nil || *license.SeatLimit != 3 {
		t.Fatalf("unexpected typed payload: %+v", license)
	}

	// Payload tamper after signing.
	tampered := cloneJSON(t, document)
	var doc map[string]any
	if err := json.Unmarshal(tampered, &doc); err != nil {
		t.Fatal(err)
	}
	licenseMap := doc["license"].(map[string]any)
	licenseMap["seat_limit"] = num(99)
	tamperedDoc, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyLicense(tamperedDoc, keyring, time.Time{}).Status; got != StatusBadSignature {
		t.Fatalf("expected bad_signature, got %s", got)
	}

	// Signature tamper: flip one bit of the last signature byte.
	flipped := cloneJSON(t, document)
	idx := bytes.LastIndex(flipped, []byte(`"signature": "`))
	flipped[idx+len(`"signature": "`)] ^= 0x01
	if got := VerifyLicense(flipped, keyring, time.Time{}).Status; got != StatusBadSignature {
		t.Fatalf("expected bad_signature for flipped signature, got %s", got)
	}

	// Unknown key id with a valid signature from another key.
	other := newRuntimeSigner(t)
	stranger := cloneJSON(t, document)
	if err := json.Unmarshal(stranger, &doc); err != nil {
		t.Fatal(err)
	}
	licenseMap = doc["license"].(map[string]any)
	licenseMap["signing"] = map[string]any{"alg": "Ed25519", "key_id": "anylab-other"}
	// Re-sign with the other key so only the unknown-key rule can reject.
	payload["signing"] = map[string]any{"alg": "Ed25519", "key_id": "anylab-other"}
	strangerDoc := other.envelope(t, LicenseSchema, "license", payload)
	if got := VerifyLicense(strangerDoc, keyring, time.Time{}).Status; got != StatusUnknownKey {
		t.Fatalf("expected unknown_key, got %s", got)
	}
}

func TestGrantRoundTrip(t *testing.T) {
	signer := newRuntimeSigner(t)
	keyring := signer.keyring(t)

	licensePayload := map[string]any{
		"id":         "lic_01JTEST0000000000000000001",
		"product":    "widock",
		"plan":       "kit",
		"subject":    map[string]any{"type": "account", "id": "user_01JTEST"},
		"issued_at":  "2026-12-27T00:00:00Z",
		"not_before": nil,
		"expires_at": nil,
		"grace_days": num(0),
		"seat_limit": num(1),
		"entitlements": []any{
			map[string]any{"code": "widock.pairing", "limit": nil},
		},
		"options": map[string]any{"offline_activation": true},
		"signing": map[string]any{"alg": "Ed25519", "key_id": TestKeyID},
	}
	licenseEnvelope := signer.envelope(t, LicenseSchema, "license", licensePayload)
	var licenseRaw map[string]any
	decoder := json.NewDecoder(bytes.NewReader(licenseEnvelope))
	decoder.UseNumber()
	if err := decoder.Decode(&licenseRaw); err != nil {
		t.Fatal(err)
	}

	device := map[string]any{
		"fingerprint": "ab01", "name": "Bench", "os": "linux", "os_version": "6.8",
	}
	nonce := "dGVzdC1ub25jZTEyMzQ1Njc4"
	grantPayload := map[string]any{
		"activation_id": "act_01JTEST",
		"nonce":         nonce,
		"expires_at":    "2027-02-27T00:00:00Z",
		"device":        device,
		"license":       licenseRaw["license"],
		"signing":       map[string]any{"alg": "Ed25519", "key_id": TestKeyID},
	}
	// The grant embeds the complete signed license envelope, as the
	// committed vectors do.
	grantPayload["license"] = licenseRaw
	document := signer.envelope(t, GrantSchema, "grant", grantPayload)

	verdict := VerifyActivationGrant(document, keyring, GrantOptions{
		Now:                 time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpectedNonce:       nonce,
		ExpectedFingerprint: "ab01",
	})
	if verdict.Status != StatusValid {
		t.Fatalf("expected valid, got %s (%s)", verdict.Status, verdict.Reason)
	}

	// Wrong nonce must be rejected even though the signature is valid.
	if got := VerifyActivationGrant(document, keyring, GrantOptions{
		Now:                 time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpectedNonce:       "other",
		ExpectedFingerprint: "ab01",
	}).Status; got != StatusNonceMismatch {
		t.Fatalf("expected nonce_mismatch, got %s", got)
	}
}

func TestReleaseRoundTrip(t *testing.T) {
	signer := newRuntimeSigner(t)
	keyring := signer.keyring(t)

	data := bytes.Repeat([]byte("release payload "), 100)
	digest := sha256.Sum256(data)
	signed := append(append([]byte{}, artifactDigestPrefix...), digest[:]...)
	artifact := map[string]any{
		"id":        "art_01JTEST",
		"os":        "linux",
		"arch":      "amd64",
		"kind":      "cli",
		"target":    nil,
		"size":      num(int64(len(data))),
		"sha256":    hexEncode(digest[:]),
		"url":       "https://dl.anylab.vn/test/app",
		"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(signer.private, signed)),
		"signing":   map[string]any{"alg": "Ed25519", "key_id": TestKeyID},
	}
	release := map[string]any{
		"id":            "rel_01JTEST",
		"product":       "unbrick",
		"version":       "1.0.0",
		"channel":       "stable",
		"created_at":    "2026-12-27T00:00:00Z",
		"published_at":  "2026-12-27T00:00:00Z",
		"changelog":     "x",
		"compatibility": map[string]any{},
		"dependencies":  []any{},
		"artifacts":     []any{artifact},
		"status":        "published",
		"signing":       map[string]any{"alg": "Ed25519", "key_id": TestKeyID},
	}
	document := signer.envelope(t, ReleaseSchema, "release", release)
	verdict := VerifyReleaseManifest(document, keyring)
	if verdict.Status != StatusValid {
		t.Fatalf("expected valid, got %s (%s)", verdict.Status, verdict.Reason)
	}
	if ok, reason := VerifyArtifact(verdict.Release.Artifacts[0], data, keyring); !ok {
		t.Fatalf("artifact verification failed: %s", reason)
	}
	corrupted := bytes.Clone(data)
	corrupted[0] ^= 0xff
	if ok, _ := VerifyArtifact(verdict.Release.Artifacts[0], corrupted, keyring); ok {
		t.Fatal("expected checksum mismatch for corrupted artifact")
	}
}

func cloneJSON(t *testing.T, raw []byte) []byte {
	t.Helper()
	out := make([]byte, len(raw))
	copy(out, raw)
	return out
}

func hexEncode(data []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(data)*2)
	for _, b := range data {
		out = append(out, digits[b>>4], digits[b&0x0f])
	}
	return string(out)
}
