package anylab

// Adapter flow tests. Everything here runs offline: HTTP flows go through
// stub servers, the shared vectors come from testdata/, and the credential
// store is an in-memory fake so the tests never touch the operating system
// credential store.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// testKeyring loads the contract test key; tests may use it (production code
// refuses it outside test builds).
func testKeyring(t *testing.T) *Keyring {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testdataRoot(t), "keys", "anylab-test-1.public.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entry PublicKeyEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatal(err)
	}
	ring, err := NewKeyring([]PublicKeyEntry{entry})
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

type memoryStore struct {
	values map[string]string
}

func newMemoryStore() *memoryStore { return &memoryStore{values: map[string]string{}} }

func (m *memoryStore) Save(name, value string) error {
	m.values[name] = value
	return nil
}

func (m *memoryStore) Load(name string) (string, error) {
	value, ok := m.values[name]
	if !ok {
		return "", ErrNotFound
	}
	return value, nil
}

func (m *memoryStore) Delete(name string) error {
	delete(m.values, name)
	return nil
}

func withMemoryStore(t *testing.T) *memoryStore {
	t.Helper()
	previous := Store
	store := newMemoryStore()
	Store = store
	t.Cleanup(func() { Store = previous })
	return store
}

func mustLicenseVector(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testdataRoot(t), "licenses", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestDeviceTokenPersistsInStore(t *testing.T) {
	withMemoryStore(t)
	first, err := DeviceToken()
	if err != nil {
		t.Fatal(err)
	}
	second, err := DeviceToken()
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || first != second {
		t.Fatalf("device token not stable: %q vs %q", first, second)
	}
}

func TestActivateByKeyVerifiesLicenseBeforeStoring(t *testing.T) {
	store := withMemoryStore(t)
	ring := testKeyring(t)
	licenseDoc := mustLicenseVector(t, "valid-perpetual.json")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/activations" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Key    string          `json:"key"`
			Device json.RawMessage `json:"device"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		response := map[string]any{
			"activation": map[string]any{"id": "act_test", "license_id": "lic_test", "activation_token": "act_token"},
			"license":    json.RawMessage(licenseDoc),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	verdict, err := ActivateByKey(ctx, server.Client(), server.URL, "AL-TEST-TEST-TEST-TEST", DeviceIdentity{Fingerprint: "fp", Name: "test", OS: "windows"}, ring, time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Status != StatusValid {
		t.Fatalf("license verdict = %s (%s)", verdict.Status, verdict.Reason)
	}
	if _, ok := store.values[storeLicenseDoc]; !ok {
		t.Fatal("verified license document was not stored")
	}
	record, ok := store.values[storeActivation]
	if !ok {
		t.Fatal("activation record was not stored")
	}
	var stored StoredActivation
	if err := json.Unmarshal([]byte(record), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.ID != "act_test" || stored.License != "lic_01JRXK8M9Q2WB6N4G1Y3Z5A7CD" || stored.Token != "act_token" || stored.Offline {
		t.Fatalf("stored activation = %+v", stored)
	}
}

func TestActivateByKeyRejectsTamperedLicense(t *testing.T) {
	store := withMemoryStore(t)
	ring := testKeyring(t)
	licenseDoc := mustLicenseVector(t, "tampered-payload.json")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]any{
			"activation": map[string]any{"id": "act_test", "license_id": "lic_test", "activation_token": "act_token"},
			"license":    json.RawMessage(licenseDoc),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := ActivateByKey(ctx, server.Client(), server.URL, "AL-TEST-TEST-TEST-TEST", DeviceIdentity{Fingerprint: "fp", Name: "test", OS: "windows"}, ring, time.Unix(0, 0).UTC())
	if err == nil || !strings.Contains(err.Error(), "bad_signature") {
		t.Fatalf("tampered license accepted: %v", err)
	}
	if len(store.values) != 0 {
		t.Fatalf("nothing must be stored when the license does not verify: %v", store.values)
	}
}

func TestImportOfflineGrant(t *testing.T) {
	store := withMemoryStore(t)
	ring := testKeyring(t)
	identity := DeviceIdentity{Fingerprint: "0f1e2d3c4b5a69788796a5b4c3d2e1f00f9e8d7c6b5a4938271605f4e3d2c1b0", Name: "Offline Bench", OS: "windows"}
	if err := store.Save(storeNonce, "dGVzdC1ub25jZTEyMzQ1Ng"); err != nil {
		t.Fatal(err)
	}
	grant, err := os.ReadFile(filepath.Join(testdataRoot(t), "activation-grants", "valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "grant.json")
	if err := os.WriteFile(path, grant, 0o600); err != nil {
		t.Fatal(err)
	}
	verdict, err := ImportOfflineGrant(path, ring, identity, time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Status != StatusValid {
		t.Fatalf("grant verdict = %s (%s)", verdict.Status, verdict.Reason)
	}
	if _, ok := store.values[storeLicenseDoc]; !ok {
		t.Fatal("grant license was not stored")
	}
	if _, pending := store.values[storeNonce]; pending {
		t.Fatal("the nonce must be consumed after a successful import")
	}
}

func signedOfflineGrant(t *testing.T, signer runtimeSigner, identity DeviceIdentity, nonce, activationToken string) []byte {
	t.Helper()
	licensePayload := map[string]any{
		"id":         "lic_offline_anyusb",
		"product":    "anyusb",
		"plan":       "pro",
		"subject":    map[string]any{"type": "account", "id": "user_01JTEST"},
		"issued_at":  "2026-12-01T00:00:00Z",
		"not_before": nil,
		"expires_at": nil,
		"grace_days": num(0),
		"seat_limit": num(3),
		"entitlements": []any{
			map[string]any{"code": "anyusb.debug_relay", "limit": nil},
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
	grantPayload := map[string]any{
		"activation_id": "act_offline",
		"nonce":         nonce,
		"expires_at":    "2027-01-26T00:00:00Z",
		"device":        map[string]any{"fingerprint": identity.Fingerprint, "name": identity.Name, "os": identity.OS},
		"license":       licenseRaw,
		"signing":       map[string]any{"alg": "Ed25519", "key_id": TestKeyID},
	}
	if activationToken != "" {
		grantPayload["activation_token"] = activationToken
	}
	return signer.envelope(t, GrantSchema, "grant", grantPayload)
}

func TestImportOfflineGrantStoresActivationToken(t *testing.T) {
	store := withMemoryStore(t)
	signer := newRuntimeSigner(t)
	ring := signer.keyring(t)
	identity := DeviceIdentity{Fingerprint: "0f1e2d3c4b5a69788796a5b4c3d2e1f00f9e8d7c6b5a4938271605f4e3d2c1b0", Name: "Offline Bench", OS: "windows"}
	const nonce = "dGVzdC1ub25jZTEyMzQ1Ng"
	if err := store.Save(storeNonce, nonce); err != nil {
		t.Fatal(err)
	}
	grant := signedOfflineGrant(t, signer, identity, nonce, "act_token_offline")
	path := filepath.Join(t.TempDir(), "grant.json")
	if err := os.WriteFile(path, grant, 0o600); err != nil {
		t.Fatal(err)
	}
	verdict, err := ImportOfflineGrant(path, ring, identity, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Status != StatusValid {
		t.Fatalf("grant verdict = %s (%s)", verdict.Status, verdict.Reason)
	}
	record, err := LoadStoredActivation()
	if err != nil {
		t.Fatal(err)
	}
	if record.ID != "act_offline" || record.License != "lic_offline_anyusb" || record.Token != "act_token_offline" || !record.Offline {
		t.Fatalf("stored activation = %+v", record)
	}
	if _, pending := store.values[storeNonce]; pending {
		t.Fatal("the nonce must be consumed after a successful import")
	}
	// The stored token authenticates heartbeat and deactivation once online.
	var heartbeatAuth, deactivateAuth string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/activations/act_offline/heartbeat":
			heartbeatAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"active"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/activations/act_offline":
			deactivateAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := Heartbeat(ctx, server.Client(), server.URL, record.ID, record.Token); err != nil {
		t.Fatal(err)
	}
	if err := Deactivate(ctx, server.Client(), server.URL, record.ID, record.Token); err != nil {
		t.Fatal(err)
	}
	if heartbeatAuth != "Bearer act_token_offline" || deactivateAuth != "Bearer act_token_offline" {
		t.Fatalf("heartbeat auth = %q, deactivate auth = %q", heartbeatAuth, deactivateAuth)
	}
}

func TestImportOfflineGrantWithoutTokenStillImports(t *testing.T) {
	store := withMemoryStore(t)
	signer := newRuntimeSigner(t)
	ring := signer.keyring(t)
	identity := DeviceIdentity{Fingerprint: "0f1e2d3c4b5a69788796a5b4c3d2e1f00f9e8d7c6b5a4938271605f4e3d2c1b0", Name: "Offline Bench", OS: "windows"}
	const nonce = "dGVzdC1ub25jZTEyMzQ1Ng"
	if err := store.Save(storeNonce, nonce); err != nil {
		t.Fatal(err)
	}
	grant := signedOfflineGrant(t, signer, identity, nonce, "")
	path := filepath.Join(t.TempDir(), "grant.json")
	if err := os.WriteFile(path, grant, 0o600); err != nil {
		t.Fatal(err)
	}
	verdict, err := ImportOfflineGrant(path, ring, identity, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Status != StatusValid {
		t.Fatalf("grant verdict = %s (%s)", verdict.Status, verdict.Reason)
	}
	record, err := LoadStoredActivation()
	if err != nil {
		t.Fatal(err)
	}
	if record.ID != "act_offline" || record.Token != "" || !record.Offline {
		t.Fatalf("stored activation = %+v", record)
	}
}

func TestImportOfflineGrantWrongNonce(t *testing.T) {
	store := withMemoryStore(t)
	ring := testKeyring(t)
	identity := DeviceIdentity{Fingerprint: "0f1e2d3c4b5a69788796a5b4c3d2e1f00f9e8d7c6b5a4938271605f4e3d2c1b0", Name: "Offline Bench", OS: "windows"}
	if err := store.Save(storeNonce, "wrong-nonce"); err != nil {
		t.Fatal(err)
	}
	grant, err := os.ReadFile(filepath.Join(testdataRoot(t), "activation-grants", "valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "grant.json")
	if err := os.WriteFile(path, grant, 0o600); err != nil {
		t.Fatal(err)
	}
	verdict, err := ImportOfflineGrant(path, ring, identity, time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Status != StatusNonceMismatch {
		t.Fatalf("wrong nonce produced status %s, want nonce_mismatch", verdict.Status)
	}
	if len(store.values) != 1 {
		t.Fatalf("a rejected grant must not store anything: %v", store.values)
	}
}

func TestCheckUpdateVerifiesManifestAndCompares(t *testing.T) {
	withMemoryStore(t)
	ring := testKeyring(t)
	manifest, err := os.ReadFile(filepath.Join(testdataRoot(t), "release-manifests", "valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.RawQuery, "os=") || !strings.Contains(r.URL.RawQuery, "arch=") {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(manifest)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	check, err := CheckUpdate(ctx, server.Client(), server.URL, ring, "unlab", "stable", "0.4.0")
	if err != nil {
		t.Fatal(err)
	}
	if check.Manifest == nil || check.Manifest.Version != "0.5.0" {
		t.Fatalf("manifest = %v", check.Manifest)
	}
	// The manifest only ships a windows/amd64 artifact: on that platform an
	// update must be offered, on any other the client cannot act on it.
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		if !check.Available {
			t.Fatalf("0.4.0 -> %s must be an update", check.LatestVer)
		}
		if check.Artifact == nil {
			t.Fatal("the windows/amd64 artifact was not selected")
		}
	} else if check.Available || check.Artifact != nil {
		t.Fatalf("a platform without a matching artifact must not be offered an update: %+v", check)
	}
	current, err := CheckUpdate(ctx, server.Client(), server.URL, ring, "unlab", "stable", "0.5.0")
	if err != nil {
		t.Fatal(err)
	}
	if current.Available {
		t.Fatal("same version must not be an update")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.5.0", "0.4.0", 1},
		{"0.4.0", "0.5.0", -1},
		{"0.2.10", "0.2.9", 1},
		{"1.0.0", "1.0.0", 0},
		{"1.0.0-nightly.1", "1.0.0", -1},
		{"0.6.0-nightly.20261227.ab12cd3", "0.6.0", -1},
		{"not-a-version", "0.1.0", 0}, // unparseable pair: no decision
	}
	for _, item := range cases {
		if got := compareVersions(item.a, item.b); got != item.want {
			t.Fatalf("compareVersions(%q, %q) = %d, want %d", item.a, item.b, got, item.want)
		}
	}
}

func TestVersionParsesRejectNonSemVer(t *testing.T) {
	if _, err := parseVersion("0.1"); err == nil {
		t.Fatal("two-part version must not parse")
	}
	if _, err := parseVersion("01.2.3"); err == nil {
		t.Fatal("leading zeros must not parse")
	}
	if _, err := parseVersion("0.1.0+build"); err == nil {
		t.Fatal("build metadata must not parse here")
	}
	if _, err := parseVersion("0.1.0-nightly.20261227"); err != nil {
		t.Fatalf("pre-release should parse: %v", err)
	}
}

func TestStoreErrorsWhenUnavailable(t *testing.T) {
	// The adapter only asserts the seam contract: LoadToken on a missing
	// name fails instead of silently returning empty. The concrete error is
	// platform-specific (Windows Credential Manager vs the not-implemented
	// fallback off Windows).
	if _, err := LoadToken("missing-key-that-does-not-exist"); err == nil {
		t.Fatal("loading a missing credential must fail")
	}
}
