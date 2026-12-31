# Uses an existing MySQL server or installs one. An existing server and its data are never changed.

$MySqlService = 'MySQL84'
$MySqlFolder = "$env:ProgramFiles\MySQL\MySQL Server 8.4"
$MySqlData = "$env:ProgramData\MySQL\MySQL Server 8.4"

# Finds the service, its programs and its port. Prefers the server that this installer has created.
function Get-MySqlServer {
    $services = @(Get-CimInstance Win32_Service | Where-Object { $_.PathName -match 'mysqld(-nt)?(\.exe)?("|\s|$)' })
    $service = $services | Sort-Object { $_.Name -ne $MySqlService }, { $_.State -ne 'Running' } | Select-Object -First 1
    if (-not $service) { return }
    $program = ''
    if ($service.PathName -match '^"([^"]+)"') { $program = $Matches[1] } elseif ($service.PathName -match '^(.+?mysqld(\.exe)?)(\s|$)') { $program = $Matches[1] }
    if ($program -notlike '*.exe') { $program += '.exe' }
    $ini = ''
    if ($service.PathName -match '--defaults-file="?([^"]+?)"?(\s|$)') { $ini = $Matches[1] }
    if ($service.PathName -match '--defaults-file="([^"]+)"') { $ini = $Matches[1] }
    $port = 3306
    if ($ini -and (Test-Path -LiteralPath $ini)) {
        $line = Select-String -LiteralPath $ini -Pattern '^\s*port\s*=\s*(\d+)' | Select-Object -Last 1
        if ($line) { $port = [int] $line.Matches[0].Groups[1].Value }
    }
    [pscustomobject]@{
        Service = $service.Name; Running = $service.State -eq 'Running'; Folder = Split-Path $program; Ini = $ini; Port = $port
        Version = (Get-Item -LiteralPath $program -ErrorAction SilentlyContinue).VersionInfo.ProductVersion
    }
}

