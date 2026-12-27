package windows

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anmh1205/anyusb/agent/platform"
)

func TestWin2PortInventory(t *testing.T) {
	out := "Imported USB devices\r\n====================\r\n" +
		"Port 03: device in use at Full Speed\r\n" +
		"         Espressif : USB JTAG/serial debug unit (303a:1001)\r\n" +
		"           -> usbip://127.0.0.1:53321/1-4.2\r\n" +
		"           -> remote bus/dev: 001/003\r\n"
	imports, err := parseImports(out)
	if err != nil || len(imports) != 1 || imports[0].Port != 3 || imports[0].RemoteBusID != "1-4.2" || imports[0].RemotePort != "53321" {
		t.Fatalf("Win2 inventory = %+v, %v", imports, err)
	}
	mapImportCOM(imports, []pnpDevice{
		{Port: "COM8", InstanceID: `USB\VID_303A&PID_1001&MI_00\1`, Virtual: true},
		{Port: "COM9", InstanceID: `USB\VID_303A&PID_1001&MI_00\2`},
	})
	if len(imports[0].SerialPorts) != 1 || imports[0].SerialPorts[0] != "COM8" {
		t.Fatalf("serial mapping = %v", imports[0].SerialPorts)
	}
	if empty, err := parseImports(""); err != nil || len(empty) > 0 {
		t.Fatalf("empty imports = %v, %v", empty, err)
	}
	if _, err := parseImports("Imported USB devices\r\nPort 03 device in use\r\n"); err == nil {
		t.Fatal("malformed Win2 port header was accepted")
	}
}

func TestWin2COMMappingUsesVirtualHubPortForIdenticalDevices(t *testing.T) {
	imports := []platform.Import{
		{Port: 3, Name: "Espressif : USB JTAG/serial debug unit (303a:1001)"},
		{Port: 4, Name: "Espressif : USB JTAG/serial debug unit (303a:1001)"},
	}
	mapImportCOM(imports, []pnpDevice{
		{Port: "COM11", InstanceID: `USB\VID_303A&PID_1001&MI_00\A`, Virtual: true, VirtualPort: 4},
		{Port: "COM8", InstanceID: `USB\VID_303A&PID_1001&MI_00\B`, Virtual: true, VirtualPort: 3},
	})
	if len(imports[0].SerialPorts) != 1 || imports[0].SerialPorts[0] != "COM8" {
		t.Fatalf("port 3 serial mapping = %v", imports[0].SerialPorts)
	}
	if len(imports[1].SerialPorts) != 1 || imports[1].SerialPorts[0] != "COM11" {
		t.Fatalf("port 4 serial mapping = %v", imports[1].SerialPorts)
	}
}

func TestWin2FallbackDoesNotGuessBetweenIdenticalDevices(t *testing.T) {
	imports := []platform.Import{{Port: 3, State: "attached", Name: "Espressif (303a:1001)"}}
	mapImportBindings(imports, []pnpDevice{
		{Port: "COM8", InstanceID: `USB\VID_303A&PID_1001&MI_00\A`, Virtual: true},
		{Port: "COM11", InstanceID: `USB\VID_303A&PID_1001&MI_00\B`, Virtual: true},
	})
	if len(imports[0].Bindings) != 0 || len(imports[0].SerialPorts) != 0 || imports[0].Readiness != "attached" {
		t.Fatalf("ambiguous fallback guessed a binding: %+v", imports[0])
	}
}

