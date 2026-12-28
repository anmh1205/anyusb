//go:build !windows

package platform

import "context"

// DetectVendorSoftware reports vendor software that can claim a HID device.
// The known conflict (Logitech G HUB and friends) is Windows software, so
// other platforms report none.
func DetectVendorSoftware(context.Context) []string { return nil }
