#requires -Version 5.1
<#
.SYNOPSIS
  Runs the AnyUSB example end to end on one Windows machine with two real
  anyusbd agents on loopback and the development mock USB backend.

.DESCRIPTION
  Builds anyusbd, anyusb and examples/mock-pyocd, starts two isolated agents
  (separate data directories and named pipes, loopback peer and UI listeners),
  then drives the real CLI through pairing, managed sharing, connect, remote
  health/log, audit, peer-policy ACL, service allowlist and a TCP forward to
  examples/mock-pyocd. Everything stays on 127.0.0.1; no USB hardware, admin
  rights or external network are needed. The mock backend is development only
  and is never hardware compatibility evidence.

.PARAMETER Go
  Go toolchain command used to build the binaries (default: go).

.PARAMETER HoldSeconds
  Keep both agents and the mock probe running for this many seconds after the
  CLI steps so the dashboard URLs can be opened in a browser. The script waits
  for <run dir>\stop to appear, or for the timeout, then stops everything.

.PARAMETER RunDir
  Directory for binaries, agent data and logs (default: %TEMP%\anyusb-example-<pid>).

.PARAMETER Keep
  Keep the run directory (binaries, data, logs) after the run.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File examples\run-demo.ps1
#>
param(
    [string]$Go = 'go',
    [int]$HoldSeconds = 0,
    [string]$RunDir = '',
    [switch]$Keep
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$repo = Split-Path -Parent $PSScriptRoot
if ($RunDir) {
    $runDir = $RunDir
} else {
    $runDir = Join-Path $env:TEMP ("anyusb-example-" + $PID)
}
$binDir = Join-Path $runDir 'bin'
$hostDir = Join-Path $runDir 'host'
$clientDir = Join-Path $runDir 'client'
$logFile = Join-Path $runDir 'demo.log'
New-Item -ItemType Directory -Force -Path $binDir, $hostDir, $clientDir | Out-Null

$script:anyusbExe = Join-Path $binDir 'anyusb.exe'
$script:anyusbdExe = Join-Path $binDir 'anyusbd.exe'
$script:mockPyocdExe = Join-Path $binDir 'mock-pyocd.exe'
$script:procs = New-Object System.Collections.ArrayList

function Write-Demo {
    param([string]$Text = '')
    [Console]::Out.WriteLine($Text)
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        try {
            Add-Content -LiteralPath $logFile -Value $Text -Encoding UTF8 -ErrorAction Stop
            return
        } catch {
            Start-Sleep -Milliseconds 25
        }
    }
}

function Get-FreePort {
    $listener = New-Object System.Net.Sockets.TcpListener([System.Net.IPAddress]::Loopback, 0)
    $listener.Start()
    $port = $listener.LocalEndpoint.Port
    $listener.Stop()
    return $port
}

function Invoke-Cli {
    param(
        [string]$Socket,
        [string[]]$Arguments,
        [switch]$AllowFailure
    )
    $display = "anyusb -socket $Socket " + ($Arguments -join ' ')
    Write-Demo "> $display"
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $output = @(& $script:anyusbExe -socket $Socket @Arguments 2>&1 | ForEach-Object { "$_" })
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previous
    }
    foreach ($line in $output) { Write-Demo $line }
    if ($code -ne 0 -and -not $AllowFailure) {
        throw "command failed with exit code ${code}: $display"
    }
    return $output
}

function Wait-Agent {
    param([string]$Socket, [int]$TimeoutSeconds = 20)
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        & $script:anyusbExe -socket $Socket list *> $null
        if ($LASTEXITCODE -eq 0) { return }
        Start-Sleep -Milliseconds 250
    }
    throw "agent on $Socket did not answer within ${TimeoutSeconds}s"
}

function Wait-Tcp {
    param([int]$Port, [int]$TimeoutSeconds = 10)
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        $client = New-Object System.Net.Sockets.TcpClient
        try {
            $client.Connect('127.0.0.1', $Port)
            return
        } catch {
            Start-Sleep -Milliseconds 150
        } finally {
            $client.Close()
        }
    }
    throw "127.0.0.1:$Port did not accept connections within ${TimeoutSeconds}s"
}

