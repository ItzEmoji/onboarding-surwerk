#Requires -Version 7.0

<#
.SYNOPSIS
    Checks whether the server is ready for Surrwerk Tickets. The script changes nothing.
.DESCRIPTION
    The result is a list with the check, its state (OK, Note or Missing) and an explanation.
.PARAMETER Port
    Port of the web interface.
.PARAMETER MySqlPort
    Port of MySQL.
.PARAMETER DomainController
    Full name of the domain controller.
.EXAMPLE
    ./Test-Prerequisites.ps1 | Format-Table -Wrap
#>
[CmdletBinding()]
param(
    [int] $Port = 8080,
    [int] $MySqlPort = 3306,
    [string] $DomainController = [Net.Dns]::GetHostEntry('localhost').HostName
)

function Write-Check([string] $Name, [bool] $Passed, [string] $Good, [string] $Bad, [string] $Otherwise = 'Missing') {
    [pscustomobject]@{ Check = $Name; State = $Passed ? 'OK' : $Otherwise; Text = $Passed ? $Good : $Bad }
}

function Test-Port([string] $Computer, [int] $Number) {
    $client = [Net.Sockets.TcpClient]::new()
    try { $client.ConnectAsync($Computer, $Number).Wait(3000) -and $client.Connected } catch { $false } finally { $client.Dispose() }
}

$principal = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
Write-Check 'Administrator rights' $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator) `
    'Present.' 'Start PowerShell as administrator for the installation.' 'Note'

$os = Get-CimInstance Win32_OperatingSystem
Write-Check 'Operating system' ($os.Caption -match 'Server 2025') $os.Caption "$($os.Caption) instead of Windows Server 2025." 'Note'
Write-Check 'Domain controller' ($os.ProductType -eq 2) 'This computer is a domain controller.' `
    'This computer is not one. For Active Directory, give a server that can be reached.' 'Note'
Write-Check 'Module ActiveDirectory' ([bool](Get-Module ActiveDirectory -ListAvailable)) 'Installed.' `
    'Needed for Initialize-LabDirectory.ps1 (RSAT).' 'Note'

$mysql = Get-NetTCPConnection -State Listen -LocalPort $MySqlPort -ErrorAction SilentlyContinue
Write-Check 'MySQL is running' ([bool]$mysql) "Port $MySqlPort is open." "Nothing answers on port $MySqlPort. Install MySQL 8.4 LTS."
if ($mysql) {
    $open = $mysql.LocalAddress | Where-Object { $_ -notin '127.0.0.1', '::1' }
    Write-Check 'MySQL is local only' (-not $open) 'Only reachable on this computer.' `
        'MySQL can be reached from the network. Set bind-address=127.0.0.1 and mysqlx=OFF in my.ini.' 'Note'
}

$listener = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue | Select-Object -First 1
$owner = if ($listener) { (Get-Process -Id $listener.OwningProcess -ErrorAction SilentlyContinue).ProcessName }
Write-Check "Port $Port" (-not $listener -or $owner -eq 'surrwerk-tickets') 'Free, or already used by Surrwerk Tickets.' `
    "Used by $owner. Choose another port in config.toml."

if (-not (Test-Port $DomainController 636)) {
    Write-Check 'LDAPS' $false '' "$DomainController does not answer on port 636. See Initialize-LdapsCertificate.ps1. The simulation works without it." 'Note'
} else {
    $client = [Net.Sockets.TcpClient]::new($DomainController, 636)
    $stream = [Net.Security.SslStream]::new($client.GetStream())
    try {
        $stream.AuthenticateAsClient($DomainController)
        Write-Check 'LDAPS' $true "The certificate of $DomainController is valid." ''
    } catch {
        Write-Check 'LDAPS' $false '' "Windows does not trust the certificate: $($_.Exception.InnerException.Message)" 'Note'
    } finally {
        $stream.Dispose()
        $client.Dispose()
    }
}
