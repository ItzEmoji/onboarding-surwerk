<#
.SYNOPSIS
    Installs, repairs, updates or uninstalls Surrwerk Tickets on Windows Server.
.DESCRIPTION
    Without parameters, the script shows a menu. It asks its questions first, then shows everything it will change, and
    changes nothing before you confirm. It can run again at any time and continues where it stopped.

    Create a snapshot of the server first: the script installs programs and, if you want, changes Active Directory.

    It runs in Windows PowerShell 5.1 and in PowerShell 7. See docs/installation.md for every question.
.PARAMETER Action
    Install, Repair, Update, Uninstall or Status. Status only checks and changes nothing.
.PARAMETER Version
    Version to install, such as 0.5.0. Without it, the latest release.
.PARAMETER Offline
    Folder with all files that would otherwise be downloaded. If one is missing, the script names it.
.PARAMETER Unattended
    Ask nothing. Answers come from the answer file, the rest are the default answers.
.PARAMETER AnswerFile
    JSON file with answers, see docs/installation.md.
.PARAMETER KeepData
    With Uninstall: remove only the program, the service and the firewall rule.
.PARAMETER Remove
    With Uninstall: what to remove besides the program, for example Database,Configuration,Logs. Possible are Database,
    Configuration, Files, Logs, MySql, Backups, Certificates and Directory. With KeepFirewall, the firewall rule stays.
.PARAMETER RemoveAll
    With Uninstall: remove everything that this installer has created, and all data.
.PARAMETER ConfirmDatabaseName
    With Uninstall: the name of the database. Without the right name, no database is deleted.
.PARAMETER BackupPath
    With Uninstall: folder for the backup of the database. Without it, SurrwerkTickets-backup in ProgramData.
.PARAMETER SkipBackup
    With Uninstall: delete the database without a backup.
.PARAMETER WhatIf
    Only show what would change.
.PARAMETER ReleaseFolder
    Used by the script itself: folder with the files of a release that it has downloaded and checked.
.PARAMETER KeepOpen
    Used by the script itself: wait before the window closes.
.PARAMETER FromMsi
    Used by the MSI: the choice comes from the standard input, and lines for the pages go to the standard output.
.EXAMPLE
    .\install.ps1
.EXAMPLE
    .\install.ps1 -Action Install -WhatIf
.EXAMPLE
    .\install.ps1 -Action Uninstall -KeepData
.EXAMPLE
    .\install.ps1 -Action Uninstall -RemoveAll -ConfirmDatabaseName surrwerk -WhatIf
.EXAMPLE
    .\install.ps1 -Action Install -Unattended -AnswerFile .\answers.json