function Wait-DeviceAvailable {
    param([string]$Socket, [string]$Device, [int]$TimeoutSeconds = 10)
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        $previous = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        try {
            $raw = @(& $script:anyusbExe -socket $Socket -json list --shared 2>$null)
            $code = $LASTEXITCODE
        } finally {
            $ErrorActionPreference = $previous
        }
        if ($code -eq 0 -and $raw.Count -gt 0) {
            try {
                $devices = @(($raw -join "`n") | ConvertFrom-Json)
                foreach ($item in $devices) {
                    if ($item.id -eq $Device -and -not $item.lease_mode) { return }
                }
            } catch { }
        }
        Start-Sleep -Milliseconds 200
    }
    throw "device $Device is still leased after ${TimeoutSeconds}s"
}

function Invoke-LocalApi {
    param([string]$PipeName, [string]$Method, [string]$Path)
    $pipe = New-Object System.IO.Pipes.NamedPipeClientStream('.', $PipeName, [System.IO.Pipes.PipeDirection]::InOut)
    try {
        $pipe.Connect(3000)
        $request = "$Method $Path HTTP/1.1`r`nHost: anyusb`r`nConnection: close`r`n`r`n"
        $bytes = [System.Text.Encoding]::ASCII.GetBytes($request)
        $pipe.Write($bytes, 0, $bytes.Length)
        $pipe.Flush()
        $reader = New-Object System.IO.StreamReader($pipe)
        return $reader.ReadToEnd()
    } finally {
        $pipe.Dispose()
    }
}

function Invoke-EchoProbe {
    param([int]$Port, [string]$Line)
    $client = New-Object System.Net.Sockets.TcpClient
    $client.Connect('127.0.0.1', $Port)
    try {
        $stream = $client.GetStream()
        $stream.ReadTimeout = 5000
        $writer = New-Object System.IO.StreamWriter($stream)
        $writer.AutoFlush = $true
        $reader = New-Object System.IO.StreamReader($stream)
        $greeting = $reader.ReadLine()
        $writer.WriteLine($Line)
        $reply = $reader.ReadLine()
        return @($greeting, $reply)
    } finally {
        $client.Close()
    }
}

