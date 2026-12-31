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
function Backup-Database($Setup, [string] $Folder) {
    $null = New-Item -ItemType Directory -Force -Path $Folder
    $file = Join-Path $Folder ('{0}-{1:yyyyMMdd-HHmmss}.sql' -f $Setup.Answers.database, (Get-Date))
    Write-AdminFile $file ''
    $Setup.DatabasePassword = "$(Invoke-Tool $Setup @('config', 'get', 'database.password'))"
    Invoke-MySql $Setup '' -As app -Program mysqldump.exe -Arguments @('--single-transaction', '--no-tablespaces', '--set-gtid-purged=OFF', "--result-file=$file", $Setup.Answers.database) | Out-Null
    $end = Get-Content -LiteralPath $file -Tail 1
    if ($end -notlike '-- Dump completed*') { throw "The backup $file is not complete." }
    $file
}

function Uninstall-Database($Setup, [switch] $Preview) {
    $own = $Setup.State.created.database
    if (-not $own) { return New-Finding Database Keep "Database '$($Setup.Answers.database)'" 'was not created by this installer' }
    if ($Setup.Remove -notcontains 'data') { return New-Finding Database Keep "Database '$($own.name)' with all cases" }
    if ($Preview) { return New-Finding Database Remove "Database '$($own.name)' with all cases, and the user '$($own.user)'" }
    Invoke-Step "Remove the database '$($own.name)'" {
        Invoke-MySql $Setup "DROP DATABASE IF EXISTS ``$($own.name)``; DROP USER IF EXISTS '$($own.user)'@'127.0.0.1';"
        Remove-Created $Setup database
    }
}
