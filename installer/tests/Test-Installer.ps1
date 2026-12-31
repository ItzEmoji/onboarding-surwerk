<#
.SYNOPSIS
    Runs the installer for real on a disposable Windows Server: install, second run, repair, update and uninstall.
.DESCRIPTION
    Runs only in GitHub Actions, because it installs MySQL and changes services, certificates and the firewall.
    It does not test Active Directory: the server of GitHub belongs to no domain.
.PARAMETER Releases
    Folder from Build-TestReleases.ps1.
#>
param([string] $Releases = "$PSScriptRoot\..\..\releases")

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'This script changes the computer. It runs only in GitHub Actions.' }
$Releases = (Resolve-Path $Releases).ProviderPath
$data = "$env:ProgramData\SurrwerkTickets"
$program = "$env:ProgramFiles\SurrwerkTickets\surrwerk-tickets.exe"
$web = 'https://localhost:8443'

function Assert-That([string] $What, [bool] $Condition) {
    if (-not $Condition) { throw "FAILED: $What" }
    Write-Host "  ok  $What" -ForegroundColor Green
}

# Starts the script like a person would, in its own process.
function Invoke-Installer([string] $Script, [string[]] $Arguments, [hashtable] $Answers = @{}, [int] $Expected = 0, [string] $Shell = 'powershell') {
    $file = Join-Path $env:RUNNER_TEMP 'answers.json'
    $Answers | ConvertTo-Json | Set-Content $file -Encoding ascii
    Write-Host "`n> install.ps1 $Arguments" -ForegroundColor Cyan
    $ErrorActionPreference = 'Continue'
    $command = @($Shell, '-NoProfile', '-ExecutionPolicy', 'RemoteSigned', '-File', $Script)
    if ($Script -like '*.cmd') { $command = @($Script) }
    $program, $options = $command
    & $program @options @Arguments -Unattended -AnswerFile $file 2>&1 | ForEach-Object { "$_" } | Tee-Object -Variable output | Out-Host
    $code = $LASTEXITCODE
    $ErrorActionPreference = 'Stop'
    if ($code -ne $Expected) {
        Get-ChildItem "$data\logs\installer-*" -Exclude *-msi-* -ErrorAction SilentlyContinue | Select-Object -Last 1 | Get-Content -Tail 30 | Out-Host
        Get-ChildItem "$data\logs\*-msi-*" -ErrorAction SilentlyContinue | Select-Object -Last 1 | Get-Content | Select-String 'return value 3|error \d+' -Context 6, 1 | Select-Object -First 8 | Out-String | Out-Host
        Write-Host 'Log of the program:'
        Get-Content "$data\surrwerk.log" -Tail 20 -ErrorAction SilentlyContinue | Out-Host
        throw "install.ps1 $Arguments ended with $code"
    }
    $output -join "`n"
}

function Get-Page([string] $Path) { (Invoke-WebRequest "$web$Path" -UseBasicParsing).Content }

# Trusted certificates with the name of this server. The image may have some of its own, which have to stay.
function Get-Trusted {
    $name = [Net.Dns]::GetHostEntry('localhost').HostName
    Get-ChildItem Cert:\LocalMachine\Root | Where-Object { $_.Subject -eq "CN=$name" } | ForEach-Object { $_.Thumbprint } | Sort-Object
}
$trustedBefore = @(Get-Trusted)
Write-Host "Trusted certificates with the name of this server before the installation: $($trustedBefore.Count) $trustedBefore"

# Only install.ps1 is on the server at first; everything else comes from this folder.
$offline = Join-Path $env:RUNNER_TEMP 'offline'
$null = New-Item -ItemType Directory $offline
Copy-Item "$Releases\0.0.1\*" $offline
$alone = Join-Path $env:RUNNER_TEMP 'alone'
$null = New-Item -ItemType Directory $alone
Copy-Item "$Releases\0.0.1\install.ps1" $alone
$start = "$alone\install.ps1"
$from = @('-Offline', $offline)