#>
[Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSAvoidUsingWriteHost', '', Justification = 'It talks to a person.')]
param(
    [ValidateSet('', 'Install', 'Repair', 'Update', 'Uninstall', 'Status')] [string] $Action = '',
    [ValidatePattern('^(\d+\.\d+\.\d+)?$')] [string] $Version = '',
    [string] $Offline = '',
    [switch] $Unattended,
    [string] $AnswerFile = '',
    [switch] $KeepData,
    [string[]] $Remove = @(),
    [switch] $RemoveAll,
    [string] $ConfirmDatabaseName = '',
    [string] $BackupPath = '',
    [switch] $SkipBackup,
    [switch] $WhatIf,
    [string] $ReleaseFolder = '',
    [switch] $KeepOpen,
    [switch] $FromMsi
)

$ErrorActionPreference = 'Stop'
$ReleasePage = 'https://github.com/ItzEmoji/onboarding-surwerk/releases'
$Modules = 'Prerequisites', 'MySql', 'Database', 'Certificate', 'ActiveDirectory', 'Application', 'Configuration', 'Firewall'

function Get-Release {
    # Downloads the MSI and the archive with the modules, checks both, and returns the folder. Common.ps1 is in that archive,
    # so this function has to manage without it.
    $folder = Join-Path ([IO.Path]::GetTempPath()) "SurrwerkTickets-$([guid]::NewGuid())"
    $null = New-Item -ItemType Directory $folder
    $address = "$ReleasePage/latest/download"
    if ($Version) { $address = "$ReleasePage/download/v$Version" }
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $fetch = {
        param($Name)
        $target = Join-Path $folder $Name
        if ($Offline) {
            $source = Join-Path $Offline $Name
            if (-not (Test-Path -LiteralPath $source)) { throw "$Name is missing in $Offline. All files of a release are at $ReleasePage" }
            Copy-Item -LiteralPath $source $target
        } else { Invoke-WebRequest "$address/$Name" -OutFile $target -UseBasicParsing }
        $target
    }
    $sums = @{}
    foreach ($line in Get-Content (& $fetch 'SHA256SUMS')) { if ($line -match '^([0-9a-f]{64})\s+(.+)$') { $sums[$Matches[2]] = $Matches[1] } }
    $files = @($sums.Keys | Where-Object { $_ -like 'SurrwerkTickets-*.msi' -or $_ -like 'surrwerk-tickets_*.zip' })
    if ($files.Count -ne 2) { throw 'This release has no installer. Choose a later version with -Version.' }
    foreach ($file in $files) {
        Write-Host "  Getting $file"
        $path = & $fetch $file
        if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $sums[$file]) { throw "The checksum of $file is wrong. Nothing was installed." }
    }
    Expand-Archive (Join-Path $folder ($files -like '*.zip')[0]) (Join-Path $folder 'program')
    $folder
}

# Windows marks every file of an archive from the internet, and RemoteSigned then refuses the modules. Whoever starts this
# script trusts the archive, so the mark is removed, but only from files that are exactly as they were delivered.
function Unblock-Archive([string] $Folder) {
    $list = Join-Path $Folder 'files.sha256'
    if (-not (Test-Path -LiteralPath $list)) { return }
    foreach ($line in Get-Content -LiteralPath $list) {
        if ($line -notmatch '^([0-9a-f]{64})\s+(.+)$') { continue }
        $sum, $name = $Matches[1], $Matches[2]
        $path = Join-Path $Folder $name
        if (-not (Test-Path -LiteralPath $path) -or -not (Get-Item -LiteralPath $path -Stream Zone.Identifier -ErrorAction SilentlyContinue)) { continue }
        if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $sum) { throw "$name was changed or is damaged. Unpack the archive again." }
        Unblock-File -LiteralPath $path
    }
}

# The version of the files beside this script, or nothing for a development build.
function Get-ArchiveVersion {
    if ("$(& "$PSScriptRoot\surrwerk-tickets.exe" --version)" -match '\d+\.\d+\.\d+') { $Matches[0] }
}

