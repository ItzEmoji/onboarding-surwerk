# What can be removed, the checks before it, and the order. The other modules remove their own part in "Uninstall-<Module>".
# $Setup.Remove contains the names of the chosen components.

# --- Selection ---------------------------------------------------------------------------------------------------------

# Every component that exists here. Default says whether it is selected at first.
function Get-Components($Setup) {
    $created = $Setup.State.created
    $data = $Setup.DataFolder
    $list = New-Object System.Collections.ArrayList
    $add = { param($Name, $Default, $Text, $Help) $null = $list.Add([pscustomobject]@{ Name = $Name; Default = $Default; Text = $Text; Help = $Help }) }
    & $add Program $true 'Program and Windows service' 'always'
    if ($created.firewall) { & $add Firewall $true 'Firewall rule' '' }
    & $add Database $true "Database '$($Setup.Answers.database)' and its user" 'all cases, tickets, accounts and pictures'
    & $add Configuration $true 'Configuration files' 'with the key that decrypts the stored passwords'
    if (Test-Path "$data\locales\*") { & $add Files $true 'Own language files' '' }
    if (Test-Path $data) { & $add Logs $true 'Logs' '' } # this run writes one too
    if ($created.mysql) { & $add MySql $false 'MySQL Server and its data folder' 'only together with the database, and only if it contains no other database' }
    if ((Test-Path "$data\config.toml*.bak") -or (Test-Path "$data\backups\*")) { & $add Backups $false 'Backups of the configuration, and of the database before updates' '' }
    if ($created.webCertificate -or $created.ldapsCertificate) { & $add Certificates $false 'Certificates' 'other programs may use the one for LDAPS' }
    if ($created.serviceAccount -or $created.directoryGroups -or $created.directoryOu) { & $add Directory $false 'Service account, groups and OU in Active Directory' 'what is in use stays' }
    $list
}

# Returns the names for "keep", "everything" or a list such as "Database,Logs".
function Get-Selection($Components, [string[]] $Wanted) {
    $names = @($Wanted | ForEach-Object { "$_" -split ',' } | ForEach-Object { $_.Trim() } | Where-Object { $_ })
    $fixed = @($Components | Where-Object { 'Program', 'Firewall' -contains $_.Name } | ForEach-Object { $_.Name })
    if ($names -contains 'KeepFirewall') { $fixed = @('Program') }
    if ('keep', 'program' -contains "$names") { return $fixed }
    if ("$names" -eq 'everything') { return @($Components | ForEach-Object { $_.Name }) }
    $possible = 'Program', 'Firewall', 'Database', 'Configuration', 'Files', 'Logs', 'MySql', 'Backups', 'Certificates', 'Directory', 'KeepFirewall'
    foreach ($name in $names) { if ($possible -notcontains $name) { throw "There is no component '$name'. Possible are: $($possible -join ', ')" } }
    if ($names -contains 'MySql' -and $names -notcontains 'Database') { throw 'MySQL contains the database, so it can only be removed together with it. Choose Database too.' }
    # A name whose component does not exist here is not an error: there is simply nothing to remove.
    @($Components | Where-Object { $fixed -contains $_.Name -or $names -contains $_.Name } | ForEach-Object { $_.Name })
}

function Read-Components($Components) {
    $chosen = @($Components | Where-Object { $_.Default } | ForEach-Object { $_.Name })
    while ($true) {
        Write-Host "`nWhat should be removed?`n"
        for ($i = 0; $i -lt $Components.Count; $i++) {
            $mark = ' '
            if ($chosen -contains $Components[$i].Name) { $mark = 'x' }
            $help = ''
            if ($Components[$i].Help) { $help = " ($($Components[$i].Help))" }
            Write-Host ('  {0,2}  [{1}] {2}{3}' -f ($i + 1), $mark, $Components[$i].Text, $help)
        }
        Write-Host "`n  Accounts of employees in Active Directory are never deleted."
        $answer = (Read-Host '  Number: switch on or off, k: keep my data, a: remove everything, q: cancel, Enter: continue').Trim()
        if (-not $answer) { return $chosen }
        if ($answer -eq 'q') { return $null }
        if ($answer -eq 'k') { $chosen = @(Get-Selection $Components 'keep'); continue }
        if ($answer -eq 'a') { $chosen = @(Get-Selection $Components 'everything'); continue }
        $number = 0
        if (-not [int]::TryParse($answer, [ref] $number) -or $number -lt 1 -or $number -gt $Components.Count) { continue }
        $name = $Components[$number - 1].Name
        if ($name -eq 'Program') { Write-Host '  The program is always removed.' -ForegroundColor Yellow; continue }
        if ($chosen -contains $name) {
            $chosen = @($chosen | Where-Object { $_ -ne $name -and -not ($name -eq 'Database' -and $_ -eq 'MySql') })
        } else {
            $chosen += $name
            if ($name -eq 'MySql' -and $chosen -notcontains 'Database') { $chosen += 'Database'; Write-Host '  MySQL contains the database, so it is selected too.' -ForegroundColor Yellow }
        }
    }
}

