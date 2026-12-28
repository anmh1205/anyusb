<#
.SYNOPSIS
Opt-in reattach preset for the third-party usbip-win2 driver on Windows.

.DESCRIPTION
usbip-win2's usbip2_ude driver retries a dropped device with an exponential
backoff. Its defaults (ReattachFirstDelay=30s, x1.5, ReattachMaxDelay=480s,
ReattachMaxAttempts=20) stop trying after about two hours. This script is an
explicit opt-in: it writes ReattachFirstDelay=5 and ReattachMaxAttempts=1000
to HKLM\SYSTEM\CurrentControlSet\Services\usbip2_ude\Parameters (the values
Longcable uses), saves the previous values, and can restore them.

This changes third-party driver behaviour. The installer only calls it when
-UsbipWin2ReattachPreset is passed; the desktop installer never enables it.
A driver reload or Windows reboot is required for the driver to read the new
values.

.PARAMETER Action
status (default, read-only), apply, or revert.

.PARAMETER RegistryPath
Registry provider path of the usbip2_ude Parameters key. Override only for
testing or a non-default driver service name.

.PARAMETER BackupPath
Where apply stores the previous values for revert.
#>
[CmdletBinding()]
param(
    [ValidateSet('status', 'apply', 'revert')]
    [string] $Action = 'status',
    [string] $RegistryPath = 'HKLM:\SYSTEM\CurrentControlSet\Services\usbip2_ude\Parameters',
    [string] $BackupPath = (Join-Path $env:ProgramData 'AnyUSB\usbip-win2-preset-backup.json')
)
$ErrorActionPreference = 'Stop'

$preset = [ordered]@{
    ReattachFirstDelay  = 5
    ReattachMaxAttempts = 1000
}
$defaults = [ordered]@{
    ReattachFirstDelay  = 30
    ReattachMaxAttempts = 20
    ReattachMaxDelay    = 480
}