function Test-Administrator {
    $principal = New-Object Security.Principal.WindowsPrincipal ([Security.Principal.WindowsIdentity]::GetCurrent())
    $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# --- Questions ---------------------------------------------------------------------------------------------------------

# Returns the answer from the file, from the person, or the default. Enter takes the default.
function Read-Answer([string] $Name, [string] $Question, $Default, [string[]] $Choices) {
    if ($GivenAnswers.ContainsKey($Name)) { $answer = $GivenAnswers[$Name] }
    elseif ($Unattended) { return $Default }
    else {
        $hint = "$Default"
        if ($Choices) { $hint = ($Choices | ForEach-Object { if ($_ -eq $Default) { "[$_]" } else { $_ } }) -join ' / ' } elseif ($hint) { $hint = "[$hint]" }
        while ($true) {
            $answer = (Read-Host "  $Question $hint").Trim()
            if (-not $answer) { return $Default }
            if (-not $Choices) { return $answer }
            $match = @($Choices | Where-Object { $_ -like "$answer*" })
            if ($match.Count -eq 1) { return $match[0] }
            Write-Host "  Please answer with one of: $($Choices -join ', ')" -ForegroundColor Yellow
        }
    }
    if ($Choices -and $Choices -notcontains $answer) { throw "The answer '$answer' for '$Name' is not possible. Choose one of: $($Choices -join ', ')" }
    $answer
}

function Read-Secret([string] $Name, [string] $Question) {
    if ($GivenAnswers.ContainsKey($Name)) {
        if (-not $GivenAnswers[$Name]) { return New-Object securestring }
        return ConvertTo-SecureString $GivenAnswers[$Name] -AsPlainText -Force
    }
    if ($Unattended) { throw "The answer file needs '$Name': $Question" }
    Read-Host "  $Question" -AsSecureString
}

# The service account was there before, so only a person knows its password. Trying it at once is better than failing at the end.
function Read-ServicePassword($Setup) {
    $login = $Setup.Answers.serviceAccount
    $Setup.Answers.resetServicePassword = $false
    $Setup.Answers.Remove('servicePassword')
    $question = "Password of the existing account $login"
    if ($Setup.Answers.createDirectoryObjects) { $question += ' (empty: set a new random one)' }
    foreach ($attempt in 1..3) {
        $password = Read-Secret servicePassword $question
        if ($password.Length -eq 0) {
            if ($Setup.Answers.createDirectoryObjects) { $Setup.Answers.resetServicePassword = $true; return }
            Write-Host '  The password is needed.' -ForegroundColor Yellow
            continue
        }
        if (Test-AccountPassword $Setup $password) { $Setup.Answers.servicePassword = $password; return }
        if ($Unattended -or $GivenAnswers.ContainsKey('servicePassword')) { break }
        Write-Host "  The domain does not accept this password for $login." -ForegroundColor Yellow
    }
    throw "The password of $login is missing or wrong."
}

# The parameters for uninstalling are answers that are known already.
function Add-UninstallAnswers($Answers) {
    if (([int] [bool] $KeepData + [int] [bool] $RemoveAll + [int] [bool] $Remove) -gt 1) { throw 'Use only one of -KeepData, -Remove and -RemoveAll.' }
    if ($KeepData) { $Answers.remove = 'keep' }
    if ($RemoveAll) { $Answers.remove = 'everything' }
    if ($Remove) { $Answers.remove = $Remove }
    if ($ConfirmDatabaseName) { $Answers.confirmDatabase = $ConfirmDatabaseName }
    if ($SkipBackup) { $Answers.backup = 'no' }
    # Whoever selects with parameters wants no questions about the backup either.
    if ($KeepData -or $RemoveAll -or $Remove) {
        if (-not $Answers.ContainsKey('backup')) { $Answers.backup = 'yes' }
        if (-not $Answers.ContainsKey('backupPath')) { $Answers.backupPath = "$env:ProgramData\SurrwerkTickets-backup" }
    }
    if ($BackupPath) { $Answers.backupPath = $BackupPath }
}

function Confirm-Plan([string] $Question) { $Unattended -or (Read-Answer '' $Question 'yes' @('yes', 'no')) -eq 'yes' }

function Get-FreePort([int] $From) {
    $port = $From
    while (($owner = Get-PortOwner $port) -and $owner -ne 'surrwerk-tickets') { $port++ }
    $port
}

# What is known already comes from the earlier run and from config.toml, which is right if both differ.
function Get-KnownAnswers($Setup) {
    $answers = @{
        database = 'surrwerk'; databaseUser = 'surrwerk_app'; mysql = 'install'; mysqlPort = 3306; access = 'network'; port = 8443
        directory = 'simulation'; ouName = 'Surrwerk'; serviceAccount = 'svc-surrwerk'; createDirectoryObjects = $true
        names = @((Get-FullComputerName), $env:COMPUTERNAME.ToLowerInvariant(), 'localhost' | Select-Object -Unique)
    }
    foreach ($key in $Setup.State.answers.Keys) { $answers[$key] = $Setup.State.answers[$key] }
    if ($Setup.Tool -and (Test-Path -LiteralPath $Setup.ConfigPath) -and -not (Get-ProgramCheck $Setup).config) {
        $answers.database = "$(Invoke-Tool $Setup @('config', 'get', 'database.name'))"
        $answers.databaseUser = "$(Invoke-Tool $Setup @('config', 'get', 'database.user'))"
        $listen = "$(Invoke-Tool $Setup @('config', 'get', 'server.listen'))"
        $answers.port = [int] ($listen -replace '^.*:', '')
        $answers.access = 'network'
        if ($listen -match '^(localhost|127\.[\d.]+|\[::1\]):') { $answers.access = 'local' }
    }
    $answers
}

# Data that was kept when the program was uninstalled.
function Confirm-KeptData([string] $Found) {
    Write-Host "  $Found"
    if ((Read-Answer reuseData 'Use this data again?' 'yes' @('yes', 'no')) -ne 'yes') { throw 'To start without the old data, choose Uninstall first and remove it there. It offers a backup.' }
}

function Read-InstallAnswers($Setup) {
    $answers = $Setup.Answers
    $configured = Test-Path -LiteralPath $Setup.ConfigPath
    Write-Host "`nQuestions. Enter takes the answer in brackets.`n"
    if ($configured -and -not (Get-InstalledProgram)) { Confirm-KeptData "The configuration of an earlier installation is in $($Setup.DataFolder)." }

    $server = Get-MySqlServer
    $own = $Setup.State.created.mysql
    if ($server -and -not $own) {
        Write-Host "  MySQL $($server.Version) is installed already and will be used. Its settings and data stay as they are."
        $answers.mysql = 'existing'
    } elseif (-not $server -and -not $own) {
        $answers.mysql = Read-Answer mysql 'No MySQL server was found. Install one, or stop to install it yourself?' 'install' @('install', 'existing')
        if ($answers.mysql -eq 'install') { $answers.mysqlPort = [int] (Read-Answer mysqlPort 'Port for MySQL' (Get-FreePort 3306)) }
    }
    if ($answers.mysql -eq 'existing' -and -not (Test-Path $Setup.RootFile) -and -not ($configured -and -not (Get-ProgramCheck $Setup).database)) {
        $answers.mysqlRootPassword = Read-Secret mysqlRootPassword 'Password of the MySQL user root'
    }

    if (-not $configured -and $server -and (Test-Path -LiteralPath $Setup.DataFolder) -and (Get-DatabaseUse $Setup)) {
        Confirm-KeptData "The database '$($answers.database)' of an earlier installation is there. Its key is lost: enter the passwords for Active Directory and email again."
    }

    if (-not $configured) {
        $answers.access = Read-Answer access 'Who may open the web interface: the network (HTTPS) or only this server?' $answers.access @('network', 'local')
        $first = 8443
        if ($answers.access -eq 'local') { $first = 8080 }
        $answers.port = [int] (Read-Answer port 'Port of the web interface' (Get-FreePort $first))
        if ($answers.access -eq 'network') {
            $name = "$(Read-Answer name 'Name under which people open it' $answers.names[0])".ToLowerInvariant()
            $answers.names = @(@($name) + $answers.names | Select-Object -Unique)
        }
    }

    $domain = Find-Domain
    if ($Setup.State.directoryPassedOn) { return }
    if (-not $domain) {
        if ($GivenAnswers.directory -eq 'yes') { throw 'This computer belongs to no domain, so Active Directory cannot be connected.' }
        Write-Host '  This computer belongs to no domain, so Active Directory is only simulated.'
        $answers.directory = 'simulation'
        return
    }
    $answers.directory = Read-Answer directory "Connect to Active Directory, domain $($domain.Name)?" $answers.directory @('yes', 'simulation', 'later')
    if ($answers.directory -ne 'yes') { return }
    $answers.directoryServer = $domain.Server
    $answers.baseDn = $domain.BaseDn
    $answers.createDirectoryObjects = (Read-Answer createDirectoryObjects 'Create the OU, the groups and a service account?' 'yes' @('yes', 'no')) -eq 'yes'
    $answers.ouName = Read-Answer ouName 'Name of the OU, directly below the domain' $answers.ouName
    if ($answers.ouName -notmatch '^[\w -]+$') { throw "This is not possible as the name of an OU: $($answers.ouName)" }
    $answers.serviceAccount = Read-Answer serviceAccount 'Login name of the service account' $answers.serviceAccount
    if ($answers.serviceAccount -notmatch '^[A-Za-z0-9._-]{1,20}$') { throw "This is not possible as a login name: $($answers.serviceAccount)" }
    $exists = -not $answers.createDirectoryObjects -or ((Test-DirectoryModule) -and (Find-Account $answers.serviceAccount) -and -not $Setup.State.created.serviceAccount)
    if ($exists) { Read-ServicePassword $Setup }
}

# Passwords stay out of the file.
function Save-Answers($Setup) {
    foreach ($key in $Setup.Answers.Keys) { if ($Setup.Answers[$key] -isnot [securestring]) { $Setup.State.answers[$key] = $Setup.Answers[$key] } }
    Save-State $Setup
}

# --- Actions -----------------------------------------------------------------------------------------------------------

function Get-Findings($Setup) { foreach ($module in $Modules) { & "Test-$module" $Setup } }

function Show-Status($Findings) {
    $words = @{ OK = 'OK'; Create = 'Missing'; Change = 'Wrong'; Note = 'Note'; Blocked = 'Wrong' }
    $Findings | Select-Object Module, @{ Name = 'State'; Expression = { $words[$_.State] } }, @{ Name = 'Check'; Expression = { $_.What } }, Detail |
        Format-Table -Wrap | Out-String | Write-Host
}

function Invoke-Changes($Setup, [string] $Verb) {
    $findings = @(Get-Findings $Setup)
    if ($Setup.Action -eq 'Repair') { Show-Status $findings }
    $blocked = @($findings | Where-Object { $_.State -eq 'Blocked' })
    $changes = @($findings | Where-Object { 'Create', 'Change' -contains $_.State })
    if (-not $changes -and -not $blocked) {
        if (-not $WhatIf) { Save-UninstallInfo $Setup }
        Write-Host 'Everything is in order. There is nothing to change.' -ForegroundColor Green
        return $true
    }

    Write-Host "`nThe following changes will be made:`n"
    Show-Plan $findings
    Show-ConfigurationDiff $Setup
    if ($blocked) { throw "This has to be solved first: $(($blocked | ForEach-Object { "$($_.What) ($($_.Detail))" }) -join '; ')" }
    if ($WhatIf) { Write-Host "`nNothing was changed, because of -WhatIf."; return $false }
    Write-Host "`nMake sure that there is a snapshot or a backup of this server." -ForegroundColor Yellow
    if (-not (Confirm-Plan 'Continue?')) { Write-Host 'Nothing was changed.'; return $false }

    Write-Host ''
    $Setup.Started = $true
    if (-not (Test-Path -LiteralPath $Setup.DataFolder)) { Initialize-DataFolder $Setup.DataFolder }
    Start-Log (Join-Path $Setup.DataFolder 'logs')
    Save-Answers $Setup
    if ($Setup.Action -eq 'Update' -and (Test-Path -LiteralPath $Setup.ConfigPath)) {
        Invoke-Step 'Back up the database' { $Setup.Backup = Backup-Database $Setup (Join-Path $Setup.DataFolder 'backups') }
        Write-Host "    $($Setup.Backup)"
    }
    foreach ($module in $Modules) { & "$Verb-$module" $Setup | Out-Null }
    Save-UninstallInfo $Setup

    $service = Get-Service $ServiceName
    if ($Setup.NeedsRestart -and $service.Status -eq 'Running') { Invoke-Step 'Restart the service' { Restart-Service $ServiceName -WarningAction SilentlyContinue } }
    elseif ($service.Status -ne 'Running') { Invoke-Step 'Start the service' { Start-Service $ServiceName -WarningAction SilentlyContinue } }
    # The program updates the tables at its start, before it answers.
    $Setup.Address = Get-WebAddress $Setup
    Invoke-Step "Wait for $($Setup.Address)" { Wait-WebServer $Setup.Address }
    $true
}

function Invoke-Install($Setup) {
    Read-InstallAnswers $Setup
    if (-not (Invoke-Changes $Setup 'Install') -or $WhatIf) { return }
    if (-not $Setup.Address) { $Setup.Address = Get-WebAddress $Setup }
    $codeFile = Join-Path $Setup.DataFolder 'setup-code.txt'
    if (-not (Test-Path -LiteralPath $codeFile)) {
        Write-Host "`nSurrwerk Tickets is ready: $($Setup.Address)" -ForegroundColor Green
        return
    }
    Write-Host "`nThe installation is complete. The setup continues in the browser: $($Setup.Address)/setup" -ForegroundColor Green
    Write-Host "  The one-time code is in $codeFile"
    Write-Host "  Keep a copy of $($Setup.ConfigPath) in a safe place. Its key decrypts the stored passwords."
    if ($Setup.Answers.access -eq 'network') { Write-Host "  Other computers trust the certificate once $($Setup.DataFolder)\web.pem is a trusted root certificate there, for example by group policy." }
    # The code is behind "#", so the browser does not send it and no log contains it.
    if (-not $Unattended) { Start-Process "$($Setup.Address)/setup#$((Get-Content -LiteralPath $codeFile -Raw).Trim())" }
}

function Invoke-Update($Setup) {
    $installed = Get-InstalledProgram
    if (-not $installed) { throw 'Surrwerk Tickets is not installed. Choose Install.' }
    if ([version] $Setup.Version -le [version] $installed.DisplayVersion) { Write-Host "Version $($installed.DisplayVersion) is installed. There is no newer one here."; return }
    try { if (Invoke-Changes $Setup 'Install') { Write-Host "`nVersion $($Setup.Version) is running: $($Setup.Address)" -ForegroundColor Green } }
    catch { if ($Setup.Backup) { Write-Host "`nThe database before the update: $($Setup.Backup)" -ForegroundColor Yellow }; throw }
}

# --- Start -------------------------------------------------------------------------------------------------------------

function Invoke-Main {
    if (-not $Action) {
        if ($Unattended) { throw 'Unattended needs an -Action.' }
        Write-Host "`nSurrwerk Tickets`n`n  1  Install`n  2  Repair`n  3  Update`n  4  Uninstall`n  5  Status (only checks)`n"
        $choice = Read-Host '  Number [1]'
        if (-not $choice) { $choice = '1' }
        $script:Action = @{ '1' = 'Install'; '2' = 'Repair'; '3' = 'Update'; '4' = 'Uninstall'; '5' = 'Status' }[$choice]
        if (-not $Action) { throw "There is no $choice." }
    }

    if (-not (Test-Administrator)) {
        Write-Host "`nThis needs administrator rights, because it installs programs and services or reads their protected files." -ForegroundColor Yellow
        if ($Unattended -or (Read-Host '  Start again as administrator? [yes] / no') -like 'n*') { throw 'Start PowerShell as administrator and run the script again.' }
        Unblock-File -LiteralPath $PSCommandPath # the new window would refuse a marked file
        $arguments = "-NoProfile -ExecutionPolicy RemoteSigned -File `"$PSCommandPath`" -Action $Action -KeepOpen"
        if ($Version) { $arguments += " -Version $Version" }
        if ($Offline) { $arguments += " -Offline `"$((Resolve-Path $Offline).ProviderPath.TrimEnd('\'))`"" }
        if ($AnswerFile) { $arguments += " -AnswerFile `"$((Resolve-Path $AnswerFile).ProviderPath)`"" }
        if ($WhatIf) { $arguments += ' -WhatIf' }
        foreach ($text in @($Remove) + $ConfirmDatabaseName + $BackupPath) { if ("$text" -match '"') { throw "A quotation mark is not possible here: $text" } }
        if ($KeepData) { $arguments += ' -KeepData' }
        if ($RemoveAll) { $arguments += ' -RemoveAll' }
        if ($SkipBackup) { $arguments += ' -SkipBackup' }
        if ($Remove) { $arguments += " -Remove `"$($Remove -join ',')`"" }
        if ($ConfirmDatabaseName) { $arguments += " -ConfirmDatabaseName `"$ConfirmDatabaseName`"" }
        if ($BackupPath) { $arguments += " -BackupPath `"$($BackupPath.TrimEnd('\'))`"" }
        Start-Process powershell.exe -Verb RunAs -ArgumentList $arguments
        $script:KeepOpen = $false
        return
    }

    # Alone, or for an update, the script first gets a release and then starts the one inside.
    $complete = (Test-Path "$PSScriptRoot\modules\Common.ps1") -and (Test-Path "$PSScriptRoot\surrwerk-tickets.exe")
    if ($complete -and $Version -and $Version -ne (Get-ArchiveVersion)) { $complete = $false }
    if (-not $ReleaseFolder -and ($Action -eq 'Update' -or -not $complete)) {
        $folder = Get-Release
        try {
            $forward = @{ Action = $Action; ReleaseFolder = $folder; Offline = $Offline; AnswerFile = $AnswerFile; Unattended = $Unattended; WhatIf = $WhatIf
                KeepData = $KeepData; Remove = $Remove; RemoveAll = $RemoveAll; ConfirmDatabaseName = $ConfirmDatabaseName; BackupPath = $BackupPath; SkipBackup = $SkipBackup }
            & "$folder\program\install.ps1" @forward
            $script:ExitCode = $LASTEXITCODE
        } finally { Remove-Item -LiteralPath $folder -Recurse -Force -ErrorAction SilentlyContinue }
        return
    }

    $installed = Get-InstalledProgram
    if ($Action -eq 'Uninstall' -and -not $FromMsi -and -not $WhatIf -and $installed.InstallLocation -and (Test-Inside $PSScriptRoot $installed.InstallLocation)) {
        # This folder is about to be removed.
        $copy = Copy-Installer $PSScriptRoot
        $forward = @{ Action = $Action; AnswerFile = $AnswerFile; Unattended = $Unattended; KeepData = $KeepData; Remove = $Remove; RemoveAll = $RemoveAll
            ConfirmDatabaseName = $ConfirmDatabaseName; BackupPath = $BackupPath; SkipBackup = $SkipBackup; KeepOpen = $KeepOpen }
        [Environment]::CurrentDirectory = $env:SystemRoot
        $script:KeepOpen = $false
        & "$copy\install.ps1" @forward
        $script:ExitCode = $LASTEXITCODE
        return
    }

    $GivenAnswers = @{}
    if ($AnswerFile) { $GivenAnswers = ConvertTo-Table (Get-Content -LiteralPath $AnswerFile -Raw | ConvertFrom-Json) }
    Add-UninstallAnswers $GivenAnswers
    if ($FromMsi) {
        $script:Unattended = $true
        $lines = while ($null -ne ($line = [Console]::In.ReadLine())) { $line }
        $GivenAnswers = Read-MsiChoice $lines
    }
    $data = "$env:ProgramData\SurrwerkTickets"
    $Setup = @{
        Action = $Action; Offline = $Offline; ReleaseFolder = $ReleaseFolder; Remove = @(); Later = @(); Started = $false; NeedsRestart = $false
        DataFolder = $data; ConfigPath = "$data\config.toml"; StatePath = "$data\install-state.json"; RootFile = "$data\mysql-root.cnf"
        ProgramFolder = "$env:ProgramFiles\SurrwerkTickets"
        Tool = "$PSScriptRoot\surrwerk-tickets.exe"; TempFolder = Join-Path ([IO.Path]::GetTempPath()) "SurrwerkTickets-$([guid]::NewGuid())"
        Dependencies = Get-Content "$PSScriptRoot\dependencies.json" -Raw | ConvertFrom-Json
    }
    $msi = $null
    if ($ReleaseFolder) { $msi = Get-ChildItem "$ReleaseFolder\SurrwerkTickets-*.msi" | Select-Object -First 1 }
    if ($msi) { $Setup.Version = $msi.BaseName -replace '^SurrwerkTickets-' } else { $Setup.Version = Get-ArchiveVersion }
    if (-not $Setup.Version) { $Setup.Version = $installed.DisplayVersion }
    if (-not $Setup.Version) { throw 'These files belong to no release. Start the install.ps1 of a release.' }
    if ($installed.InstallLocation) { $Setup.ProgramFolder = $installed.InstallLocation.TrimEnd('\') }
    $Setup.Program = "$($Setup.ProgramFolder)\surrwerk-tickets.exe"
    $Setup.State = Read-State $Setup.StatePath
    $Setup.Answers = Get-KnownAnswers $Setup
    $null = New-Item -ItemType Directory $Setup.TempFolder
    Write-Log "$Action, version $($Setup.Version), PowerShell $($PSVersionTable.PSVersion)"
    try {
        switch ($Action) {
            'Install' { Invoke-Install $Setup }
            'Update' { Invoke-Update $Setup }
            'Repair' { if (Invoke-Changes $Setup 'Repair') { Write-Host "`nThe installation is in order." -ForegroundColor Green } }
            'Uninstall' { Invoke-Uninstall $Setup }
            'Status' {
                $findings = @(Get-Findings $Setup)
                Show-Status $findings
                if ($findings | Where-Object { 'Create', 'Change', 'Blocked' -contains $_.State }) { Write-Host 'Choose Repair to correct this, or Install if it is a new server.'; $script:ExitCode = 2 }
            }
        }
    } catch {
        Write-Host "`n$($_.Exception.Message)" -ForegroundColor Red
        Send-ToMsi problem ($_.Exception.Message -replace '\s+', ' ')
        if ($FromMsi) { $script:ExitCode = 1; return }
        if ($Setup.Started) {
            Write-Host "The steps marked `"done`" are complete and stay. The failed step can be repeated: correct the cause and run the script again.`nIt then continues here. Details: $($LogTarget.Path)" -ForegroundColor Yellow
        } else { Write-Host 'Nothing was changed.' -ForegroundColor Yellow }
        $script:ExitCode = 1
    } finally { Remove-Item -LiteralPath $Setup.TempFolder -Recurse -Force -ErrorAction SilentlyContinue }
}

if (Test-Path "$PSScriptRoot\modules\Common.ps1") {
    Unblock-Archive $PSScriptRoot
    foreach ($module in @('Common', 'Uninstall') + $Modules) { . "$PSScriptRoot\modules\$module.ps1" }
}
if ($MyInvocation.InvocationName -eq '.') { return } # the tests only want the functions

$ExitCode = 0
if ($FromMsi) { [Console]::OutputEncoding = New-Object Text.UTF8Encoding $false }
try { Invoke-Main } catch {
    Write-Host "`n$($_.Exception.Message)" -ForegroundColor Red
    if ($FromMsi) { Send-ToMsi problem $_.Exception.Message }
    $ExitCode = 1
}
# The copy that an uninstall works with removes itself. PowerShell has read it completely.
if ((Split-Path $PSScriptRoot) -eq "$env:SystemRoot\Temp" -and (Split-Path $PSScriptRoot -Leaf) -like 'SurrwerkTickets-uninstall-*') {
    Remove-Item -LiteralPath $PSScriptRoot -Recurse -Force -ErrorAction SilentlyContinue
}
if ($KeepOpen) { $null = Read-Host "`nEnter closes this window" }
exit $ExitCode