# --- Checks before anything is changed ---------------------------------------------------------------------------------

function Test-Inside([string] $Path, [string] $Folder) {
    $path = [IO.Path]::GetFullPath($Path).TrimEnd('\')
    $folder = [IO.Path]::GetFullPath($Folder).TrimEnd('\')
    $path -eq $folder -or $path.StartsWith("$folder\", [StringComparison]::OrdinalIgnoreCase)
}

# The backup must survive, so it cannot be in a folder that is removed.
function Resolve-BackupFolder($Setup, [string] $Folder) {
    if (-not $Folder) { return "$env:ProgramData\SurrwerkTickets-backup" }
    if (-not [IO.Path]::IsPathRooted($Folder)) { throw "The folder for the backup needs a full path such as D:\Backup: $Folder" }
    foreach ($removed in $Setup.DataFolder, $Setup.ProgramFolder, $MySqlData, $MySqlFolder) {
        if (Test-Inside $Folder $removed) { throw "The backup cannot be in $removed, because this folder is removed. Choose another one." }
    }
    [IO.Path]::GetFullPath($Folder)
}

# Asks for the password of root if it is needed, and what to do if the database cannot be reached.
function Confirm-DatabaseAccess($Setup) {
    while ($Setup.Remove -contains 'Database') {
        $state = Get-DatabaseState $Setup
        if ('Ready', 'Missing' -contains $state.State) { return }
        if ($state.State -eq 'Access' -and -not $Setup.AskedForRoot -and -not $Unattended) {
            $Setup.AskedForRoot = $true
            Write-Host "  $($state.Detail)" -ForegroundColor Yellow
            $Setup.Answers.mysqlRootPassword = Read-Secret mysqlRootPassword 'Password of the MySQL user root'
            continue
        }
        if ($state.State -eq 'Access' -and $GivenAnswers.ContainsKey('mysqlRootPassword') -and -not $Setup.Answers.mysqlRootPassword) {
            $Setup.Answers.mysqlRootPassword = Read-Secret mysqlRootPassword 'Password of the MySQL user root'
            continue
        }
        Write-Host "`n  The database '$($Setup.Answers.database)' cannot be deleted: $($state.Detail)" -ForegroundColor Yellow
        $answer = Read-Answer databaseProblem 'Try again, continue without deleting it, or cancel?' 'cancel' @('retry', 'continue', 'cancel')
        if ($answer -eq 'continue') { $Setup.Remove = @($Setup.Remove | Where-Object { 'Database', 'MySql' -notcontains $_ }); return }
        if ($answer -eq 'cancel') { throw "The database '$($Setup.Answers.database)' cannot be deleted: $($state.Detail)" }
        $Setup.AskedForRoot = $false
    }
}

# --- Removing files ----------------------------------------------------------------------------------------------------

function Test-Link([string] $Path) { [bool] ([IO.File]::GetAttributes($Path) -band [IO.FileAttributes]::ReparsePoint) }

# Remove-Item of PowerShell 5.1 follows links. This one removes a link and leaves its target alone.
function Remove-Tree([string] $Path) {
    if ([IO.Directory]::Exists($Path)) {
        if (-not (Test-Link $Path)) { foreach ($child in [IO.Directory]::GetFileSystemEntries($Path)) { Remove-Tree $child } }
        [IO.File]::SetAttributes($Path, 'Directory')
        [IO.Directory]::Delete($Path, $false)
    } elseif ([IO.File]::Exists($Path)) {
        [IO.File]::SetAttributes($Path, 'Normal')
        [IO.File]::Delete($Path)
    }
}

# Removes only inside the folders of this installation, and never through a link that leads out of them.
function Remove-OwnItem($Setup, [string] $Path) {
    $path = [IO.Path]::GetFullPath($Path)
    $folder = @($Setup.DataFolder, $MySqlData, $MySqlFolder | Where-Object { Test-Inside $path $_ })[0]
    if (-not $folder) { throw "$path is not in a folder of this installation, so it is not removed." }
    if (-not (Test-Path -LiteralPath $path)) { return }
    $parent = $path
    while ($parent -and (Test-Inside $parent $folder)) {
        if ($parent -ne $path -and (Test-Link $parent)) { throw "$parent is a link to another folder, so nothing in it is removed." }
        $parent = Split-Path $parent
    }
    Remove-Tree $path
}

# --- Together with the MSI ---------------------------------------------------------------------------------------------

# The pages of the MSI run without administrator rights and cannot read the data folder, so they find here what exists.
# There are no secrets in it. What is not listed, or if the whole key is missing, the MSI offers to remove.
$InfoKey = 'HKLM:\SOFTWARE\SurrwerkTickets'

function Save-UninstallInfo($Setup) {
    $created = $Setup.State.created
    $exists = [ordered]@{
        Firewall = $created.firewall; MySql = $created.mysql; Certificates = $created.webCertificate -or $created.ldapsCertificate
        Directory = $created.serviceAccount -or $created.directoryGroups -or $created.directoryOu; AdminAccess = Test-Path -LiteralPath $Setup.RootFile
    }
    $null = New-Item $InfoKey -Force
    Set-ItemProperty $InfoKey DatabaseName $Setup.Answers.database
    foreach ($name in $exists.Keys) {
        $word = 'no'
        if ($exists[$name]) { $word = 'yes' }
        Set-ItemProperty $InfoKey $name $word
    }
}

# The custom action of the MSI sends "name=value" lines, with the values in Base64. A command line would show them to others.
function Read-MsiChoice([string[]] $Lines) {
    $wish = @{}
    foreach ($line in $Lines) {
        if ($line -match '([A-Za-z]+)=([A-Za-z0-9+/=]*)$') { $wish[$Matches[1]] = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($Matches[2])) }
    }
    $answers = @{ remove = 'keep'; backup = 'yes'; backupPath = $wish['backupPath'] }
    if ($wish['remove']) { $answers.remove = $wish['remove'] }
    if ($wish['backup'] -eq 'no') { $answers.backup = 'no' }
    if ($wish['window'] -eq 'yes') { $answers.window = 'yes' }
    if ($wish['password']) { $answers.mysqlRootPassword = $wish['password'] }
    # The page showed this name when the person confirmed. Without pages there is none, and REMOVE_DATABASE=1 is the confirmation.
    if ($wish['database']) { $answers.confirmDatabase = $wish['database'] }
    $answers
}

# Uninstalling removes the program folder, so the scripts continue in a copy. Only administrators can write to its folder
# from the first moment on, because somebody else could change what runs with administrator rights otherwise.
$CopyName = 'SurrwerkTickets-uninstall-'

function Copy-Installer([string] $From) {
    $folder = "$env:SystemRoot\Temp\$CopyName$([guid]::NewGuid())"
    $rules = New-Object Security.AccessControl.DirectorySecurity
    $rules.SetSecurityDescriptorSddlForm('D:PAI(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)', 'Access')
    if ($PSVersionTable.PSVersion.Major -lt 6) { $null = [IO.Directory]::CreateDirectory($folder, $rules) }
    else { [IO.FileSystemAclExtensions]::Create((New-Object IO.DirectoryInfo $folder), $rules) }
    foreach ($item in 'install.ps1', 'modules', 'dependencies.json', 'surrwerk-tickets.exe', 'files.sha256') {
        if (Test-Path "$From\$item") { Copy-Item -LiteralPath "$From\$item" $folder -Recurse }
    }
    $folder
}

# --- Uninstall ---------------------------------------------------------------------------------------------------------

# The configuration is needed until the database is gone, and the program until everything else is.
$UninstallOrder = 'Database', 'MySql', 'ActiveDirectory', 'Certificate', 'Firewall', 'Configuration', 'Application'

function Get-UninstallPlan($Setup) { foreach ($module in $UninstallOrder) { & "Uninstall-$module" $Setup -Preview } }

# Everything that can fail and be repeated comes before the first deletion. After the database is gone, there is no way
# back: a failed step is noted, and the others continue.
function Invoke-Removal($Setup) {
    $Setup.Failed = @()
    $Setup.Kept = @()
    try {
        if (Get-Service $ServiceName -ErrorAction SilentlyContinue) { Invoke-Step 'Stop the service' { Stop-Service $ServiceName -WarningAction SilentlyContinue } }
        if ($Setup.Remove -contains 'Database' -and (Get-DatabaseState $Setup).State -eq 'Ready') {
            if ($Setup.BackupFolder) {
                Invoke-Step 'Create and check the database backup' {
                    $Setup.Backup = Backup-Database $Setup $Setup.BackupFolder root
                    if (Test-Path -LiteralPath $Setup.ConfigPath) {
                        Write-AdminFile "$($Setup.Backup).config.toml" ([IO.File]::ReadAllText($Setup.ConfigPath))
                    }
                }
            }
        }
        $Setup.Kept += @(Uninstall-Database $Setup)
    } catch {
        $problem = $_
        if ($Setup.Remove -contains 'Database' -and (Get-DatabaseState $Setup).State -eq 'Missing') { $Setup.Failed += "Database: $($problem.Exception.Message)" }
        else {
            # Nothing is lost yet, so the program continues to work. In the MSI, Windows Installer starts the service again.
            if (-not $FromMsi) { Start-Service $ServiceName -ErrorAction SilentlyContinue -WarningAction SilentlyContinue }
            throw $problem
        }
    }
    foreach ($module in $UninstallOrder | Where-Object { $_ -ne 'Database' }) {
        try { $Setup.Kept += @(& "Uninstall-$module" $Setup) }
        catch { $Setup.Failed += "${module}: $($_.Exception.Message)" }
    }
    $Setup.Kept += @(Remove-EmptyDataFolder $Setup)
    Remove-Item $InfoKey -Recurse -ErrorAction SilentlyContinue
}

function Get-FindingText($Finding) {
    if ($Finding.Detail) { "  $($Finding.What) ($($Finding.Detail))" } else { "  $($Finding.What)" }
}

# Two installations cannot run at the same time, so a MySQL server with its own MSI is removed after ours has finished. A
# window continues with that, and with everything that has failed.
function Send-Result($Setup, $Removed, $Left) {
    Send-ToMsi removed 'Program and Windows service'
    foreach ($line in $Removed) { Send-ToMsi removed $line.Trim() }
    foreach ($line in $Left) { Send-ToMsi kept $line.Trim() }
    foreach ($line in $Setup.Failed) { Send-ToMsi failed ($line -replace '\s+', ' ') }
    if (-not $Setup.Failed -and -not $Setup.Later) { return }
    if ($Setup.Later) { Send-ToMsi kept 'MySQL Server and its data folder. It can only be removed after this uninstall has ended' }
    if ($GivenAnswers.window -ne 'yes') { return } # nobody is there to see it
    $names = @(@($Setup.Remove) + $Setup.Later | Where-Object { $_ -and $_ -ne 'Program' })
    if ($names -notcontains 'Firewall') { $names += 'KeepFirewall' }
    Send-ToMsi continueWith ($names -join ',')
    Send-ToMsi database $Setup.Answers.database
    Send-ToMsi continue (Copy-Installer (Split-Path $PSScriptRoot))
}

function Show-UninstallResult($Setup, $Plan) {
    $kept = @($Setup.Kept | Where-Object { $_ -and $_.State -eq 'Keep' })
    $names = @($kept | ForEach-Object { $_.What })
    $removed = @($Plan | Where-Object { $_.State -eq 'Remove' -and $names -notcontains $_.What } | ForEach-Object { "  $($_.What)" })
    $left = @($kept | Where-Object { $Setup.Later -notcontains $_.Module } | ForEach-Object { Get-FindingText $_ })
    if ($Setup.Backup) { $left += "  Backup: $($Setup.Backup), with a copy of config.toml beside it. It contains personal data and keys." }
    if ($FromMsi) { Send-Result $Setup $removed $left; return }
    if ($Setup.Failed) {
        Write-Host "`nNot finished:" -ForegroundColor Red
        $Setup.Failed | ForEach-Object { "  $_" } | Write-Host
        Write-Host '  Correct the cause and start the uninstall again. It continues with what is left.'
    } else { Write-Host "`nRemoved:"; $removed | Write-Host }
    Write-Host "`nStill there:"
    if ($left) { $left | Write-Host } else { Write-Host '  nothing' }
}

function Invoke-Uninstall($Setup) {
    $components = @(Get-Components $Setup)
    $asked = $false
    if ($GivenAnswers.ContainsKey('remove')) { $Setup.Remove = @(Get-Selection $components $GivenAnswers.remove) }
    elseif ($Unattended) { $Setup.Remove = @(Get-Selection $components 'keep') } # nobody can confirm that data is lost
    else {
        $asked = $true
        $chosen = Read-Components $components
        if ($null -eq $chosen) { Write-Host 'Nothing was removed.'; return }
        $Setup.Remove = @($chosen)
    }
    Confirm-DatabaseAccess $Setup
    if ($FromMsi) {
        if (-not $GivenAnswers.ContainsKey('confirmDatabase')) { $GivenAnswers.confirmDatabase = $Setup.Answers.database }
        if ($Setup.Remove -contains 'MySql' -and $Setup.State.created.mysql.msi) {
            $Setup.Later = @('MySql')
            $Setup.Remove = @($Setup.Remove | Where-Object { $_ -ne 'MySql' })
        }
    }

    if ($Setup.Remove -contains 'Database' -and (Get-DatabaseState $Setup).State -eq 'Ready') {
        if ((Read-Answer backup 'Create a database backup first?' 'yes' @('yes', 'no')) -eq 'yes') {
            while (-not $Setup.BackupFolder) {
                $folder = Read-Answer backupPath 'Folder for the backup' "$env:ProgramData\SurrwerkTickets-backup"
                try { $Setup.BackupFolder = Resolve-BackupFolder $Setup $folder }
                catch {
                    if ($Unattended -or $GivenAnswers.ContainsKey('backupPath')) { throw }
                    Write-Host "  $($_.Exception.Message)" -ForegroundColor Yellow
                }
            }
        }
    }

    $plan = @(Get-UninstallPlan $Setup)
    Write-Host "`nThis will happen:`n"
    Show-Plan $plan
    if ($Setup.BackupFolder) { Write-Host "`n  Before that, the database is saved in $($Setup.BackupFolder)" }
    Write-Host "`n  Accounts of employees in Active Directory are never deleted."
    if ($WhatIf) { Write-Host "`nNothing was changed, because of -WhatIf."; return }

    if ($Setup.Remove -contains 'Database') {
        $name = $Setup.Answers.database
        Write-Host "`n  The database '$name' is deleted permanently, with all cases, tickets and accounts." -ForegroundColor Red
        # Without this name, no database is deleted. An answer file and -ConfirmDatabaseName need it too.
        $typed = ''
        if ($GivenAnswers.ContainsKey('confirmDatabase')) { $typed = $GivenAnswers.confirmDatabase }
        elseif ($asked -or $KeepOpen) { $typed = Read-Host "  To continue, type the name of the database ($name)" }
        if ("$typed".Trim() -cne $name) { throw "The name of the database was not confirmed. Nothing was removed. It is needed exactly: -ConfirmDatabaseName $name" }
    } elseif ($asked -and -not (Confirm-Plan "`n  Continue?")) { Write-Host 'Nothing was removed.'; return }

    Write-Host ''
    $Setup.Started = $true
    if (Test-Path -LiteralPath $Setup.DataFolder) { Start-Log (Join-Path $Setup.DataFolder 'logs') }
    Invoke-Removal $Setup
    Show-UninstallResult $Setup $plan
    if ($Setup.Failed -and -not $FromMsi) { $script:ExitCode = 1 } # the MSI would restore the program, although the data is gone
}