Write-Host 'Downloads'
. "$PSScriptRoot\..\modules\Common.ps1"
$Setup = @{ Offline = ''; TempFolder = $offline; Dependencies = Get-Content "$PSScriptRoot\..\dependencies.json" -Raw | ConvertFrom-Json }
foreach ($name in 'mysql', 'vcredist') {
    $signature = Get-AuthenticodeSignature (Get-Dependency $Setup $name)
    Assert-That "$name has the right checksum and is signed: $($signature.SignerCertificate.Subject)" ($signature.Status -eq 'Valid' -and $signature.SignerCertificate.Subject -match 'O="?(Oracle|Microsoft)')
}

Write-Host "`nNew server"
# The image of GitHub contains the programs of MySQL without a service. A new server does not.
Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' | Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -like 'MySQL Server*' } | ForEach-Object {
    Write-Host "  Removing $($_.DisplayName) $($_.DisplayVersion) of the image"
    $null = Start-Process msiexec.exe -ArgumentList "/x $($_.PSChildName) /qn /norestart" -Wait
}
Remove-Item "$env:ProgramFiles\MySQL\MySQL Server 8.4", "$env:ProgramData\MySQL\MySQL Server 8.4" -Recurse -Force -ErrorAction SilentlyContinue
Assert-That 'no programs of MySQL' (-not (Test-Path "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysqld.exe"))
$existing = @(Get-CimInstance Win32_Service | Where-Object { $_.PathName -match 'mysqld' })
Assert-That "no MySQL service: $($existing.PathName)" ($existing.Count -eq 0)
$output = Invoke-Installer $start (@('-Action', 'Install', '-WhatIf') + $from)
Assert-That 'the plan names everything' ($output -match 'Create +MySQL Server' -and $output -match "Create +Database 'surrwerk'" -and $output -match 'Create +Firewall port 8443')
Assert-That '-WhatIf has changed nothing' (-not (Test-Path $data) -and -not (Get-Service SurrwerkTickets, MySQL84 -ErrorAction SilentlyContinue))

$output = Invoke-Installer $start (@('-Action', 'Install') + $from)
Assert-That 'the differences of the files are shown, without secrets' ($output -match '\+bind-address=127.0.0.1' -and $output -match '\+password = "\*{6}')
Assert-That 'MySQL was installed in the version of dependencies.json' ((Get-Item "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysqld.exe").VersionInfo.ProductVersion -like "$($Setup.Dependencies.mysql.version)*")
Assert-That 'both services run' (@(Get-Service SurrwerkTickets, MySQL84 | Where-Object Status -eq 'Running').Count -eq 2)
foreach ($name in 'SurrwerkTickets', 'MySQL84') { Assert-That "$name has its own account" ((Get-CimInstance Win32_Service -Filter "Name='$name'").StartName -eq "NT SERVICE\$name") }
Assert-That 'MySQL is only reachable on this server' (-not (Get-NetTCPConnection -State Listen -LocalPort 3306 | Where-Object LocalAddress -ne '127.0.0.1') -and -not (Get-NetTCPConnection -State Listen -LocalPort 33060 -ErrorAction SilentlyContinue))
Assert-That 'the firewall opens the port only in the domain network' ("$((Get-NetFirewallRule -Name SurrwerkTickets).Profile)" -eq 'Domain')
Assert-That 'HTTPS works with a trusted certificate' ((Get-Page '/healthz') -match 'ok')
Assert-That 'users cannot read the data folder' (-not ((Get-Acl $data).Access.IdentityReference.Value -match 'Users|Everyone'))
Assert-That 'the service cannot read the root password of MySQL' (-not ((Get-Acl "$data\mysql-root.cnf").Access.IdentityReference.Value -match 'SurrwerkTickets'))
$secrets = @((Get-Content "$data\config.toml" | Select-String '^(password|secret_key) = "(.+)"').Matches | ForEach-Object { $_.Groups[2].Value }) + @((Get-Content "$data\mysql-root.cnf" | Select-String '^password="(.+)"').Matches[0].Groups[1].Value)
$logs = (Get-ChildItem "$data\logs" | Get-Content -Raw) -join ''
Assert-That "none of the $($secrets.Count) secrets is in the logs or on the screen" ($secrets.Count -eq 3 -and -not ($secrets | Where-Object { $logs.Contains($_) -or $output.Contains($_) }))

