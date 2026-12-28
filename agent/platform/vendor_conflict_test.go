package platform

import (
	"strings"
	"testing"
)

func TestVendorConflictWarnings(t *testing.T) {
	logitechHID := Device{
		VendorID: "046d", ProductID: "C52B", Manufacturer: "Logitech", Product: "USB Receiver",
		Profiles: []string{"hid", "input"},
	}
	warnings := VendorConflictWarnings(logitechHID, []string{VendorSoftwareLogitechGHUB})
	if len(warnings) != 1 || !strings.Contains(warnings[0], "Logitech G HUB") ||
		!strings.Contains(warnings[0], "046d:c52b") || !strings.Contains(warnings[0], "unpolled") {
		t.Fatalf("Logitech HID warning = %v", warnings)
	}
	if got := VendorConflictWarnings(logitechHID, []string{VendorSoftwareLogiOptionsPlus}); len(got) != 1 || !strings.Contains(got[0], "Logi Options+") {
		t.Fatalf("Logi Options+ warning = %v", got)
	}
	if got := VendorConflictWarnings(logitechHID, nil); len(got) != 0 {
		t.Fatalf("warning without active software = %v", got)
	}
	webcam := Device{VendorID: "046d", ProductID: "0825", Profiles: []string{"video"}}
	if got := VendorConflictWarnings(webcam, []string{VendorSoftwareLogitechGHUB}); len(got) != 0 {
		t.Fatalf("non-HID Logitech warning = %v", got)
	}
	otherHID := Device{VendorID: "05ac", ProductID: "0256", Profiles: []string{"hid"}}
	if got := VendorConflictWarnings(otherHID, []string{VendorSoftwareLogitechGHUB}); len(got) != 0 {
		t.Fatalf("non-Logitech HID warning = %v", got)
	}
	functionOnly := Device{VendorID: "046d", ProductID: "c52b", Functions: []USBFunction{{Kind: "hid"}}}
	if got := VendorConflictWarnings(functionOnly, []string{VendorSoftwareLogitechGHUB}); len(got) != 1 {
		t.Fatalf("function-only HID warning = %v", got)
	}
}

func TestVendorConflictCheck(t *testing.T) {
	device := Device{VendorID: "046d", ProductID: "c52b", Manufacturer: "Logitech", Product: "USB Receiver", Profiles: []string{"hid"}}
	conflict := VendorConflictCheck([]Device{device}, []string{VendorSoftwareLogitechGHUB})
	if conflict.OK || !conflict.Optional || conflict.Name != "vendor driver conflict" || !strings.Contains(conflict.Detail, "Logitech G HUB") {
		t.Fatalf("conflict check = %+v", conflict)
	}
	clean := VendorConflictCheck([]Device{device}, nil)
	if !clean.OK || !clean.Optional || !strings.Contains(clean.Detail, "no known vendor-software conflict") {
		t.Fatalf("clean check = %+v", clean)
	}
	softwareOnly := VendorConflictCheck(nil, []string{VendorSoftwareLogitechGHUB})
	if !softwareOnly.OK || !softwareOnly.Optional || !strings.Contains(softwareOnly.Detail, "no matching vendor HID device") {
		t.Fatalf("software-only check = %+v", softwareOnly)
	}
}
