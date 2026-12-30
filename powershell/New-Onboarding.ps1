#Requires -Version 7.0

<#
.SYNOPSIS
    Starts an onboarding in the ticket system.
.DESCRIPTION
    The script checks the IBAN, sends the master data to the REST API and returns the case number and a link.
    It changes nothing in Active Directory. The ticket system does that later.

    An invalid IBAN only causes a warning: the case starts, and Finance receives a ticket.
    If other information is missing, HR receives a ticket to complete it.

    With -CsvPath, the script starts one case per row. The columns have the names of the parameters
    (FirstName, LastName, EntryDate, Function, Department, Supervisor, Workload, Location, Iban).
    The separator is a comma or a semicolon, and the file must be saved as UTF-8.
.PARAMETER EntryDate
    Start date in the format YYYY-MM-DD.
.PARAMETER Supervisor
    User name of the supervisor in the ticket system, e.g. hans.meier.
.PARAMETER Workload
    Workload in per cent, 1 to 100.
.PARAMETER CsvPath
    Path to a CSV file with one row per person.
.PARAMETER Actor
    Name for the history. It appears there with the note "via API, not verified".
.PARAMETER BaseUrl
    Address of the ticket system.
.EXAMPLE
    ./New-Onboarding.ps1 -FirstName Lea -LastName Müller -EntryDate 2027-02-01 -Function 'Administrative assistant' `
        -Department Finance -Supervisor hans.meier -Workload 80 -Location Headquarters -Iban 'CH93 0076 2011 6238 5295 7'
.EXAMPLE
    ./New-Onboarding.ps1 -CsvPath ./onboardings.csv -WhatIf

    Shows which cases would be started and already checks all IBANs.
#>
[CmdletBinding(SupportsShouldProcess, DefaultParameterSetName = 'Person')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Person')] [string] $FirstName,
    [Parameter(Mandatory, ParameterSetName = 'Person')] [string] $LastName,
    [Parameter(ParameterSetName = 'Person')] [string] $EntryDate,
    [Parameter(ParameterSetName = 'Person')] [string] $Function,
    [Parameter(ParameterSetName = 'Person')] [string] $Department,
    [Parameter(ParameterSetName = 'Person')] [string] $Supervisor,
    [Parameter(ParameterSetName = 'Person')] [string] $Workload,
    [Parameter(ParameterSetName = 'Person')] [string] $Location,
    [Parameter(ParameterSetName = 'Person')] [string] $Iban,
    [Parameter(Mandatory, ParameterSetName = 'Csv')] [string] $CsvPath,
    [string] $Actor = [Environment]::UserName,
    [string] $BaseUrl = 'http://localhost:8080'
)

$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/Test-Iban.ps1"

if ($CsvPath) {
    $text = Get-Content -LiteralPath $CsvPath -Raw
    if ($text -match "`u{FFFD}") {
        throw "The file $CsvPath is not saved as UTF-8, so accented letters were lost. In Excel, choose 'CSV UTF-8'."
    }
    $header = ($text -split "`r?`n", 2)[0]
    $people = @($text | ConvertFrom-Csv -Delimiter ($header.Contains(';') ? ';' : ','))
} else {
    $people = @([pscustomobject]$PSBoundParameters)
}

$fields = 'firstName', 'lastName', 'entryDate', 'function', 'department', 'supervisor', 'workload', 'location', 'iban'
$failed = 0
$line = 1 # the header
foreach ($person in $people) {
    $line++
    $name = "$($person.FirstName) $($person.LastName)"
    $where = $CsvPath ? "Row $line ($name)" : $name

    $check = Test-Iban "$($person.Iban)"
    if (-not $check.Valid) {
        Write-Warning "${where}: $($check.Reason). The case starts anyway, and Finance clarifies the number."
    }

    $body = @{ actor = $Actor }
    foreach ($field in $fields) {
        if ($person.$field) { $body[$field] = "$($person.$field)" }
    }
    if (-not $PSCmdlet.ShouldProcess("$where, start date $($person.EntryDate)", 'Start onboarding')) { continue }
    try {
        $case = Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/v1/onboardings" `
            -ContentType 'application/json; charset=utf-8' -Body ($body | ConvertTo-Json)
        # The IBAN was already reported above.
        $case.warnings | Where-Object { $_ -notlike '*IBAN*' } | ForEach-Object { Write-Warning "${where}: $_" }
        [pscustomobject]@{ Name = $name; CaseNumber = $case.caseNumber; Url = $case.url }
    } catch {
        # The server explains the problem in JSON. Without an answer, the message of PowerShell must do.
        $message = try { ($_.ErrorDetails.Message | ConvertFrom-Json).error.message } catch { $null }
        Write-Error "${where}: $($message ?? $_.Exception.Message)" -ErrorAction Continue
        $failed++ # the other rows still get their chance
    }
}
if ($failed) { exit 1 }
