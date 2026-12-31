# The connection to Active Directory: domain, OU, groups and a service account that may only work in this OU.
# Accounts of employees are never deleted.

$DirectoryGroups = 'GG_Office', 'GG_Printers', 'GG_Finance', 'GG_Development', 'GG_Workshop', 'GG_HighVoltage'
# The attributes that internal/directory/ldap.go writes.
$DirectoryAttributes = 'givenName', 'sn', 'displayName', 'title', 'department', 'physicalDeliveryOfficeName', 'manager', 'mail',
    'employeeID', 'sAMAccountName', 'userPrincipalName', 'userAccountControl', 'pwdLastSet'

# Returns nothing if this computer belongs to no domain.
function Find-Domain {
    $computer = Get-CimInstance Win32_ComputerSystem
    if (-not $computer.PartOfDomain) { return }
    try {
        $domain = [DirectoryServices.ActiveDirectory.Domain]::GetComputerDomain()
        $server = $domain.PdcRoleOwner.Name
    } catch { return }
    if (Test-DomainController) { $server = Get-FullComputerName }
    [pscustomobject]@{ Name = $domain.Name; Server = $server.ToLowerInvariant(); BaseDn = 'DC=' + ($domain.Name -replace '\.', ',DC=') }
}

function Test-DirectoryModule { [bool] (Get-Module ActiveDirectory -ListAvailable) }

function Get-TargetOu($Setup) { "OU=$($Setup.Answers.ouName),$($Setup.Answers.baseDn)" }

function Test-OuExists([string] $Path) { try { [bool] (Get-ADOrganizationalUnit -Identity $Path) } catch { $false } }

function Find-Account([string] $Login) { Get-ADUser -Filter "SamAccountName -eq '$Login'" }

# Signs in like the program does later. "Secure" never sends the password itself.
function Test-AccountPassword($Setup, [securestring] $Password) {
    $domain = $Setup.Answers.baseDn -replace '^DC=' -replace ',DC=', '.'
    $entry = New-Object DirectoryServices.DirectoryEntry "LDAP://$($Setup.Answers.directoryServer)/$($Setup.Answers.baseDn)",
        "$($Setup.Answers.serviceAccount)@$domain", (ConvertTo-PlainText $Password), 'Secure'
    try { [bool] $entry.psbase.NativeGuid } catch { $false } finally { $entry.psbase.Dispose() }
}

function Test-ActiveDirectory($Setup) {
    if ($Setup.Answers.directory -ne 'yes') {
        if ($Setup.Answers.directory -eq 'simulation') { New-Finding ActiveDirectory Note 'Active Directory' 'only simulated; no real accounts are created' }
        return
    }
    if (-not $Setup.Answers.baseDn) { return New-Finding ActiveDirectory Blocked 'Active Directory' 'this computer belongs to no domain that answers' }
    $ou = Get-TargetOu $Setup
    if (-not $Setup.Answers.createDirectoryObjects) { return New-Finding ActiveDirectory OK 'Existing OU and service account' "$ou, $($Setup.Answers.serviceAccount)" }
    if (-not (Test-DirectoryModule)) { return New-Finding ActiveDirectory Blocked 'PowerShell module ActiveDirectory' 'install the RSAT tools for Active Directory' }
    if (Test-OuExists $ou) { New-Finding ActiveDirectory OK "OU $ou" } else { New-Finding ActiveDirectory Create "OU $ou" }
    $missing = @($DirectoryGroups | Where-Object { -not (Get-ADGroup -Filter "SamAccountName -eq '$_'") })
    if ($missing) { New-Finding ActiveDirectory Create "Groups $($missing -join ', ')" } else { New-Finding ActiveDirectory OK 'Groups of the role profiles' }
    $login = $Setup.Answers.serviceAccount
    if ($Setup.Answers.resetServicePassword -and -not $Setup.State.directoryPassedOn) { New-Finding ActiveDirectory Change "Service account $login" 'gets a new password; whatever else uses this account needs it too' }
    elseif (Find-Account $login) { New-Finding ActiveDirectory OK "Service account $login" }
    else { New-Finding ActiveDirectory Create "Service account $login" 'no administrator; may create and change users in this OU, but delete nothing' }
}

function Grant-DirectoryRights([string] $Ou, [string] $Login) {
    $account = "$((Get-ADDomain).NetBIOSName)\$Login"
    # Permission and where it applies: T is the OU and everything below, S only the objects below.
    $rights = @(@("${account}:CC;user", '/I:T'), @("${account}:RP;;user", '/I:S'), @("${account}:RPWP;member;group", '/I:S'))
    foreach ($attribute in $DirectoryAttributes) { $rights += , @("${account}:WP;$attribute;user", '/I:S') }
    foreach ($right in $rights) { Invoke-Native dsacls.exe @($Ou, $right[1], '/G', $right[0]) | Out-Null }
    # dsacls knows the right to set a password only by its name in the language of the server, so it is set by its fixed ID.
    $resetPassword = [guid] '00299570-246d-11d0-a768-00aa006e0529'
    $userClass = [guid] 'bf967aba-0de6-11d0-a285-00aa003049e2'
    # PowerShell hides the .NET members of a directory entry; psbase gives access to them.
    $entry = (New-Object DirectoryServices.DirectoryEntry "LDAP://$Ou").psbase
    $entry.Options.SecurityMasks = 'Dacl'
    $entry.ObjectSecurity.AddAccessRule((New-Object DirectoryServices.ActiveDirectoryAccessRule (Find-Account $Login).SID, 'ExtendedRight', 'Allow', $resetPassword, 'Descendents', $userClass))
    $entry.CommitChanges()
}

