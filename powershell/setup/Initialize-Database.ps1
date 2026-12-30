#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Creates the database, its user and the configuration file.
.DESCRIPTION
    The script changes:
    - MySQL: one database and one user that may only access this database
    - the file config.toml with a random database password and key. Only administrators and SYSTEM may
      read it; Install-TicketService.ps1 also gives access to the service account.

    An existing database and an existing configuration are kept. The program creates the tables itself at the
    first start.
.PARAMETER RootPassword
    Password of the MySQL administrator. The script asks for it if it is not given.
.PARAMETER MySqlPath
    Path to mysql.exe.
.PARAMETER ConfigPath
    Path of the configuration file.
.EXAMPLE
    ./Initialize-Database.ps1 -WhatIf
.EXAMPLE
    ./Initialize-Database.ps1
#>
[CmdletBinding(SupportsShouldProcess)]
param(
    [securestring] $RootPassword,
    [string] $RootUser = 'root',
    [string] $MySqlPath = "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin\mysql.exe",
    [int] $Port = 3306,
    [ValidatePattern('^[a-z0-9_]+$')] [string] $Database = 'surrwerk',
    [ValidatePattern('^[a-z0-9_]+$')] [string] $User = 'surrwerk_app',
    [string] $ConfigPath = "$env:ProgramData\SurrwerkTickets\config.toml"
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $MySqlPath)) { throw "mysql.exe not found: $MySqlPath. Give the path with -MySqlPath." }

function New-Secret([int] $Bytes) {
    $random = [byte[]]::new($Bytes)
    [Security.Cryptography.RandomNumberGenerator]::Fill($random)
    [Convert]::ToBase64String($random)
}

$hasConfig = Test-Path -LiteralPath $ConfigPath
if ($hasConfig) {
    $line = Select-String -LiteralPath $ConfigPath -Pattern '^\s*password\s*=\s*["''](.+)["'']' | Select-Object -First 1
    if (-not $line) { throw "$ConfigPath contains no database password. Please add it or rename the file." }
    $password = $line.Matches[0].Groups[1].Value
    if ($password -match '[\\'']') { throw 'The password in the configuration contains characters that this script cannot process.' }
} else {
    $password = New-Secret 24
}

# Migrations create tables, indexes and foreign keys. Nothing else is needed, and
# nothing outside this database is allowed.
$sql = @"
CREATE DATABASE IF NOT EXISTS ``$Database`` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS '$User'@'127.0.0.1' IDENTIFIED BY '$password';
ALTER USER '$User'@'127.0.0.1' IDENTIFIED BY '$password';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES ON ``$Database``.* TO '$User'@'127.0.0.1';
"@

if ($PSCmdlet.ShouldProcess("MySQL on 127.0.0.1:$Port", "Set up database $Database and user $User")) {
    if (-not $RootPassword) { $RootPassword = Read-Host "Password of $RootUser in MySQL" -AsSecureString }
    # The variable hides the password from the process list.
    $env:MYSQL_PWD = [Net.NetworkCredential]::new('', $RootPassword).Password
    try {
        $sql | & $MySqlPath --host=127.0.0.1 --port=$Port --user=$RootUser --batch
        if ($LASTEXITCODE) { throw 'MySQL has refused the setup. See the message above.' }
    } finally {
        Remove-Item Env:MYSQL_PWD
    }
    "Database $Database and user $User are ready."
}

if ($hasConfig) {
    "The configuration $ConfigPath already exists and is not changed."
} elseif ($PSCmdlet.ShouldProcess($ConfigPath, 'Write configuration with random secrets')) {
    $folder = Split-Path $ConfigPath
    $null = New-Item -ItemType Directory -Force -Path $folder
    # Protect the folder before a secret gets into it. S-1-5-32-544 are the administrators, S-1-5-18 is SYSTEM.
    & icacls.exe $folder /inheritance:r /grant '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-18:(OI)(CI)F' | Out-Null
    if ($LASTEXITCODE) { throw "The permissions of $folder could not be set." }
    @"
[server]
listen = "127.0.0.1:8080"
tls_cert = ""
tls_key = ""

[database]
host = "127.0.0.1"
port = $Port
name = "$Database"
user = "$User"
password = "$password"

[log]
level = "info"
path = '$(Join-Path $folder 'surrwerk.log')'

[security]
secret_key = "$(New-Secret 32)"

[interface]
language = "en"
"@ | Set-Content -LiteralPath $ConfigPath -Encoding utf8NoBOM
    "Configuration written: $ConfigPath"
    'Back up this file: without secret_key, stored passwords can no longer be decrypted.'
}