try {
    Write-Demo "== AnyUSB example run =="
    Write-Demo "repo: $repo"
    Write-Demo "run dir: $runDir"
    Write-Demo ""

    Write-Demo "== build =="
    Push-Location $repo
    try {
        & $Go build -o $script:anyusbdExe ./agent/cmd/anyusbd
        if ($LASTEXITCODE -ne 0) { throw "go build anyusbd failed" }
        & $Go build -o $script:anyusbExe ./cli
        if ($LASTEXITCODE -ne 0) { throw "go build anyusb failed" }
        & $Go build -o $script:mockPyocdExe ./examples/mock-pyocd
        if ($LASTEXITCODE -ne 0) { throw "go build mock-pyocd failed" }
    } finally {
        Pop-Location
    }
    Write-Demo "built anyusbd.exe, anyusb.exe, mock-pyocd.exe"
    Write-Demo ""

    $hostPeerPort = Get-FreePort
    $clientPeerPort = Get-FreePort
    $hostUIPort = Get-FreePort
    $clientUIPort = Get-FreePort
    $mockPort = Get-FreePort
    $forwardPort = Get-FreePort
    $hostSocket = "\\.\pipe\anyusb-example-$PID-host"
    $clientSocket = "\\.\pipe\anyusb-example-$PID-client"
    $clientPipe = "anyusb-example-$PID-client"

    $mockProc = Start-Process -FilePath $script:mockPyocdExe -ArgumentList @('-listen', "127.0.0.1:$mockPort") -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $runDir 'mock-pyocd.log') -RedirectStandardError (Join-Path $runDir 'mock-pyocd.err')
    [void]$script:procs.Add($mockProc)
    Wait-Tcp -Port $mockPort

    $hostProc = Start-Process -FilePath $script:anyusbdExe -ArgumentList @('-dev-scenario', 'basic', '-data', $hostDir, '-socket', $hostSocket, '-peer-listen', "127.0.0.1:$hostPeerPort", '-ui-listen', "127.0.0.1:$hostUIPort", '-advertise', "127.0.0.1:$hostPeerPort", '-name', 'ExampleHost') -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $hostDir 'stdout.log') -RedirectStandardError (Join-Path $hostDir 'stderr.log')
    [void]$script:procs.Add($hostProc)
    $clientProc = Start-Process -FilePath $script:anyusbdExe -ArgumentList @('-dev-scenario', 'basic', '-data', $clientDir, '-socket', $clientSocket, '-peer-listen', "127.0.0.1:$clientPeerPort", '-ui-listen', "127.0.0.1:$clientUIPort", '-advertise', "127.0.0.1:$clientPeerPort", '-name', 'ExampleClient') -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $clientDir 'stdout.log') -RedirectStandardError (Join-Path $clientDir 'stderr.log')
    [void]$script:procs.Add($clientProc)
    Wait-Agent -Socket $hostSocket
    Wait-Agent -Socket $clientSocket
    Write-Demo "started host agent (peer 127.0.0.1:$hostPeerPort, ui 127.0.0.1:$hostUIPort) and client agent (peer 127.0.0.1:$clientPeerPort, ui 127.0.0.1:$clientUIPort)"
    Write-Demo ""

    Write-Demo "== 1. doctor on the host (development mock backend) =="
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('doctor'))
    Write-Demo ""

    Write-Demo "== 2. host lists its local device and shares it (managed) =="
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('list'))
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('share', '--managed', 'mock-port-1'))
    Write-Demo ""

    Write-Demo "== 3. pair the client with the host using a 4-digit invite =="
    $invite = Invoke-Cli -Socket $hostSocket -Arguments @('pair', 'invite')
    $code = $null
    foreach ($line in $invite) {
        if ($line -match 'Invite code:\s*(\d+)') { $code = $Matches[1] }
    }
    if (-not $code) { throw "could not read the invite code from: $($invite -join ' | ')" }
    $paired = Invoke-Cli -Socket $clientSocket -Arguments @('pair', "127.0.0.1:$hostPeerPort", $code)
    $peerId = $null
    foreach ($line in $paired) {
        if ($line -match 'Paired with .* \(([^)]+)\) at ') { $peerId = $Matches[1] }
    }
    if (-not $peerId) { throw "could not read the peer id from: $($paired -join ' | ')" }
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('peers'))
    $hostPeers = Invoke-Cli -Socket $hostSocket -Arguments @('peers')
    $clientPeerId = $null
    foreach ($line in $hostPeers) {
        if ($line -match '^ExampleClient\s+(\S+)') { $clientPeerId = $Matches[1] }
    }
    if (-not $clientPeerId) { throw "could not read the client peer id from the host: $($hostPeers -join ' | ')" }
    Write-Demo ""

    Write-Demo "== 4. client sees the shared device and connects (mock attach) =="
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('list', '--peer', $peerId))
    $connected = Invoke-Cli -Socket $clientSocket -Arguments @('connect', '--peer', $peerId, 'mock-port-1', '--wait', '30s')
    $connectionId = $null
    foreach ($line in $connected) {
        if ($line -match '^Connection (\S+):') { $connectionId = $Matches[1] }
    }
    if (-not $connectionId) { throw "could not read the connection id from: $($connected -join ' | ')" }
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('list', '--imports'))
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('list', '--connections'))
    Write-Demo ""

    Write-Demo "== 5. remote health and log through the paired channel =="
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('remote', 'health', $peerId))
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('remote', 'log', $peerId, '--lines', '4'))
    Write-Demo ""

    Write-Demo "== 6. host audit log (JSONL in the host data dir) =="
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('audit', '--limit', '12'))
    Write-Demo ""

    Write-Demo "== 7. per-peer ACL: allow view only, then clear =="
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('peer-policy', $clientPeerId, '--caps', 'view'))
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('peer-policy'))
    Write-Demo "client lists shared devices while only view is allowed:"
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('list', '--peer', $peerId))
    Write-Demo "client asks for remote health while only view is allowed:"
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('remote', 'health', $peerId) -AllowFailure)
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('audit', '--action', 'acl.denied', '--limit', '3'))
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('peer-policy', $clientPeerId, '--clear'))
    Write-Demo "client asks again after the policy is cleared:"
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('remote', 'health', $peerId))
    Write-Demo ""

    Write-Demo "== 8. debug relay: allow pyocd on the host and forward it =="
    Write-Demo "the relay takes a service lease, so the client releases its USB/IP connection first:"
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('disconnect', '--connection', $connectionId))
    Wait-DeviceAvailable -Socket $hostSocket -Device 'mock-port-1'
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('list', '--shared'))
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('service', 'allow', 'pyocd', '--port', "$mockPort"))
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('service', 'list'))
    $fwdOut = Join-Path $runDir 'forward.json'
    $fwdErr = Join-Path $runDir 'forward.err'
    $fwdProc = Start-Process -FilePath $script:anyusbExe -ArgumentList @('-socket', $clientSocket, '-json', 'forward', '--peer', $peerId, '--device', 'mock-port-1', '--service', 'pyocd', '--local-port', "$forwardPort") -PassThru -WindowStyle Hidden -RedirectStandardOutput $fwdOut -RedirectStandardError $fwdErr
    [void]$script:procs.Add($fwdProc)
    $forward = $null
    $deadline = (Get-Date).AddSeconds(15)
    while ((Get-Date) -lt $deadline) {
        if (Test-Path -LiteralPath $fwdOut) {
            $text = Get-Content -LiteralPath $fwdOut -Raw -ErrorAction SilentlyContinue
            if ($text -and $text.Trim().Length -gt 0) {
                try { $forward = $text.Trim() | ConvertFrom-Json } catch { $forward = $null }
                if ($forward) { break }
            }
        }
        Start-Sleep -Milliseconds 150
    }
    if (-not $forward) { throw "forward did not start; stderr: $(Get-Content -LiteralPath $fwdErr -Raw -ErrorAction SilentlyContinue)" }
    Write-Demo "> anyusb -socket $clientSocket forward --peer $peerId --device mock-port-1 --service pyocd --local-port $forwardPort"
    Write-Demo "Forwarding $($forward.service) on $($forward.peer.Substring(0, 12)) ($($forward.device)) at $($forward.local)"
    if ($forward.hint) { Write-Demo "Hint: $($forward.hint)" }
    Write-Demo ""
    Write-Demo "host service list while the forward holds a service lease:"
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('service', 'list'))
    Write-Demo ""
    Write-Demo "sending a JSON line through the relay to examples/mock-pyocd:"
    $probeLine = '{"jsonrpc":"2.0","id":1,"method":"probe.info"}'
    Write-Demo "  -> $probeLine"
    $reply = Invoke-EchoProbe -Port $forwardPort -Line $probeLine
    foreach ($line in $reply) { Write-Demo "  <- $line" }
    Write-Demo ""
    Write-Demo "stopping the forward through the local API (DELETE /v1/mesh/forwards/$($forward.id)):"
    $deleteResponse = Invoke-LocalApi -PipeName $clientPipe -Method 'DELETE' -Path "/v1/mesh/forwards/$($forward.id)"
    $statusLine = ($deleteResponse -split "`r?`n")[0]
    Write-Demo "  $statusLine"
    $deadline = (Get-Date).AddSeconds(10)
    while ((Get-Date) -lt $deadline -and -not $fwdProc.HasExited) { Start-Sleep -Milliseconds 100 }
    Write-Demo ""

    Write-Demo "== 9. audit after the relay (host lease/tunnel, client forward) =="
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('audit', '--limit', '6'))
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('audit', '--limit', '4'))
    Write-Demo ""

    Write-Demo "== 10. reconnect for the dashboards and print the authorized URLs =="
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('connect', '--peer', $peerId, 'mock-port-1', '--wait', '30s'))
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('list', '--imports'))
    [void](Invoke-Cli -Socket $hostSocket -Arguments @('ui'))
    [void](Invoke-Cli -Socket $clientSocket -Arguments @('ui'))
    Write-Demo ""

    if ($HoldSeconds -gt 0) {
        $stopFile = Join-Path $runDir 'stop'
        Write-Demo "== holding for $HoldSeconds s: open the dashboard URLs above; create $stopFile to stop early =="
        $deadline = (Get-Date).AddSeconds($HoldSeconds)
        while ((Get-Date) -lt $deadline -and -not (Test-Path -LiteralPath $stopFile)) {
            Start-Sleep -Milliseconds 250
        }
        Write-Demo ""
    }

    Write-Demo "== done =="
} catch {
    Write-Demo "ERROR: $($_.Exception.Message)"
    throw
} finally {
    foreach ($proc in $script:procs) {
        if ($proc -and -not $proc.HasExited) {
            try { Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue } catch { }
        }
    }
    if (-not $Keep) {
        Start-Sleep -Milliseconds 300
        Remove-Item -LiteralPath $runDir -Recurse -Force -ErrorAction SilentlyContinue
    } else {
        [Console]::Out.WriteLine("kept run dir: $runDir")
    }
}
