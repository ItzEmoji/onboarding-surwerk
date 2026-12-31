<#
.SYNOPSIS
    Installs, repairs, upgrades and uninstalls the MSI on a disposable computer and checks the result.
.DESCRIPTION
    Runs only in GitHub Actions, because it changes the computer: service, program files and ProgramData.
.PARAMETER Old
    MSI of an older version.
.PARAMETER New
    MSI of a newer version.
#>
param([Parameter(Mandatory = $true)] [string] $Old, [Parameter(Mandatory = $true)] [string] $New)

$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'This script changes the computer. It runs only in GitHub Actions.' }
$program = "$env:ProgramFiles\SurrwerkTickets\surrwerk-tickets.exe"
$data = "$env:ProgramData\SurrwerkTickets"
$uninstall = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'

# msiexec accepts only backslashes.
$Old = (Resolve-Path $Old).Path
$New = (Resolve-Path $New).Path

function Assert-That([string] $What, [bool] $Condition) {
    if (-not $Condition) { throw "FAILED: $What" }
    "  ok  $What"
}

function Invoke-Msi([string] $Arguments, [int[]] $Expected = @(0)) {
    $log = Join-Path $env:RUNNER_TEMP 'msi.log'
    $process = Start-Process msiexec.exe -ArgumentList "$Arguments /qn /norestart /l*v `"$log`"" -Wait -PassThru
    if ($process.ExitCode -notin $Expected) {
        Get-Content $log | Select-String 'error|return value 3' -Context 4, 1 | Select-Object -First 20 | Out-String | Write-Host
        throw "msiexec $Arguments ended with $($process.ExitCode)"
    }
}

function Get-Entry { @(Get-ItemProperty $uninstall | Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'Surrwerk Tickets' }) }

function Assert-Running([string] $Version) {
    $service = Get-CimInstance Win32_Service -Filter "Name='SurrwerkTickets'"
    Assert-That 'the service runs' ($service.State -eq 'Running')
    Assert-That 'it starts automatically and delayed' ($service.StartMode -eq 'Auto' -and $service.DelayedAutoStart)
    Assert-That 'it uses its own account' ($service.StartName -eq 'NT SERVICE\SurrwerkTickets')
    Assert-That 'it restarts after a failure' ((& sc.exe qfailure SurrwerkTickets | Out-String) -match 'RESTART')
    Assert-That "one entry in the installed apps, version $Version" (@(Get-Entry).Count -eq 1 -and (Get-Entry).DisplayVersion -eq $Version)
    $page = & curl.exe -s --retry 20 --retry-connrefused --retry-delay 1 http://127.0.0.1:8080/ | Out-String
    Assert-That 'the page names install.ps1' ($page -like '*install.ps1*')
}

'Installation'
Invoke-Msi "/i `"$Old`""
Assert-Running '0.0.1'
$access = (Get-Acl $data).Access.IdentityReference.Value
Assert-That "only administrators, SYSTEM and the service have access: $($access -join ', ')" (
    $access.Count -eq 3 -and $access -contains 'BUILTIN\Administrators' -and $access -contains 'NT SERVICE\SurrwerkTickets')

'Repair, with the file in another folder than before'
$moved = Join-Path (New-Item -ItemType Directory (Join-Path $env:RUNNER_TEMP 'moved')) (Split-Path $Old -Leaf)
Move-Item $Old $moved
$Old = $moved
Stop-Service SurrwerkTickets
Remove-Item $program
Invoke-Msi "/fav `"$Old`""
Assert-That 'the program is back' (Test-Path $program)
Assert-Running '0.0.1'

'Upgrade'
Set-Content "$data\keep-me.txt" 'data'
Invoke-Msi "/i `"$New`""
Assert-Running '0.0.2'
Assert-That 'the data is still there' (Test-Path "$data\keep-me.txt")
Invoke-Msi "/i `"$Old`"" -Expected 1603
Assert-That 'an older version is refused' ((Get-Entry).DisplayVersion -eq '0.0.2')

'Uninstall'
Invoke-Msi "/x `"$New`""
Assert-That 'the service is gone' (-not (Get-Service SurrwerkTickets -ErrorAction SilentlyContinue))
Assert-That 'the program is gone' (-not (Test-Path $program))
Assert-That 'the entry is gone' (@(Get-Entry).Count -eq 0)
Assert-That 'the data is still there, with a note' ((Test-Path "$data\keep-me.txt") -and (Test-Path "$data\README.txt"))
