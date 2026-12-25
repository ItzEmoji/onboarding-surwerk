#Requires -Version 7.0
#Requires -Modules ActiveDirectory

<#
.SYNOPSIS
    Richtet die Labor-OU, die Demo-Gruppen und das Dienstkonto im Active Directory ein.
.DESCRIPTION
    Vorher einen Snapshot der VM erstellen. Das Skript ändert das Active Directory:
    - eine OU, gegen versehentliches Löschen geschützt
    - darin die Gruppen der Demo-Rollenprofile
    - ein Dienstkonto ausserhalb der OU, damit es seine eigenen Rechte nicht ändern kann
    - Rechte des Dienstkontos nur auf dieser OU: Benutzer anlegen, die verwendeten Attribute schreiben, Passwörter setzen
      und Gruppenmitglieder ändern. Löschen darf es nichts.

    Was schon besteht, bleibt unverändert. Das Skript löscht nichts.
.PARAMETER OuName
    Name der OU direkt unter der Domäne.
.PARAMETER ServiceAccount
    Anmeldename des Dienstkontos.
.EXAMPLE
    ./Initialize-LabDirectory.ps1 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param(
    [ValidatePattern('^[\w -]+$')] [string] $OuName = 'Surrwerk',
    [ValidatePattern('^[a-z0-9-]{1,20}$')] [string] $ServiceAccount = 'svc-surrwerk',
    [string[]] $Groups = @('GG_Buero', 'GG_Drucker', 'GG_Finanzen', 'GG_Entwicklung', 'GG_Werkstatt', 'GG_Hochvolt')
)

$ErrorActionPreference = 'Stop'
$domain = Get-ADDomain
$ou = "OU=$OuName,$($domain.DistinguishedName)"

if (Get-ADOrganizationalUnit -Filter "Name -eq '$OuName'" -SearchBase $domain.DistinguishedName -SearchScope OneLevel) {
    "OU besteht: $ou"
} elseif ($PSCmdlet.ShouldProcess($ou, 'OU anlegen')) {
    New-ADOrganizationalUnit -Name $OuName -Path $domain.DistinguishedName -ProtectedFromAccidentalDeletion $true
}

foreach ($group in $Groups) {
    $existing = Get-ADGroup -Filter "SamAccountName -eq '$group'"
    if ($existing) {
        "Gruppe besteht: $($existing.DistinguishedName)"
        if ($existing.DistinguishedName -notlike "*,$ou") {
            Write-Warning "$group liegt ausserhalb der OU. Das Ticketsystem kann diese Gruppe nicht vergeben."
        }
    } elseif ($PSCmdlet.ShouldProcess("$group in $ou", 'Gruppe anlegen')) {
        New-ADGroup -Name $group -SamAccountName $group -GroupScope Global -GroupCategory Security -Path $ou `
            -Description 'Surrwerk Tickets, Rollenprofil'
    }
}

if (Get-ADUser -Filter "SamAccountName -eq '$ServiceAccount'") {
    "Dienstkonto besteht: $ServiceAccount"
} elseif ($PSCmdlet.ShouldProcess("$ServiceAccount in $($domain.UsersContainer)", 'Dienstkonto anlegen')) {
    $random = [byte[]]::new(24)
    [Security.Cryptography.RandomNumberGenerator]::Fill($random)
    $password = [Convert]::ToBase64String($random) + 'aA1!' # contains every class that the policy may want
    New-ADUser -Name $ServiceAccount -SamAccountName $ServiceAccount -UserPrincipalName "$ServiceAccount@$($domain.DNSRoot)" `
        -Path $domain.UsersContainer -Description 'LDAP-Zugriff von Surrwerk Tickets, nur auf die eigene OU' `
        -AccountPassword (ConvertTo-SecureString $password -AsPlainText -Force) -Enabled $true `
        -PasswordNeverExpires $true -CannotChangePassword $true
    "Dienstkonto: $ServiceAccount@$($domain.DNSRoot)"
    "Passwort, wird nur jetzt angezeigt: $password"
}

if ($PSCmdlet.ShouldProcess($ou, "Rechte an $ServiceAccount delegieren")) {
    $account = "$($domain.NetBIOSName)\$ServiceAccount"
    # The attributes that internal/directory/ldap.go writes.
    $attributes = 'givenName', 'sn', 'displayName', 'title', 'department', 'physicalDeliveryOfficeName', 'manager', 'mail',
        'employeeID', 'sAMAccountName', 'userPrincipalName', 'userAccountControl', 'pwdLastSet'
    # Permission and where it applies: T is the OU and everything below, S only the objects below.
    $rights = [ordered]@{
        "${account}:CC;user"           = '/I:T' # create users
        "${account}:RP;;user"          = '/I:S' # read users, including memberOf
        "${account}:RPWP;member;group" = '/I:S'
    }
    foreach ($attribute in $attributes) { $rights["${account}:WP;$attribute;user"] = '/I:S' }
    foreach ($right in $rights.GetEnumerator()) {
        $output = & dsacls.exe $ou $right.Value /G $right.Key
        if ($LASTEXITCODE) {
            throw "Das Recht $($right.Key) konnte nicht vergeben werden (dsacls $LASTEXITCODE): $($output -join ' ')"
        }
    }
    # dsacls knows this right only by its name in the language of the server, so it is set by its fixed ID.
    $resetPassword = [guid]'00299570-246d-11d0-a768-00aa006e0529'
    $userClass = [guid]'bf967aba-0de6-11d0-a285-00aa003049e2'
    $sid = (Get-ADUser $ServiceAccount).SID
    # PowerShell hides the .NET members of a directory entry; psbase gives access to them.
    $entry = [DirectoryServices.DirectoryEntry]::new("LDAP://$ou").psbase
    $entry.Options.SecurityMasks = 'Dacl'
    $entry.ObjectSecurity.AddAccessRule([DirectoryServices.ActiveDirectoryAccessRule]::new(
            $sid, 'ExtendedRight', 'Allow', $resetPassword, 'Descendents', $userClass))
    $entry.CommitChanges()
    "Rechte vergeben auf $ou"
}

@"

Werte für Administration → Active Directory:
  Server:      $($domain.PDCEmulator)
  Basis-DN:    $($domain.DistinguishedName)
  Ziel-OU:     $ou
  Dienstkonto: $ServiceAccount@$($domain.DNSRoot)
"@
