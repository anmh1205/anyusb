//go:build !windows

package anylab

import "errors"

// ErrCredentialStoreUnavailable reports that the adapter cannot store tokens
// the way the contract requires on this platform: freedesktop Secret Service
// integration is not implemented yet. The adapter stays inert — it performs
// no network call and falls back to no storage — until that lands.
var ErrCredentialStoreUnavailable = errors.New("the AnyLab credential store is not implemented on this platform yet; account flows are unavailable on Linux for now")

// Save is only implemented on Windows for now.
func (systemStore) Save(name, value string) error {
	return ErrCredentialStoreUnavailable
}

// Load is only implemented on Windows for now.
func (systemStore) Load(name string) (string, error) {
	return "", ErrCredentialStoreUnavailable
}

// Delete is only implemented on Windows for now.
func (systemStore) Delete(name string) error {
	return ErrCredentialStoreUnavailable
}

// systemStore is the production backing; unavailable off Windows for now.
type systemStore struct{}