$thumbprint = (New-Object Security.Cryptography.X509Certificates.X509Certificate2 "$data\web.pem").Thumbprint
Assert-That "exactly its own certificate was added: $thumbprint" ("$(@(Get-Trusted | Where-Object { $trustedBefore -notcontains $_ }))" -eq $thumbprint)

Write-Host "`nSetup in the browser"
$form = @{ code = (Get-Content "$data\setup-code.txt" -Raw).Trim() }
$page = Invoke-WebRequest "$web/setup" -Method Post -Body $form -SessionVariable session -UseBasicParsing
Assert-That 'the code opens the setup' ($page.Content -match 'Welcome to Surrwerk Tickets')
$steps = [ordered]@{
    welcome = @{}; administrator = @{ name = 'Mia Berger'; username = 'mia'; password = 'correct horse battery' }
    passwords = @{ min_length = '14'; block_common = 'true'; block_username = 'true' }; directory = @{ mode = 'simulation' }
    departments = @{ 'd0-name' = 'Finance' }; people = @{ action = 'skip' }; check = @{}
}
foreach ($step in $steps.Keys) { $page = Invoke-WebRequest "$web/setup/$step" -Method Post -Body $steps[$step] -WebSession $session -UseBasicParsing }
Assert-That 'the setup is complete' ($page.Content -match 'You are signed in as Mia Berger')
Assert-That 'the file with the code is gone' (-not (Test-Path "$data\setup-code.txt"))

Write-Host "`nSecond run and status, in PowerShell 7"
$inside = "$env:ProgramFiles\SurrwerkTickets\install.ps1"
Assert-That 'the second run changes nothing' ((Invoke-Installer $inside (@('-Action', 'Install') + $from) -Shell pwsh) -match 'nothing to change')
$null = Invoke-Installer $inside @('-Action', 'Status') -Shell pwsh

Write-Host "`nRepair"
Stop-Service SurrwerkTickets, MySQL84
Remove-Item $program
Remove-NetFirewallRule -Name SurrwerkTickets
& icacls.exe $data /grant '*S-1-5-32-545:(OI)(CI)R' | Out-Null
$output = Invoke-Installer $start (@('-Action', 'Status') + $from) -Expected 2
Assert-That 'the status shows the damage' ($output -match 'Wrong')
$null = Invoke-Installer $start (@('-Action', 'Repair') + $from)
Assert-That 'the program works again' ((Get-Page '/healthz') -match 'ok')
Assert-That 'the firewall rule is back' ([bool] (Get-NetFirewallRule -Name SurrwerkTickets))
Assert-That 'the folder is protected again' (-not ((Get-Acl $data).Access.IdentityReference.Value -match 'Users'))
Assert-That 'the settings were not reset' ((Get-Content "$data\config.toml" -Raw) -match 'min_length = 14')

Write-Host "`nUpdate"
Copy-Item "$Releases\0.0.2\*" $offline -Force
$null = Invoke-Installer $inside (@('-Action', 'Update') + $from)
Assert-That 'the new version runs' ((& $program --version) -match '0\.0\.2')
Assert-That 'there is a backup of the database' ((Get-ChildItem "$data\backups\*.sql").Length -gt 10000)
Assert-That 'the data is still there' ((Get-Page '/login') -notmatch 'One-time code')

Write-Host "`nUninstall the program only"
$null = Invoke-Installer $start (@('-Action', 'Uninstall') + $from)
Assert-That 'the program is gone, the data is still there' (-not (Get-Service SurrwerkTickets -ErrorAction SilentlyContinue) -and (Test-Path "$data\config.toml") -and (Get-Service MySQL84).Status -eq 'Running')

# Like an archive that a person has downloaded and unpacked with the Explorer: every file is marked, and the version is not in an MSI beside it.
$archive = Join-Path $env:RUNNER_TEMP 'archive'
Expand-Archive "$Releases\0.0.2\surrwerk-tickets_v0.0.2_windows_amd64.zip" $archive
Get-ChildItem $archive -Recurse -File | ForEach-Object { Set-Content -LiteralPath $_.FullName -Stream Zone.Identifier "[ZoneTransfer]`r`nZoneId=3" }
$output = Invoke-Installer "$archive\install.cmd" (@('-Action', 'Install') + $from)
Assert-That 'the unpacked archive knows its version and starts although it is marked' ($output -match 'Create +Surrwerk Tickets 0\.0\.2')
Assert-That 'installing again finds the data, without a new setup' ((Get-Page '/login') -notmatch 'One-time code' -and -not (Test-Path "$data\setup-code.txt"))

