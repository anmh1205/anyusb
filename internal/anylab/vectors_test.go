package anylab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testdataRoot points at the vector copy vendored with this adapter.
func testdataRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("testdata not found at %s", root)
	}
	return root
}

func loadVectorIndex(t *testing.T) (root string, index vectorIndex, keyring *Keyring) {
	t.Helper()
	root = testdataRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	if index.Schema != "anylab.vectors/v1" {
		t.Fatalf("unexpected vectors schema %q", index.Schema)
	}
	var entries []PublicKeyEntry
	for _, keyFile := range index.Keyring {
		keyRaw, err := os.ReadFile(filepath.Join(root, keyFile))
		if err != nil {
			t.Fatal(err)
		}
		var entry PublicKeyEntry
		if err := json.Unmarshal(keyRaw, &entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	keyring, err = NewKeyring(entries)
	if err != nil {
		t.Fatal(err)
	}
	return root, index, keyring
}

type vectorIndex struct {
	Schema         string            `json:"schema"`
	Keyring        []string          `json:"keyring"`
	ReferenceTimes map[string]string `json:"reference_times"`
	Cases          []vectorCase      `json:"cases"`
}

type vectorCase struct {
	ID                  string `json:"id"`
	Kind                string `json:"kind"`
	File                string `json:"file"`
	At                  string `json:"at"`
	Expect              string `json:"expect"`
	ExpectedNonce       string `json:"expected_nonce,omitempty"`
	ExpectedFingerprint string `json:"expected_fingerprint,omitempty"`
	ArtifactFile        string `json:"artifact_file,omitempty"`
}

func (v vectorIndex) at(name string) time.Time {
	parsed, err := time.Parse(time.RFC3339, v.ReferenceTimes[name])
	if err != nil {
		panic(err)
	}
	return parsed
}

// TestVectors runs every shared vector through the Go SDK. The committed
// vectors were signed by the TypeScript generator, so this is also the
// cross-implementation proof that both canonical forms agree byte for byte.
func TestVectors(t *testing.T) {
	root, index, keyring := loadVectorIndex(t)
	for _, vector := range index.Cases {
		vector := vector
		t.Run(vector.ID, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(vector.File)))
			if err != nil {
				t.Fatal(err)
			}
			now := index.at(vector.At)
			switch vector.Kind {
			case "license":
				verdict := VerifyLicense(raw, keyring, now)
				if verdict.Status != vector.Expect {
					t.Fatalf("expected %s, got %s (%s)", vector.Expect, verdict.Status, verdict.Reason)
				}
			case "activation_grant":
				verdict := VerifyActivationGrant(raw, keyring, GrantOptions{
					Now:                 now,
					ExpectedNonce:       vector.ExpectedNonce,
					ExpectedFingerprint: vector.ExpectedFingerprint,
				})
				if verdict.Status != vector.Expect {
					t.Fatalf("expected %s, got %s (%s)", vector.Expect, verdict.Status, verdict.Reason)
				}
			case "release_manifest":
				verdict := VerifyReleaseManifest(raw, keyring)
				if verdict.Status != vector.Expect {
					t.Fatalf("expected %s, got %s (%s)", vector.Expect, verdict.Status, verdict.Reason)
				}
				if verdict.Status == StatusValid {
					artifactPath := filepath.Join(root, filepath.FromSlash(vector.ArtifactFile))
					data, err := os.ReadFile(artifactPath)
					if err != nil {
						t.Fatal(err)
					}
					ok, reason := VerifyArtifact(verdict.Release.Artifacts[0], data, keyring)
					if !ok {
						t.Fatalf("artifact verification failed: %s", reason)
					}
				}
			default:
				t.Fatalf("unknown vector kind %q", vector.Kind)
			}
		})
	}
}