function Test-Elevated {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

function Test-HklmPath([string] $Path) {
    return ($Path -match '^(HKLM:|HKEY_LOCAL_MACHINE\\)')
}

function Require-WriteAccess([string] $Path) {
    if ((Test-HklmPath $Path) -and -not (Test-Elevated)) {
        throw "Changing $Path requires an elevated PowerShell (Run as administrator)."
    }
}

function Read-Dword([string] $Path, [string] $Name) {
    $item = Get-ItemProperty -LiteralPath $Path -Name $Name -ErrorAction SilentlyContinue
    if ($null -eq $item) { return $null }
    $property = $item.PSObject.Properties[$Name]
    if ($null -eq $property) { return $null }
    return [uint32] $property.Value
}

function Write-Dword([string] $Path, [string] $Name, [uint32] $Value) {
    New-ItemProperty -LiteralPath $Path -Name $Name -Value $Value -PropertyType DWord -Force | Out-Null
}

function Remove-Dword([string] $Path, [string] $Name) {
    if ($null -ne (Read-Dword $Path $Name)) {
        Remove-ItemProperty -LiteralPath $Path -Name $Name -ErrorAction SilentlyContinue
    }
}

function Show-Status {
    if (-not (Test-Path -LiteralPath $RegistryPath)) {
        Write-Host "Registry key not found: $RegistryPath"
        Write-Host 'usbip-win2 (usbip2_ude) does not appear to be installed; nothing to configure.'
        return
    }
    $first = Read-Dword $RegistryPath 'ReattachFirstDelay'
    $attempts = Read-Dword $RegistryPath 'ReattachMaxAttempts'
    $maxDelay = Read-Dword $RegistryPath 'ReattachMaxDelay'
    $firstText = if ($null -eq $first) { 'not set (default 30)' } else { "$first (default 30)" }
    $attemptsText = if ($null -eq $attempts) { 'not set (default 20)' } else { "$attempts (default 20)" }
    $maxDelayText = if ($null -eq $maxDelay) { 'not set (default 480)' } else { "$maxDelay (default 480)" }
    Write-Host "Registry: $RegistryPath"
    Write-Host "  ReattachFirstDelay  = $firstText"
    Write-Host "  ReattachMaxAttempts = $attemptsText"
    Write-Host "  ReattachMaxDelay    = $maxDelayText"
    if ($first -eq $preset.ReattachFirstDelay -and $attempts -eq $preset.ReattachMaxAttempts) {
        Write-Host 'Preset: applied (ReattachFirstDelay=5, ReattachMaxAttempts=1000).'
    } else {
        Write-Host 'Preset: not applied. Driver defaults give up after about 2 hours (20 attempts).'
        Write-Host 'Opt-in: run this script with -Action apply (requires administrator; changes third-party driver registry).'
    }
    if (Test-Path -LiteralPath $BackupPath) {
        Write-Host "Backup of previous values: $BackupPath"
    }
}

function Save-Backup {
    if (Test-Path -LiteralPath $BackupPath) {
        try {
            $existing = Get-Content -LiteralPath $BackupPath -Raw | ConvertFrom-Json
            if ($null -eq $existing.values) { throw 'missing values' }
        } catch {
            throw "Existing backup $BackupPath is unreadable ($($_.Exception.Message)); move it away before applying."
        }
        return
    }
    $values = [ordered]@{}
    foreach ($name in $preset.Keys) {
        $current = Read-Dword $RegistryPath $name
        $values[$name] = [ordered]@{
            exists = ($null -ne $current)
            value  = $current
        }
    }
    $backup = [ordered]@{
        version       = 1
        registry_path = $RegistryPath
        saved_at      = (Get-Date).ToUniversalTime().ToString('o')
        values        = $values
    }
    $directory = Split-Path -Parent $BackupPath
    if ($directory -and -not (Test-Path -LiteralPath $directory)) {
        New-Item -ItemType Directory -Path $directory -Force | Out-Null
    }
    $temporary = $BackupPath + '.tmp'
    $backup | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $temporary -Encoding UTF8
    Move-Item -LiteralPath $temporary -Destination $BackupPath -Force
}

function Apply-Preset {
    if (-not (Test-Path -LiteralPath $RegistryPath)) {
        throw "Registry key not found: $RegistryPath. Install usbip-win2 before applying the preset."
    }
    Require-WriteAccess $RegistryPath
    $first = Read-Dword $RegistryPath 'ReattachFirstDelay'
    $attempts = Read-Dword $RegistryPath 'ReattachMaxAttempts'
    if ($first -eq $preset.ReattachFirstDelay -and $attempts -eq $preset.ReattachMaxAttempts) {
        Write-Host 'usbip-win2 reattach preset is already applied (ReattachFirstDelay=5, ReattachMaxAttempts=1000).'
        return
    }
    Save-Backup
    Write-Dword $RegistryPath 'ReattachFirstDelay' ([uint32] $preset.ReattachFirstDelay)
    Write-Dword $RegistryPath 'ReattachMaxAttempts' ([uint32] $preset.ReattachMaxAttempts)
    Write-Host 'Applied the opt-in usbip-win2 reattach preset:'
    Write-Host '  ReattachFirstDelay  = 5'
    Write-Host '  ReattachMaxAttempts = 1000'
    Write-Host 'The driver clamps attempts to its 72-hour total-delay ceiling (about 549 attempts with a 5 s first delay and 480 s max delay).'
    Write-Host 'Reload the usbip2_ude driver or reboot Windows for the new values to take effect.'
    Write-Host "Revert with: $PSCommandPath -Action revert"
}

function Revert-Preset {
    if (-not (Test-Path -LiteralPath $RegistryPath)) {
        Write-Host "Registry key not found: $RegistryPath; nothing to revert."
        return
    }
    Require-WriteAccess $RegistryPath
    if (Test-Path -LiteralPath $BackupPath) {
        $backup = Get-Content -LiteralPath $BackupPath -Raw | ConvertFrom-Json
        foreach ($name in $preset.Keys) {
            $entry = $backup.values.PSObject.Properties[$name]
            if ($null -ne $entry -and $entry.Value.exists) {
                Write-Dword $RegistryPath $name ([uint32] $entry.Value.value)
                Write-Host "Restored $name = $($entry.Value.value)"
            } else {
                Remove-Dword $RegistryPath $name
                Write-Host "Removed $name (was not set before the preset)"
            }
        }
        Remove-Item -LiteralPath $BackupPath -Force -ErrorAction SilentlyContinue
        Write-Host 'Reverted the usbip-win2 reattach preset to the saved previous values.'
    } else {
        foreach ($name in $preset.Keys) {
            Remove-Dword $RegistryPath $name
        }
        Write-Host 'No backup found; removed the preset values so usbip-win2 defaults apply (30 s first delay, 20 attempts, 480 s max delay).'
    }
    Write-Host 'Reload the usbip2_ude driver or reboot Windows for the restored values to take effect.'
}

switch ($Action) {
    'status' { Show-Status }
    'apply' { Apply-Preset }
    'revert' { Revert-Preset }
}
