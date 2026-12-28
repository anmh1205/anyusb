// Package windows wraps usbipd-win and usbip-win2.
package windows

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
	"golang.org/x/sys/windows/registry"
)

type Adapter struct {
	host, client, identity string
	// Windows reports a device's ACPI location path through
	// DEVPKEY_Device_LocationPaths, and that read can transiently return
	// nothing while the PnP service is busy (for example right after a
	// device is disabled and re-enabled, or at the first read after boot).
	// The stable device ID is derived from the location path, so an empty
	// read must not mint a second identity for the same physical port. The
	// adapter therefore remembers the last reported location per Windows
	// instance ID and persists it, so the identity also survives agent
	// restarts with a failed first read.
	mu        sync.Mutex
	locations map[string]string
	cachePath string
}

var _ platform.Adapter = (*Adapter)(nil)
var hardwareID = regexp.MustCompile(`(?i)^USB\\VID_([0-9a-f]{4})&PID_([0-9a-f]{4})`)
var comPattern = regexp.MustCompile(`(?i)\bCOM[0-9]+\b`)
var importedID = regexp.MustCompile(`(?i)\(([0-9a-f]{4}):([0-9a-f]{4})\)$`)
var usbClassID = regexp.MustCompile(`(?i)^USB\\Class_([0-9a-f]{2})(?:&SubClass_([0-9a-f]{2})(?:&Prot_([0-9a-f]{2}))?)?$`)
var usbInterfaceID = regexp.MustCompile(`(?i)&MI_([0-9a-f]{2})\\`)

func New(host, client, cachePath string) (*Adapter, error) {
	for _, path := range []string{host, client} {
		if path != "" && !filepath.IsAbs(path) {
			return nil, fmt.Errorf("USB/IP executable overrides must be absolute")
		}
	}
	if cachePath != "" && !filepath.IsAbs(cachePath) {
		return nil, fmt.Errorf("the USB/IP location cache path must be absolute")
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return nil, fmt.Errorf("read Windows machine identity: %w", err)
	}
	defer key.Close()
	id, _, err := key.GetStringValue("MachineGuid")
	if err != nil || id == "" {
		return nil, fmt.Errorf("Windows MachineGuid unavailable")
	}
	locations := make(map[string]string)
	if cachePath != "" {
		locations = loadLocations(cachePath)
	}
	return &Adapter{
		host: resolve(host, "usbipd.exe", "usbipd-win"), client: resolve(client, "usbip.exe", "USBip"), identity: id,
		locations: locations, cachePath: cachePath,
	}, nil
}

func loadLocations(path string) map[string]string {
	locations := make(map[string]string)
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &locations)
	}
	return locations
}

func resolve(override, file, directory string) string {
	if override != "" {
		return override
	}
	for _, env := range []string{"ProgramW6432", "ProgramFiles"} {
		path := filepath.Join(os.Getenv(env), directory, file)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && filepath.IsAbs(path) {
			return path
		}
	}
	path, _ := exec.LookPath(file)
	return path
}

