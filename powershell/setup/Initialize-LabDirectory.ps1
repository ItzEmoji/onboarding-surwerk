#Requires -Version 7.0
#Requires -Modules ActiveDirectory

<#
.SYNOPSIS
    Sets up the lab OU, the demo groups and the service account in Active Directory.
.DESCRIPTION
    Create a snapshot of the VM first. The script changes Active Directory:
    - an OU, protected against accidental deletion
    - the groups of the demo role profiles in it
    - a service account outside the OU, so that it cannot change its own rights
    - rights of the service account on this OU only: create users, write the attributes in use, set passwords
      and change group members. It may not delete anything.

    Whatever exists already is not changed. The script deletes nothing.
.PARAMETER OuName
    Name of the OU directly below the domain.
.PARAMETER ServiceAccount
    Login name of the service account.
.EXAMPLE
    ./Initialize-LabDirectory.ps1 -WhatIf
#>
[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param(
    [ValidatePattern('^[\w -]+$')] [string] $OuName = 'Surrwerk',
    [ValidatePattern('^[a-z0-9-]{1,20}$')] [string] $ServiceAccount = 'svc-surrwerk',
    [string[]] $Groups = @('GG_Office', 'GG_Printers', 'GG_Finance', 'GG_Development', 'GG_Workshop', 'GG_HighVoltage')
)

$ErrorActionPreference = 'Stop'
$domain = Get-ADDomain
$ou = "OU=$OuName,$($domain.DistinguishedName)"

if (Get-ADOrganizationalUnit -Filter "Name -eq '$OuName'" -SearchBase $domain.DistinguishedName -SearchScope OneLevel) {
    "OU exists: $ou"
} elseif ($PSCmdlet.ShouldProcess($ou, 'Create OU')) {
    New-ADOrganizationalUnit -Name $OuName -Path $domain.DistinguishedName -ProtectedFromAccidentalDeletion $true
}

foreach ($group in $Groups) {
    $existing = Get-ADGroup -Filter "SamAccountName -eq '$group'"
    if ($existing) {
        "Group exists: $($existing.DistinguishedName)"
        if ($existing.DistinguishedName -notlike "*,$ou") {
            Write-Warning "$group is outside the OU. The ticket system cannot grant this group."
        }
    } elseif ($PSCmdlet.ShouldProcess("$group in $ou", 'Create group')) {
        New-ADGroup -Name $group -SamAccountName $group -GroupScope Global -GroupCategory Security -Path $ou `
            -Description 'Surrwerk Tickets, role profile'
    }
}

if (Get-ADUser -Filter "SamAccountName -eq '$ServiceAccount'") {
    "Service account exists: $ServiceAccount"
} elseif ($PSCmdlet.ShouldProcess("$ServiceAccount in $($domain.UsersContainer)", 'Create service account')) {
    $random = [byte[]]::new(24)
    [Security.Cryptography.RandomNumberGenerator]::Fill($random)
    $password = [Convert]::ToBase64String($random) + 'aA1!' # contains every class that the policy may want
    New-ADUser -Name $ServiceAccount -SamAccountName $ServiceAccount -UserPrincipalName "$ServiceAccount@$($domain.DNSRoot)" `
        -Path $domain.UsersContainer -Description 'LDAP access of Surrwerk Tickets, only to its own OU' `
        -AccountPassword (ConvertTo-SecureString $password -AsPlainText -Force) -Enabled $true `
        -PasswordNeverExpires $true -CannotChangePassword $true
    "Service account: $ServiceAccount@$($domain.DNSRoot)"
    "Password, shown only now: $password"
}

if ($PSCmdlet.ShouldProcess($ou, "Delegate rights to $ServiceAccount")) {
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
            throw "The right $($right.Key) could not be granted (dsacls $LASTEXITCODE): $($output -join ' ')"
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
    "Rights granted on $ou"
}

@"

Values for Administration → Active Directory:
  Server:          $($domain.PDCEmulator)
  Base DN:         $($domain.DistinguishedName)
  Target OU:       $ou
  Service account: $ServiceAccount@$($domain.DNSRoot)
"@