func TestWin2CompositeBindingsStayOnTheirVirtualPorts(t *testing.T) {
	imports := []platform.Import{
		{Port: 3, State: "attached", Name: "ST-LINK (0483:374b)"},
		{Port: 4, State: "attached", Name: "ST-LINK (0483:374b)"},
	}
	mapImportBindings(imports, []pnpDevice{
		{InstanceID: `USB\VID_0483&PID_374B&MI_00\A`, Virtual: true, VirtualPort: 3, Class: "USB", FriendlyName: "ST-Link Debug", Service: "WinUSB", Status: "OK"},
		{InstanceID: `USB\VID_0483&PID_374B&MI_02\A`, Virtual: true, VirtualPort: 3, Class: "Ports", FriendlyName: "ST-Link VCP (COM8)", Port: "COM8", Service: "usbser", Status: "OK"},
		{InstanceID: `USB\VID_0483&PID_374B&MI_00\B`, Virtual: true, VirtualPort: 4, Class: "USB", FriendlyName: "ST-Link Debug", Status: "OK"},
		{InstanceID: `USB\VID_0483&PID_374B&MI_02\B`, Virtual: true, VirtualPort: 4, Class: "Ports", FriendlyName: "ST-Link VCP (COM11)", Port: "COM11", Service: "usbser", Status: "OK"},
	})
	if imports[0].Readiness != "ready" || len(imports[0].Bindings) != 2 || imports[0].SerialPorts[0] != "COM8" {
		t.Fatalf("port 3 composite import = %+v", imports[0])
	}
	if imports[1].Readiness != "degraded" || len(imports[1].Bindings) != 2 || imports[1].SerialPorts[0] != "COM11" {
		t.Fatalf("port 4 composite import = %+v", imports[1])
	}
	for _, binding := range imports[0].Bindings {
		if strings.HasSuffix(binding.Function, `\B`) {
			t.Fatalf("port 3 received a port 4 binding: %+v", binding)
		}
	}
}

func TestWin2ReadinessRequiresUsableBinding(t *testing.T) {
	tests := []struct {
		name      string
		device    pnpDevice
		readiness string
		status    string
		problem   string
	}{
		{"composite parent", pnpDevice{InstanceID: `USB\VID_1209&PID_A11B\PARENT`, Class: "USB", Service: "usbccgp", Status: "OK", Problem: "0"}, "unknown", "enumerated", ""},
		{"driverless interface", pnpDevice{InstanceID: `USB\VID_1209&PID_A11B&MI_00\CHILD`, Class: "USB", Status: "OK", Problem: "0"}, "driver_missing", "driver_missing", ""},
		{"winusb interface", pnpDevice{InstanceID: `USB\VID_1209&PID_A11B&MI_00\CHILD`, Class: "USB", Service: "WinUSB", Status: "OK", Problem: "0"}, "ready", "ready", ""},
		{"driver install needed", pnpDevice{InstanceID: `USB\VID_1209&PID_A11B&MI_00\CHILD`, Class: "USB", Problem: "28"}, "driver_missing", "driver_missing", ""},
		{"problem code", pnpDevice{InstanceID: `USB\VID_1209&PID_A11B&MI_00\CHILD`, Class: "USB", Service: "WinUSB", Status: "OK", Problem: "10"}, "error", "error", "10"},
	}
	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			imports := []platform.Import{{Port: index + 1, State: "attached"}}
			test.device.Virtual, test.device.VirtualPort = true, index+1
			mapImportBindings(imports, []pnpDevice{test.device})
			if imports[0].Readiness != test.readiness || len(imports[0].Bindings) != 1 ||
				imports[0].Bindings[0].Status != test.status || imports[0].Bindings[0].Problem != test.problem {
				t.Fatalf("Windows import readiness = %+v", imports[0])
			}
		})
	}
}

func TestWin2NetworkBindingMatchesNetworkProfile(t *testing.T) {
	imports := []platform.Import{{Port: 7, State: "attached", Name: "CDC NCM (1209:0002)"}}
	mapImportBindings(imports, []pnpDevice{{
		InstanceID: `USB\VID_1209&PID_0002\NCM`, Virtual: true, VirtualPort: 7,
		Class: "Net", FriendlyName: "USB NCM Network Adapter", Service: "UsbNcm", Status: "OK", NetworkName: "Ethernet 4",
	}})
	if imports[0].Readiness != "ready" || len(imports[0].Bindings) != 1 || imports[0].Bindings[0].Kind != "network" ||
		imports[0].Functions[0].Kind != "network" || imports[0].Bindings[0].ID != "Ethernet 4" {
		t.Fatalf("Windows NCM import = %+v", imports[0])
	}
}

