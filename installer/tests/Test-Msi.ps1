<#
.SYNOPSIS
    Installs, repairs, upgrades and uninstalls the MSI on a disposable computer and checks the result.
.DESCRIPTION
    Runs only in GitHub Actions, because it changes the computer: service, program files and ProgramData.
.PARAMETER Old
    MSI of an older version.
.PARAMETER New
    MSI of a newer version.
.PARAMETER Released
    MSI of version 0.5.1, the last one without the pages for uninstalling.
.PARAMETER Latest
    MSI with a higher version than the released one.
#>
param(
    [Parameter(Mandatory = $true)] [string] $Old, [Parameter(Mandatory = $true)] [string] $New,
    [Parameter(Mandatory = $true)] [string] $Released, [Parameter(Mandatory = $true)] [string] $Latest
)

$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'This script changes the computer. It runs only in GitHub Actions.' }
$program = "$env:ProgramFiles\SurrwerkTickets\surrwerk-tickets.exe"
$data = "$env:ProgramData\SurrwerkTickets"
$uninstall = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'

# msiexec accepts only backslashes.
$Old = (Resolve-Path $Old).Path
$New = (Resolve-Path $New).Path
$Released = (Resolve-Path $Released).Path
$Latest = (Resolve-Path $Latest).Path
. "$PSScriptRoot\MsiPages.ps1"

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

# What people see in "Installed apps": Windows hides system components there.
function Get-Entry {
    @(Get-ItemProperty $uninstall | Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'Surrwerk Tickets' -and
        -not ($_.PSObject.Properties['SystemComponent'] -and $_.SystemComponent -eq 1) })
}

function Assert-Running([string] $Version) {
    $service = Get-CimInstance Win32_Service -Filter "Name='SurrwerkTickets'"
    if ($service.State -ne 'Running') {
        $service | Format-List State, ExitCode, PathName | Out-String | Write-Host
        Get-ChildItem (Split-Path $program) -ErrorAction SilentlyContinue | Out-String | Write-Host
        Get-WinEvent -FilterHashtable @{ LogName = 'System', 'Application'; Level = 1, 2, 3 } -MaxEvents 8 -ErrorAction SilentlyContinue | Format-List TimeCreated, ProviderName, Message | Out-String | Write-Host
    }
    Assert-That 'the service runs' ($service.State -eq 'Running')
    Assert-That 'it starts automatically and delayed' ($service.StartMode -eq 'Auto' -and $service.DelayedAutoStart)
    Assert-That 'it uses its own account' ($service.StartName -eq 'NT SERVICE\SurrwerkTickets')
    Assert-That 'it restarts after a failure' ((& sc.exe qfailure SurrwerkTickets | Out-String) -match 'RESTART')
    Assert-That 'also if it ends by itself with an error' ((& sc.exe qfailureflag SurrwerkTickets | Out-String) -match 'TRUE')
    Assert-That "one entry in the installed apps, version $Version" (@(Get-Entry).Count -eq 1 -and (Get-Entry).DisplayVersion -eq $Version)
    $page = & curl.exe -s --retry 20 --retry-connrefused --retry-delay 1 http://127.0.0.1:8080/ | Out-String
    Assert-That 'the page names install.ps1' ($page -like '*install.ps1*')
}

