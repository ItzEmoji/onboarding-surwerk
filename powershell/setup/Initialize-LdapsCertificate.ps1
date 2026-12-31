#Requires -Version 7.0
#Requires -RunAsAdministrator

<#
.SYNOPSIS
    Creates an LDAPS certificate for the domain controller in the lab if there is none.
.DESCRIPTION
    Create a snapshot of the VM first and run the script on the domain controller. It changes:
    - certificate store of the computer: a self-signed certificate with a key that cannot be exported
    - trusted root certificates of the computer: the same certificate without the key
    - Active Directory reloads the certificate, without a restart
    - a PEM file with the public certificate for the setting "CA file"

    If there is already a valid certificate for the server name, the script does not change it.
    Outside the lab, use a certificate of your own certification authority instead.
.PARAMETER CaFile
    Target path of the PEM file.
.PARAMETER Years
    Validity in years.
.EXAMPLE
    ./Initialize-LdapsCertificate.ps1 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param(
    [string] $CaFile = "$env:ProgramData\SurrwerkTickets\ldaps-ca.pem",
    [ValidateRange(1, 5)] [int] $Years = 2
)

$ErrorActionPreference = 'Stop'
if ((Get-CimInstance Win32_OperatingSystem).ProductType -ne 2) { throw 'This computer is not a domain controller.' }
$name = [Net.Dns]::GetHostEntry('localhost').HostName
$serverAuthentication = '1.3.6.1.5.5.7.3.1'

$existing = Get-ChildItem Cert:\LocalMachine\My | Where-Object {
    $_.HasPrivateKey -and $_.NotAfter -gt (Get-Date).AddDays(30) -and $_.DnsNameList.Unicode -contains $name -and
    $_.EnhancedKeyUsageList.ObjectId -contains $serverAuthentication
} | Sort-Object NotAfter -Descending | Select-Object -First 1

if ($existing) {
    "There is a valid certificate for $name until $($existing.NotAfter.ToString('yyyy-MM-dd'))."
    if ($existing.Subject -ne $existing.Issuer) {
        "It was issued by $($existing.Issuer). Use the certificate of this authority as the CA file, or leave the field empty."
        return
    }
    $certificate = $existing
} elseif ($PSCmdlet.ShouldProcess($name, "Create a self-signed certificate for $Years years and reload Active Directory")) {
    $certificate = New-SelfSignedCertificate -DnsName $name -CertStoreLocation Cert:\LocalMachine\My -NotAfter (Get-Date).AddYears($Years) `
        -KeyAlgorithm RSA -KeyLength 3072 -HashAlgorithm SHA256 -KeyExportPolicy NonExportable -FriendlyName 'Surrwerk LDAPS (lab)'
    # The domain controller only uses a certificate that it trusts itself.
    $public = [Security.Cryptography.X509Certificates.X509Certificate2]::new($certificate.RawData)
    $store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
    $store.Open('ReadWrite')
    try { $store.Add($public) } finally { $store.Close() }
    $root = [DirectoryServices.DirectoryEntry]::new('LDAP://localhost/RootDSE')
    $root.Properties['renewServerCertificate'].Value = 1
    $root.CommitChanges()
    "Certificate for $name created."
}

if ($certificate -and $PSCmdlet.ShouldProcess($CaFile, 'Write the public certificate as PEM')) {
    $null = New-Item -ItemType Directory -Force -Path (Split-Path $CaFile)
    $base64 = [Convert]::ToBase64String($certificate.RawData, 'InsertLineBreaks')
    "-----BEGIN CERTIFICATE-----`n$base64`n-----END CERTIFICATE-----" | Set-Content -LiteralPath $CaFile -Encoding ascii
    "CA file for Administration → Active Directory: $CaFile"
}
