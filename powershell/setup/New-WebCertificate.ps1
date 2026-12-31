#Requires -Version 7.0

<#
.SYNOPSIS
    Creates a self-signed certificate for the web interface and switches HTTPS on in config.toml.
.DESCRIPTION
    Without HTTPS, the program only accepts connections from the server itself. The script changes:
    - web.pem and web.key in the folder of the configuration: the certificate and its private key
    - config.toml: the entries listen, tls_cert and tls_key

    An existing certificate is only replaced with -Force. Browsers warn about a self-signed certificate until it is
    a trusted root certificate on the computers, for example through a group policy. If you have a certification
    authority, use a certificate from there instead and enter its files in config.toml yourself.
.PARAMETER DnsName
    Names under which people open the application. The first one is the main name.
.PARAMETER Port
    Port of the web interface.
.PARAMETER ConfigPath
    Path of the configuration file from Initialize-Database.ps1.
.PARAMETER Years
    Validity in years.
.PARAMETER Force
    Replace an existing certificate.
.EXAMPLE
    ./New-WebCertificate.ps1 -WhatIf
.EXAMPLE
    ./New-WebCertificate.ps1 -DnsName srv01.surrwerk.local, srv01
#>
[CmdletBinding(SupportsShouldProcess)]
param(
    [string[]] $DnsName = @([Net.Dns]::GetHostEntry('localhost').HostName, [Environment]::MachineName, 'localhost'),
    [ValidateRange(1, 65535)] [int] $Port = 8443,
    [string] $ConfigPath = "$env:ProgramData\SurrwerkTickets\config.toml",
    [ValidateRange(1, 5)] [int] $Years = 2,
    [switch] $Force
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $ConfigPath)) { throw "Configuration not found: $ConfigPath. Run Initialize-Database.ps1 first." }
$folder = Split-Path (Resolve-Path -LiteralPath $ConfigPath).ProviderPath
$certificatePath = Join-Path $folder 'web.pem'
$keyPath = Join-Path $folder 'web.key'
$names = $DnsName | ForEach-Object { $_.ToLowerInvariant() } | Select-Object -Unique

function ConvertTo-Pem([string] $Label, [byte[]] $Data) {
    "-----BEGIN $Label-----`n$([Convert]::ToBase64String($Data, 'InsertLineBreaks'))`n-----END $Label-----"
}

if ((Test-Path -LiteralPath $certificatePath) -and -not $Force) {
    "The certificate $certificatePath already exists and is kept. Replace it with -Force."
} elseif ($PSCmdlet.ShouldProcess($certificatePath, "Create a self-signed certificate for $($names -join ', ') for $Years years")) {
    $key = [Security.Cryptography.RSA]::Create(3072)
    try {
        $request = [Security.Cryptography.X509Certificates.CertificateRequest]::new("CN=$(@($names)[0])", $key,
            [Security.Cryptography.HashAlgorithmName]::SHA256, [Security.Cryptography.RSASignaturePadding]::Pkcs1)
        $alternatives = [Security.Cryptography.X509Certificates.SubjectAlternativeNameBuilder]::new()
        $names | ForEach-Object { $alternatives.AddDnsName($_) }
        $usages = [Security.Cryptography.OidCollection]::new()
        $null = $usages.Add([Security.Cryptography.Oid]::new('1.3.6.1.5.5.7.3.1')) # server authentication
        $request.CertificateExtensions.Add($alternatives.Build())
        $request.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509EnhancedKeyUsageExtension]::new($usages, $false))
        # Not a certification authority: whoever trusts it only trusts these names.
        $request.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509BasicConstraintsExtension]::new($false, $false, 0, $true))
        $now = [DateTimeOffset]::UtcNow
        $certificate = $request.CreateSelfSigned($now.AddHours(-1), $now.AddYears($Years))
        ConvertTo-Pem 'PRIVATE KEY' $key.ExportPkcs8PrivateKey() | Set-Content -LiteralPath $keyPath -Encoding ascii
        ConvertTo-Pem 'CERTIFICATE' $certificate.RawData | Set-Content -LiteralPath $certificatePath -Encoding ascii
    } finally {
        $key.Dispose()
    }
    "Certificate for $($names -join ', ') created: $certificatePath"
    'Trust this file on the computers of the users. Keep web.key secret.'
}

if ($PSCmdlet.ShouldProcess($ConfigPath, "Switch HTTPS on, port $Port")) {
    $entries = [ordered]@{ listen = "`":$Port`""; tls_cert = "'$certificatePath'"; tls_key = "'$keyPath'" }
    $text = Get-Content -LiteralPath $ConfigPath -Raw
    foreach ($name in $entries.Keys) {
        $line = "$name = $($entries[$name])"
        $pattern = "(?m)^[ \t]*$name[ \t]*=[^\r\n]*"
        # The replacement is a script block, because a path can contain characters such as $.
        $text = if ($text -match $pattern) { [regex]::Replace($text, $pattern, { $line }) } else { [regex]::Replace($text, '(?m)^\[server\]', { "[server]`n$line" }) }
    }
    Set-Content -LiteralPath $ConfigPath -Value $text -Encoding utf8NoBOM -NoNewline
    "Configuration changed: $ConfigPath. Restart the service if it is already running."
}
