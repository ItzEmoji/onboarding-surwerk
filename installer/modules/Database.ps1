# One database and one user that can only use this database. The program creates the tables itself.

function ConvertTo-SqlText([string] $Text) { "'" + $Text.Replace('\', '\\').Replace("'", "''") + "'" }

# What the program itself says about config.toml and the database.
function Get-ProgramCheck($Setup) {
    if (-not (Test-Path -LiteralPath $Setup.ConfigPath)) { return }
    (Invoke-Tool $Setup @('config', 'check')) -join '' | ConvertFrom-Json
}

function Get-DatabaseUse($Setup) {
    try { @(Invoke-MySql $Setup "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = $(ConvertTo-SqlText $Setup.Answers.database);")[0] -as [int] } catch { 0 }
}

function Test-Database($Setup) {
    $what = "Database '$($Setup.Answers.database)' and user '$($Setup.Answers.databaseUser)'"
    $check = Get-ProgramCheck $Setup
    if ($check -and -not $check.config) {
        if ($check.database) { return New-Finding Database Change $what "not usable: $($check.database)" }
        if ($check.pending) { return New-Finding Database Change $what "$($check.pending) updates of its tables are missing; the program applies them at its next start" }
        return New-Finding Database OK $what
    }
    if ((Test-Path -LiteralPath $Setup.DataFolder) -and (Get-MySqlServer) -and (Get-DatabaseUse $Setup)) {
        return New-Finding Database Change $what 'exists and is used as it is; the user gets a new password'
    }
    New-Finding Database Create $what 'the user may only use this database'
}

function Install-Database($Setup) {
    $check = Get-ProgramCheck $Setup
    if ($check -and -not $check.config -and -not $check.database) { return }
    $name = $Setup.Answers.database
    $user = $Setup.Answers.databaseUser
    foreach ($text in $name, $user) { if ($text -notmatch '^[a-z0-9_]+$') { throw "Only small letters, digits and _ are possible in a name of the database: $text" } }
    $Setup.DatabasePassword = ''
    if ($check -and -not $check.config) { $Setup.DatabasePassword = "$(Invoke-Tool $Setup @('config', 'get', 'database.password'))" }
    if (-not $Setup.DatabasePassword -or $Setup.DatabasePassword -match '[^\x20-\x7e]') { $Setup.DatabasePassword = New-Secret }
    $password = ConvertTo-SqlText $Setup.DatabasePassword
    Invoke-Step "Set up the database '$name' and the user '$user'" {
        $exists = @(Invoke-MySql $Setup "SELECT SCHEMA_NAME FROM information_schema.schemata WHERE SCHEMA_NAME = '$name';") -contains $name
        # Migrations create tables, indexes and foreign keys. Nothing else is needed.
        Invoke-MySql $Setup @"
CREATE DATABASE IF NOT EXISTS ``$name`` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS '$user'@'127.0.0.1' IDENTIFIED BY $password;
ALTER USER '$user'@'127.0.0.1' IDENTIFIED BY $password;
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES ON ``$name``.* TO '$user'@'127.0.0.1';
"@
        if (-not $exists) { Add-Created $Setup database @{ name = $name; user = $user } }
    }
    Invoke-Step 'Test the connection of this user' { Invoke-MySql $Setup "SELECT 1 FROM DUAL;" -As app -Arguments @($name, '--batch') }
}

function Repair-Database($Setup) { Install-Database $Setup }

# Writes all tables into a file and makes sure that the file is complete.
function Backup-Database($Setup, [string] $Folder, [string] $As = 'app') {
    $null = New-Item -ItemType Directory -Force -Path $Folder
    $file = Join-Path $Folder ('{0}-{1:yyyyMMdd-HHmmss}.sql' -f $Setup.Answers.database, (Get-Date))
    Write-AdminFile $file ''
    if ($As -eq 'app') { $Setup.DatabasePassword = "$(Invoke-Tool $Setup @('config', 'get', 'database.password'))" }
    Invoke-MySql $Setup '' -As $As -Program mysqldump.exe -Arguments @('--single-transaction', '--no-tablespaces', '--set-gtid-purged=OFF', "--result-file=$file", $Setup.Answers.database) | Out-Null
    $end = Get-Content -LiteralPath $file -Tail 1
    if ($end -notlike '-- Dump completed*') { throw "The backup $file is not complete." }
    $tables = @(Invoke-MySql $Setup 'SHOW TABLES;' -As $As -Arguments @($Setup.Answers.database, '--batch', '--skip-column-names') | Where-Object { $_ }).Count
    $saved = @(Select-String -LiteralPath $file -Pattern '^CREATE TABLE ').Count
    if ($saved -ne $tables) { throw "The backup $file contains $saved of $tables tables." }
    $file
}

# The tables of the program. A database with any other table also belongs to somebody else and is never deleted.
$OwnTables = 'api_tokens', 'audit_log', 'audit_records', 'cases', 'comments', 'cost_centers', 'counters', 'departments', 'devices', 'employees', 'holidays',
    'idempotency_keys', 'jobs', 'locations', 'outbox_messages', 'pictures', 'process_tokens', 'role_profiles', 'schema_migrations', 'scim_groups', 'settings',
    'simulated_accounts', 'tickets', 'timers', 'users'

# Is it really our database, and can it be deleted? Ready, Missing, Access (password of root is needed) or Problem.
function Get-DatabaseState($Setup) {
    $say = { param($State, $Detail) [pscustomobject]@{ State = $State; Detail = $Detail } }
    $name = $Setup.Answers.database
    $server = Get-MySqlServer
    if (-not $server) { return & $say Missing 'there is no MySQL server on this computer' }
    if (Test-Path -LiteralPath $Setup.ConfigPath) {
        $check = Get-ProgramCheck $Setup
        if ($check.config) { return & $say Problem "config.toml cannot be read: $($check.config)" }
        $place = "$(Invoke-Tool $Setup @('config', 'get', 'database.host'))"
        if ('127.0.0.1', 'localhost', '::1' -notcontains $place) { return & $say Problem "it is on another server, $place. Delete it there" }
        $port = "$(Invoke-Tool $Setup @('config', 'get', 'database.port'))"
        if ($port -ne "$($server.Port)") { return & $say Problem "config.toml names port $port, but the MySQL service $($server.Service) uses $($server.Port)" }
    } elseif (-not $Setup.State.created.database) { return & $say Missing 'no configuration names a database' }
    if ($name -notmatch '^[A-Za-z0-9_]+$' -or 'mysql', 'sys', 'information_schema', 'performance_schema' -contains $name) { return & $say Problem "'$name' cannot be the name of our database" }
    if (-not $server.Running) { return & $say Problem "the MySQL service $($server.Service) does not run" }
    try {
        if (-not (@(Invoke-MySql $Setup "SELECT SCHEMA_NAME FROM information_schema.schemata WHERE SCHEMA_NAME = '$name';") -contains $name)) { return & $say Missing 'it does not exist' }
        $tables = @(Invoke-MySql $Setup "SELECT TABLE_NAME FROM information_schema.tables WHERE TABLE_SCHEMA = '$name';" | Where-Object { $_ })
    } catch {
        if ("$_" -match 'Access denied|ERROR 1045|password of the MySQL user root') { return & $say Access 'The administrator access to MySQL is missing or no longer works.' }
        return & $say Problem $_.Exception.Message
    }
    $foreign = @($tables | Where-Object { $OwnTables -notcontains $_ })
    if ($foreign) { return & $say Problem "it also contains tables of another program: $(($foreign | Select-Object -First 5) -join ', ')" }
    $own = $Setup.State.created.database -and $Setup.State.created.database.name -eq $name
    if (-not ($tables -contains 'cases' -and $tables -contains 'tickets' -and $tables -contains 'schema_migrations') -and -not ($own -and -not $tables)) {
        return & $say Problem 'it does not contain the tables of this program'
    }
    & $say Ready ''
}

# The hosts of a user that has no right outside our database. Nobody else loses an account this way.
function Get-DatabaseUserHosts($Setup, [string] $User, [string] $Name) {
    $sql = "SELECT u.Host FROM mysql.user u WHERE u.User = '$User' AND u.Select_priv = 'N' AND u.Create_user_priv = 'N' AND u.Super_priv = 'N'" +
        " AND NOT EXISTS (SELECT 1 FROM mysql.db d WHERE d.User = u.User AND d.Host = u.Host AND REPLACE(d.Db, '\\', '') <> '$Name')" +
        " AND NOT EXISTS (SELECT 1 FROM mysql.tables_priv t WHERE t.User = u.User AND t.Host = u.Host AND t.Db <> '$Name');"
    @(Invoke-MySql $Setup $sql | Where-Object { $_ -match '^[A-Za-z0-9.:%_-]+$' })
}

function Uninstall-Database($Setup, [switch] $Preview) {
    $name = $Setup.Answers.database
    $user = $Setup.Answers.databaseUser
    $what = "Database '$name' with all cases"
    if ($Setup.Remove -notcontains 'Database') { return New-Finding Database Keep $what }
    $state = Get-DatabaseState $Setup
    if ($state.State -eq 'Missing') {
        if (-not $Preview -and $Setup.State.created.database) { Remove-Created $Setup database }
        return New-Finding Database Note "Database '$name'" $state.Detail
    }
    if ($Preview) {
        if ($state.State -ne 'Ready') { return New-Finding Database Keep $what $state.Detail }
        return New-Finding Database Remove $what
    }
    if ($state.State -ne 'Ready') { throw "The database '$name' was not deleted: $($state.Detail)" }
    Invoke-Step "Delete the database '$name' and its user" {
        $script:userHosts = @()
        if ($user -match '^[A-Za-z0-9_]+$') { $script:userHosts = @(Get-DatabaseUserHosts $Setup $user $name) }
        Invoke-MySql $Setup "DROP DATABASE ``$name``;"
        foreach ($place in $script:userHosts) { Invoke-MySql $Setup "DROP USER IF EXISTS '$user'@'$place';" }
    }
    Invoke-Step 'Check that both are gone' {
        if (@(Invoke-MySql $Setup "SELECT SCHEMA_NAME FROM information_schema.schemata WHERE SCHEMA_NAME = '$name';") -contains $name) { throw "The database '$name' still exists." }
        $Setup.State.Remove('directoryPassedOn') # these settings were in the database
        Remove-Created $Setup database
        $left = @(Invoke-MySql $Setup "SELECT Host FROM mysql.user WHERE User = '$($user.Replace("'", "''"))';" | Where-Object { $_ })
        if (@($left | Where-Object { $script:userHosts -contains $_ })) { throw "The user '$user' still exists." }
        $script:userLeft = $left.Count
    }
    if ($script:userLeft) { New-Finding Database Keep "MySQL user '$user'" 'it also has rights for other databases' }
}
