#Requires -Version 7.0

<#
.SYNOPSIS
    Starts cases for the requests that a Microsoft Form has put into a SharePoint list.
.DESCRIPTION
    A flow writes every form answer into a SharePoint list. This script reads the entries with the status New, sends
    them to the REST API of the ticket system and writes the case number or a readable error back to the entry.
    It only opens outgoing connections. A scheduled task runs it, for example every 5 minutes.

    Status of an entry:
      New      waits for the script
      Sending  the script is working on it. If it was interrupted, the next run continues.
      Done     the case was started, its number is in CaseNumber
      Exists   a case was already running for this person, its number is in CaseNumber. Nothing was started.
      Error    HR must correct the entry (see Result) and set the status to New

    If SharePoint or the ticket system cannot be reached, the script stops, and the entries wait for the next run.
    It signs in to Microsoft Graph with a certificate from Cert:\LocalMachine\My and needs the module
    Microsoft.Graph.Authentication. The setup is described in docs/power-automate.md.
.PARAMETER TenantId
    Directory (tenant) ID of the app registration.
.PARAMETER ClientId
    Application (client) ID of the app registration.
.PARAMETER CertificateThumbprint
    Thumbprint of the certificate of the app registration.
.PARAMETER SiteId
    ID of the SharePoint site, e.g. contoso.sharepoint.com,<guid>,<guid>.
.PARAMETER ListName
    Name of the SharePoint list.
.PARAMETER TokenPath
    File with the encrypted service token. Without it, the script uses the environment variable SURRWERK_API_TOKEN.
.PARAMETER BaseUrl
    Address of the ticket system.
.PARAMETER SaveToken
    Asks for the service token, writes it encrypted to TokenPath and ends. The file can only be decrypted on this
    computer, and only administrators and the account from -Account may read it.
.PARAMETER Account
    Account of the scheduled task, e.g. SURRWERK\svc-forms.
.EXAMPLE
    ./Import-FormsRequests.ps1 -SaveToken -TokenPath C:\ProgramData\SurrwerkForms\token.bin -Account SURRWERK\svc-forms
