//go:build windows

package platform

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const vendorSoftwareCacheTTL = 15 * time.Second

var vendorSoftwareCache struct {
	mu     sync.Mutex
	at     time.Time
	values []string
}

var vendorProcessNames = map[string]string{
	"lghub.exe":                 VendorSoftwareLogitechGHUB,
	"lghub_agent.exe":           VendorSoftwareLogitechGHUB,
	"lghub_updater.exe":         VendorSoftwareLogitechGHUB,
	"lghub_system_tray.exe":     VendorSoftwareLogitechGHUB,
	"logioptionsplus_agent.exe": VendorSoftwareLogiOptionsPlus,
	"logioptionsplus.exe":       VendorSoftwareLogiOptionsPlus,
	"lcore.exe":                 VendorSoftwareLogitechGamingSoftware,
	"setpoint.exe":              VendorSoftwareLogitechSetPoint,
}

var vendorDisplayNames = []struct {
	needle string
	name   string
}{
	{"logitech g hub", VendorSoftwareLogitechGHUB},
	{"logi options+", VendorSoftwareLogiOptionsPlus},
	{"logitech gaming software", VendorSoftwareLogitechGamingSoftware},
	{"logitech setpoint", VendorSoftwareLogitechSetPoint},
}

var vendorUninstallRoots = []struct {
	root registry.Key
	path string
}{
	{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
}

// DetectVendorSoftware returns the canonical names of vendor software that
// can claim a HID device, detected from running processes, installed programs
// and the G HUB updater service. Results are cached briefly because doctor
// and probe can be called back to back.
func DetectVendorSoftware(ctx context.Context) []string {
	if ctx.Err() != nil {
		return nil
	}
	vendorSoftwareCache.mu.Lock()
	defer vendorSoftwareCache.mu.Unlock()
	if !vendorSoftwareCache.at.IsZero() && time.Since(vendorSoftwareCache.at) < vendorSoftwareCacheTTL {
		return slices.Clone(vendorSoftwareCache.values)
	}
	values := detectVendorSoftware(ctx)
	vendorSoftwareCache.at, vendorSoftwareCache.values = time.Now(), values
	return slices.Clone(values)
}

func detectVendorSoftware(ctx context.Context) []string {
	found := make(map[string]bool)
	for _, name := range runningVendorProcesses() {
		found[name] = true
	}
	for _, name := range installedVendorSoftware() {
		found[name] = true
	}
	if ctx.Err() != nil {
		return nil
	}
	values := make([]string, 0, len(found))
	for name := range found {
		values = append(values, name)
	}
	slices.Sort(values)
	return values
}

func runningVendorProcesses() []string {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil
	}
	var found []string
	for {
		if name := matchVendorProcess(windows.UTF16ToString(entry.ExeFile[:])); name != "" && !slices.Contains(found, name) {
			found = append(found, name)
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}
	return found
}

func matchVendorProcess(exe string) string {
	return vendorProcessNames[strings.ToLower(strings.TrimSpace(exe))]
}

func matchVendorSoftware(displayName string) string {
	lower := strings.ToLower(displayName)
	for _, item := range vendorDisplayNames {
		if strings.Contains(lower, item.needle) {
			return item.name
		}
	}
	return ""
}

func installedVendorSoftware() []string {
	var found []string
	for _, root := range vendorUninstallRoots {
		key, err := registry.OpenKey(root.root, root.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, err := key.ReadSubKeyNames(-1)
		key.Close()
		if err != nil {
			continue
		}
		for _, subkey := range names {
			entry, err := registry.OpenKey(root.root, root.path+`\`+subkey, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			displayName, _, err := entry.GetStringValue("DisplayName")
			entry.Close()
			if err != nil {
				continue
			}
			if name := matchVendorSoftware(displayName); name != "" && !slices.Contains(found, name) {
				found = append(found, name)
			}
		}
	}
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\LGHUBUpdaterService`, registry.QUERY_VALUE); err == nil {
		key.Close()
		if !slices.Contains(found, VendorSoftwareLogitechGHUB) {
			found = append(found, VendorSoftwareLogitechGHUB)
		}
	}
	return found
}
