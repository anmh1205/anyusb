package anylab

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"sync"
)

// PublicKeyEntry mirrors the contract key file shape ({ key_id, public_key }),
// the same as files under testdata/keys/ and GET /v1/keys.
type PublicKeyEntry struct {
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
}

// Keyring holds embedded verification keys. Clients build it from constants
// compiled into the product; keys are never fetched at runtime.
type Keyring struct {
	mu    sync.RWMutex
	keys  map[string]ed25519.PublicKey
	order []string
}

// NewKeyring builds a keyring from public key entries.
func NewKeyring(entries []PublicKeyEntry) (*Keyring, error) {
	ring := &Keyring{keys: make(map[string]ed25519.PublicKey, len(entries))}
	for _, entry := range entries {
		if err := ring.Add(entry); err != nil {
			return nil, err
		}
	}
	return ring, nil
}

// MustKeyring panics on malformed entries; for package-level test setups.
func MustKeyring(entries []PublicKeyEntry) *Keyring {
	ring, err := NewKeyring(entries)
	if err != nil {
		panic(err)
	}
	return ring
}

// Add registers one public key. Raw keys are 32 bytes, base64 (RFC 4648).
func (k *Keyring) Add(entry PublicKeyEntry) error {
	raw, err := base64.StdEncoding.DecodeString(entry.PublicKey)
	if err != nil {
		return fmt.Errorf("key %s: %w", entry.KeyID, err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return fmt.Errorf("key %s: expected 32 raw Ed25519 bytes, got %d", entry.KeyID, len(raw))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, exists := k.keys[entry.KeyID]; !exists {
		k.order = append(k.order, entry.KeyID)
	}
	k.keys[entry.KeyID] = ed25519.PublicKey(raw)
	return nil
}

// Has reports whether the keyring can verify with keyID.
func (k *Keyring) Has(keyID string) bool {
	k.mu.RLock()
	defer k.mu.RUnlock()
	_, ok := k.keys[keyID]
	return ok
}

// Verify checks an Ed25519 signature under keyID.
func (k *Keyring) Verify(keyID string, data, signature []byte) bool {
	k.mu.RLock()
	key, ok := k.keys[keyID]
	k.mu.RUnlock()
	if !ok || len(signature) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(key, data, signature)
}

// TestKeyID is reserved for contract test vectors; production code must
// refuse it outside tests (see contract section 03).
const TestKeyID = "anylab-test-1"
