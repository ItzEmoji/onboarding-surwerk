#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Installs Surrwerk Tickets as a Windows service or updates an existing installation.
.DESCRIPTION
    The script changes:
    - program folder: copies surrwerk-tickets.exe, the previous version stays as surrwerk-tickets.alt.exe
    - service SurrwerkTickets: automatic start (delayed), restart after a failure, its own virtual account without
      administrator rights
    - permissions: the service account may read and write the folder of the configuration
    - firewall: one rule for the port, only in the domain profile, if the program is reachable from the network

    Create the configuration with Initialize-Database.ps1 first, and switch HTTPS on with New-WebCertificate.ps1. Back up the database before an update.
.PARAMETER Source
    Path to the new surrwerk-tickets.exe.
.PARAMETER Port
    Port from server.listen in config.toml, for the firewall rule.
.PARAMETER NoFirewallRule
    Do not create a rule. The web interface is then only reachable on the server itself.
.EXAMPLE
    ./Install-TicketService.ps1 -WhatIf
.EXAMPLE
    ./Install-TicketService.ps1 -Source C:\Temp\surrwerk-tickets.exe

    Updates the service to this version.
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param(
    [string] $Source = "$PSScriptRoot\..\..\surrwerk-tickets.exe",
    [string] $ProgramFolder = "$env:ProgramFiles\SurrwerkTickets",
    [string] $ConfigPath = "$env:ProgramData\SurrwerkTickets\config.toml",
    [switch] $NoFirewallRule
)

$ErrorActionPreference = 'Stop'
$name = 'SurrwerkTickets' # serviceName in cmd/surrwerk-tickets/service_windows.go
$exe = Join-Path $ProgramFolder 'surrwerk-tickets.exe'
if (-not (Test-Path -LiteralPath $Source)) { throw "Program not found: $Source" }
if (-not (Test-Path -LiteralPath $ConfigPath)) { throw "Configuration not found: $ConfigPath. Run Initialize-Database.ps1 first." }

# The configuration decides about address, port and HTTPS.
$config = Get-Content -LiteralPath $ConfigPath -Raw
if ($config -notmatch '(?m)^\s*listen\s*=\s*["''](?<host>.*):(?<port>\d+)["'']') { throw "$ConfigPath contains no address in server.listen." }
$port = [int] $Matches.port
$onlyHere = $Matches.host -match '^(localhost|127\..*|\[::1\])$'
$https = $config -match '(?m)^\s*tls_cert\s*=\s*["''][^"'']'
if (-not $onlyHere -and -not $https) {
    throw 'Without HTTPS, the program refuses an address that others can reach. Run New-WebCertificate.ps1 first.'
}

function Invoke-Sc {
    & sc.exe @args | Out-Null
    if ($LASTEXITCODE) { throw "sc.exe $($args[0]) has failed (code $LASTEXITCODE)." }
}

$service = Get-Service $name -ErrorAction SilentlyContinue
if ($service -and $service.Status -ne 'Stopped' -and $PSCmdlet.ShouldProcess($name, 'Stop the service for the update')) {
    Stop-Service $name
}

if ($PSCmdlet.ShouldProcess($exe, 'Copy the program')) {
    $null = New-Item -ItemType Directory -Force -Path $ProgramFolder
    if (Test-Path -LiteralPath $exe) { Copy-Item -LiteralPath $exe (Join-Path $ProgramFolder 'surrwerk-tickets.alt.exe') -Force }
    Copy-Item -LiteralPath $Source $exe -Force
}

if ($PSCmdlet.ShouldProcess($name, $service ? 'Adjust service' : 'Create service')) {
    if (-not $service) {
        $null = New-Service -Name $name -BinaryPathName "`"$exe`" --config `"$ConfigPath`"" -DisplayName 'Surrwerk Tickets' `
            -Description 'Ticket system for onboarding and offboarding at Surrwerk AG' -StartupType Automatic
    }
    # Delayed: MySQL and Active Directory need their time after a restart of the server.
    Invoke-Sc config $name start= delayed-auto obj= "NT SERVICE\$name"
    Invoke-Sc failure $name reset= 86400 actions= restart/10000/restart/30000/restart/60000
    Invoke-Sc failureflag $name 1
}

$folder = Split-Path $ConfigPath
if ($PSCmdlet.ShouldProcess($folder, "Allow access for NT SERVICE\$name")) {
    & icacls.exe $folder /grant "NT SERVICE\${name}:(OI)(CI)M" | Out-Null
    if ($LASTEXITCODE) { throw "The permissions of $folder could not be set." }
}

if (-not $NoFirewallRule -and -not $onlyHere -and $PSCmdlet.ShouldProcess("TCP $port, domain profile", 'Set firewall rule')) {
    if (Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue) {
        Set-NetFirewallRule -Name $name -LocalPort $port -Program $exe
    } else {
        $null = New-NetFirewallRule -Name $name -DisplayName 'Surrwerk Tickets' -Direction Inbound -Action Allow -Protocol TCP `
            -LocalPort $port -Program $exe -Profile Domain
    }
}

if ($PSCmdlet.ShouldProcess($name, 'Start service')) {
    Start-Service $name
    "Service started. Web interface: $($https ? 'https' : 'http')://$($onlyHere ? 'localhost' : [Net.Dns]::GetHostEntry('localhost').HostName):$port"
    "First installation: open this address on the server. The code for the setup is in $(Join-Path (Split-Path $ConfigPath) 'setup-code.txt')"
}