func runWithOptions(ctx context.Context, tool, path string, input []byte, skipOK bool, args ...string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: install %s or set its executable path", platform.ErrUnavailable, tool)
	}
	result, err := (platform.OSNativeRunner{}).Run(ctx, platform.CommandRequest{
		Tool: tool, Path: path, Input: input, Args: args, Timeout: 15 * time.Second,
		SensitiveOutput: len(args) != 1 || args[0] != "--version", SkipDiagnosticOnOK: skipOK,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(result.Stdout, "\ufeff"), nil
}

func run(ctx context.Context, tool, path string, input []byte, args ...string) (string, error) {
	return runWithOptions(ctx, tool, path, input, false, args...)
}

type deviceState struct {
	BusID, InstanceID, Description, PersistedGuid, ClientIPAddress string
}

type pnpDevice struct {
	InstanceID, Parent, Location, Port      string
	Class, ClassGUID, FriendlyName, Service string
	Status, Problem                         string
	Virtual                                 bool
	VirtualPort                             int
	CompatibleIDs                           []string
	NetworkName                             string
}

const pnpScript = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$ids = [Console]::In.ReadToEnd() | ConvertFrom-Json
$all = @(Get-PnpDevice -PresentOnly -ErrorAction SilentlyContinue | Where-Object {
    $id = [string]$_.InstanceId
    $id -match '^(ROOT\\USB(IP_WIN2)?\\|USB\\|USBSTOR\\|HID\\|FTDIBUS\\|SERENUM\\|SCSI\\|SWD\\|STORAGE\\|VOLUME\\)' -or
        $ids -contains $id
})
$parents = @{}
$propertyData = @{}
function Read-Properties([string[]] $instanceIds, [string[]] $keys) {
	$instanceIds = @($instanceIds | Where-Object { $_ })
    if (!$instanceIds.Count) { return }
    foreach ($id in $instanceIds) {
        foreach ($key in $keys) { $propertyData[$id + '|' + $key] = $null }
    }
    foreach ($property in @(Get-PnpDeviceProperty -InstanceId $instanceIds -KeyName $keys -ErrorAction SilentlyContinue)) {
        $propertyData[[string]$property.InstanceId + '|' + [string]$property.KeyName] = $property.Data
    }
}
Read-Properties @($all.InstanceId) @('DEVPKEY_Device_Parent')
foreach ($dev in $all) {
    if ($dev.PSObject.Properties['Service']) {
        $propertyData[[string]$dev.InstanceId + '|DEVPKEY_Device_Service'] = $dev.Service
    }
}
function Get-PropertyData([string] $id, [string] $key) {
    if ([string]::IsNullOrEmpty($id)) { return '' }
    $lookup = $id + '|' + $key
    if (!$propertyData.ContainsKey($lookup)) {
        $propertyData[$lookup] = (Get-PnpDeviceProperty -InstanceId $id -KeyName $key -ErrorAction SilentlyContinue).Data
    }
    return $propertyData[$lookup]
}
function Get-Parent([string] $id) {
    if (!$parents.ContainsKey($id)) { $parents[$id] = [string](Get-PropertyData $id 'DEVPKEY_Device_Parent') }
    return [string]$parents[$id]
}
$virtualCache = @{}
function Test-Win2Ancestry([string] $id) {
    if ($virtualCache.ContainsKey($id)) { return $virtualCache[$id] }
    $first = $id
    $virtual = $false
    for ($i = 0; $id -and $i -lt 12; $i++) {
        if ($virtualCache.ContainsKey($id)) { $virtual = $virtualCache[$id]; break }
        if ($id -match '^(PCI|ACPI|HTREE)\\') { break }
        if ($id.StartsWith('ROOT\USBIP_WIN2\', [StringComparison]::OrdinalIgnoreCase) -or
            [string](Get-PropertyData $id 'DEVPKEY_Device_Service') -ieq 'usbip2_ude') { $virtual = $true; break }
        $id = Get-Parent $id
    }
    $virtualCache[$first] = $virtual
    return $virtual
}
function Test-RequestedAncestry([string] $id) {
    if (!$ids.Count) { return $false }
    for ($i = 0; $id -and $i -lt 12; $i++) {
        foreach ($root in $ids) { if ($id -eq [string]$root) { return $true } }
        if ($id -match '^(PCI|ACPI|HTREE)\\') { break }
        $id = Get-Parent $id
    }
    return $false
}
$portByRoot = @{}
function Get-Win2Port([string] $id) {
    for ($i = 0; $id -and $i -lt 12; $i++) {
        $parent = Get-Parent $id
        if ($parent.StartsWith('USB\ROOT_HUB', [StringComparison]::OrdinalIgnoreCase) -and (Test-Win2Ancestry $parent)) {
            if (!$portByRoot.ContainsKey($id)) {
                $value = (Get-PnpDeviceProperty -InstanceId $id -KeyName 'DEVPKEY_Device_Address' -ErrorAction SilentlyContinue).Data
                $number = 0
                if (![int]::TryParse([string]$value, [ref]$number)) { $number = 0 }
                $portByRoot[$id] = $number
            }
            return $portByRoot[$id]
        }
        $id = $parent
    }
    return 0
}
function New-Device([string] $id, $dev) {
    $paths = $null
    if ($ids -contains $id) { $paths = Get-PropertyData $id 'DEVPKEY_Device_LocationPaths' }
    $virtual = Test-Win2Ancestry $id
    $port = ''
    $friendly = [string]$dev.FriendlyName
    $compatible = $dev.CompatibleID
    if (!$dev.PSObject.Properties['CompatibleID']) { $compatible = Get-PropertyData $id 'DEVPKEY_Device_CompatibleIds' }
    $problem = $dev.ConfigManagerErrorCode
    if (!$dev.PSObject.Properties['ConfigManagerErrorCode']) { $problem = Get-PropertyData $id 'DEVPKEY_Device_ProblemCode' }
    if ($friendly -match '\((COM\d+)\)') { $port = $Matches[1] }
    [pscustomobject]@{
        InstanceID=$id; Parent=$(Get-Parent $id); Location=[string](@($paths | Sort-Object)[0]); Port=$port
        Class=[string]$dev.Class; ClassGUID=[string]$dev.ClassGuid
        FriendlyName=$friendly; Service=[string](Get-PropertyData $id 'DEVPKEY_Device_Service')
        Status=[string]$dev.Status; Problem=[string]$problem
        CompatibleIDs=@($compatible | Where-Object { $_ })
        NetworkName=[string]$networkNames[$id]
        Virtual=$virtual; VirtualPort=$(if ($virtual) { Get-Win2Port $id } else { 0 })
    }
}
$targets = @(
    $seen = @{}
    foreach ($rawId in $ids) {
        $id = [string]$rawId
        if ([string]::IsNullOrEmpty($id)) { continue }
        $dev = $all | Where-Object InstanceId -EQ $id | Select-Object -First 1
        if (!$dev) { $dev = [pscustomobject]@{InstanceId=$id; FriendlyName=''; Class=''; Status=''} }
        $seen[$id] = $true
        $dev
    }
    foreach ($dev in $all) {
        $id = [string]$dev.InstanceId
        if ([string]::IsNullOrEmpty($id) -or $seen.ContainsKey($id)) { continue }
        if ((Test-Win2Ancestry $id) -or (Test-RequestedAncestry $id)) {
            $seen[$id] = $true
            $dev
        }
    }
)
Read-Properties @($ids) @('DEVPKEY_Device_LocationPaths')
$networkNames = @{}
if ($targets.Class -contains 'Net') {
    foreach ($nic in @(Get-CimInstance Win32_NetworkAdapter -Filter "PNPDeviceID LIKE 'USB%'" -ErrorAction SilentlyContinue)) {
        if ($nic.PNPDeviceID -and $nic.NetConnectionID) { $networkNames[[string]$nic.PNPDeviceID] = [string]$nic.NetConnectionID }
    }
}
$result = @(foreach ($dev in $targets) { New-Device ([string]$dev.InstanceId) $dev })
ConvertTo-Json -InputObject $result -Compress`

func pnp(ctx context.Context, ids []string) ([]pnpDevice, error) {
	data, _ := json.Marshal(ids)
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	out, err := runWithOptions(ctx, "PowerShell PnP", path, data, true, "-NoProfile", "-NonInteractive", "-Command", pnpScript)
	if err != nil {
		return nil, err
	}
	var devices []pnpDevice
	err = json.Unmarshal([]byte(out), &devices)
	return devices, err
}

func (a *Adapter) readState(ctx context.Context) ([]deviceState, error) {
	out, err := runWithOptions(ctx, "usbipd-win", a.host, nil, true, "state")
	if err != nil {
		return nil, err
	}
	var state struct{ Devices []deviceState }
	if err := json.Unmarshal([]byte(out), &state); err != nil {
		return nil, fmt.Errorf("decode usbipd state: %w", err)
	}
	return state.Devices, nil
}

func (a *Adapter) inventory(ctx context.Context) ([]platform.Device, map[string]deviceState, []pnpDevice, error) {
	state, err := a.readState(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	ids := make([]string, 0)
	for _, item := range state {
		if item.BusID != "" && hardwareID.MatchString(item.InstanceID) {
			ids = append(ids, item.InstanceID)
		}
	}
	ports, err := pnp(ctx, ids)
	if err != nil {
		return nil, nil, nil, err
	}
	locations, virtual := a.mergeLocations(ports, state)
	devices := make([]platform.Device, 0)
	byBus := make(map[string]deviceState)
	for _, item := range state {
		vidpid := hardwareID.FindStringSubmatch(item.InstanceID)
		if item.BusID == "" || len(vidpid) != 3 {
			continue
		}
		location := locations[strings.ToUpper(item.InstanceID)]
		if virtual[strings.ToUpper(item.InstanceID)] || strings.Contains(location, "USBIP_WIN2") || strings.Contains(location, "USBIP2") {
			continue
		}
		if location == "" {
			location = "instance:" + strings.ToUpper(item.InstanceID)
		}
		parts := strings.Split(item.InstanceID, `\`)
		serial := ""
		if len(parts) == 3 && !strings.Contains(parts[2], "&") {
			serial = parts[2]
		}
		key := sha256.Sum256([]byte("anyusb-device-v1\x00" + a.identity + "\x00" + location))
		device := platform.Device{
			ID: fmt.Sprintf("%x", key[:16]), BusID: item.BusID, PortPath: location,
			Incarnation: item.InstanceID, VendorID: strings.ToLower(vidpid[1]), ProductID: strings.ToLower(vidpid[2]),
			Serial: serial, Product: item.Description, Functions: pnpFunctions(item.InstanceID, ports),
			Exported: item.PersistedGuid != "",
		}
		devices = append(devices, platform.EnrichDevice(device))
		byBus[item.BusID] = item
	}
	return devices, byBus, ports, nil
}

// saveLocationsLocked persists the per-instance location cache so the
// stable identity survives agent restarts whose first PnP read fails.
// Writes are rare (a new path arrives at most once per boot per device),
// so a plain temp-and-rename write is enough.
func (a *Adapter) saveLocationsLocked() {
	if a.cachePath == "" {
		return
	}
	data, err := json.Marshal(a.locations)
	if err != nil {
		return
	}
	temp := a.cachePath + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(temp, a.cachePath)
}

// mergeLocations builds the location lookup for one inventory pass and keeps
// the stable identity across transient empty DEVPKEY_Device_LocationPaths
// reads: paths that arrive refresh the per-instance cache, and instances
// whose fresh read came back empty keep their cached path.
func (a *Adapter) mergeLocations(ports []pnpDevice, state []deviceState) (map[string]string, map[string]bool) {
	locations := make(map[string]string)
	virtual := make(map[string]bool)
	for _, item := range ports {
		upper := strings.ToUpper(item.InstanceID)
		virtual[upper] = item.Virtual
		if item.Location != "" {
			locations[upper] = strings.ToUpper(item.Location)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, item := range ports {
		upper := strings.ToUpper(item.InstanceID)
		if location, ok := locations[upper]; ok && a.locations[upper] != location {
			a.locations[upper] = location
			a.saveLocationsLocked()
		}
	}
	for _, item := range state {
		if item.BusID == "" || !hardwareID.MatchString(item.InstanceID) {
			continue
		}
		upper := strings.ToUpper(item.InstanceID)
		if _, fresh := locations[upper]; !fresh {
			if cached, ok := a.locations[upper]; ok {
				locations[upper] = cached
			}
		}
	}
	return locations, virtual
}

func (a *Adapter) ListLocalDevices(ctx context.Context) ([]platform.Device, error) {
	devices, _, _, err := a.inventory(ctx)
	return devices, err
}

func selectDevice(devices []platform.Device, target string) (platform.Device, error) {
	var result platform.Device
	for _, d := range devices {
		if d.ID == target || d.BusID == target {
			if result.ID != "" {
				return platform.Device{}, fmt.Errorf("%w: multiple devices match %q", platform.ErrConflict, target)
			}
			result = d
		}
	}
	if result.ID == "" {
		return result, fmt.Errorf("%w: %q", platform.ErrNotFound, target)
	}
	return result, nil
}

func (a *Adapter) LocalSerialPorts(ctx context.Context, target string) ([]string, error) {
	devices, _, pnpDevices, err := a.inventory(ctx)
	if err != nil {
		return nil, err
	}
	d, err := selectDevice(devices, target)
	if err != nil {
		return nil, err
	}
	var ports []string
	for _, item := range pnpDevices {
		loc := strings.ToUpper(item.Location)
		if item.Port != "" && (strings.EqualFold(item.InstanceID, d.Incarnation) || loc == d.PortPath || strings.HasPrefix(loc, d.PortPath+"#USBMI(")) {
			ports = append(ports, item.Port)
		}
	}
	if len(ports) == 0 {
		ports = comPattern.FindAllString(d.Product, -1)
	}
	return ports, nil
}

func (a *Adapter) Export(ctx context.Context, target string) (platform.Device, error) {
	return a.setExport(ctx, target, true)
}

func (a *Adapter) Unexport(ctx context.Context, target string) (platform.Device, error) {
	return a.setExport(ctx, target, false)
}

func (a *Adapter) setExport(ctx context.Context, target string, shared bool) (platform.Device, error) {
	devices, state, _, err := a.inventory(ctx)
	if err != nil {
		return platform.Device{}, err
	}
	d, err := selectDevice(devices, target)
	if err != nil || d.Exported == shared {
		return d, err
	}
	verb := "bind"
	if !shared {
		if state[d.BusID].ClientIPAddress != "" {
			return d, fmt.Errorf("%w: detach the current import first", platform.ErrConflict)
		}
		verb = "unbind"
	}
	if _, err := run(ctx, "usbipd-win", a.host, nil, verb, "--busid", d.BusID); err != nil {
		return platform.Device{}, err
	}
	current, err := a.readState(ctx)
	if err != nil {
		return d, fmt.Errorf("%w: %s returned success but Windows export state could not be read: %v", platform.ErrConflict, verb, err)
	}
	for _, item := range current {
		if item.BusID == d.BusID && strings.EqualFold(item.InstanceID, d.Incarnation) && (item.PersistedGuid != "") == shared {
			d.Exported = shared
			return d, nil
		}
	}
	return d, fmt.Errorf("%w: device or bind state changed during %s", platform.ErrConflict, verb)
}

func (a *Adapter) WatchHotplug(ctx context.Context) (<-chan platform.HotplugEvent, error) {
	return platform.PollHotplug(ctx, a.ListLocalDevices)
}

func (a *Adapter) ListRemote(ctx context.Context, endpoint string) ([]platform.RemoteDevice, error) {
	host, port, err := platform.USBIPEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	out, err := run(ctx, "usbip-win2", a.client, nil, "--tcp-port", port, "list", "--remote", host)
	if err != nil {
		return nil, err
	}
	return platform.RemoteList(out)
}

func (a *Adapter) Attach(ctx context.Context, endpoint, busID string) (platform.Import, error) {
	return a.AttachWithOptions(ctx, endpoint, busID, platform.AttachOptions{})
}

func (a *Adapter) AttachWithOptions(ctx context.Context, endpoint, busID string, options platform.AttachOptions) (platform.Import, error) {
	host, service, err := platform.USBIPEndpoint(endpoint)
	if err != nil || !platform.BusIDPattern.MatchString(busID) {
		return platform.Import{}, fmt.Errorf("%w: invalid USB/IP endpoint or busid", platform.ErrInvalid)
	}
	imports, err := a.ListImports(ctx)
	if err != nil {
		return platform.Import{}, err
	}
	for _, device := range imports {
		if device.RemoteHost == host && device.RemotePort == service && device.RemoteBusID == busID {
			return device, nil
		}
	}
	out, err := run(ctx, "usbip-win2", a.client, nil, attachArgs(service, host, busID, options)...)
	if err != nil {
		return platform.Import{}, err
	}
	port, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || port <= 0 {
		return platform.Import{}, fmt.Errorf("%w: attach did not report a valid virtual port; list imports before retrying", platform.ErrConflict)
	}
	return platform.Import{Port: port, State: "attached", RemoteHost: host, RemotePort: service, RemoteBusID: busID}, nil
}

func attachArgs(service, host, busID string, options platform.AttachOptions) []string {
	args := []string{"--tcp-port", service, "attach", "--remote", host, "--bus-id", busID, "--once", "--terse"}
	if options.ReceiveMode == platform.ReceiveModeLowLatency {
		args = append(args, "--receive-mode=low-latency")
	}
	return args
}

func (a *Adapter) ListImports(ctx context.Context) ([]platform.Import, error) {
	out, err := runWithOptions(ctx, "usbip-win2", a.client, nil, true, "port")
	if err != nil {
		return nil, err
	}
	imports, err := parseImports(out)
	if err != nil || len(imports) == 0 {
		return imports, err
	}
	if ports, pnpErr := pnp(ctx, []string{}); pnpErr == nil {
		mapImportBindings(imports, ports)
	} else {
		for i := range imports {
			imports[i] = platform.FinalizeImport(imports[i])
		}
	}
	return imports, nil
}

func mapImportCOM(imports []platform.Import, devices []pnpDevice) {
	mapImportBindings(imports, devices)
}

func mapImportBindings(imports []platform.Import, devices []pnpDevice) {
	matches := make(map[string]int)
	for _, entry := range imports {
		if ids := importedID.FindStringSubmatch(entry.Name); ids != nil {
			matches[strings.ToLower(ids[1]+":"+ids[2])]++
		}
	}
	for i := range imports {
		for _, device := range devices {
			if device.Virtual && device.VirtualPort == imports[i].Port {
				function := pnpFunction(device)
				kind := function.Kind
				identifier := device.InstanceID
				if device.Port != "" {
					identifier, kind = device.Port, "serial"
				} else if kind == "network" && device.NetworkName != "" {
					identifier = device.NetworkName
				}
				status, problem := windowsBindingStatus(device, kind)
				imports[i].Bindings = append(imports[i].Bindings, platform.LocalBinding{
					Function: device.InstanceID, Kind: kind, ID: identifier, Driver: device.Service, Status: status, Problem: problem,
				})
				if device.InstanceID != "" {
					imports[i].Functions = append(imports[i].Functions, function)
				}
			}
		}
		if len(imports[i].Bindings) == 0 {
			ids := importedID.FindStringSubmatch(imports[i].Name)
			if ids != nil {
				key := strings.ToLower(ids[1] + ":" + ids[2])
				if matches[key] == 1 {
					var candidate *pnpDevice
					for _, device := range devices {
						vidpid := hardwareID.FindStringSubmatch(device.InstanceID)
						if device.Virtual && device.VirtualPort == 0 && device.Port != "" && len(vidpid) == 3 &&
							strings.EqualFold(vidpid[1]+":"+vidpid[2], key) {
							if candidate != nil {
								candidate = nil
								break
							}
							copy := device
							candidate = &copy
						}
					}
					if candidate != nil {
						status, problem := windowsBindingStatus(*candidate, "serial")
						imports[i].Bindings = append(imports[i].Bindings, platform.LocalBinding{Function: candidate.InstanceID,
							Kind: "serial", ID: candidate.Port, Driver: candidate.Service, Status: status, Problem: problem})
					}
				}
			}
		}
		imports[i].Functions = platform.EnrichDevice(platform.Device{Functions: imports[i].Functions}).Functions
		imports[i] = platform.FinalizeImport(imports[i])
	}
}

func windowsBindingStatus(device pnpDevice, kind string) (string, string) {
	problem := strings.TrimSpace(device.Problem)
	if problem == "0" || strings.EqualFold(problem, "CM_PROB_NONE") {
		problem = ""
	}
	switch {
	case problem == "28" || strings.EqualFold(problem, "CM_PROB_FAILED_INSTALL"):
		return "driver_missing", ""
	case problem != "" || (device.Status != "" && !strings.EqualFold(device.Status, "OK")):
		if problem == "" {
			problem = device.Status
		}
		return "error", problem
	case kind == "hub" || windowsEnumeratorService(device.Service):
		return "enumerated", ""
	case device.Service == "" && device.Port == "" && expectsWindowsDriver(kind):
		return "driver_missing", ""
	case kind == "network" && strings.EqualFold(device.Class, "Net") && device.NetworkName == "":
		return "enumerating", ""
	case device.Service == "" && device.Port == "":
		return "enumerated", ""
	default:
		return "ready", ""
	}
}

func windowsEnumeratorService(service string) bool {
	switch strings.ToLower(strings.TrimSpace(service)) {
	case "usbccgp", "usbhub", "usbhub3", "usbip2_ude", "usbip2_filter":
		return true
	default:
		return false
	}
}

func pnpFunctions(parent string, devices []pnpDevice) []platform.USBFunction {
	byID := make(map[string]pnpDevice, len(devices))
	for _, device := range devices {
		byID[strings.ToUpper(device.InstanceID)] = device
	}
	var functions []platform.USBFunction
	var root *pnpDevice
	for _, device := range devices {
		if strings.EqualFold(device.InstanceID, parent) {
			root = &device
			continue
		}
		if !pnpDescendsFrom(device, parent, byID) {
			continue
		}
		functions = append(functions, pnpFunction(device))
	}
	if len(functions) == 0 && root != nil && !windowsEnumeratorService(root.Service) {
		functions = append(functions, pnpFunction(*root))
	}
	return functions
}

func pnpFunction(device pnpDevice) platform.USBFunction {
	function := platform.USBFunction{
		ID: device.InstanceID, Kind: pnpKind(device), Driver: device.Service, Description: device.FriendlyName,
	}
	for _, compatibleID := range device.CompatibleIDs {
		if descriptor := usbClassID.FindStringSubmatch(compatibleID); descriptor != nil {
			function.Class, function.SubClass, function.Protocol = descriptor[1], descriptor[2], descriptor[3]
			if function.Kind == "usb" {
				function.Kind = ""
			}
			break
		}
	}
	if number := usbInterfaceID.FindStringSubmatch(device.InstanceID); number != nil {
		function.Interface = platform.ParseHexAttribute(number[1])
	}
	return platform.EnrichDevice(platform.Device{Functions: []platform.USBFunction{function}}).Functions[0]
}

func pnpDescendsFrom(device pnpDevice, parent string, byID map[string]pnpDevice) bool {
	current := device.Parent
	for i := 0; current != "" && i < 12; i++ {
		if strings.EqualFold(current, parent) {
			return true
		}
		current = byID[strings.ToUpper(current)].Parent
	}
	return false
}

func pnpKind(device pnpDevice) string {
	class := strings.ToLower(device.Class)
	label := strings.ToLower(device.FriendlyName)
	switch {
	case device.Port != "" || class == "ports":
		return "serial"
	case strings.Contains(label, "usb hub") || strings.Contains(label, "root hub"):
		return "hub"
	case strings.Contains(label, "st-link") || strings.Contains(label, "stlink") || strings.Contains(label, "j-link") || strings.Contains(label, "jlink") || strings.Contains(label, "cmsis-dap"):
		return "debug"
	case class == "hidclass":
		return "hid"
	case class == "diskdrive" || class == "volume":
		return "storage"
	case class == "net" || class == "bluetooth":
		return "network"
	case class == "audioendpoint" || class == "media":
		return "audio"
	case class == "camera" || class == "image":
		return "video"
	case class == "printer":
		return "printer"
	case class == "smartcardreader":
		return "security"
	default:
		return "usb"
	}
}

func expectsWindowsDriver(kind string) bool {
	switch kind {
	case "serial", "debug", "hid", "storage", "network", "audio", "video", "printer", "security", "usb":
		return true
	default:
		return false
	}
}

func parseImports(output string) ([]platform.Import, error) {
	if clean := strings.TrimSpace(output); clean != "" && !strings.HasPrefix(clean, "Imported USB devices") {
		return nil, fmt.Errorf("%w: unexpected usbip-win2 port output", platform.ErrUnavailable)
	}
	imports := make([]platform.Import, 0)
	var item *platform.Import
	for line := range strings.Lines(output) {
		if header, ok := strings.CutPrefix(line, "Port "); ok {
			number, state, found := strings.Cut(header, ":")
			port, err := strconv.Atoi(number)
			if !found || err != nil || port < 1 {
				return nil, fmt.Errorf("%w: invalid Win2 virtual port header %q", platform.ErrUnavailable, line)
			}
			imports = append(imports, platform.Import{Port: port, State: strings.TrimSpace(state)})
			item = &imports[len(imports)-1]
			continue
		}
		if item == nil {
			continue
		}
		line = strings.TrimSpace(line)
		if loc, ok := strings.CutPrefix(line, "-> usbip://"); ok {
			addr, bus, _ := strings.Cut(loc, "/")
			if colon := strings.LastIndexByte(addr, ':'); colon > 0 {
				item.RemoteHost, item.RemotePort, item.RemoteBusID = strings.Trim(addr[:colon], "[]"), addr[colon+1:], bus
			}
		} else if item.Name == "" && !strings.HasPrefix(line, "->") {
			item.Name = line
		}
	}
	return imports, nil
}

func (a *Adapter) Detach(ctx context.Context, port int) error {
	if port < 1 || port > 255 {
		return fmt.Errorf("%w: Win2 virtual port must be 1–255", platform.ErrInvalid)
	}
	devices, err := a.ListImports(ctx)
	if err != nil {
		return err
	}
	for _, device := range devices {
		if device.Port == port {
			_, err = run(ctx, "usbip-win2", a.client, nil, "detach", "--port", strconv.Itoa(port))
			return err
		}
	}
	return nil
}

func (a *Adapter) Doctor(ctx context.Context) []platform.Check {
	checks := make([]platform.Check, 0, 7)
	for _, tools := range []struct{ name, path string }{{"usbipd-win", a.host}, {"usbip-win2", a.client}} {
		version, err := run(ctx, tools.name, tools.path, nil, "--version")
		checks = append(checks, check(tools.name, version, err))
	}
	sc := filepath.Join(os.Getenv("SystemRoot"), "System32", "sc.exe")
	for _, name := range []string{"usbipd", "VBoxUSBMon", "usbip2_ude", "usbip2_filter"} {
		state, err := run(ctx, "sc.exe", sc, nil, "query", name)
		checks = append(checks, windowsServiceCheck(name, state, err))
	}
	checks = append(checks, reattachPresetCheck())
	socket, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", "127.0.0.1:3240")
	if socket != nil {
		socket.Close()
	}
	checks = append(checks, check("TCP 3240 on loopback", "stock USB/IP listener accepts TCP", err))
	if err == nil {
		path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		output, err := run(ctx, "PowerShell firewall", path, nil, "-NoProfile", "-NonInteractive", "-Command",
			`$rule = @(Get-NetFirewallRule -DisplayName usbipd -ErrorAction SilentlyContinue | Where-Object Enabled -eq True); if ($rule.Count) { 'enabled' } else { 'disabled' }`)
		scoped := err == nil && strings.TrimSpace(output) == "disabled"
		detail := "default usbipd inbound rule is disabled; verify other rules and peer reachability"
		if !scoped {
			detail = "default usbipd inbound rule is enabled or could not be checked; restrict TCP 3240 for managed leases"
		}
		checks = append(checks, platform.Check{Name: "TCP 3240 peer isolation", OK: scoped, Detail: detail})
		checks = append(checks, a.tailscaleCheck(ctx, path))
	}
	return checks
}

// tailscaleCheck catches the live failure seen on 2026-12-27: tailscaled
// stays connected to the coordination plane while the tunnel adapter loses
// its 100.64/10 address (APIPA only), so no remote machine can reach the
// peer endpoint until the adapter is reset.
func (a *Adapter) tailscaleCheck(ctx context.Context, powershell string) platform.Check {
	output, err := run(ctx, "PowerShell Tailscale", powershell, nil, "-NoProfile", "-NonInteractive", "-Command",
		`$ip = @(Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -like '100.*' -and $_.InterfaceAlias -eq 'Tailscale' }); if ($ip.Count) { 'ready' } elseif (@(Get-NetAdapter -InterfaceAlias 'Tailscale' -ErrorAction SilentlyContinue).Count) { 'no-address' } else { 'absent' }`)
	return tailscaleCheck(strings.TrimSpace(output), err)
}

func tailscaleCheck(output string, err error) platform.Check {
	if err != nil {
		return platform.Check{Name: "Tailscale address", OK: true, Detail: "could not query the Tailscale adapter: " + err.Error()}
	}
	switch output {
	case "ready":
		return platform.Check{Name: "Tailscale address", OK: true, Detail: "tunnel adapter holds a 100.64/10 address"}
	case "no-address":
		return platform.Check{Name: "Tailscale address", OK: false, Detail: "adapter holds only an autoconfiguration (169.254.x.x) address; run tailscale down and tailscale up, then re-check (docs/test-report/m2-two-machine-plan.md section 2.1)"}
	default:
		return platform.Check{Name: "Tailscale address", OK: true, Detail: "Tailscale adapter not present; LAN-only operation"}
	}
}

const usbipWin2ParametersKey = `SYSTEM\CurrentControlSet\Services\usbip2_ude\Parameters`

func reattachPresetCheck() platform.Check {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, usbipWin2ParametersKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return reattachPresetCheckValues(0, 0, err)
	}
	defer key.Close()
	first, _, err := key.GetIntegerValue("ReattachFirstDelay")
	var attempts uint64
	if err == nil {
		attempts, _, err = key.GetIntegerValue("ReattachMaxAttempts")
	}
	return reattachPresetCheckValues(first, attempts, err)
}

func reattachPresetCheckValues(first, attempts uint64, err error) platform.Check {
	check := platform.Check{Name: "usbip-win2 reattach preset", OK: true, Optional: true}
	if err != nil {
		check.Detail = "usbip2_ude reattach values not readable; driver may not be installed"
		return check
	}
	if first == 5 && attempts == 1000 {
		check.Detail = "opt-in preset active: ReattachFirstDelay=5s, ReattachMaxAttempts=1000 (driver caps attempts to its 72h total-delay ceiling)"
		return check
	}
	check.Detail = fmt.Sprintf("driver values ReattachFirstDelay=%ds, ReattachMaxAttempts=%d; defaults are 30s/20 (~2h). Opt-in preset: scripts/usbip-win2-preset.ps1 -Action apply", first, attempts)
	return check
}

func windowsServiceCheck(name, state string, err error) platform.Check {
	if err != nil {
		return check(name, "", err)
	}
	if strings.Contains(state, "RUNNING") {
		return platform.Check{Name: name, OK: true, Detail: "running"}
	}
	detail := "registered in Service Control Manager, but not running (start service or reboot Windows if just installed)"
	if name == "usbipd" {
		detail = "service is stopped (start the usbipd service or reboot Windows)"
	}
	return platform.Check{Name: name, OK: false, Detail: detail}
}

func check(name, detail string, err error) platform.Check {
	if err != nil {
		detail = err.Error()
	}
	return platform.Check{Name: name, OK: err == nil, Detail: strings.TrimSpace(detail)}
}
