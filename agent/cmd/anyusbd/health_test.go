package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
)

type healthAdapter struct {
	results [][]platform.Check
	mu      sync.Mutex
	calls   int
}

func (adapter *healthAdapter) Doctor(context.Context) []platform.Check {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	index := adapter.calls
	if index >= len(adapter.results) {
		index = len(adapter.results) - 1
	}
	adapter.calls++
	return adapter.results[index]
}

func (adapter *healthAdapter) passCount() int {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	return adapter.calls
}

func (adapter *healthAdapter) run(interval time.Duration, passes int) string {
	var log strings.Builder
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		healthLoop(ctx, adapter, interval, &log)
		close(done)
	}()
	deadline := time.After(5 * time.Second)
	for adapter.passCount() < passes {
		select {
		case <-done:
			return log.String()
		case <-deadline:
			cancel()
			<-done
			return log.String()
		}
	}
	cancel()
	<-done
	return log.String()
}

func TestHealthLoopLogsOnlyChanges(t *testing.T) {
	adapter := &healthAdapter{results: [][]platform.Check{
		{
			{Name: "usbipd", OK: true, Detail: "running"},
			{Name: "Tailscale address", OK: true, Detail: "ready"},
			{Name: "stlink profile", OK: true, Optional: true, Detail: "optional"},
		},
		{
			{Name: "usbipd", OK: true, Detail: "running"},
			{Name: "Tailscale address", OK: false, Detail: "APIPA only"},
			{Name: "stlink profile", OK: true, Optional: true, Detail: "optional"},
		},
		{
			{Name: "usbipd", OK: true, Detail: "running"},
			{Name: "Tailscale address", OK: false, Detail: "APIPA only"},
			{Name: "stlink profile", OK: true, Optional: true, Detail: "optional"},
		},
	}}
	log := adapter.run(30*time.Millisecond, 4)
	if !strings.Contains(log, "health: usbipd OK (running)") {
		t.Fatalf("missing first-pass OK line:\n%s", log)
	}
	if !strings.Contains(log, "health: Tailscale address OK (ready)") {
		t.Fatalf("missing Tailscale OK line:\n%s", log)
	}
	if !strings.Contains(log, "health: Tailscale address FAIL (APIPA only)") {
		t.Fatalf("missing FAIL transition:\n%s", log)
	}
	if strings.Contains(log, "stlink profile") {
		t.Fatalf("optional check must not be logged:\n%s", log)
	}
	if strings.Count(log, "Tailscale address FAIL") != 1 {
		t.Fatalf("unchanged state must not be logged again:\n%s", log)
	}
}