func TestWindowsNCMDescriptorRequiresConfirmationWithoutADriver(t *testing.T) {
	parent := `USB\VID_1209&PID_0002\NCM`
	devices := []pnpDevice{{InstanceID: parent, Service: "usbccgp"}, {
		InstanceID: `USB\VID_1209&PID_0002&MI_02\NCM`, Parent: parent,
		CompatibleIDs: []string{`USB\Class_02&SubClass_0D&Prot_00`, `USB\Class_02`},
	}}
	device := platform.EnrichDevice(platform.Device{Functions: pnpFunctions(parent, devices)})
	if len(device.Functions) != 1 || device.Functions[0].Interface != 2 || device.Risk != "network" ||
		device.SharePolicy != platform.ShareConfirm || device.ReconnectPolicy != platform.ReconnectConfirmed {
		t.Fatalf("driverless Windows NCM = %+v", device)
	}
}

func TestPowerShellPnPInstanceIDs(t *testing.T) {
	const fixture = `
function Get-PnpDevice { param($Class, [switch]$PresentOnly) }
function Get-PnpDeviceProperty {
    [CmdletBinding()]
    param([ValidateNotNullOrEmpty()][string[]]$InstanceId, [string[]]$KeyName)
    foreach ($id in $InstanceId) {
        foreach ($key in $KeyName) {
            [pscustomobject]@{InstanceId=$id; KeyName=$key; Data=''}
        }
    }
}
`
	powerShell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	for _, ids := range [][]string{nil, {}, {"USB\\VID_1209&PID_A11B\\ONE"}, {"a", "b"}} {
		payload, err := json.Marshal(ids)
		if err != nil {
			t.Fatal(err)
		}
		output, err := run(t.Context(), "PowerShell PnP", powerShell, payload, "-NoProfile", "-NonInteractive", "-Command", fixture+pnpScript)
		if err != nil {
			t.Fatalf("PnP %v: %v", ids, err)
		}
		var devices []pnpDevice
		if err := json.Unmarshal([]byte(output), &devices); err != nil {
			t.Fatalf("PnP %v: %v (%s)", ids, err, output)
		}
		if len(devices) != len(ids) {
			t.Fatalf("PnP %v returned %+v", ids, devices)
		}
		for i, id := range ids {
			if devices[i].InstanceID != id {
				t.Fatalf("PnP InstanceID = %q, want %q", devices[i].InstanceID, id)
			}
		}
	}
}

func TestPowerShellFindsWin2VirtualHubPort(t *testing.T) {
	const fixture = `
function Get-PnpDevice {
    param($Class, [switch]$PresentOnly)
    [pscustomobject]@{FriendlyName='USB Serial Device (COM8)'; InstanceId='USB\VID_303A&PID_1001&MI_00\A'}
}
function Get-PnpDeviceProperty {
    [CmdletBinding()]
    param([ValidateNotNullOrEmpty()][string[]]$InstanceId, [string[]]$KeyName)
    foreach ($id in $InstanceId) {
        foreach ($key in $KeyName) {
            $data = switch ($key) {
                'DEVPKEY_Device_Parent' {
                    switch ($id) {
                        'USB\VID_303A&PID_1001&MI_00\A' { 'USB\VID_303A&PID_1001\A' }
                        'USB\VID_303A&PID_1001\A' { 'USB\ROOT_HUB30\VIRTUAL' }
                        'USB\ROOT_HUB30\VIRTUAL' { 'ROOT\USB\0002' }
                        'ROOT\USB\0002' { 'HTREE\ROOT\0' }
                        default { '' }
                    }
                }
                'DEVPKEY_Device_Address' { if ($id -eq 'USB\VID_303A&PID_1001\A') { 3 } else { 0 } }
                'DEVPKEY_Device_LocationPaths' { 'USBROOT(0)#USB(3)' }
                'DEVPKEY_Device_Service' { if ($id -eq 'ROOT\USB\0002') { 'usbip2_ude' } else { '' } }
                default { '' }
            }
            [pscustomobject]@{InstanceId=$id; KeyName=$key; Data=$data}
        }
    }
}
`
	powerShell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	output, err := run(t.Context(), "PowerShell PnP", powerShell, []byte("[]"), "-NoProfile", "-NonInteractive", "-Command", fixture+pnpScript)
	if err != nil {
		t.Fatal(err)
	}
	var devices []pnpDevice
	if err := json.Unmarshal([]byte(output), &devices); err != nil {
		t.Fatalf("decode PnP output: %v (%s)", err, output)
	}
	if len(devices) != 1 || !devices[0].Virtual || devices[0].VirtualPort != 3 || devices[0].Port != "COM8" {
		t.Fatalf("virtual COM topology = %+v", devices)
	}
}

