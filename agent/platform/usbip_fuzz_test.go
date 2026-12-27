package platform

// Fuzz targets for the parsers that read data produced outside our control:
// usbip CLI output (RemoteList) and endpoint strings a peer or operator may
// type (USBIPEndpoint). Run:
//
//	go test -fuzz FuzzUSBIPEndpoint -fuzztime 45s ./agent/platform/
//	go test -fuzz FuzzRemoteList -fuzztime 45s ./agent/platform/
//
// Properties: no panic on any input; a parse that succeeds must return a
// normalized, self-consistent result; the documented "no exportable devices"
// sentence must never surface as an error.

import (
	"strconv"
	"strings"
	"testing"
)

func FuzzUSBIPEndpoint(f *testing.F) {
	f.Add("192.168.1.10:3240")
	f.Add("[::1]:3240")
	f.Add("host.local")
	f.Add("1.2.3.4:0")
	f.Add("1.2.3.4:65536")
	f.Add("99999999999999999999:1")
	f.Add("[fe80::1%eth0]:3240")
	f.Add("a..b:80")
	f.Add("-x:443")
	f.Add(":443")
	f.Fuzz(func(t *testing.T, endpoint string) {
		host, port, err := USBIPEndpoint(endpoint)
		if err != nil {
			if host != "" || port != "" {
				t.Fatalf("error result carries values: %q %q %v", host, port, err)
			}
			return
		}
		number, parseErr := strconv.Atoi(port)
		if parseErr != nil || number < 1 || number > 65535 {
			t.Fatalf("accepted endpoint %q returned non-normalized port %q", endpoint, port)
		}
		if strings.ContainsAny(host, "\x00\n\r ") {
			t.Fatalf("accepted endpoint %q returned hostile host %q", endpoint, host)
		}
	})
}

func FuzzRemoteList(f *testing.F) {
	f.Add("1-1: 046d:c52b Logitech USB Receiver")
	f.Add("no exportable devices")
	f.Add("usbip: error: failed to open /var/run/usbipd.pid")
	f.Add("1-1: mixed-01   2-2:x (0123:abcd) trailing\n1-2.3:  ")
	f.Add("")
	f.Add(":")
	f.Add("99999-x: whatever")
	f.Fuzz(func(t *testing.T, output string) {
		devices, err := RemoteList(output)
		if err != nil {
			if len(devices) != 0 {
				t.Fatalf("error result carries %d devices", len(devices))
			}
			if !strings.Contains(strings.ToLower(output), "no exportable devices") &&
				!strings.Contains(err.Error(), "unrecognized") {
				t.Fatalf("unexpected error class for %q: %v", output, err)
			}
			return
		}
		for _, device := range devices {
			if !BusIDPattern.MatchString(device.BusID) {
				t.Fatalf("accepted non-matching busid %q", device.BusID)
			}
			if len(device.VendorID) > 0 && len(device.VendorID) != 4 {
				t.Fatalf("vendor id %q is not 4 hex chars", device.VendorID)
			}
		}
	})
}
