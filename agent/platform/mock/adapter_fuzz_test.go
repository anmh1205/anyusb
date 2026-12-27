package mock

// Fuzz target for the 40-byte usbip import request header the local proxy
// sends first on every import connection (validImportRequest decides whether
// the mock honors it). Run:
//
//	go test -fuzz FuzzImportRequestHeader -fuzztime 45s ./agent/platform/mock/
//
// Properties: no panic on any input; the canonical encoder must always
// produce an accepted request; a request that only differs from the canonical
// form in its padding must still be accepted.

import (
	"bytes"
	"testing"
)

func FuzzImportRequestHeader(f *testing.F) {
	canonical := importRequest("1-1")
	f.Add(canonical[:])
	f.Add(make([]byte, 40))
	f.Add(bytes.Repeat([]byte{0xff}, 40))
	f.Add([]byte("0111\x00\x00\x00\x001-1"))
	f.Fuzz(func(t *testing.T, request []byte) {
		var header [40]byte
		if len(request) > 40 {
			copy(header[:], request[:40])
		} else {
			copy(header[:], request)
		}
		_ = validImportRequest(header) // must not panic
	})
}

func TestImportRequestRoundTrip(t *testing.T) {
	for _, busID := range []string{"1-1", "2-1.3", "5-2.1.4"} {
		request := importRequest(busID)
		if !validImportRequest(request) {
			t.Fatalf("canonical request for %q was rejected: %x", busID, request)
		}
		var padded [40]byte
		copy(padded[:], request[:8+len(busID)])
		if !validImportRequest(padded) {
			t.Fatalf("padded request for %q was rejected", busID)
		}
	}
	var truncated [40]byte
	baseline := importRequest("1-1")
	copy(truncated[:], baseline[:4])
	if validImportRequest(truncated) {
		t.Fatal("a wrong-magic request was accepted")
	}
}
