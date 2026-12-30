#Requires -Version 7.0

<#
.SYNOPSIS
    Starts an offboarding in the ticket system.
.DESCRIPTION
    The script sends the information to the REST API and returns the case number and a link.
    The ticket system locks the account later, not this script.
.PARAMETER Person
    Personnel number or login name, e.g. 10042 or lea.mueller.
.PARAMETER ExitDate
    Exit date (end of the employment contract) in the format YYYY-MM-DD.
.PARAMETER LastWorkDay
    Last working day in the format YYYY-MM-DD. It can be before the exit date because of holidays.
.PARAMETER Token
    API token with the permission cases:create. Without it, the script uses the environment variable
    SURRWERK_API_TOKEN. The token is never printed or stored.
.PARAMETER BaseUrl
    Address of the ticket system.
.EXAMPLE
    ./Start-Offboarding.ps1 -Person lea.mueller -ExitDate 2027-06-30 -LastWorkDay 2027-06-25
.EXAMPLE
    ./Start-Offboarding.ps1 10042 2027-06-30 2027-06-30 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory, Position = 0)] [string] $Person,
    [Parameter(Mandatory, Position = 1)] [string] $ExitDate,
    [Parameter(Mandatory, Position = 2)] [string] $LastWorkDay,
    [securestring] $Token,
    [string] $BaseUrl = 'http://localhost:8080'
)

$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/Invoke-TicketApi.ps1"

$body = @{ exitDate = $ExitDate; lastWorkDay = $LastWorkDay }
$body[$Person -match '^\d+$' ? 'personnelNumber' : 'login'] = $Person

if (-not $PSCmdlet.ShouldProcess("$Person, last working day $LastWorkDay", 'Start offboarding')) { return }
try {
    $case = Invoke-TicketApi /api/v1/offboardings -Body $body -Token $Token -BaseUrl $BaseUrl
} catch {
    Write-Error "${Person}: $($_.Exception.Message)" -ErrorAction Continue
    exit 1
}
$case.warnings | ForEach-Object { Write-Warning "${Person}: $_" }
[pscustomobject]@{ CaseNumber = $case.caseNumber; Url = $case.url }
