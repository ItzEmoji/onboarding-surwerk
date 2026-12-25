#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Legt die Datenbank, ihren Benutzer und die Konfigurationsdatei an.
.DESCRIPTION
    Das Skript ändert:
    - MySQL: eine Datenbank und einen Benutzer, der nur auf diese Datenbank zugreifen darf
    - die Datei config.toml mit zufälligem Datenbankpasswort und Schlüssel. Nur Administratoren und SYSTEM dürfen sie
      lesen; Install-TicketService.ps1 gibt sie zusätzlich dem Dienstkonto frei.

    Eine bestehende Datenbank und eine bestehende Konfiguration bleiben erhalten. Die Tabellen legt das Programm beim
    ersten Start selbst an.
.PARAMETER RootPassword
    Passwort des MySQL-Administrators. Ohne Angabe fragt das Skript danach.
.PARAMETER MySqlPath
    Pfad zu mysql.exe.
.PARAMETER ConfigPath
    Pfad der Konfigurationsdatei.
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
if (-not (Test-Path -LiteralPath $MySqlPath)) { throw "mysql.exe nicht gefunden: $MySqlPath. Den Pfad mit -MySqlPath angeben." }

function New-Secret([int] $Bytes) {
    $random = [byte[]]::new($Bytes)
    [Security.Cryptography.RandomNumberGenerator]::Fill($random)
    [Convert]::ToBase64String($random)
}

$hasConfig = Test-Path -LiteralPath $ConfigPath
if ($hasConfig) {
    $line = Select-String -LiteralPath $ConfigPath -Pattern '^\s*password\s*=\s*["''](.+)["'']' | Select-Object -First 1
    if (-not $line) { throw "$ConfigPath enthält kein Datenbankpasswort. Bitte ergänzen oder die Datei umbenennen." }
    $password = $line.Matches[0].Groups[1].Value
    if ($password -match '[\\'']') { throw 'Das Passwort in der Konfiguration enthält Zeichen, die dieses Skript nicht verarbeitet.' }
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

if ($PSCmdlet.ShouldProcess("MySQL auf 127.0.0.1:$Port", "Datenbank $Database und Benutzer $User einrichten")) {
    if (-not $RootPassword) { $RootPassword = Read-Host "Passwort von $RootUser in MySQL" -AsSecureString }
    # The variable hides the password from the process list.
    $env:MYSQL_PWD = [Net.NetworkCredential]::new('', $RootPassword).Password
    try {
        $sql | & $MySqlPath --host=127.0.0.1 --port=$Port --user=$RootUser --batch
        if ($LASTEXITCODE) { throw 'MySQL hat die Einrichtung abgelehnt. Die Meldung steht oben.' }
    } finally {
        Remove-Item Env:MYSQL_PWD
    }
    "Datenbank $Database und Benutzer $User sind bereit."
}

if ($hasConfig) {
    "Die Konfiguration $ConfigPath besteht bereits und bleibt unverändert."
} elseif ($PSCmdlet.ShouldProcess($ConfigPath, 'Konfiguration mit zufälligen Geheimnissen schreiben')) {
    $folder = Split-Path $ConfigPath
    $null = New-Item -ItemType Directory -Force -Path $folder
    # Protect the folder before a secret gets into it. S-1-5-32-544 are the administrators, S-1-5-18 is SYSTEM.
    & icacls.exe $folder /inheritance:r /grant '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-18:(OI)(CI)F' | Out-Null
    if ($LASTEXITCODE) { throw "Die Rechte von $folder konnten nicht gesetzt werden." }
    @"
[server]
listen = ":8080"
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
"@ | Set-Content -LiteralPath $ConfigPath -Encoding utf8NoBOM
    "Konfiguration geschrieben: $ConfigPath"
    'Die Datei sichern: Ohne secret_key lassen sich gespeicherte Passwörter nicht mehr entschlüsseln.'
}
