//go:build windows

package anylab

// The adapter stores tokens and the device token in the operating system
// credential store (contract section 02, binding for CLI/desktop adapters).
// On Windows that is Credential Manager, reached through plain syscalls so
// the adapter adds no new module dependency.

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credentialTypeGeneric  = 1
	credentialPersistLocal = 2
)

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWrite  = advapi32.NewProc("CredWriteW")
	procCredRead   = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

type credential struct {
	flags       uint32
	typ         uint32
	targetName  *uint16
	comment     *uint16
	lastWritten windows.Filetime
	blobSize    uint32
	blob        *byte
	persist     uint32
	attrCount   uint32
	attributes  uintptr
	targetAlias *uint16
	userName    *uint16
}

func utf16Ptr(s string) (*uint16, error) {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Save stores one credential value under the given target name.
func (systemStore) Save(name, value string) error {
	target, err := utf16Ptr(name)
	if err != nil {
		return fmt.Errorf("credential name %q: %w", name, err)
	}
	user, err := utf16Ptr("anylab")
	if err != nil {
		return err
	}
	blob := []byte(value)
	entry := credential{
		typ:        credentialTypeGeneric,
		targetName: target,
		userName:   user,
		persist:    credentialPersistLocal,
		blobSize:   uint32(len(blob)),
	}
	if len(blob) > 0 {
		entry.blob = &blob[0]
	}
	ret, _, _ := procCredWrite.Call(uintptr(unsafe.Pointer(&entry)), 0)
	if ret == 0 {
		return fmt.Errorf("credential store: CredWriteW failed: %w", windows.GetLastError())
	}
	return nil
}

// Load reads one credential value; errors with ErrNotFound when absent.
func (systemStore) Load(name string) (string, error) {
	target, err := utf16Ptr(name)
	if err != nil {
		return "", fmt.Errorf("credential name %q: %w", name, err)
	}
	var cred *credential
	ret, _, _ := procCredRead.Call(uintptr(unsafe.Pointer(target)), credentialTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if ret == 0 {
		lastErr := windows.GetLastError()
		if lastErr == windows.ERROR_NOT_FOUND {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("credential store: CredReadW failed: %w", lastErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	value := make([]byte, cred.blobSize)
	if cred.blobSize > 0 {
		copy(value, unsafe.Slice(cred.blob, cred.blobSize))
	}
	return string(value), nil
}

// Delete removes one credential; missing credentials are fine.
func (systemStore) Delete(name string) error {
	target, err := utf16Ptr(name)
	if err != nil {
		return fmt.Errorf("credential name %q: %w", name, err)
	}
	ret, _, _ := procCredDelete.Call(uintptr(unsafe.Pointer(target)), credentialTypeGeneric, 0)
	if ret == 0 {
		lastErr := windows.GetLastError()
		if lastErr == windows.ERROR_NOT_FOUND {
			return nil
		}
		return fmt.Errorf("credential store: CredDeleteW failed: %w", lastErr)
	}
	return nil
}

// systemStore is the production backing: Windows Credential Manager.
type systemStore struct{}