.EXAMPLE
    ./Import-FormsRequests.ps1 -TenantId $tenant -ClientId $client -CertificateThumbprint $thumbprint -SiteId $site `
        -TokenPath C:\ProgramData\SurrwerkForms\token.bin -BaseUrl https://srv01.surrwerk.local:8443 -WhatIf

    Shows which cases would be started and changes nothing.
#>
[CmdletBinding(SupportsShouldProcess, DefaultParameterSetName = 'Import')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Import')] [guid] $TenantId,
    [Parameter(Mandatory, ParameterSetName = 'Import')] [guid] $ClientId,
    [Parameter(Mandatory, ParameterSetName = 'Import')] [string] $CertificateThumbprint,
    [Parameter(Mandatory, ParameterSetName = 'Import')] [string] $SiteId,
    [Parameter(ParameterSetName = 'Import')] [string] $ListName = 'HR requests',
    [Parameter(ParameterSetName = 'Import')] [string] $BaseUrl = 'http://localhost:8080',
    [Parameter(ParameterSetName = 'Import')] [Parameter(Mandatory, ParameterSetName = 'Token')] [string] $TokenPath,
    [Parameter(Mandatory, ParameterSetName = 'Token')] [switch] $SaveToken,
    [Parameter(Mandatory, ParameterSetName = 'Token')] [string] $Account
)

$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/Invoke-TicketApi.ps1"
Add-Type -AssemblyName System.Security.Cryptography.ProtectedData

if ($SaveToken) {
    $token = Read-Host 'Service token' -AsSecureString
    if (-not $PSCmdlet.ShouldProcess($TokenPath, "Save the token for $Account")) { return }
    $null = New-Item -ItemType Directory -Path (Split-Path $TokenPath) -Force
    # The file is empty until only the right accounts can read it. It stays open, because they may not include you.
    $file = [IO.File]::Create($TokenPath)
    try {
        $null = icacls $TokenPath /inheritance:r /grant:r '*S-1-5-32-544:F' '*S-1-5-18:F' "${Account}:R"
        if ($LASTEXITCODE) { throw "The permissions of $TokenPath cannot be set. Is the account $Account correct?" }
        $plain = [Text.Encoding]::UTF8.GetBytes([Net.NetworkCredential]::new('', $token).Password)
        $file.Write([Security.Cryptography.ProtectedData]::Protect($plain, $null, 'LocalMachine'))
    } finally {
        $file.Dispose()
    }
    return
}

# Sends a request to Microsoft Graph. Only this function talks to it.
function Invoke-Graph([string] $Uri, [string] $Method = 'GET', [hashtable] $Body, [hashtable] $Headers = @{}) {
    $request = @{ Uri = $Uri; Method = $Method; Headers = $Headers; OutputType = 'Json' }
    if ($Body) { $request += @{ Body = $Body | ConvertTo-Json; ContentType = 'application/json; charset=utf-8' } }
    Invoke-MgGraphRequest @request | ConvertFrom-Json -AsHashtable
}

function Set-Entry([string] $Id, [hashtable] $Fields, [hashtable] $Headers = @{}) {
    $null = Invoke-Graph "$list/items/$Id/fields" -Method PATCH -Body $Fields -Headers $Headers
}

$token = $null
if ($TokenPath) {
    $plain = [Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($TokenPath), $null, 'LocalMachine')
    $token = ConvertTo-SecureString ([Text.Encoding]::UTF8.GetString($plain)) -AsPlainText -Force
}

$list = "v1.0/sites/$SiteId/lists/$([uri]::EscapeDataString($ListName))"
$entries = @()
try {
    $certificate = Get-Item "Cert:\LocalMachine\My\$CertificateThumbprint"
    Connect-MgGraph -TenantId $TenantId -ClientId $ClientId -Certificate $certificate -ContextScope Process -NoWelcome
    foreach ($status in 'New', 'Sending') {
        $page = "$list/items?`$expand=fields&`$filter=fields/Status%20eq%20'$status'"
        while ($page) {
            $answer = Invoke-Graph $page
            $entries += $answer.value
            $page = $answer.'@odata.nextLink'
        }
    }
} catch {
    Write-Error "The requests cannot be read, the next run tries again: $($_.Exception.Message)" -ErrorAction Continue
    exit 1
}

$columns = @{
    Onboarding  = @{ FirstName = 'firstName'; LastName = 'lastName'; EntryDate = 'entryDate'; JobFunction = 'function'
        Department = 'department'; Supervisor = 'supervisor'; Workload = 'workload'; Location = 'location' }
    Offboarding = @{ Login = 'login'; ExitDate = 'exitDate'; LastWorkDay = 'lastWorkDay' }
}
$paths = @{ Onboarding = '/api/v1/onboardings'; Offboarding = '/api/v1/offboardings' }
$failed = 0
foreach ($entry in $entries) {
    $values = $entry.fields
    $type = "$($values.RequestType)"
    $where = "Entry $($entry.id) ($type)"
    if (-not $PSCmdlet.ShouldProcess($where, 'Start a case')) { continue }

    $result = $null
    $stop = $false
    try {
        # If somebody has changed the entry in the meantime, SharePoint refuses, and the next run reads it again.
        Set-Entry $entry.id @{ Status = 'Sending' } @{ 'If-Match' = $entry.eTag }
    } catch {
        Write-Warning "${where}: skipped until the next run: $($_.Exception.Message)"
        continue
    }
    if (-not $paths.ContainsKey($type)) {
        $result = @{ Status = 'Error'; Result = 'RequestType must be Onboarding or Offboarding.' }
    } else {
        $body = @{}
        foreach ($column in $columns[$type].Keys) {
            if ("$($values[$column])".Trim()) { $body[$columns[$type][$column]] = "$($values[$column])".Trim() }
        }
        try {
            $case = Invoke-TicketApi $paths[$type] -Body $body -Token $token -BaseUrl $BaseUrl
            $result = @{ Status = 'Done'; CaseNumber = $case.caseNumber; Result = "Started. $($case.warnings -join ' ')".Trim() }
        } catch {
            $refusal = $_.Exception # inside switch, $_ is something else
            $message = $refusal.Message
            switch ($refusal.Data['Status']) {
                409 { $result = @{ Status = 'Exists'; CaseNumber = "$($refusal.Data['CaseNumber'])"; Result = $message } }
                { $_ -in 400, 404, 422 } { $result = @{ Status = 'Error'; Result = $message } }
                default {
                    # A wrong token or a server that does not answer concerns all entries.
                    $result = @{ Status = 'New'; Result = "Waiting: $message" }
                    $stop = $true
                }
            }
        }
    }
    try {
        Set-Entry $entry.id $result
    } catch {
        # The entry stays on Sending. The next run gets the existing case number from the ticket system.
        Write-Error "${where}: the result cannot be saved: $($_.Exception.Message)" -ErrorAction Continue
        $failed++
        break
    }
    [pscustomobject]@{ Entry = $entry.id; Type = $type; Status = $result.Status; CaseNumber = $result.CaseNumber; Result = $result.Result }
    if ($result.Status -in 'New', 'Error') { $failed++ }
    if ($stop) {
        Write-Error "The ticket system does not accept requests, the next run tries again: $message" -ErrorAction Continue
        break
    }
}
if ($failed) { exit 1 }
