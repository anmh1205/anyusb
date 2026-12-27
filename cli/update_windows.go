//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func currentIsElevated() (bool, error) {
	return windows.GetCurrentProcessToken().IsElevated(), nil
}

// stopService stops the service (waiting for Stopped, tolerating the
// pending-stop state) so the running binary can be replaced.
func stopService(ctx context.Context, name string) error {
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(name)
	if err != nil {
		return fmt.Errorf("open service %s: %w", name, err)
	}
	defer service.Close()

	status, err := service.Query()
	if err != nil {
		return fmt.Errorf("query service %s: %w", name, err)
	}
	if status.State == svc.Stopped {
		return nil
	}
	if _, err := service.Control(svc.Stop); err != nil {
		return fmt.Errorf("stop service %s: %w", name, err)
	}
	return waitForState(ctx, service, svc.Stopped, 40*time.Second)
}

// startService starts the service and waits for Running.
func startService(ctx context.Context, name string) error {
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(name)
	if err != nil {
		return fmt.Errorf("open service %s: %w", name, err)
	}
	defer service.Close()

	if err := service.Start(); err != nil {
		return fmt.Errorf("start service %s: %w", name, err)
	}
	return waitForState(ctx, service, svc.Running, 30*time.Second)
}

// isReplaceLockedFile reports whether err is Windows' sharing violation on a
// running executable image.
func isReplaceLockedFile(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}

func waitForState(ctx context.Context, service *mgr.Service, want svc.State, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		status, err := service.Query()
		if err != nil {
			return fmt.Errorf("query service state: %w", err)
		}
		if status.State == want {
			return nil
		}
		if status.State == svc.Stopped && want != svc.Stopped {
			return fmt.Errorf("service stopped instead of reaching state %d", want)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service did not reach state %d within %s (now %d)", want, limit, status.State)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
}
