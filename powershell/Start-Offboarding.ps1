#Requires -Version 7.0

<#
.SYNOPSIS
    Startet einen Austritt im Ticketsystem.
.DESCRIPTION
    Das Skript sendet die Angaben an die REST-API und gibt Vorgangsnummer und Link aus.
    Das Konto sperrt später das Ticketsystem, nicht dieses Skript.
.PARAMETER Person
    Personalnummer oder Anmeldename, z. B. 10042 oder lea.mueller.
.PARAMETER ExitDate
    Austrittsdatum (Ende des Arbeitsvertrags) im Format JJJJ-MM-TT.
.PARAMETER LastWorkDay
    Letzter Arbeitstag im Format JJJJ-MM-TT. Er kann wegen Ferien vor dem Austrittsdatum liegen.
.PARAMETER Actor
    Name für den Verlauf. Er erscheint dort mit dem Hinweis «über API, nicht geprüft».
.PARAMETER BaseUrl
    Adresse des Ticketsystems.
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

if (-not $PSCmdlet.ShouldProcess("$Person, letzter Arbeitstag $LastWorkDay", 'Austritt starten')) { return }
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
