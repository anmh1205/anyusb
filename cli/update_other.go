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

// restartService is only reachable on Windows; keep a stub so the CLI
// cross-compiles for every supported target.
func restartService(ctx context.Context, name string) error {
	return errors.New("service control is Windows-only; use systemctl on Linux")
}