Write-Host "`nUninstall everything"
# Asks the MySQL server itself, as its administrator.
function Invoke-Sql([string] $Sql) { $Sql | & "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysql.exe" "--defaults-extra-file=$data\mysql-root.cnf" --batch --skip-column-names }
$backup = Join-Path $env:RUNNER_TEMP 'backup'
$remove = @('-Action', 'Uninstall') + $from
$output = Invoke-Installer $start ($remove + '-RemoveAll', '-ConfirmDatabaseName', 'wrong') -Expected 1
Assert-That 'a wrong name removes nothing' ($output -match 'Nothing was removed' -and (Test-Path "$data\config.toml") -and (Get-Service SurrwerkTickets).Status -eq 'Running')
$output = Invoke-Installer $start ($remove + '-RemoveAll', '-ConfirmDatabaseName', 'surrwerk', '-WhatIf')
Assert-That '-WhatIf names everything and removes nothing' ($output -match "Remove +Database 'surrwerk'" -and $output -match 'Remove +MySQL Server' -and (Get-Service SurrwerkTickets).Status -eq 'Running')
$null = Invoke-Installer $start ($remove + '-RemoveAll', '-ConfirmDatabaseName', 'surrwerk', '-BackupPath', "$data\backups") -Expected 1
Assert-That 'a backup in a folder that is removed is refused' (Test-Path "$data\config.toml")

Write-Host "`nUninstall with the database, but keep MySQL"
Invoke-Sql "CREATE DATABASE shop; CREATE TABLE shop.orders (id INT); CREATE USER 'shop'@'127.0.0.1' IDENTIFIED BY 'x';"
$null = Invoke-Installer $start ($remove + '-Remove', 'Database,Configuration,Logs', '-ConfirmDatabaseName', 'surrwerk', '-BackupPath', $backup)
Assert-That 'the database is gone, the one of another program is not' ("$(Invoke-Sql 'SHOW DATABASES;')" -eq 'information_schema mysql performance_schema shop sys')
Assert-That 'its user is gone, another one is not' ("$(Invoke-Sql "SELECT User FROM mysql.user WHERE User IN ('surrwerk_app', 'shop');")" -eq 'shop')
$file = @(Get-ChildItem "$backup\surrwerk-*.sql")
Assert-That 'there is one backup, with a copy of the configuration' ($file.Count -eq 1 -and (Test-Path "$($file[0].FullName).config.toml"))
Assert-That 'the backup can be read by administrators only' (-not ((Get-Acl $file[0].FullName).Access.IdentityReference.Value -match 'Users|Everyone|SurrwerkTickets'))
Assert-That 'configuration and logs are gone, the password of MySQL is not' (-not (Test-Path "$data\config.toml") -and -not (Test-Path "$data\logs") -and (Test-Path "$data\mysql-root.cnf"))

Write-Host "`nThe backup can be restored"
Invoke-Sql 'CREATE DATABASE surrwerk;'
Get-Content $file[0].FullName -Raw -Encoding UTF8 | & "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysql.exe" "--defaults-extra-file=$data\mysql-root.cnf" --default-character-set=utf8mb4 surrwerk
Assert-That 'with all accounts' ([int] "$(Invoke-Sql 'SELECT COUNT(*) FROM surrwerk.users;')" -ge 1)
$output = Invoke-Installer $start (@('-Action', 'Install') + $from)
Assert-That 'installing again recognises the database' ($output -match 'of an earlier installation is there')

Write-Host "`nRemove everything, with another database in MySQL"
$output = Invoke-Installer $start ($remove + '-RemoveAll', '-ConfirmDatabaseName', 'surrwerk', '-SkipBackup')
Assert-That 'MySQL stays and the reason is named' ($output -match 'it also contains shop' -and (Get-Service MySQL84).Status -eq 'Running' -and "$(Invoke-Sql 'SHOW TABLES FROM shop;')" -eq 'orders')
Invoke-Sql 'DROP DATABASE shop;'

