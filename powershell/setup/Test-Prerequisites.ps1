#Requires -Version 7.0

<#
.SYNOPSIS
    Prüft, ob der Server für Surrwerk Tickets bereit ist. Das Skript ändert nichts.
.DESCRIPTION
    Das Ergebnis ist eine Liste mit Prüfung, Zustand (OK, Hinweis oder Fehlt) und Erklärung.
.PARAMETER Port
    Port der Weboberfläche.
.PARAMETER MySqlPort
    Port von MySQL.
.PARAMETER DomainController
    Vollständiger Name des Domänencontrollers.
.EXAMPLE
    ./Test-Prerequisites.ps1 | Format-Table -Wrap
#>
[CmdletBinding()]
param(
    [int] $Port = 8080,
    [int] $MySqlPort = 3306,
    [string] $DomainController = [Net.Dns]::GetHostEntry('localhost').HostName
)

function Write-Check([string] $Name, [bool] $Passed, [string] $Good, [string] $Bad, [string] $Otherwise = 'Fehlt') {
    [pscustomobject]@{ Check = $Name; State = $Passed ? 'OK' : $Otherwise; Text = $Passed ? $Good : $Bad }
}

function Test-Port([string] $Computer, [int] $Number) {
    $client = [Net.Sockets.TcpClient]::new()
    try { $client.ConnectAsync($Computer, $Number).Wait(3000) -and $client.Connected } catch { $false } finally { $client.Dispose() }
}

$principal = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
Write-Check 'Administratorrechte' $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator) `
    'Vorhanden.' 'Für die Installation PowerShell als Administrator starten.' 'Hinweis'

$os = Get-CimInstance Win32_OperatingSystem
Write-Check 'Betriebssystem' ($os.Caption -match 'Server 2025') $os.Caption "$($os.Caption) statt Windows Server 2025." 'Hinweis'
Write-Check 'Domänencontroller' ($os.ProductType -eq 2) 'Dieser Computer ist ein Domänencontroller.' `
    'Dieser Computer ist keiner. Für Active Directory einen erreichbaren Server angeben.' 'Hinweis'
Write-Check 'Modul ActiveDirectory' ([bool](Get-Module ActiveDirectory -ListAvailable)) 'Installiert.' `
    'Wird für Initialize-LabDirectory.ps1 gebraucht (RSAT).' 'Hinweis'

$mysql = Get-NetTCPConnection -State Listen -LocalPort $MySqlPort -ErrorAction SilentlyContinue
Write-Check 'MySQL läuft' ([bool]$mysql) "Port $MySqlPort ist offen." "Auf Port $MySqlPort antwortet nichts. MySQL 8.4 LTS installieren."
if ($mysql) {
    $open = $mysql.LocalAddress | Where-Object { $_ -notin '127.0.0.1', '::1' }
    Write-Check 'MySQL nur lokal' (-not $open) 'Nur auf diesem Computer erreichbar.' `
        'MySQL ist aus dem Netzwerk erreichbar. In my.ini bind-address=127.0.0.1 und mysqlx=OFF setzen.' 'Hinweis'
}

$listener = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue | Select-Object -First 1
$owner = if ($listener) { (Get-Process -Id $listener.OwningProcess -ErrorAction SilentlyContinue).ProcessName }
Write-Check "Port $Port" (-not $listener -or $owner -eq 'surrwerk-tickets') 'Frei oder schon von Surrwerk Tickets belegt.' `
    "Belegt von $owner. In config.toml einen anderen Port wählen."

if (-not (Test-Port $DomainController 636)) {
    Write-Check 'LDAPS' $false '' "$DomainController antwortet nicht auf Port 636. Siehe Initialize-LdapsCertificate.ps1. Die Simulation geht ohne." 'Hinweis'
} else {
    $client = [Net.Sockets.TcpClient]::new($DomainController, 636)
    $stream = [Net.Security.SslStream]::new($client.GetStream())
    try {
        $stream.AuthenticateAsClient($DomainController)
        Write-Check 'LDAPS' $true "Zertifikat von $DomainController ist gültig." ''
    } catch {
        Write-Check 'LDAPS' $false '' "Windows vertraut dem Zertifikat nicht: $($_.Exception.InnerException.Message)" 'Hinweis'
    } finally {
        $stream.Dispose()
        $client.Dispose()
    }
}
