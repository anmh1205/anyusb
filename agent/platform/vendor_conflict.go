package platform

import (
	"fmt"
	"slices"
	"strings"
)

const (
	VendorSoftwareLogitechGHUB           = "Logitech G HUB"
	VendorSoftwareLogiOptionsPlus        = "Logi Options+"
	VendorSoftwareLogitechGamingSoftware = "Logitech Gaming Software"
	VendorSoftwareLogitechSetPoint       = "Logitech SetPoint"
)

type vendorConflictRule struct {
	VendorID string
	Vendor   string
	Software []string
	Advice   string
}

// vendorConflictRules lists vendor IDs whose host software can claim a HID
// device and leave its interrupt endpoint unpolled. MouseBridge documents the
// Logitech + G HUB case: the vendor driver claims the device, its vendor
// requests go unanswered, and the endpoint is never polled.
var vendorConflictRules = []vendorConflictRule{
	{
		VendorID: "046d",
		Vendor:   "Logitech",
		Software: []string{
			VendorSoftwareLogitechGHUB,
			VendorSoftwareLogiOptionsPlus,
			VendorSoftwareLogitechGamingSoftware,
			VendorSoftwareLogitechSetPoint,
		},
		Advice: "close or stop the vendor software before attaching, or test with a device that does not use a vendor-software-controlled VID/PID",
	},
}

func deviceHasProfile(device Device, profile string) bool {
	if slices.Contains(device.Profiles, profile) {
		return true
	}
	for _, function := range device.Functions {
		if function.Kind == profile {
			return true
		}
	}
	return false
}

// VendorConflictWarnings returns one warning per device whose vendor has
// known host software active on this machine. It is advisory: the device can
// still enumerate, but the vendor driver may prevent its HID endpoint from
// being polled.
func VendorConflictWarnings(device Device, activeSoftware []string) []string {
	var warnings []string
	for _, rule := range vendorConflictRules {
		if !strings.EqualFold(strings.TrimSpace(device.VendorID), rule.VendorID) || !deviceHasProfile(device, "hid") {
			continue
		}
		var matched []string
		for _, software := range activeSoftware {
			if slices.Contains(rule.Software, software) && !slices.Contains(matched, software) {
				matched = append(matched, software)
			}
		}
		if len(matched) == 0 {
			continue
		}
		id := rule.VendorID
		if device.ProductID != "" {
			id += ":" + strings.ToLower(device.ProductID)
		}
		label := strings.TrimSpace(device.Manufacturer + " " + device.Product)
		if label == "" {
			label = rule.Vendor + " HID device"
		}
		warnings = append(warnings, fmt.Sprintf("%s (%s) with %s detected on this host: vendor software can claim the device and leave its HID endpoint unpolled; %s",
			label, id, strings.Join(matched, ", "), rule.Advice))
	}
	return warnings
}

// VendorConflictCheck reports known vendor-software conflicts as an optional
// doctor check: it never fails the mandatory doctor verdict.
func VendorConflictCheck(devices []Device, activeSoftware []string) Check {
	check := Check{Name: "vendor driver conflict", OK: true, Optional: true}
	var warnings []string
	for _, device := range devices {
		warnings = append(warnings, VendorConflictWarnings(device, activeSoftware)...)
	}
	if len(warnings) > 0 {
		check.OK = false
		check.Detail = strings.Join(warnings, "; ")
		return check
	}
	if len(activeSoftware) > 0 {
		check.Detail = strings.Join(activeSoftware, ", ") + " detected; no matching vendor HID device is currently present"
		return check
	}
	check.Detail = "no known vendor-software conflict detected"
	return check
}
