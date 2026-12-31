# The certificate of the web interface, and one for LDAPS if this domain controller has none.

function Read-CertificateFile([string] $Path) {
    if ($Path -and (Test-Path -LiteralPath $Path)) { New-Object Security.Cryptography.X509Certificates.X509Certificate2 $Path }
}

# config.toml can name a certificate of a real certification authority. Without the file it is the one of the installer.
function Get-WebCertificatePath($Setup) {
    $path = ''
    if (Test-Path -LiteralPath $Setup.ConfigPath) { $path = "$(Invoke-Tool $Setup @('config', 'get', 'server.tls_cert'))" }
    if ($path) { $path } else { Join-Path $Setup.DataFolder 'web.pem' }
}

function Test-WebCertificate($Setup) {
    if ($Setup.Answers.access -ne 'network') { return }
    $path = Get-WebCertificatePath $Setup
    $certificate = Read-CertificateFile $path
    if (-not $certificate) { return New-Finding Certificate Create 'HTTPS certificate' "self-signed, for $($Setup.Answers.names -join ', '), trusted on this server" }
    $until = $certificate.NotAfter.ToString('yyyy-MM-dd')
    if ($certificate.NotAfter -gt (Get-Date).AddDays(30)) { return New-Finding Certificate OK 'HTTPS certificate' "valid until $until" }
    if ($path -eq (Join-Path $Setup.DataFolder 'web.pem') -and $certificate.Subject -eq $certificate.Issuer) {
        return New-Finding Certificate Change 'HTTPS certificate' "renew it, valid only until $until"
    }
    New-Finding Certificate Note 'HTTPS certificate' "valid only until $until; it comes from another authority, so please renew it there"
}

# Returns an empty text if Windows accepts the certificate of the server.
function Test-Ldaps([string] $Server) {
    $client = New-Object Net.Sockets.TcpClient
    try {
        if (-not $client.ConnectAsync($Server, 636).Wait(4000)) { return "$Server does not answer on port 636" }
        $stream = New-Object Net.Security.SslStream $client.GetStream()
        $stream.AuthenticateAsClient($Server)
        ''
    } catch {
        $problem = $_.Exception
        while ($problem.InnerException) { $problem = $problem.InnerException }
        "$Server has no usable certificate for LDAPS: $($problem.Message)"
    } finally { $client.Dispose() }
}

function Test-DomainController { (Get-CimInstance Win32_OperatingSystem).ProductType -eq 2 }

function Test-Certificate($Setup) {
    Test-WebCertificate $Setup
    if ($Setup.Answers.directory -ne 'yes') { return }
    $server = $Setup.Answers.directoryServer
    $problem = Test-Ldaps $server
    if (-not $problem) { return New-Finding Certificate OK "LDAPS certificate of $server" }
    if ((Test-DomainController) -and $server -eq (Get-FullComputerName)) {
        New-Finding Certificate Create "LDAPS certificate for $server" 'self-signed, for the lab; Active Directory reloads it without a restart'
    } else { New-Finding Certificate Blocked 'LDAPS' $problem }
}

function Add-TrustedCertificate($Certificate) {
    $public = New-Object Security.Cryptography.X509Certificates.X509Certificate2 (, $Certificate.RawData)
    $store = New-Object Security.Cryptography.X509Certificates.X509Store 'Root', 'LocalMachine'
    $store.Open('ReadWrite')
    try { $store.Add($public) } finally { $store.Close() }
}

function Remove-StoredCertificate([string] $Thumbprint, [string[]] $Stores) {
    foreach ($store in $Stores) {
        $path = "Cert:\LocalMachine\$store\$Thumbprint"
        if ($Thumbprint -and (Test-Path $path)) { Remove-Item $path }
    }
}

function Install-WebCertificate($Setup) {
    $names = @($Setup.Answers.names)
    Invoke-Step "Create the HTTPS certificate for $($names[0])" { Invoke-Tool $Setup (@('certificate', $Setup.DataFolder) + $names) }
    Invoke-Step 'Trust it on this server' {
        $old = $Setup.State.created.webCertificate
        $certificate = Read-CertificateFile (Join-Path $Setup.DataFolder 'web.pem')
        Add-TrustedCertificate $certificate
        Add-Created $Setup webCertificate @{ thumbprint = $certificate.Thumbprint }
        if ($old -and $old.thumbprint -ne $certificate.Thumbprint) { Remove-StoredCertificate $old.thumbprint Root }
    }
}

function Install-LdapsCertificate($Setup) {
    $name = $Setup.Answers.directoryServer
    Invoke-Step "Create the LDAPS certificate for $name" {
        $certificate = New-SelfSignedCertificate -DnsName $name -CertStoreLocation Cert:\LocalMachine\My -NotAfter (Get-Date).AddYears(2) `
            -KeyAlgorithm RSA -KeyLength 3072 -HashAlgorithm SHA256 -KeyExportPolicy NonExportable -FriendlyName 'Surrwerk LDAPS (lab)'
        Add-Created $Setup ldapsCertificate @{ thumbprint = $certificate.Thumbprint }
        Add-TrustedCertificate $certificate # a domain controller only uses a certificate that it trusts itself
        $root = New-Object DirectoryServices.DirectoryEntry 'LDAP://localhost/RootDSE'
        $root.psbase.Properties['renewServerCertificate'].Value = 1
        $root.psbase.CommitChanges()
        $end = (Get-Date).AddSeconds(30)
        while (($problem = Test-Ldaps $name) -and (Get-Date) -lt $end) { Start-Sleep 1 }
        if ($problem) { throw $problem }
    }
}

function Install-Certificate($Setup) {
    foreach ($finding in @(Test-Certificate $Setup | Where-Object { 'Create', 'Change' -contains $_.State })) {
        if ($finding.What -like 'HTTPS*') { Install-WebCertificate $Setup } else { Install-LdapsCertificate $Setup }
    }
}

function Repair-Certificate($Setup) { Install-Certificate $Setup }

function Uninstall-Certificate($Setup, [switch] $Preview) {
    $web = $Setup.State.created.webCertificate
    if ($web) {
        if ($Setup.Remove -notcontains 'Certificates') { New-Finding Certificate Keep 'HTTPS certificate' "web.pem and web.key in $($Setup.DataFolder)" }
        elseif ($Preview) { New-Finding Certificate Remove 'HTTPS certificate' }
        else { 
            Invoke-Step 'Remove the HTTPS certificate' {
                Remove-StoredCertificate $web.thumbprint Root
                foreach ($file in 'web.pem', 'web.key') { Remove-OwnItem $Setup (Join-Path $Setup.DataFolder $file) }
                Remove-Created $Setup webCertificate
            }
        }
    }
    $ldaps = $Setup.State.created.ldapsCertificate
    if ($ldaps) {
        if ($Setup.Remove -notcontains 'Certificates') { New-Finding Certificate Keep 'LDAPS certificate' }
        elseif ($Preview) { New-Finding Certificate Remove 'LDAPS certificate' 'other programs cannot use LDAPS afterwards' }
        else { Invoke-Step 'Remove the LDAPS certificate' { Remove-StoredCertificate $ldaps.thumbprint My, Root; Remove-Created $Setup ldapsCertificate } }
    }
}
