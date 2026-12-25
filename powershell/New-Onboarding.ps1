#Requires -Version 7.0

<#
.SYNOPSIS
    Startet einen Eintritt im Ticketsystem.
.DESCRIPTION
    Das Skript prüft die IBAN, sendet die Stammdaten an die REST-API und gibt Vorgangsnummer und Link aus.
    Es ändert nichts am Active Directory. Das erledigt später das Ticketsystem.

    Eine ungültige IBAN führt nur zu einer Warnung: Der Vorgang startet, und Finanzen erhält ein Ticket.
    Fehlen andere Angaben, erhält HR ein Ticket, um sie zu ergänzen.

    Mit -CsvPath startet das Skript einen Vorgang pro Zeile. Die Spalten heissen wie die Parameter
    (FirstName, LastName, EntryDate, Function, Department, Supervisor, Workload, Location, Iban).
    Trennzeichen ist Komma oder Strichpunkt, die Datei muss als UTF-8 gespeichert sein.
.PARAMETER EntryDate
    Eintrittsdatum im Format JJJJ-MM-TT.
.PARAMETER Supervisor
    Benutzername der vorgesetzten Person im Ticketsystem, z. B. hans.meier.
.PARAMETER Workload
    Pensum in Prozent, 1 bis 100.
.PARAMETER CsvPath
    Pfad zu einer CSV-Datei mit einer Zeile pro Person.
.PARAMETER Actor
    Name für den Verlauf. Er erscheint dort mit dem Hinweis «über API, nicht geprüft».
.PARAMETER BaseUrl
    Adresse des Ticketsystems.
.EXAMPLE
    ./New-Onboarding.ps1 -FirstName Lea -LastName Müller -EntryDate 2027-02-01 -Function Sachbearbeiterin `
        -Department Finanzen -Supervisor hans.meier -Workload 80 -Location Hauptsitz -Iban 'CH93 0076 2011 6238 5295 7'
.EXAMPLE
    ./New-Onboarding.ps1 -CsvPath ./eintritte.csv -WhatIf

    Zeigt, welche Vorgänge gestartet würden, und prüft dabei schon alle IBANs.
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
        throw "Die Datei $CsvPath ist nicht als UTF-8 gespeichert, Umlaute gingen verloren. In Excel «CSV UTF-8» wählen."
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
    $where = $CsvPath ? "Zeile $line ($name)" : $name

    $check = Test-Iban "$($person.Iban)"
    if (-not $check.Valid) {
        Write-Warning "${where}: $($check.Reason). Der Vorgang startet trotzdem, Finanzen klärt die Nummer."
    }

    $body = @{ actor = $Actor }
    foreach ($field in $fields) {
        if ($person.$field) { $body[$field] = "$($person.$field)" }
    }
    if (-not $PSCmdlet.ShouldProcess("$where, Eintritt $($person.EntryDate)", 'Eintritt starten')) { continue }
    try {
        $case = Invoke-RestMethod -Method Post -Uri "$BaseUrl/api/v1/onboardings" `
            -ContentType 'application/json; charset=utf-8' -Body ($body | ConvertTo-Json)
        # The IBAN was already reported above.
        $case.warnings | Where-Object { $_ -notlike 'IBAN*' } | ForEach-Object { Write-Warning "${where}: $_" }
        [pscustomobject]@{ Name = $name; CaseNumber = $case.caseNumber; Url = $case.url }
    } catch {
        # The server explains the problem in JSON. Without an answer, the message of PowerShell must do.
        $message = try { ($_.ErrorDetails.Message | ConvertFrom-Json).error.message } catch { $null }
        Write-Error "${where}: $($message ?? $_.Exception.Message)" -ErrorAction Continue
        $failed++ # the other rows still get their chance
    }
}
if ($failed) { exit 1 }