function Install-ActiveDirectory($Setup) {
    if ($Setup.Answers.directory -ne 'yes' -or -not $Setup.Answers.createDirectoryObjects) { return }
    $ou = Get-TargetOu $Setup
    if (-not (Test-OuExists $ou)) {
        Invoke-Step "Create $ou" {
            New-ADOrganizationalUnit -Name $Setup.Answers.ouName -Path $Setup.Answers.baseDn -ProtectedFromAccidentalDeletion $true
            Add-Created $Setup directoryOu @{ path = $ou }
        }
    }
    foreach ($group in $DirectoryGroups) {
        if (Get-ADGroup -Filter "SamAccountName -eq '$group'") { continue }
        Invoke-Step "Create the group $group" {
            New-ADGroup -Name $group -SamAccountName $group -GroupScope Global -GroupCategory Security -Path $ou -Description 'Surrwerk Tickets, role profile'
            Add-Created $Setup directoryGroups @(@($Setup.State.created.directoryGroups | Where-Object { $_ }) + $group)
        }
    }
    $login = $Setup.Answers.serviceAccount
    $own = $Setup.State.created.serviceAccount
    $exists = Find-Account $login
    # The program has not received the password of an interrupted attempt, so the account gets a new one.
    if (-not $exists -or (($own -or $Setup.Answers.resetServicePassword) -and -not $Setup.State.directoryPassedOn)) {
        $step = "Create the service account $login"
        if ($exists) { $step = "Set a new password for $login" }
        Invoke-Step $step {
            $password = (New-Secret) + 'aA1!' # contains every class that the policy may want
            $secure = ConvertTo-SecureString $password -AsPlainText -Force
            if ($exists) { Set-ADAccountPassword -Identity $login -Reset -NewPassword $secure } else {
                $domain = Get-ADDomain
                New-ADUser -Name $login -SamAccountName $login -UserPrincipalName "$login@$($domain.DNSRoot)" -Path $domain.UsersContainer `
                    -Description 'LDAP access of Surrwerk Tickets, only to its own OU' -AccountPassword $secure -Enabled $true `
                    -PasswordNeverExpires $true -CannotChangePassword $true
                Add-Created $Setup serviceAccount @{ login = $login }
            }
            $Setup.Answers.servicePassword = $secure
        }
    }
    if (-not $Setup.State.created.directoryRights) {
        Invoke-Step "Allow $login to work in this OU" {
            Grant-DirectoryRights $ou $login
            Add-Created $Setup directoryRights @{ ou = $ou; login = $login }
        }
    }
}

function Repair-ActiveDirectory($Setup) { Install-ActiveDirectory $Setup }

# An OU with accounts and a group with members are in use. They stay, whatever was selected.
function Uninstall-ActiveDirectory($Setup, [switch] $Preview) {
    $created = $Setup.State.created
    if (-not ($created.directoryOu -or $created.directoryGroups -or $created.serviceAccount)) { return }
    if ($Setup.Remove -notcontains 'directory') { return New-Finding ActiveDirectory Keep 'OU, groups and service account' }
    if (-not (Test-DirectoryModule)) { return New-Finding ActiveDirectory Keep 'OU, groups and service account' 'the PowerShell module ActiveDirectory is missing' }

    foreach ($group in @($created.directoryGroups | Where-Object { $_ })) {
        $found = Get-ADGroup -Filter "SamAccountName -eq '$group'" -Properties Members
        if ($found -and @($found.Members).Count) { New-Finding ActiveDirectory Keep "Group $group" 'it has members'; continue }
        if ($Preview) { New-Finding ActiveDirectory Remove "Group $group"; continue }
        Invoke-Step "Remove the group $group" {
            if ($found) { Remove-ADGroup -Identity $found -Confirm:$false }
            Add-Created $Setup directoryGroups @($created.directoryGroups | Where-Object { $_ -ne $group })
        }
    }
    if ($created.serviceAccount) {
        $login = $created.serviceAccount.login
        if ($Setup.Remove -notcontains 'program') { New-Finding ActiveDirectory Keep "Service account $login" 'the program still uses it' }
        elseif ($Preview) { New-Finding ActiveDirectory Remove "Service account $login" }
        else {
            Invoke-Step "Remove the service account $login" {
                $account = Find-Account $login
                if ($account) { Remove-ADUser -Identity $account -Confirm:$false }
                Remove-Created $Setup serviceAccount
                Remove-Created $Setup directoryRights
            }
        }
    }
    if ($created.directoryOu) {
        $ou = $created.directoryOu.path
        if (Test-OuExists $ou) {
            $own = @($created.directoryGroups | Where-Object { $_ })
            $inside = @(Get-ADObject -Filter * -SearchBase $ou -SearchScope Subtree | Where-Object { $_.DistinguishedName -ne $ou -and -not ($Preview -and $own -contains $_.Name) })
            if ($inside) { return New-Finding ActiveDirectory Keep "OU $ou" "it contains $($inside.Count) objects; accounts of employees are never deleted" }
        }
        if ($Preview) { return New-Finding ActiveDirectory Remove "OU $ou" }
        Invoke-Step "Remove $ou" {
            if (Test-OuExists $ou) {
                Set-ADOrganizationalUnit -Identity $ou -ProtectedFromAccidentalDeletion $false
                Remove-ADOrganizationalUnit -Identity $ou -Confirm:$false
            }
            Remove-Created $Setup directoryOu
        }
    }
}
