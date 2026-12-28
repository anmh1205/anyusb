//go:build windows

package platform

import (
	"slices"
	"testing"
)

func TestVendorSoftwareNameMatching(t *testing.T) {
	cases := map[string]string{
		"Logitech G HUB":             VendorSoftwareLogitechGHUB,
		"Logitech G HUB 2026.6":      VendorSoftwareLogitechGHUB,
		"Logi Options+":              VendorSoftwareLogiOptionsPlus,
		"Logitech Gaming Software":   VendorSoftwareLogitechGamingSoftware,
		"Logitech SetPoint":          VendorSoftwareLogitechSetPoint,
		"Some Unrelated Application": "",
	}
	for displayName, want := range cases {
		if got := matchVendorSoftware(displayName); got != want {
			t.Errorf("matchVendorSoftware(%q) = %q, want %q", displayName, got, want)
		}
	}
}

func TestVendorProcessMatching(t *testing.T) {
	cases := map[string]string{
		"lghub.exe":                 VendorSoftwareLogitechGHUB,
		"LGHUB_AGENT.EXE":           VendorSoftwareLogitechGHUB,
		"lghub_updater.exe":         VendorSoftwareLogitechGHUB,
		"logioptionsplus_agent.exe": VendorSoftwareLogiOptionsPlus,
		"LCore.exe":                 VendorSoftwareLogitechGamingSoftware,
		"SetPoint.exe":              VendorSoftwareLogitechSetPoint,
		"notepad.exe":               "",
	}
	for exe, want := range cases {
		if got := matchVendorProcess(exe); got != want {
			t.Errorf("matchVendorProcess(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestDetectVendorSoftwareReturnsSortedUnique(t *testing.T) {
	values := detectVendorSoftware(t.Context())
	if !slices.IsSorted(values) {
		t.Fatalf("detected vendor software is not sorted: %v", values)
	}
	for index := 1; index < len(values); index++ {
		if values[index] == values[index-1] {
			t.Fatalf("detected vendor software has duplicates: %v", values)
		}
	}
}