# An option file hides the password from the process list. The text is ASCII, because 5.1 sends it that way.
function Write-MySqlOptions([string] $Path, [string] $User, [string] $Password, [int] $Port) {
    $quoted = $Password.Replace('\', '\\').Replace('"', '\"')
    Write-AdminFile $Path "[client]`nhost=127.0.0.1`nport=$Port`nuser=$User`npassword=`"$quoted`"`n"
}

# Runs SQL or a program of MySQL. As = root or the user of the application.
function Invoke-MySql($Setup, [string] $Sql, [string] $As = 'root', [string] $Program = 'mysql.exe', [string[]] $Arguments = @('--batch', '--skip-column-names')) {
    $server = Get-MySqlServer
    if (-not $server) { throw 'There is no MySQL server on this computer.' }
    $options = $Setup.RootFile
    # A password that a person has just entered counts more than a stored one, which may no longer work.
    $temporary = $As -ne 'root' -or $Setup.Answers.mysqlRootPassword -or -not (Test-Path -LiteralPath $options)
    if ($temporary) {
        $options = Join-Path $Setup.DataFolder 'mysql-temporary.cnf'
        if ($As -eq 'root') {
            if (-not $Setup.Answers.mysqlRootPassword) { throw 'The password of the MySQL user root is needed.' }
            Write-MySqlOptions $options 'root' (ConvertTo-PlainText $Setup.Answers.mysqlRootPassword) $server.Port
        } else { Write-MySqlOptions $options $Setup.Answers.databaseUser $Setup.DatabasePassword $server.Port }
    }
    try {
        Invoke-Native (Join-Path $server.Folder $Program) (@("--defaults-extra-file=$options") + $Arguments) -InputText $Sql
    } finally { if ($temporary) { Remove-Item -LiteralPath $options -Force } }
}

function Test-VisualCRuntime {
    $runtime = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\VisualStudio\14.0\VC\Runtimes\x64' -ErrorAction SilentlyContinue
    $runtime -and $runtime.Installed -eq 1 -and $runtime.Minor -ge 40
}

function Test-MySql($Setup) {
    $server = Get-MySqlServer
    $own = $Setup.State.created.mysql
    if ($server -and -not ($own -and -not $own.complete)) {
        $name = "MySQL $($server.Version), service $($server.Service)"
        if ($server.Version -match '^[0-7]\.') { return New-Finding MySql Blocked $name 'MySQL 8.4 is needed' }
        if (-not $server.Running) { return New-Finding MySql Change $name 'start the service' }
        New-Finding MySql OK $name "port $($server.Port)"
        $open = @(Get-NetTCPConnection -State Listen -LocalPort $server.Port -ErrorAction SilentlyContinue | Where-Object { '127.0.0.1', '::1' -notcontains $_.LocalAddress })
        if ($open) { New-Finding MySql Note 'MySQL can be reached from the network' "it is not changed; to close it, set bind-address=127.0.0.1 in $($server.Ini)" }
        return
    }
    if ($own -and $own.complete) { return New-Finding MySql Change "Windows service $MySqlService" 'it is missing; the data stays as it is' }
    if ($Setup.Answers.mysql -eq 'existing') { return New-Finding MySql Blocked 'Existing MySQL server' 'no MySQL service was found on this computer' }
    if ((Test-Path "$MySqlData\Data\*") -and -not $own) {
        return New-Finding MySql Blocked "$MySqlData\Data" 'data of an earlier MySQL server is there; move the folder away or install that server again'
    }
    $owner = Get-PortOwner $Setup.Answers.mysqlPort
    if ($owner) { return New-Finding MySql Blocked "Port $($Setup.Answers.mysqlPort)" "used by $owner" }
    $program = Get-Item "$MySqlFolder\bin\mysqld.exe" -ErrorAction SilentlyContinue
    if ($program) { New-Finding MySql OK "MySQL Server $($program.VersionInfo.ProductVersion)" 'installed already, but without a service' }
    if (-not (Test-VisualCRuntime)) { New-Finding MySql Create "$($Setup.Dependencies.vcredist.name) $($Setup.Dependencies.vcredist.version)" 'needed by MySQL' }
    if (-not $program) { New-Finding MySql Create "MySQL Server $($Setup.Dependencies.mysql.version)" }
    New-Finding MySql Create "Windows service $MySqlService" "port $($Setup.Answers.mysqlPort), only on this server"
    New-Finding MySql Create $Setup.RootFile 'random password of the MySQL user root, only for administrators'
}

function Get-MySqlConfiguration([int] $Port) {
    $program = $MySqlFolder.Replace('\', '/')
    $data = $MySqlData.Replace('\', '/')
    @(
        '# Written by the installer of Surrwerk Tickets.', '[mysqld]', "port=$Port", "basedir=`"$program`"", "datadir=`"$data/Data`"",
        '# Only programs on this server can connect.', 'bind-address=127.0.0.1', 'mysqlx=OFF', 'character-set-server=utf8mb4', 'log-error=mysql.err', ''
    ) -join "`r`n"
}

function New-MySqlService([string] $Ini, [int] $Port) {
    New-Service -Name $MySqlService -DisplayName $MySqlService -StartupType Automatic `
        -BinaryPathName "`"$MySqlFolder\bin\mysqld.exe`" --defaults-file=`"$Ini`" $MySqlService"
    # Its own account without administrator rights, which can only write its own data.
    Invoke-Native sc.exe @('config', $MySqlService, 'obj=', "NT SERVICE\$MySqlService")
    Invoke-Native icacls.exe @($MySqlData, '/inheritance:r', '/grant', '*S-1-5-32-544:(OI)(CI)F', '*S-1-5-18:(OI)(CI)F', "NT SERVICE\${MySqlService}:(OI)(CI)M")
    Start-Service $MySqlService -WarningAction SilentlyContinue
    $end = (Get-Date).AddSeconds(60)
    while (-not (Test-TcpPort 127.0.0.1 $Port 500)) { if ((Get-Date) -gt $end) { throw "MySQL does not answer on port $Port. See $MySqlData\Data\mysql.err" }; Start-Sleep -Milliseconds 300 }
}

function Install-MySqlServer($Setup) {
    $port = [int] $Setup.Answers.mysqlPort
    # A server that was complete once has data. Then only its programs and its service are created again.
    $hasData = [bool] ($Setup.State.created.mysql -and $Setup.State.created.mysql.complete)
    $ini = "$MySqlData\my.ini"
    if (-not (Test-VisualCRuntime)) {
        Invoke-Step "Install $($Setup.Dependencies.vcredist.name)" { Invoke-Setup (Get-Dependency $Setup vcredist) '/install /quiet /norestart' @(0, 1638, 3010) }
    }
    if (-not (Test-Path "$MySqlFolder\bin\mysqld.exe")) {
        Invoke-Step "Install MySQL Server $($Setup.Dependencies.mysql.version)" {
            $msi = Get-Dependency $Setup mysql
            Add-Created $Setup mysql @{ service = $MySqlService; data = $MySqlData; msi = $true; complete = $hasData }
            Invoke-Setup msiexec.exe "/i `"$msi`" /qn /norestart"
        }
    } elseif (-not $Setup.State.created.mysql) { Add-Created $Setup mysql @{ service = $MySqlService; data = $MySqlData; msi = $false; complete = $false } }
    if ($hasData) {
        Invoke-Step "Create the service $MySqlService again" { New-MySqlService $ini $port }
        return
    }
    # An interrupted attempt has no data yet, only a server whose password nobody knows.
    if (Get-WindowsService $MySqlService) {
        Stop-Service $MySqlService -ErrorAction SilentlyContinue
        Invoke-Native sc.exe @('delete', $MySqlService) | Out-Null
    }
    if (Test-Path "$MySqlData\Data") { Remove-Item "$MySqlData\Data" -Recurse -Force }

    $null = New-Item -ItemType Directory -Force -Path $MySqlData
    Write-TextFile "$ini.new" (Get-MySqlConfiguration $port)
    if (-not (Test-Path -LiteralPath $ini)) { Write-TextFile $ini '' }
    $diff = Invoke-Tool $Setup @('config', 'diff', $ini, "$ini.new")
    if ($diff) {
        Show-Diff $diff
        if ((Get-Item -LiteralPath $ini).Length) {
            $backup = '{0}.{1:yyyyMMdd-HHmmss}.bak' -f $ini, (Get-Date)
            Copy-Item -LiteralPath $ini $backup
            Write-Host "    Backup: $backup"
        }
    }
    Move-Item -LiteralPath "$ini.new" $ini -Force

    Invoke-Step 'Create the data folder of MySQL' {
        $output = Invoke-Native "$MySqlFolder\bin\mysqld.exe" @("--defaults-file=$ini", '--initialize', '--log-error-verbosity=3', '--console')
        $line = $output | Select-String 'temporary password is generated for root@localhost: (.+)$' | Select-Object -First 1
        if (-not $line) { throw 'MySQL has not named its first password.' }
        $Setup.FirstRootPassword = $line.Matches[0].Groups[1].Value.Trim()
    }
    Invoke-Step "Create and start the service $MySqlService" { New-MySqlService $ini $port }
    Invoke-Step 'Set a random password for the MySQL user root' {
        $password = New-Secret
        Write-MySqlOptions $Setup.RootFile 'root' $Setup.FirstRootPassword $port
        Invoke-MySql $Setup "ALTER USER 'root'@'localhost' IDENTIFIED BY '$password';" -Arguments @('--connect-expired-password')
        Write-MySqlOptions $Setup.RootFile 'root' $password $port
        Invoke-MySql $Setup 'SELECT 1;'
        $Setup.State.created.mysql.complete = $true
        Add-Created $Setup rootFile @{ path = $Setup.RootFile }
    }
}

function Install-MySql($Setup) {
    $server = Get-MySqlServer
    $own = $Setup.State.created.mysql
    if (-not $server -or ($own -and -not $own.complete)) { return Install-MySqlServer $Setup }
    if (-not $server.Running) { Invoke-Step "Start the service $($server.Service)" { Start-Service $server.Service -WarningAction SilentlyContinue } }
}

function Repair-MySql($Setup) { Install-MySql $Setup }

function Uninstall-MySql($Setup, [switch] $Preview) {
    $server = Get-MySqlServer
    $own = $Setup.State.created.mysql
    if (-not $own) {
        if ($server) { New-Finding MySql Keep "MySQL $($server.Version)" 'was not installed by this installer' }
        return
    }
    if ($Setup.Remove -notcontains 'MySql') { return New-Finding MySql Keep 'MySQL Server and its data' }
    if ($server -and $server.Running) {
        # Checked again directly before removing. Then our own database is gone, so every other one counts.
        $known = @('mysql', 'sys', 'information_schema', 'performance_schema')
        if ($Preview) { $known += $Setup.Answers.database }
        $others = @(Invoke-MySql $Setup 'SHOW DATABASES;' | Where-Object { $_ -and $known -notcontains $_ })
        if ($others) { return New-Finding MySql Keep 'MySQL Server' "it also contains $($others -join ', ')" }
    } elseif ($own.complete) { return New-Finding MySql Keep 'MySQL Server' 'it is not running, so its databases cannot be checked' }
    if ($Preview) { return New-Finding MySql Remove 'MySQL Server and all its data' }
    Invoke-Step 'Remove MySQL Server and its data' {
        if (Get-WindowsService $own.service) {
            Stop-Service $own.service
            Invoke-Native sc.exe @('delete', $own.service)
        }
        if ($own.msi) {
            $entry = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' | Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'MySQL Server 8.4' } | Select-Object -First 1
            if ($entry) { Invoke-Setup msiexec.exe "/x $($entry.PSChildName) /qn /norestart" }
        }
        Remove-OwnItem $Setup $own.data
        if ($own.msi) { Remove-OwnItem $Setup $MySqlFolder }
        Remove-OwnItem $Setup $Setup.RootFile
        Remove-Created $Setup rootFile
        Remove-Created $Setup mysql
    }
}