Write-Host "`nRemove the rest"
$null = Invoke-Installer $start ($remove + '-RemoveAll', '-ConfirmDatabaseName', 'surrwerk')
# Windows lists a deleted service until every handle is closed. This script still has some from Get-Service above.
Write-Host "  Services before the handles are closed: $((Get-Service SurrwerkTickets, MySQL84 -ErrorAction SilentlyContinue).Name -join ', ')"
[GC]::Collect()
[GC]::WaitForPendingFinalizers()
$services = @(& "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -Command '(Get-Service SurrwerkTickets, MySQL84 -ErrorAction SilentlyContinue).Name')
Assert-That "no service is left: $services" ($services.Count -eq 0)
foreach ($path in $data, "$env:ProgramFiles\SurrwerkTickets", "$env:ProgramData\MySQL\MySQL Server 8.4", "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysqld.exe") {
    Assert-That "$path is gone" (-not (Test-Path $path))
}
Assert-That 'the firewall rule is gone' (-not (Get-NetFirewallRule -Name SurrwerkTickets -ErrorAction SilentlyContinue))
Assert-That 'its certificate is no longer trusted' (-not (Test-Path "Cert:\LocalMachine\Root\$thumbprint"))
Assert-That 'certificates of others are still there' ("$(Get-Trusted)" -eq "$trustedBefore")
Assert-That 'the backup is still there' (Test-Path $file[0].FullName)

Write-Host "`nUninstall with the MSI, without pages"
$null = Invoke-Installer $start (@('-Action', 'Install') + $from)
$code = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' | Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'Surrwerk Tickets' -and $_.PSChildName -like '{*}' }).PSChildName
$silent = Join-Path $env:RUNNER_TEMP 'silent'
$process = Start-Process msiexec.exe -ArgumentList "/x $code /qn REMOVE_DATABASE=1 REMOVE_CONFIG=1 BACKUP_PATH=`"$silent`" /l*v `"$silent.log`"" -Wait -PassThru
if ($process.ExitCode) { Get-Content "$silent.log" | Select-String 'install.ps1|RemoveData|@|return value 3' | Select-Object -Last 40 | Out-String | Write-Host }
Assert-That 'msiexec ends without an error' ($process.ExitCode -eq 0)
Assert-That 'the database is gone, MySQL is not' ("$(Invoke-Sql 'SHOW DATABASES;')" -eq 'information_schema mysql performance_schema sys')
Assert-That 'the backup is there' (Test-Path "$silent\surrwerk-*.sql")
Assert-That 'the program and the configuration are gone, the logs are not' (-not (Test-Path $program) -and -not (Test-Path "$data\config.toml") -and (Test-Path "$data\logs"))

Write-Host "`nUninstall everything with the pages of the MSI"
. "$PSScriptRoot\MsiPages.ps1"
$null = Invoke-Installer $start (@('-Action', 'Install') + $from)
$backup = Join-Path $env:RUNNER_TEMP 'backup from the pages'
$log = Join-Path $env:RUNNER_TEMP 'pages.log'
$secret = (Get-Content "$data\mysql-root.cnf" | Select-String '^password="(.+)"').Matches[0].Groups[1].Value

Write-Host '  A step fails: cancel, and continue in PowerShell'
function Get-Window([string] $Text) { @(Get-CimInstance Win32_Process -Filter "Name='powershell.exe'" | Where-Object { $_.CommandLine -match $Text -and $_.CommandLine -match '-KeepOpen' }) }
Stop-Service MySQL84
$windows = Start-Uninstall
Push-Button (Wait-Page 'What should be removed?') 'Next*'
$page = Wait-Page 'Is this right?'
Push-Button $page 'Delete the database permanently'
Push-Button $page 'Uninstall'
Push-Button (Wait-Page 'Nothing was deleted yet' '' 180) '*Cancel*'
# Windows Installer tries for a while to start the service again, which cannot succeed without MySQL.
$watch = [Diagnostics.Stopwatch]::StartNew()
$page = Wait-Page 'The program was not removed' '4-failed' 400
Write-Host "  Restored after $([int] $watch.Elapsed.TotalSeconds) s"
Assert-That 'cancelling keeps the program' (Test-Path $program)
Assert-That 'and the configuration' (Test-Path "$data\config.toml")
Write-Host "  The service without MySQL: $((Get-Service SurrwerkTickets).Status)"
$before = [MsiWindow]::Consoles()
Push-Button $page 'Continue in PowerShell'
Start-Sleep 15
$console = @([MsiWindow]::Consoles() | Where-Object { $before -notcontains $_ })
Assert-That 'one new window is visible' ($console.Count -eq 1)
[MsiWindow]::Save($console[0], "$PictureFolder\5-powershell.png")
$window = @(Get-Window 'SurrwerkTickets')
Assert-That "it continues with the same choice: $($window.CommandLine)" ($window.Count -eq 1 -and $window[0].CommandLine -match '-Remove "[\w,]*Database,Configuration' -and
    $window[0].CommandLine -match '-ConfirmDatabaseName "surrwerk"')
Stop-Process -Id $window[0].ProcessId
Remove-Item "$env:SystemRoot\Temp\SurrwerkTickets-uninstall-*" -Recurse -Force
Start-Service MySQL84
# Without its database, the program ends, and Windows starts it again after a while.
$end = (Get-Date).AddMinutes(3)
do { Start-Sleep 2; $answer = & curl.exe -sk "$web/healthz" } while ("$answer" -notmatch 'ok' -and (Get-Date) -lt $end)
Assert-That 'the program works as before once MySQL is back, without any help' ("$answer" -match 'ok')

$windows = Start-Uninstall $log
$page = Wait-Page 'What should be removed?' '1-selection'
Assert-That 'the page names the database' (Test-Ticked $page 'Database surrwerk*')
Assert-That 'it does not offer what the installer has not created' (-not ((Get-PageText) -match 'Service account'))
Push-Button $page 'Remove everything'
$page = Wait-Page 'What should be removed?' '1-everything'
Assert-That 'the button selects MySQL too' (Test-Ticked $page 'MySQL Server*')
Write-Field $page $backup
Push-Button $page 'Next*'
$page = Wait-Page 'Is this right?' '2-confirmation'

Write-Host '  The database cannot be reached'
Stop-Service MySQL84
Push-Button $page 'Delete the database permanently'
Push-Button $page 'Uninstall'
$question = Wait-Page 'Nothing was deleted yet' '3-problem' 180
Assert-That 'the reason is named' ((Get-PageText) -match 'does not run')
Start-Service MySQL84
Push-Button $question '*Retry*'
$page = Wait-Page 'was removed' '4-result' 300
$text = Get-PageText
Write-Host $text
Assert-That 'the result names the backup and what is left' ($text.Contains($backup) -and $text -match 'MySQL Server and its data folder')
Assert-That 'the backup is complete' ((Get-Content (Get-ChildItem "$backup\surrwerk-*.sql").FullName -Tail 1) -match 'Dump completed')
Assert-That 'the program and the configuration are gone' (-not (Test-Path $program) -and -not (Test-Path "$data\config.toml"))
$before = @(Get-Process powershell -ErrorAction SilentlyContinue | ForEach-Object { $_.Id })
Push-Button $page 'Finish'
$end = (Get-Date).AddMinutes(4)
while (((Test-Path $data) -or (Test-Path "$env:SystemRoot\Temp\SurrwerkTickets-uninstall-*")) -and (Get-Date) -lt $end) { Start-Sleep 1 }
$window = @(Get-CimInstance Win32_Process -Filter "Name='powershell.exe'" | Where-Object { $before -notcontains $_.ProcessId -and $_.CommandLine -match 'SurrwerkTickets-uninstall-' })
Assert-That 'the PowerShell window waits for a key' ($window.Count -eq 1)
Stop-Process -Id $window[0].ProcessId
foreach ($path in $data, "$env:ProgramData\MySQL\MySQL Server 8.4", "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysqld.exe", "$env:SystemRoot\Temp\SurrwerkTickets-uninstall-*", 'HKLM:\SOFTWARE\SurrwerkTickets') {
    Assert-That "$path is gone" (-not (Test-Path $path))
}
Assert-That 'the password of MySQL is not in the log' (-not (Get-Content $log -Raw).Contains($secret))
Assert-That 'no entry is left' (-not (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' | Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'Surrwerk Tickets' }))
