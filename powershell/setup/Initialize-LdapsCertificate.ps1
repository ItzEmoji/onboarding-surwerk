#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Erstellt ein LDAPS-Zertifikat für den Domänencontroller im Labor, falls keines vorhanden ist.
.DESCRIPTION
    Vorher einen Snapshot der VM erstellen und das Skript auf dem Domänencontroller ausführen. Es ändert:
    - Zertifikatsspeicher des Computers: ein selbst signiertes Zertifikat mit nicht exportierbarem Schlüssel
    - vertrauenswürdige Stammzertifikate des Computers: dasselbe Zertifikat ohne Schlüssel
    - Active Directory lädt das Zertifikat neu, ohne Neustart
    - eine PEM-Datei mit dem öffentlichen Zertifikat für die Einstellung «CA-Datei»

    Besteht schon ein gültiges Zertifikat für den Servernamen, ändert das Skript nichts daran.
    Für einen Betrieb ausserhalb des Labors gehört hier ein Zertifikat einer eigenen Zertifizierungsstelle hin.
.PARAMETER CaFile
    Zielpfad der PEM-Datei.
.PARAMETER Years
    Gültigkeit in Jahren.
.EXAMPLE
    ./Initialize-LdapsCertificate.ps1 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param(
    [string] $CaFile = "$env:ProgramData\SurrwerkTickets\ldaps-ca.pem",
    [ValidateRange(1, 5)] [int] $Years = 2
)

$ErrorActionPreference = 'Stop'
if ((Get-CimInstance Win32_OperatingSystem).ProductType -ne 2) { throw 'Dieser Computer ist kein Domänencontroller.' }
$name = [Net.Dns]::GetHostEntry('localhost').HostName
$serverAuthentication = '1.3.6.1.5.5.7.3.1'

$existing = Get-ChildItem Cert:\LocalMachine\My | Where-Object {
    $_.HasPrivateKey -and $_.NotAfter -gt (Get-Date).AddDays(30) -and $_.DnsNameList.Unicode -contains $name -and
    $_.EnhancedKeyUsageList.ObjectId -contains $serverAuthentication
} | Sort-Object NotAfter -Descending | Select-Object -First 1

if ($existing) {
    "Ein gültiges Zertifikat für $name besteht bis $($existing.NotAfter.ToString('dd.MM.yyyy'))."
    if ($existing.Subject -ne $existing.Issuer) {
        "Es stammt von $($existing.Issuer). Als CA-Datei das Zertifikat dieser Stelle verwenden oder das Feld leer lassen."
        return
    }
    $certificate = $existing
} elseif ($PSCmdlet.ShouldProcess($name, "Selbst signiertes Zertifikat für $Years Jahre erstellen und Active Directory neu laden")) {
    $certificate = New-SelfSignedCertificate -DnsName $name -CertStoreLocation Cert:\LocalMachine\My -NotAfter (Get-Date).AddYears($Years) `
        -KeyAlgorithm RSA -KeyLength 3072 -HashAlgorithm SHA256 -KeyExportPolicy NonExportable -FriendlyName 'Surrwerk LDAPS (Labor)' `
        -TextExtension "2.5.29.37={text}$serverAuthentication"
    # The domain controller only uses a certificate that it trusts itself.
    $public = [Security.Cryptography.X509Certificates.X509Certificate2]::new($certificate.RawData)
    $store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
    $store.Open('ReadWrite')
    try { $store.Add($public) } finally { $store.Close() }
    $root = [DirectoryServices.DirectoryEntry]::new('LDAP://localhost/RootDSE')
    $root.Properties['renewServerCertificate'].Value = 1
    $root.CommitChanges()
    "Zertifikat für $name erstellt."
}

if ($certificate -and $PSCmdlet.ShouldProcess($CaFile, 'Öffentliches Zertifikat als PEM schreiben')) {
    $null = New-Item -ItemType Directory -Force -Path (Split-Path $CaFile)
    $base64 = [Convert]::ToBase64String($certificate.RawData, 'InsertLineBreaks')
    "-----BEGIN CERTIFICATE-----`n$base64`n-----END CERTIFICATE-----" | Set-Content -LiteralPath $CaFile -Encoding ascii
    "CA-Datei für Administration → Active Directory: $CaFile"
}
