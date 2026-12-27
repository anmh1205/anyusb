//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
)

func currentIsElevated() (bool, error) {
	return os.Geteuid() == 0, nil
}

// stopService, startService, and isReplaceLockedFile are only reachable on
// Windows; keep stubs so the CLI cross-compiles for every supported target.
func stopService(ctx context.Context, name string) error {
	return errors.New("service control is Windows-only; use systemctl on Linux")
}

func startService(ctx context.Context, name string) error {
	return errors.New("service control is Windows-only; use systemctl on Linux")
}

func isReplaceLockedFile(err error) bool {
	return false
}
