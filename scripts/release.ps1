[CmdletBinding()]
param(
    [string] $Go = 'go',
    [string] $Version,
    [switch] $Draft,
    [switch] $SkipBuild,
    [switch] $NoUpload
)
# Builds every supported target, packages the release archives the updater
# expects (anyusb-vX.Y.Z-<os>-<arch>.zip / .tar.gz + checksums.txt) and creates
# a GitHub release with gh. Draft by default: publishing is a manual step.
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    if (-not $SkipBuild) {
        & (Join-Path $PSScriptRoot 'build.ps1') -Go $Go
        if ($LASTEXITCODE -ne 0) { throw 'build failed' }
    }
    if (-not $Version) {
        $package = Get-Content 'desktop/package.json' -Raw | ConvertFrom-Json
        $Version = [string] $package.version
    }
    $releaseDir = Join-Path 'dist' "release-v$Version"
    if (Test-Path $releaseDir) { Remove-Item $releaseDir -Recurse -Force }
    New-Item -ItemType Directory -Path $releaseDir | Out-Null

    foreach ($target in @('windows-amd64', 'windows-arm64', 'linux-amd64', 'linux-arm64')) {
        $binDir = Join-Path 'dist' $target
        if ($target -like 'windows-*') {
            $extension = '.exe'
            $archiveName = "anyusb-v$Version-$target.zip"
            $archivePath = Join-Path $releaseDir $archiveName
            Compress-Archive -Path (Join-Path $binDir "anyusbd$extension"), (Join-Path $binDir "anyusb$extension"), (Join-Path $PSScriptRoot 'install-windows.ps1'), (Join-Path $PSScriptRoot 'usbip-win2-preset.ps1') -DestinationPath $archivePath -Force
        } else {
            $archiveName = "anyusb-v$Version-$target.tar.gz"
            $archivePath = Join-Path $releaseDir $archiveName
            tar -czf $archivePath -C $binDir anyusbd anyusb
            if ($LASTEXITCODE -ne 0) { throw "tar failed for $target" }
        }
        $hash = (Get-FileHash $archivePath -Algorithm SHA256).Hash.ToLower()
        Add-Content -Path (Join-Path $releaseDir 'checksums.txt') -Value "$hash  $archiveName"
    }

    $arguments = @('release', 'create', "v$Version")
    if ($Draft) { $arguments += '--draft' }
    $arguments += @('--generate-notes', "--title", "AnyUSB v$Version", (Get-ChildItem $releaseDir | ForEach-Object { $_.FullName }))
    if ($NoUpload) {
        Write-Host "NOUPLOAD: archives + checksums.txt ready in $releaseDir; gh release create v$Version would run with $($arguments.Count) arguments"
    } else {
        & gh @arguments
        if ($LASTEXITCODE -ne 0) { throw 'gh release create failed' }
        Write-Host "release v$Version created from $releaseDir"
    }
} finally {
    Pop-Location
}