'Upgrade from the last version without the pages'
Invoke-Msi "/i `"$Released`""
Set-Content "$data\keep-me.txt" 'data'
Assert-That 'the old version has one entry' (@(Get-Entry).Count -eq 1)
Invoke-Msi "/i `"$Latest`" REMOVE_CONFIG=1 REMOVE_LOGS=1"
Assert-Running '99.0.0'
Assert-That 'the data is still there' (Test-Path "$data\keep-me.txt")
Assert-That 'the entry opens the pages' ((Get-Entry).UninstallString -match 'msiexec\.exe /i \{[0-9A-F-]+\} CHOOSEREMOVE=1$')
$shortcut = "$env:ProgramData\Microsoft\Windows\Start Menu\Programs\Uninstall Surrwerk Tickets.lnk"
Assert-That 'the Start menu has an entry for it' ((New-Object -ComObject WScript.Shell).CreateShortcut($shortcut).Arguments -match 'CHOOSEREMOVE=1')
Invoke-Msi "/x `"$Latest`""
Assert-That 'the entries are gone' (@(Get-Entry).Count -eq 0 -and -not (Test-Path $shortcut))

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
# Windows, for example its virus scanner, can hold the file for a moment longer.
foreach ($attempt in 1..20) { try { Remove-Item $program; break } catch { if ($attempt -eq 20) { throw }; Start-Sleep -Milliseconds 500 } }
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

'Uninstall without pages, with a choice'
Invoke-Msi "/i `"$New`""
$null = New-Item -ItemType Directory -Force "$data\logs", "$data\locales"
foreach ($file in 'config.toml.20270201.bak', 'logs\old.log', 'locales\fr.toml') { Set-Content "$data\$file" 'x' }
Invoke-Msi "/x `"$New`" REMOVE_LOGS=1 MYSQLROOTPASSWORD=geheim-4711"
Assert-That 'the logs are gone' (-not (Test-Path "$data\logs"))
Assert-That 'the rest is still there' ((Test-Path "$data\config.toml.20270201.bak") -and (Test-Path "$data\locales\fr.toml") -and (Test-Path "$data\keep-me.txt"))
Assert-That 'the program is gone' (-not (Test-Path $program))
$text = Get-Content (Join-Path $env:RUNNER_TEMP 'msi.log') -Raw
Assert-That 'the password is not in the log' ($text.Length -gt 10000 -and -not $text.Contains('geheim-4711') -and -not $text.Contains([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes('geheim-4711'))))

'The pages: cancel, then remove only the program'
Invoke-Msi "/i `"$New`""
$windows = Start-Uninstall
$page = Wait-Page 'What should be removed?' '1-selection'
foreach ($name in 'Database*', 'Configuration files*', 'Logs', 'Create a database backup*') { Assert-That "selected at first: $name" (Test-Ticked $page $name) }
foreach ($name in 'MySQL Server*', 'Certificates', 'Earlier backups*', 'Service account*') { Assert-That "not selected at first: $name" (-not (Test-Ticked $page $name)) }
Assert-That 'employees are safe, and the page says so' ((Get-PageText) -match 'Accounts of employees in Active Directory are never deleted')
Assert-That 'the program itself cannot be kept' (-not (Test-Usable $page 'Program and Windows service*'))
Push-Button $page 'Database*'
Assert-That 'MySQL needs the database' (-not (Test-Usable $page 'MySQL Server*'))
Push-Button $page 'Database*'
Write-Field $page "$data\backup"
Push-Button $page 'Next*'
$problem = Wait-Page 'The backup cannot be in' '1-backup-folder'
Push-Button $problem 'OK'
Write-Field $page 'D:\Backup'
Push-Button $page 'Next*'
$page = Wait-Page 'Is this right?' '2-confirmation'
Assert-That 'Uninstall waits for the confirmation' (-not (Test-Usable $page 'Uninstall'))
Push-Button $page 'Delete the database permanently'
Assert-That 'and works after it' (Test-Usable $page 'Uninstall')
Push-Button $page 'Cancel'
Push-Button (Wait-Page 'Are you sure you want to cancel') 'Yes'
Push-Button (Wait-Page 'interrupted') 'Finish'
Assert-That 'the window closes' ($windows.WaitForExit(60000))
Assert-That 'cancelling changes nothing' ((Test-Path $program) -and (Test-Path "$data\locales\fr.toml") -and (Get-Service SurrwerkTickets).Status -eq 'Running')

$windows = Start-Uninstall
Push-Button (Wait-Page 'What should be removed?') 'Keep my data'
$page = Wait-Page 'What should be removed?' '1-keep-my-data'
Assert-That 'the button switches the data off' (-not (Test-Ticked $page 'Database*') -and -not (Test-Ticked $page 'Configuration files*') -and -not (Test-Ticked $page 'Logs'))
Push-Button $page 'Next*'
$page = Wait-Page 'Is this right?' '2-keep-my-data'
Push-Button $page 'Uninstall'
$page = Wait-Page 'was removed' '4-result' 180
Push-Button $page 'Finish'
Assert-That 'the window closes' ($windows.WaitForExit(60000))
Assert-That 'the program is gone, the data is not' (-not (Test-Path $program) -and (Test-Path "$data\locales\fr.toml") -and (Test-Path "$data\keep-me.txt"))
Assert-That 'the entry is gone' (@(Get-Entry).Count -eq 0)
