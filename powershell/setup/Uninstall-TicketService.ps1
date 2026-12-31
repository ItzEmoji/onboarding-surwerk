#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Removes the Windows service of Surrwerk Tickets.
.DESCRIPTION
    The script removes the service, the firewall rule and the two program files. The database, configuration, log and
    Active Directory stay as they are.
.EXAMPLE
    ./Uninstall-TicketService.ps1 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param([string] $ProgramFolder = "$env:ProgramFiles\SurrwerkTickets")

$ErrorActionPreference = 'Stop'
$name = 'SurrwerkTickets'

if ((Get-Service $name -ErrorAction SilentlyContinue) -and $PSCmdlet.ShouldProcess($name, 'Stop and remove service')) {
    Stop-Service $name
    Remove-Service $name
}
if ((Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue) -and $PSCmdlet.ShouldProcess($name, 'Remove firewall rule')) {
    Remove-NetFirewallRule -Name $name
}
foreach ($file in 'surrwerk-tickets.exe', 'surrwerk-tickets.alt.exe') {
    $path = Join-Path $ProgramFolder $file
    if ((Test-Path -LiteralPath $path) -and $PSCmdlet.ShouldProcess($path, 'Delete program file')) { Remove-Item -LiteralPath $path }
}
'The database and the configuration still exist.'
