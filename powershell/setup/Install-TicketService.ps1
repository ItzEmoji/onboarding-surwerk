#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Installiert Surrwerk Tickets als Windows-Dienst oder aktualisiert eine bestehende Installation.
.DESCRIPTION
    Das Skript ändert:
    - Programmordner: kopiert surrwerk-tickets.exe, die vorherige Version bleibt als surrwerk-tickets.alt.exe
    - Dienst SurrwerkTickets: automatischer Start (verzögert), Neustart nach einem Fehler, eigenes virtuelles Konto ohne
      Administratorrechte
    - Rechte: das Dienstkonto darf den Ordner der Konfiguration lesen und schreiben
    - Firewall: eine Regel für den Port, nur im Domänenprofil

    Vorher mit Initialize-Database.ps1 die Konfiguration anlegen. Bei einer Aktualisierung die Datenbank sichern.
.PARAMETER Source
    Pfad zur neuen surrwerk-tickets.exe.
.PARAMETER Port
    Port aus server.listen in config.toml, für die Firewall-Regel.
.PARAMETER NoFirewallRule
    Keine Regel anlegen. Die Weboberfläche ist dann nur auf dem Server selbst erreichbar.
.EXAMPLE
    ./Install-TicketService.ps1 -WhatIf
.EXAMPLE
    ./Install-TicketService.ps1 -Source C:\Temp\surrwerk-tickets.exe

    Aktualisiert den Dienst auf diese Version.
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param(
    [string] $Source = "$PSScriptRoot\..\..\surrwerk-tickets.exe",
    [string] $ProgramFolder = "$env:ProgramFiles\SurrwerkTickets",
    [string] $ConfigPath = "$env:ProgramData\SurrwerkTickets\config.toml",
    [ValidateRange(1, 65535)] [int] $Port = 8080,
    [switch] $NoFirewallRule
)

$ErrorActionPreference = 'Stop'
$name = 'SurrwerkTickets' # serviceName in cmd/surrwerk-tickets/service_windows.go
$exe = Join-Path $ProgramFolder 'surrwerk-tickets.exe'
if (-not (Test-Path -LiteralPath $Source)) { throw "Programm nicht gefunden: $Source" }
if (-not (Test-Path -LiteralPath $ConfigPath)) { throw "Konfiguration nicht gefunden: $ConfigPath. Zuerst Initialize-Database.ps1 ausführen." }

function Invoke-Sc {
    & sc.exe @args | Out-Null
    if ($LASTEXITCODE) { throw "sc.exe $($args[0]) ist fehlgeschlagen (Code $LASTEXITCODE)." }
}

$service = Get-Service $name -ErrorAction SilentlyContinue
if ($service -and $service.Status -ne 'Stopped' -and $PSCmdlet.ShouldProcess($name, 'Dienst für die Aktualisierung stoppen')) {
    Stop-Service $name
}

if ($PSCmdlet.ShouldProcess($exe, 'Programm kopieren')) {
    $null = New-Item -ItemType Directory -Force -Path $ProgramFolder
    if (Test-Path -LiteralPath $exe) { Copy-Item -LiteralPath $exe (Join-Path $ProgramFolder 'surrwerk-tickets.alt.exe') -Force }
    Copy-Item -LiteralPath $Source $exe -Force
}

if ($PSCmdlet.ShouldProcess($name, $service ? 'Dienst anpassen' : 'Dienst anlegen')) {
    if (-not $service) {
        $null = New-Service -Name $name -BinaryPathName "`"$exe`" --config `"$ConfigPath`"" -DisplayName 'Surrwerk Tickets' `
            -Description 'Ticketsystem für Ein- und Austritte der Surrwerk AG' -StartupType Automatic
    }
    # Delayed: MySQL and Active Directory need their time after a restart of the server.
    Invoke-Sc config $name start= delayed-auto obj= "NT SERVICE\$name"
    Invoke-Sc failure $name reset= 86400 actions= restart/10000/restart/30000/restart/60000
    Invoke-Sc failureflag $name 1
}

$folder = Split-Path $ConfigPath
if ($PSCmdlet.ShouldProcess($folder, "Zugriff für NT SERVICE\$name erlauben")) {
    & icacls.exe $folder /grant "NT SERVICE\${name}:(OI)(CI)M" | Out-Null
    if ($LASTEXITCODE) { throw "Die Rechte von $folder konnten nicht gesetzt werden." }
}

if (-not $NoFirewallRule -and $PSCmdlet.ShouldProcess("TCP $Port, Domänenprofil", 'Firewall-Regel setzen')) {
    if (Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue) {
        Set-NetFirewallRule -Name $name -LocalPort $Port -Program $exe
    } else {
        $null = New-NetFirewallRule -Name $name -DisplayName 'Surrwerk Tickets' -Direction Inbound -Action Allow -Protocol TCP `
            -LocalPort $Port -Program $exe -Profile Domain
    }
}

if ($PSCmdlet.ShouldProcess($name, 'Dienst starten')) {
    Start-Service $name
    "Dienst gestartet. Weboberfläche: http://$([Environment]::MachineName.ToLower()):$Port"
    "Ersten Administrator einrichten: & '$exe' --config '$ConfigPath' --create-admin admin"
}
