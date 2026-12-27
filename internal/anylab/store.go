package anylab

import "errors"

// The adapter's token storage seam. Production uses the operating system
// credential store (store_windows.go / store_other.go); tests swap in a
// memory store so nothing ever touches the real credential store.

/** Error values the store returns. */
var ErrNotFound = errors.New("credential not found")

// TokenStore persists named credential values.
type TokenStore interface {
	Save(name, value string) error
	Load(name string) (string, error)
	Delete(name string) error
}

// Store is the adapter's active store. The system credential store backs it
// in production.
var Store TokenStore = systemStore{}

func SaveToken(name, value string) error {
	return Store.Save(name, value)
}

func LoadToken(name string) (string, error) {
	return Store.Load(name)
}

func DeleteToken(name string) error {
	return Store.Delete(name)
}
