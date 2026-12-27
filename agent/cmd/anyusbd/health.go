package main

import (
	"context"
	"io"
	"log"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
)

// doctorSource is the slice of platform.Adapter healthLoop needs; a narrow
// interface keeps the loop testable without a full adapter stub.
type doctorSource interface {
	Doctor(context.Context) []platform.Check
}

// healthLoop records the adapter's doctor verdict in the service log on
// every change: a fresh log line shows the current state after each tick's
// first pass, and later lines only appear when a check flips, so the log
// gives operators a history of failures (for example the Tailscale adapter
// losing its address) without spamming every interval. Optional checks are
// never logged; they are convenience notes, not service health.
func healthLoop(ctx context.Context, adapter doctorSource, interval time.Duration, output io.Writer) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	logger := log.New(output, "", log.LstdFlags)
	previous := make(map[string]bool, 8)
	for {
		checks := adapter.Doctor(ctx)
		for _, check := range checks {
			if check.Optional {
				continue
			}
			was, seen := previous[check.Name]
			if seen && was == check.OK {
				continue
			}
			previous[check.Name] = check.OK
			if check.OK {
				logger.Printf("health: %s OK (%s)", check.Name, check.Detail)
			} else {
				logger.Printf("health: %s FAIL (%s)", check.Name, check.Detail)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
