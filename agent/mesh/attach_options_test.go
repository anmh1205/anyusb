package mesh

import (
	"context"
	"testing"

	"github.com/anmh1205/anyusb/agent/platform"
)

type optionsTestAdapter struct {
	*testAdapter
	got    platform.AttachOptions
	called bool
}

func (a *optionsTestAdapter) AttachWithOptions(_ context.Context, _, busID string, options platform.AttachOptions) (platform.Import, error) {
	a.got, a.called = options, true
	return platform.Import{Port: 2, State: "attached", RemoteBusID: busID}, nil
}

type plainAttachTestAdapter struct {
	*testAdapter
	called bool
}

func (a *plainAttachTestAdapter) Attach(_ context.Context, _, busID string) (platform.Import, error) {
	a.called = true
	return platform.Import{Port: 3, State: "attached", RemoteBusID: busID}, nil
}

func TestAttachOptionsUseLowLatencyForHID(t *testing.T) {
	if got := attachOptionsFor(nil); got.ReceiveMode != "" {
		t.Fatalf("nil device options = %+v", got)
	}
	if got := attachOptionsFor(&platform.Device{Profiles: []string{"serial"}}); got.ReceiveMode != "" {
		t.Fatalf("serial device options = %+v", got)
	}
	for _, profiles := range [][]string{{"hid"}, {"hid", "input"}, {"serial", "hid"}} {
		if got := attachOptionsFor(&platform.Device{Profiles: profiles}); got.ReceiveMode != platform.ReceiveModeLowLatency {
			t.Fatalf("HID device %v options = %+v, want low-latency", profiles, got)
		}
	}
}

func TestAttachImportPassesOptionsToCapableAdapter(t *testing.T) {
	options := platform.AttachOptions{ReceiveMode: platform.ReceiveModeLowLatency}
	capable := &optionsTestAdapter{testAdapter: &testAdapter{}}
	imported, err := attachImport(t.Context(), capable, "127.0.0.1:3240", "1-4", options)
	if err != nil || !capable.called || capable.got != options || imported.Port != 2 {
		t.Fatalf("capable adapter import = %+v, %v, called=%v, options=%+v", imported, err, capable.called, capable.got)
	}
	plain := &plainAttachTestAdapter{testAdapter: &testAdapter{}}
	imported, err = attachImport(t.Context(), plain, "127.0.0.1:3240", "1-4", options)
	if err != nil || !plain.called || imported.Port != 3 {
		t.Fatalf("plain adapter import = %+v, %v, called=%v", imported, err, plain.called)
	}
}
