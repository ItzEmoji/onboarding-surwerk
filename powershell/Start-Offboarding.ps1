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
.PARAMETER Actor
    Name for the history. It appears there with the note "via API, not verified".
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
    [string] $Actor = [Environment]::UserName,
    [string] $BaseUrl = 'http://localhost:8080'
)

$ErrorActionPreference = 'Stop'

$body = @{ exitDate = $ExitDate; lastWorkDay = $LastWorkDay; actor = $Actor }
$body[$Person -match '^\d+$' ? 'personnelNumber' : 'login'] = $Person

if (-not $PSCmdlet.ShouldProcess("$Person, last working day $LastWorkDay", 'Start offboarding')) { return }
try {
    $case = Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/v1/offboardings" `
        -ContentType 'application/json; charset=utf-8' -Body ($body | ConvertTo-Json)
} catch {
    # The server explains the problem in JSON. Without an answer, the message of PowerShell must do.
    $message = try { ($_.ErrorDetails.Message | ConvertFrom-Json).error.message } catch { $null }
    Write-Error "${Person}: $($message ?? $_.Exception.Message)" -ErrorAction Continue
    exit 1
}
$case.warnings | ForEach-Object { Write-Warning "${Person}: $_" }
[pscustomobject]@{ CaseNumber = $case.caseNumber; Url = $case.url }
