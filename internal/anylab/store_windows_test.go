//go:build windows

package anylab

// These tests exercise the real Windows Credential Manager path: the memory
// store used by the flow tests cannot catch a broken Win32 error mapping.
// Every credential name is unique and removed on cleanup so the user's own
// AnyUSB credentials are never touched.

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func testCredentialName(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("AnyLab anyusb test %d %d", os.Getpid(), time.Now().UnixNano())
}

func TestSystemStoreMissingCredentialIsNotFound(t *testing.T) {
	store := systemStore{}
	name := testCredentialName(t)
	if _, err := store.Load(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load(missing) error = %v, want ErrNotFound", err)
	}
	if err := store.Delete(name); err != nil {
		t.Fatalf("Delete(missing) error = %v, want nil", err)
	}
}

func TestSystemStoreRoundTrip(t *testing.T) {
	store := systemStore{}
	name := testCredentialName(t)
	t.Cleanup(func() { _ = store.Delete(name) })

	if err := store.Save(name, "value-1"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Load(name)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != "value-1" {
		t.Fatalf("Load = %q, want %q", got, "value-1")
	}
	if err := store.Save(name, "value-2"); err != nil {
		t.Fatalf("Save overwrite: %v", err)
	}
	got, err = store.Load(name)
	if err != nil || got != "value-2" {
		t.Fatalf("Load after overwrite = (%q, %v), want value-2", got, err)
	}
	if err := store.Delete(name); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Load(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load after Delete error = %v, want ErrNotFound", err)
	}
}
