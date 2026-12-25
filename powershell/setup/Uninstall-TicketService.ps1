#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Entfernt den Windows-Dienst von Surrwerk Tickets.
.DESCRIPTION
    Das Skript entfernt den Dienst, die Firewall-Regel und die beiden Programmdateien. Datenbank, Konfiguration, Protokoll und
    Active Directory bleiben unverändert.
.EXAMPLE
    ./Uninstall-TicketService.ps1 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param([string] $ProgramFolder = "$env:ProgramFiles\SurrwerkTickets")

$ErrorActionPreference = 'Stop'
$name = 'SurrwerkTickets'

if ((Get-Service $name -ErrorAction SilentlyContinue) -and $PSCmdlet.ShouldProcess($name, 'Dienst stoppen und entfernen')) {
    Stop-Service $name
    Remove-Service $name
}
if ((Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue) -and $PSCmdlet.ShouldProcess($name, 'Firewall-Regel entfernen')) {
    Remove-NetFirewallRule -Name $name
}
foreach ($file in 'surrwerk-tickets.exe', 'surrwerk-tickets.alt.exe') {
    $path = Join-Path $ProgramFolder $file
    if ((Test-Path -LiteralPath $path) -and $PSCmdlet.ShouldProcess($path, 'Programmdatei löschen')) { Remove-Item -LiteralPath $path }
}
'Datenbank und Konfiguration sind noch vorhanden.'