func TestWindowsServiceCheckRequiresRunningState(t *testing.T) {
	if got := windowsServiceCheck("usbip2_ude", "STATE : 4  RUNNING", nil); !got.OK || got.Detail != "running" {
		t.Fatalf("running check = %+v", got)
	}
	if got := windowsServiceCheck("usbip2_ude", "STATE : 1  STOPPED", nil); got.OK || !strings.Contains(got.Detail, "reboot") {
		t.Fatalf("stopped driver check = %+v", got)
	}
	if got := windowsServiceCheck("usbipd", "STATE : 1  STOPPED", nil); got.OK || !strings.Contains(got.Detail, "stopped") {
		t.Fatalf("stopped service check = %+v", got)
	}
}

func TestAdapterLocationCacheKeepsOneIdentityAcrossEmptyReads(t *testing.T) {
	adapter := &Adapter{locations: make(map[string]string)}
	instance := `USB\VID_048D&PID_5702\5&30741CDD&0&5`
	shared := []deviceState{{BusID: "1-5", InstanceID: instance}}
	located := []pnpDevice{{InstanceID: instance, Location: `ACPI(_SB_)#ACPI(PC00)#ACPI(XHCI)#ACPI(RHUB)#ACPI(HS05)`}}

	first, _ := adapter.mergeLocations(located, shared)
	if first[strings.ToUpper(instance)] == "" {
		t.Fatalf("first read lost the location path: %v", first)
	}
	second, _ := adapter.mergeLocations([]pnpDevice{{InstanceID: instance}}, shared)
	if second[strings.ToUpper(instance)] != first[strings.ToUpper(instance)] {
		t.Fatalf("empty read changed the identity source: %v vs %v", second, first)
	}
	relocated := []pnpDevice{{InstanceID: instance, Location: `ACPI(_SB_)#ACPI(PC00)#ACPI(XHCI)#ACPI(RHUB)#ACPI(HS14)`}}
	third, _ := adapter.mergeLocations(relocated, shared)
	if third[strings.ToUpper(instance)] != strings.ToUpper(relocated[0].Location) {
		t.Fatalf("fresh path did not replace the cached one: %v", third)
	}
}

func TestAdapterLocationCachePersistsAcrossRestarts(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "usbip-locations.json")
	instance := `USB\VID_048D&PID_5702\5&30741CDD&0&5`
	shared := []deviceState{{BusID: "1-5", InstanceID: instance}}
	located := []pnpDevice{{InstanceID: instance, Location: `ACPI(_SB_)#ACPI(PC00)#ACPI(XHCI)#ACPI(RHUB)#ACPI(HS05)`}}

	first := &Adapter{locations: map[string]string{}, cachePath: cache}
	first.mergeLocations(located, shared)

	second := &Adapter{locations: loadLocations(cache), cachePath: cache}
	empty, _ := second.mergeLocations([]pnpDevice{}, shared)
	if empty[strings.ToUpper(instance)] != located[0].Location {
		t.Fatalf("restarted adapter lost the persisted identity: %v", empty)
	}
}

func TestTailscaleCheckStates(t *testing.T) {
	cases := []struct {
		name   string
		output string
		err    error
		wantOK bool
		detail string
	}{
		{"ready", "ready", nil, true, "tunnel adapter holds a 100.64/10 address"},
		{"no-address", "no-address", nil, false, "adapter holds only an autoconfiguration"},
		{"absent", "absent", nil, true, "Tailscale adapter not present"},
		{"query-failed", "", errors.New("timeout"), false, "could not query the Tailscale adapter"},
	}
	for _, item := range cases {
		got := tailscaleCheck(item.output, item.err)
		if got.OK != item.wantOK {
			t.Fatalf("%s: OK=%v want %v (detail %q)", item.name, got.OK, item.wantOK, got.Detail)
		}
		if !strings.Contains(got.Detail, item.detail) {
			t.Fatalf("%s: detail %q does not contain %q", item.name, got.Detail, item.detail)
		}
	}
}
