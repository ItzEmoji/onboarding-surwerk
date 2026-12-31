#Requires -Modules @{ ModuleName = 'Pester'; ModuleVersion = '5.0.0' }

# Tests without any change to the computer: everything that touches Windows, MySQL or Active Directory is simulated.
# They run in Windows PowerShell 5.1 and in PowerShell 7. Start: Invoke-Pester installer/tests/Installer.Tests.ps1
# Test-Installer.ps1 does the real thing on a disposable server.

BeforeDiscovery {
    $scripts = Get-ChildItem "$PSScriptRoot/.." -Recurse -Filter *.ps1 | ForEach-Object { @{ Name = $_.Name; Path = $_.FullName } }
    $modules = 'Prerequisites', 'MySql', 'Database', 'Certificate', 'ActiveDirectory', 'Application', 'Configuration', 'Firewall' | ForEach-Object { @{ Module = $_ } }
}

BeforeAll {
    . "$PSScriptRoot/../install.ps1"
    # Commands that exist only on a server, or only with the Active Directory module.
    foreach ($name in 'Get-ADUser', 'Get-ADGroup', 'Get-ADOrganizationalUnit', 'Get-ADDomain', 'Get-ADObject', 'New-ADUser', 'New-ADGroup', 'New-ADOrganizationalUnit',
        'Set-ADAccountPassword', 'Set-ADOrganizationalUnit', 'Remove-ADUser', 'Remove-ADGroup', 'Remove-ADOrganizationalUnit') {
        Set-Item "function:global:$name" { param($Identity, $Filter, $Name, $SamAccountName, $Properties, $SearchBase, $SearchScope, $NewPassword) throw 'not simulated' }
    }

    function New-TestSetup {
        $data = Join-Path $TestDrive ([guid]::NewGuid())
        $null = New-Item -ItemType Directory $data
        @{
            Action = 'Install'; Offline = ''; ReleaseFolder = ''; Remove = @(); Version = '0.5.0'; Tool = 'tool.exe'; TempFolder = $data
            DataFolder = $data; ConfigPath = "$data\config.toml"; StatePath = "$data\install-state.json"; RootFile = "$data\mysql-root.cnf"
            ProgramFolder = "$data\program"; Program = "$data\program\surrwerk-tickets.exe"
            Dependencies = Get-Content "$PSScriptRoot/../dependencies.json" -Raw | ConvertFrom-Json
            State = @{ created = @{}; answers = @{} }
            Answers = @{
                database = 'surrwerk'; databaseUser = 'surrwerk_app'; mysql = 'install'; mysqlPort = 3306; access = 'network'; port = 8443; names = @('srv01.surrwerk.local', 'localhost')
                directory = 'simulation'; ouName = 'Surrwerk'; serviceAccount = 'svc-surrwerk'; createDirectoryObjects = $true; baseDn = 'DC=surrwerk,DC=local'; directoryServer = 'srv01.surrwerk.local'
            }
        }
    }
    function Get-States($Findings) { @($Findings | ForEach-Object { $_.State }) }

    # Nothing may reach the computer, whatever a test forgets.
    Mock Invoke-Native { throw "not simulated: $File $Arguments" }
    Mock Invoke-Setup { throw "not simulated: $File" }
    Mock Save-WebFile { throw "not simulated: $Url" }
    Mock Write-Host { }
    Mock Save-UninstallInfo { }
}

AfterAll { Get-ChildItem function: | Where-Object { $_.Name -match '^\w+-AD(User|Group|Domain|Object|OrganizationalUnit|AccountPassword)$' } | Remove-Item }

Describe 'Scripts' {
    It '<Name> contains only ASCII' -TestCases $scripts {
        [regex]::IsMatch([IO.File]::ReadAllText($Path), '[^\x00-\x7f]') | Should -BeFalse
    }
    It '<Name> has no syntax error in this PowerShell' -TestCases $scripts {
        $errors = $null
        $null = [Management.Automation.Language.Parser]::ParseFile($Path, [ref] $null, [ref] $errors)
        $errors | Should -BeNullOrEmpty
    }
    It '<Module> has the four functions' -TestCases $modules {
        foreach ($verb in 'Test', 'Install', 'Repair', 'Uninstall') { Get-Command "$verb-$Module" -CommandType Function | Should -Not -BeNullOrEmpty }
    }
    It 'never turns off a security feature' {
        $text = (Get-ChildItem "$PSScriptRoot/.." -Recurse -Filter *.ps1 | Where-Object Name -NotLike '*.Tests.ps1' | Get-Content -Raw) -join "`n"
        $text += Get-Content "$PSScriptRoot/../install.cmd" -Raw
        $text | Should -Not -Match 'SkipCertificateCheck|ServerCertificateValidationCallback|ExecutionPolicy (Bypass|Unrestricted)|Set-MpPreference|-Profile Any|Set-ExecutionPolicy'
    }
    It 'removes the mark of the internet only from files that were not changed' {
        $folder = Join-Path $TestDrive 'archive'
        $null = New-Item -ItemType Directory $folder
        Set-Content "$folder\good.ps1" 'good'
        Set-Content "$folder\files.sha256" "$((Get-FileHash "$folder\good.ps1").Hash.ToLower())  good.ps1"
        Set-Content "$folder\good.ps1" -Stream Zone.Identifier "[ZoneTransfer]`r`nZoneId=3"
        Set-Content "$folder\foreign.ps1" 'foreign'
        Set-Content "$folder\foreign.ps1" -Stream Zone.Identifier "[ZoneTransfer]`r`nZoneId=3"
        Unblock-Archive $folder
        Get-Item "$folder\good.ps1" -Stream Zone.Identifier -ErrorAction SilentlyContinue | Should -BeNullOrEmpty
        Get-Item "$folder\foreign.ps1" -Stream Zone.Identifier -ErrorAction SilentlyContinue | Should -Not -BeNullOrEmpty
        Set-Content "$folder\good.ps1" 'changed'
        Set-Content "$folder\good.ps1" -Stream Zone.Identifier "[ZoneTransfer]`r`nZoneId=3"
        { Unblock-Archive $folder } | Should -Throw '*good.ps1 was changed*'
    }
}

Describe 'Downloads' {
    BeforeEach { $Setup = New-TestSetup }
    It 'come only from official HTTPS addresses, with a checksum' {
        foreach ($entry in $Setup.Dependencies.mysql, $Setup.Dependencies.vcredist) {
            $entry.url | Should -Match '^https://(cdn\.mysql\.com|download\.visualstudio\.microsoft\.com)/'
            $entry.sha256 | Should -Match '^[0-9a-f]{64}$'
        }
    }
    It 'stops at a wrong checksum and removes the file' {
        Mock Save-WebFile { Set-Content $Path 'something else' }
        { Get-Dependency $Setup mysql } | Should -Throw '*checksum*'
        Join-Path $Setup.TempFolder $Setup.Dependencies.mysql.file | Should -Not -Exist
    }
    It 'accepts the right file' {
        Mock Save-WebFile { Set-Content $Path 'content' -NoNewline }
        $sum = 'ed7002b439e9ac845f22357d822bac1444730fbdb6016d3ec9432297b9ec9f73'
        Get-VerifiedFile $Setup 'file.txt' 'https://example.org/file.txt' $sum | Should -Exist
    }
    It 'names the missing file and its address with -Offline' {
        $Setup.Offline = $TestDrive
        { Get-Dependency $Setup mysql } | Should -Throw '*mysql-*.msi is missing*https://cdn.mysql.com/*'
        Should -Invoke Save-WebFile -Times 0 -Exactly
    }
}

Describe 'Log' {
    It 'contains no secrets' {
        Hide-Secret "ALTER USER 'a' IDENTIFIED BY 'geheim'" | Should -Not -Match 'geheim'
        Hide-Secret 'password = "geheim"' | Should -Not -Match 'geheim'
        Hide-Secret 'A temporary password is generated for root@localhost: geheim' | Should -Not -Match 'geheim'
    }
}

Describe 'Data folder' {
    It 'is open only for administrators and the service, even before the service exists' {
        $folder = Join-Path $TestDrive 'data'
        $null = New-Item -ItemType Directory $folder
        $rules = Get-Acl $folder
        $rules.AddAccessRule((New-Object Security.AccessControl.FileSystemAccessRule((New-Object Security.Principal.SecurityIdentifier 'S-1-5-32-545'), 'Read', 'Allow')))
        Set-Acl $folder $rules
        Test-DataFolder $folder | Should -BeFalse
        Initialize-DataFolder $folder
        Test-DataFolder $folder | Should -BeTrue
    }
}

Describe 'MySQL' {
    BeforeEach {
        $Setup = New-TestSetup
        Mock Test-VisualCRuntime { $true }
        Mock Get-PortOwner { }
        Mock Test-Path { $false } -ParameterFilter { "$Path" -like '*MySQL Server 8.4*' }
        Mock Get-NetTCPConnection { }
        Mock Get-Item { } -ParameterFilter { "$Path" -like '*mysqld.exe' }
    }
    It 'is planned on a new server' {
        Mock Get-MySqlServer { }
        $findings = Test-MySql $Setup
        Get-States $findings | Select-Object -Unique | Should -Be 'Create'
        "$($findings.What)" | Should -BeLike '*MySQL Server 8.4.*MySQL84*'
    }
    It 'uses programs that are there without a service, and says so' {
        Mock Get-MySqlServer { }
        Mock Get-Item { [pscustomobject]@{ VersionInfo = [pscustomobject]@{ ProductVersion = '8.4.13.0' } } } -ParameterFilter { "$Path" -like '*mysqld.exe' }
        $findings = Test-MySql $Setup
        $findings[0].State | Should -Be 'OK'
        "$($findings.What)" | Should -Match '8\.4\.13'
        "$($findings.What)" | Should -Not -Match '8\.4\.11'
    }
    It 'reports a port in use' {
        Mock Get-MySqlServer { }
        Mock Get-PortOwner { 'other' }
        (Test-MySql $Setup).State | Should -Be 'Blocked'
    }
    It 'leaves an existing server alone' {
        Mock Get-MySqlServer { [pscustomobject]@{ Service = 'MySQL80'; Running = $true; Folder = 'C:\MySQL\bin'; Ini = 'C:\MySQL\my.ini'; Port = 3306; Version = '8.0.42' } }
        Mock Get-NetTCPConnection { [pscustomobject]@{ LocalAddress = '0.0.0.0' } }
        Get-States (Test-MySql $Setup) | Should -Be 'OK', 'Note'
        Install-MySql $Setup
        $Setup.Remove = 'Program', 'Database', 'MySql'
        (Uninstall-MySql $Setup).State | Should -Be 'Keep'
        Should -Invoke Invoke-Native -Times 0 -Exactly
        Should -Invoke Invoke-Setup -Times 0 -Exactly
    }
    It 'does not touch the data folder of an earlier server' {
        Mock Get-MySqlServer { }
        Mock Test-Path { $true } -ParameterFilter { "$Path" -like '*MySQL Server 8.4\Data*' }
        (Test-MySql $Setup).State | Should -Be 'Blocked'
    }
    It 'keeps the data if only the service is missing' {
        $Setup.State.created.mysql = @{ service = 'MySQL84'; data = 'x'; msi = $true; complete = $true }
        Mock Get-MySqlServer { }
        Mock Test-Path { $true } -ParameterFilter { "$Path" -like '*MySQL Server 8.4*' }
        Mock Invoke-Tool { }
        Mock New-MySqlService { }
        Mock Remove-Item { }
        Mock Move-Item { }
        Mock Copy-Item { }
        Mock New-Item { }
        Mock Write-TextFile { }
        Mock Get-Item { [pscustomobject]@{ Length = 1 } }
        (Test-MySql $Setup).State | Should -Be 'Change'
        Install-MySql $Setup
        Should -Invoke New-MySqlService -Times 1 -Exactly
        Should -Invoke Remove-Item -Times 0 -Exactly
        Should -Invoke Invoke-Native -Times 0 -Exactly
    }
    It 'is kept if it contains other databases' {
        $Setup.State.created.mysql = @{ service = 'MySQL84'; data = 'x'; msi = $true; complete = $true }
        $Setup.Remove = 'Program', 'Database', 'MySql'
        Mock Get-MySqlServer { [pscustomobject]@{ Service = 'MySQL84'; Running = $true; Version = '8.4.11' } }
        Mock Invoke-MySql { 'mysql', 'sys', 'information_schema', 'performance_schema', 'surrwerk', 'shop' }
        $finding = Uninstall-MySql $Setup
        $finding.State | Should -Be 'Keep'
        $finding.Detail | Should -BeLike '*shop*'
    }
    It 'passes a password with special characters only in a protected file' {
        Mock Invoke-Native { }
        $path = Join-Path $Setup.DataFolder 'options.cnf'
        Write-MySqlOptions $path 'root' 'a"b\c' 3306
        Get-Content $path -Raw | Should -BeLike '*password="a\"b\\c"*'
        Should -Invoke Invoke-Native -Times 1 -Exactly -ParameterFilter { $File -eq 'icacls.exe' -and "$Arguments" -like '*/inheritance:r*' }
    }
}

Describe 'Database' {
    BeforeEach {
        $Setup = New-TestSetup
        $sent = New-Object System.Collections.ArrayList
        Mock Get-MySqlServer { [pscustomobject]@{ Running = $true; Port = 3306 } }
        Mock Invoke-MySql { $null = $sent.Add($Sql) }
    }
    It 'is created with a user that may only use it' {
        Mock Get-ProgramCheck { }
        (Test-Database $Setup).State | Should -Be 'Create'
        Install-Database $Setup
        "$sent" | Should -Match 'GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES ON `surrwerk`\.\* TO'
        "$sent" | Should -Not -Match 'ALL PRIVILEGES|DROP|\*\.\*'
        $Setup.DatabasePassword.Length | Should -BeGreaterThan 30
        (Read-State $Setup.StatePath).created.database.name | Should -Be 'surrwerk'
    }
    It 'is not changed at the second run' {
        Mock Get-ProgramCheck { [pscustomobject]@{ config = ''; database = ''; pending = 0 } }
        (Test-Database $Setup).State | Should -Be 'OK'
        Install-Database $Setup
        $sent.Count | Should -Be 0
    }
    It 'that existed before is not recorded as our own' {
        Mock Get-ProgramCheck { }
        Mock Invoke-MySql { 'surrwerk' }
        Install-Database $Setup
        $Setup.State.created.ContainsKey('database') | Should -BeFalse
    }
    It 'is only backed up if the file is complete' {
        Mock Write-AdminFile { }
        Mock Invoke-Tool { 'secret' }
        Mock Get-Content { '-- half a fi' }
        { Backup-Database $Setup $TestDrive } | Should -Throw '*not complete*'
    }
}

Describe 'Certificate' {
    BeforeEach { $Setup = New-TestSetup }
    It 'is created only if there is none' {
        (Test-Certificate $Setup).State | Should -Be 'Create'
        Mock Read-CertificateFile { [pscustomobject]@{ NotAfter = (Get-Date).AddYears(1); Subject = 'CN=a'; Issuer = 'CN=a' } }
        (Test-Certificate $Setup).State | Should -Be 'OK'
    }
    It 'is renewed shortly before its end, but not one of another authority' {
        Mock Read-CertificateFile { [pscustomobject]@{ NotAfter = (Get-Date).AddDays(10); Subject = 'CN=a'; Issuer = 'CN=a' } }
        (Test-Certificate $Setup).State | Should -Be 'Change'
        Mock Read-CertificateFile { [pscustomobject]@{ NotAfter = (Get-Date).AddDays(10); Subject = 'CN=a'; Issuer = 'CN=CA' } }
        (Test-Certificate $Setup).State | Should -Be 'Note'
    }
    It 'for LDAPS of another authority is never touched' {
        $Setup.Answers.access = 'local'
        $Setup.Answers.directory = 'yes'
        Mock Test-Ldaps { '' }
        Get-States (Test-Certificate $Setup) | Should -Be 'OK'
        $Setup.Remove = 'Program', 'Directory'
        Uninstall-Certificate $Setup | Should -BeNullOrEmpty
    }
}

Describe 'Active Directory' {
    BeforeEach {
        $Setup = New-TestSetup
        $Setup.Answers.directory = 'yes'
        Mock Test-DirectoryModule { $true }
        Mock Get-ADUser { }
        Mock Get-ADGroup { }
        Mock Get-ADOrganizationalUnit { throw 'not found' }
        Mock Get-ADDomain { [pscustomobject]@{ NetBIOSName = 'SURRWERK'; DNSRoot = 'surrwerk.local'; UsersContainer = 'CN=Users,DC=surrwerk,DC=local' } }
        foreach ($name in 'New-ADUser', 'New-ADGroup', 'New-ADOrganizationalUnit', 'Remove-ADUser', 'Remove-ADGroup', 'Remove-ADOrganizationalUnit', 'Set-ADOrganizationalUnit', 'Grant-DirectoryRights') { Mock $name { } }
    }
    It 'is not touched with the simulation' {
        $Setup.Answers.directory = 'simulation'
        Install-ActiveDirectory $Setup
        (Test-ActiveDirectory $Setup).State | Should -Be 'Note'
        Should -Invoke New-ADOrganizationalUnit -Times 0 -Exactly
    }
    It 'gets the OU, the groups and a service account, and all of it is recorded' {
        Get-States (Test-ActiveDirectory $Setup) | Select-Object -Unique | Should -Be 'Create'
        Install-ActiveDirectory $Setup
        Should -Invoke New-ADGroup -Times 6 -Exactly
        Should -Invoke New-ADUser -Times 1 -Exactly
        $created = (Read-State $Setup.StatePath).created
        $created.directoryOu.path | Should -Be 'OU=Surrwerk,DC=surrwerk,DC=local'
        @($created.directoryGroups).Count | Should -Be 6
        $created.serviceAccount.login | Should -Be 'svc-surrwerk'
        Get-Content $Setup.StatePath -Raw | Should -Not -Match 'aA1!'
    }
    It 'keeps groups with members and an OU with accounts' {
        $Setup.Remove = 'Program', 'Directory'
        $Setup.State.created = @{ directoryOu = @{ path = 'OU=Surrwerk,DC=surrwerk,DC=local' }; directoryGroups = @('GG_Office', 'GG_Finance'); serviceAccount = @{ login = 'svc-surrwerk' } }
        Mock Get-ADOrganizationalUnit { 'ou' }
        Mock Get-ADGroup { [pscustomobject]@{ Name = 'GG_Office'; Members = @('CN=Lea') } } -ParameterFilter { "$Filter" -like '*Office*' }
        Mock Get-ADGroup { [pscustomobject]@{ Name = 'GG_Finance'; Members = @() } } -ParameterFilter { "$Filter" -like '*Finance*' }
        Mock Get-ADObject { [pscustomobject]@{ Name = 'Lea'; DistinguishedName = 'CN=Lea,OU=Surrwerk,DC=surrwerk,DC=local' } }
        $left = Uninstall-ActiveDirectory $Setup
        "$($left.What)" | Should -Be 'Group GG_Office OU OU=Surrwerk,DC=surrwerk,DC=local'
        Should -Invoke Remove-ADGroup -Times 1 -Exactly
        Should -Invoke Remove-ADOrganizationalUnit -Times 0 -Exactly
        Should -Invoke Remove-ADUser -Times 0 -Exactly -ParameterFilter { $Identity -like '*Lea*' }
    }
    It 'is not removed if it was not created here' {
        $Setup.Remove = 'Program', 'Directory'
        Uninstall-ActiveDirectory $Setup | Should -BeNullOrEmpty
        Should -Invoke Remove-ADUser -Times 0 -Exactly
    }
}

Describe 'Existing service account' {
    BeforeEach {
        $Setup = New-TestSetup
        $Setup.Answers.directory = 'yes'
        $GivenAnswers = @{}
        $Unattended = $false
        Mock Find-Account { [pscustomobject]@{ SID = 'S-1-5-21-1-2-3-1000' } }
        Mock Test-DirectoryModule { $true }
        Mock Set-ADAccountPassword { }
        Mock New-ADUser { }
        Mock Get-ADGroup { 'group' }
        Mock Get-ADOrganizationalUnit { 'ou' }
        Mock Grant-DirectoryRights { }
    }
    It 'asks again after a wrong password, before anything is changed' {
        $script:answers = @('wrong', 'right')
        Mock Read-Host { $next, $script:answers = $script:answers; ConvertTo-SecureString $next -AsPlainText -Force }
        Mock Test-AccountPassword { (ConvertTo-PlainText $Password) -eq 'right' }
        Read-ServicePassword $Setup
        ConvertTo-PlainText $Setup.Answers.servicePassword | Should -Be 'right'
        Install-ActiveDirectory $Setup
        Should -Invoke Set-ADAccountPassword -Times 0 -Exactly
    }
    It 'refuses a wrong password from the answer file at once' {
        $GivenAnswers = @{ servicePassword = 'wrong' }
        $Unattended = $true
        Mock Test-AccountPassword { $false }
        { Read-ServicePassword $Setup } | Should -Throw '*missing or wrong*'
        Should -Invoke Test-AccountPassword -Times 1 -Exactly
    }
    It 'gets a new password for an empty answer, and the plan says so' {
        Mock Read-Host { New-Object securestring }
        Read-ServicePassword $Setup
        (Test-ActiveDirectory $Setup | Where-Object What -like 'Service account*').State | Should -Be 'Change'
        Install-ActiveDirectory $Setup
        Should -Invoke Set-ADAccountPassword -Times 1 -Exactly
        Should -Invoke New-ADUser -Times 0 -Exactly
        $Setup.Answers.servicePassword.Length | Should -BeGreaterThan 20
        $Setup.State.created.ContainsKey('serviceAccount') | Should -BeFalse
    }
    It 'needs the password if the installer may not change Active Directory' {
        $Setup.Answers.createDirectoryObjects = $false
        Mock Read-Host { New-Object securestring }
        { Read-ServicePassword $Setup } | Should -Throw '*missing or wrong*'
    }
    It 'is reported by Repair, which does not ask' {
        (Test-Configuration $Setup | Where-Object What -like 'Connection*').State | Should -Be 'Blocked'
    }
}

Describe 'Program' {
    BeforeEach {
        $Setup = New-TestSetup
        Mock Test-DataFolder { $true }
        Mock Get-WindowsService { [pscustomobject]@{ PathName = "`"$($Setup.Program)`" --config `"$($Setup.ConfigPath)`""; StartName = 'NT SERVICE\SurrwerkTickets'; StartMode = 'Auto'; State = 'Running' } }
        Mock Get-InstalledProgram { [pscustomobject]@{ DisplayVersion = '0.5.0'; PSChildName = '{1}' } }
        $null = New-Item -ItemType Directory $Setup.ProgramFolder
        Set-Content $Setup.Program 'program' -NoNewline
        Set-Content "$($Setup.ProgramFolder)\files.sha256" "$((Get-FileHash $Setup.Program).Hash.ToLower())  surrwerk-tickets.exe"
        Mock Get-ProgramMsi { 'C:\x.msi' }
        Mock Invoke-Setup { }
        Mock Stop-Service { }
    }
    It 'is in order at the second run' {
        Get-States (Test-Application $Setup) | Select-Object -Unique | Should -Be 'OK'
        Install-Application $Setup
        Should -Invoke Invoke-Setup -Times 0 -Exactly
    }
    It 'is repaired with the same version if a file is damaged' {
        Set-Content $Setup.Program 'changed'
        (Test-Application $Setup)[0].State | Should -Be 'Change'
        Repair-Application $Setup
        Should -Invoke Invoke-Setup -Times 1 -Exactly -ParameterFilter { $Arguments -like '/fa*' }
    }
    It 'reports a service with another account' {
        Mock Get-WindowsService { [pscustomobject]@{ PathName = "`"$($Setup.Program)`" --config `"$($Setup.ConfigPath)`""; StartName = 'LocalSystem'; StartMode = 'Auto'; State = 'Running' } }
        (Test-Application $Setup)[1].Detail | Should -BeLike '*LocalSystem*'
    }
}

Describe 'Firewall' {
    BeforeEach {
        $Setup = New-TestSetup
        Mock New-NetFirewallRule { }
        Mock Get-NetFirewallRule { }
    }
    It 'opens the port only in the domain network' {
        (Test-Firewall $Setup).State | Should -Be 'Create'
        Install-Firewall $Setup
        Should -Invoke New-NetFirewallRule -Times 1 -Exactly -ParameterFilter { "$Profile" -eq 'Domain' -and "$LocalPort" -eq '8443' }
    }
    It 'stays closed if only this server uses the program' {
        $Setup.Answers.access = 'local'
        Test-Firewall $Setup | Should -BeNullOrEmpty
        Install-Firewall $Setup
        Should -Invoke New-NetFirewallRule -Times 0 -Exactly
    }
}

Describe 'Configuration' {
    BeforeEach {
        $Setup = New-TestSetup
        Mock Get-MySqlServer { [pscustomobject]@{ Port = 3307 } }
    }
    It 'takes over everything that is known in a new file' {
        $Setup.DatabasePassword = 'secret'
        $changes = Get-ConfigurationChanges $Setup
        $changes['server.listen'] | Should -Be ':8443'
        $changes['database.port'] | Should -Be '3307'
        $changes['database.password'] | Should -Be '-'
        "$($changes.Values)" | Should -Not -Match 'secret'
    }
    It 'does not change a working file' {
        Set-Content $Setup.ConfigPath 'x'
        Set-Content (Join-Path $Setup.DataFolder 'web.pem') 'x'
        Mock Get-ProgramCheck { [pscustomobject]@{ config = '' } }
        Mock Invoke-Tool { if ("$Arguments" -like '*tls_cert') { Join-Path $Setup.DataFolder 'web.pem' } else { 'other' } }
        (Get-ConfigurationChanges $Setup).Count | Should -Be 0
    }
    It 'reports a damaged file and leaves it alone' {
        Set-Content $Setup.ConfigPath 'x'
        Mock Get-ProgramCheck { [pscustomobject]@{ config = 'line 3 is wrong' } }
        Mock Invoke-Tool { throw 'must not run' }
        (Test-Configuration $Setup)[0].State | Should -Be 'Blocked'
    }
    It 'sends a password with umlauts as ASCII' {
        $password = "p$([char]0xe4)ss"
        $json = ConvertTo-AsciiJson @{ a = $password }
        $json | Should -Not -Match '[^\x00-\x7f]'
        ($json | ConvertFrom-Json).a | Should -Be $password
    }
}

Describe 'install.ps1' {
    BeforeEach {
        $Setup = New-TestSetup
        $GivenAnswers = @{}
        $Unattended = $true
        $WhatIf = $false
        foreach ($module in $Modules) {
            Mock "Install-$module" { }
            Mock "Repair-$module" { }
            Mock "Uninstall-$module" { }
            Mock "Test-$module" { }
        }
        Mock Test-Firewall { New-Finding Firewall Create 'Firewall port 8443' }
        Mock Show-ConfigurationDiff { }
        Mock Initialize-DataFolder { }
        Mock Get-Service { [pscustomobject]@{ Status = 'Running' } }
        Mock Get-WebAddress { 'https://localhost:8443' }
        Mock Wait-WebServer { }
        Mock Restart-Service { }
    }
    It 'changes nothing with -WhatIf' {
        $WhatIf = $true
        Invoke-Changes $Setup 'Install' | Should -BeFalse
        Should -Invoke Install-Firewall -Times 0 -Exactly
        Get-ChildItem $Setup.DataFolder | Should -BeNullOrEmpty
    }
    It 'does nothing if everything is in order' {
        Mock Test-Firewall { New-Finding Firewall OK 'Firewall port 8443' }
        Invoke-Changes $Setup 'Install' | Should -BeTrue
        Should -Invoke Install-Firewall -Times 0 -Exactly
    }
    It 'stops before the first change if something is not possible' {
        Mock Test-MySql { New-Finding MySql Blocked 'Port 3306' 'used by other' }
        { Invoke-Changes $Setup 'Install' } | Should -Throw '*Port 3306*used by other*'
        Should -Invoke Install-Firewall -Times 0 -Exactly
    }
    It 'continues after an interruption and forgets nothing' {
        Mock Install-Certificate { Add-Created $Setup webCertificate @{ thumbprint = 'AB' }; throw 'power failure' }
        { Invoke-Changes $Setup 'Install' } | Should -Throw 'power failure'
        $Setup.State = Read-State $Setup.StatePath
        $Setup.State.created.webCertificate.thumbprint | Should -Be 'AB'
        $Setup.State.answers.port | Should -Be 8443
        Mock Install-Certificate { }
        Invoke-Changes $Setup 'Install' | Should -BeTrue
        Should -Invoke Install-Firewall -Times 1 -Exactly
    }
    It 'keeps passwords out of the state' {
        $Setup.Answers.mysqlRootPassword = ConvertTo-SecureString 'geheim' -AsPlainText -Force
        Save-Answers $Setup
        Get-Content $Setup.StatePath -Raw | Should -Not -Match 'mysqlRootPassword|geheim'
    }
    It 'refuses an answer that is not possible' {
        $GivenAnswers = @{ access = 'everybody' }
        { Read-Answer access 'Who?' 'network' @('network', 'local') } | Should -Throw '*everybody*'
    }
}

Describe 'Uninstalling' {
    BeforeEach {
        $Setup = New-TestSetup
        $LogTarget.Path = ''
        $data = $Setup.DataFolder
        $Setup.State.created = @{
            database = @{ name = 'surrwerk'; user = 'surrwerk_app' }; mysql = @{ service = 'MySQL84'; data = $MySqlData; msi = $true; complete = $true }
            firewall = @{ rule = 'SurrwerkTickets' }; directoryOu = @{ path = 'OU=Surrwerk' }; webCertificate = @{ thumbprint = 'AB' }
        }
        $null = New-Item -ItemType Directory "$data\locales", "$data\logs"
        foreach ($file in 'mysql-root.cnf', 'config.toml', 'config.toml.20270201.bak', 'locales\fr.toml', 'logs\old.log', 'surrwerk.log', 'web.pem', 'web.key', 'README.txt') { Set-Content "$data\$file" 'x' }
        Save-State $Setup
        $Unattended = $true
        $WhatIf = $false
        $GivenAnswers = @{}
        # A small MySQL server that remembers what was deleted, and the order of everything that happens.
        $events = New-Object System.Collections.ArrayList
        $mysql = @{ Databases = @('mysql', 'sys', 'surrwerk'); Tables = @('schema_migrations', 'cases', 'tickets'); Hosts = @('127.0.0.1'); Error = '' }
        Mock Get-MySqlServer { if ($mysql.Databases) { [pscustomobject]@{ Service = 'MySQL84'; Running = $true; Version = '8.4.11'; Port = 3306; Folder = 'x' } } }
        Mock Invoke-MySql {
            if ($mysql.Error) { throw $mysql.Error }
            switch -Wildcard ($Sql) {
                'DROP DATABASE*' { $null = $events.Add('database'); $mysql.Databases = @($mysql.Databases | Where-Object { $_ -ne 'surrwerk' }) }
                'DROP USER*' { $null = $events.Add('user'); $mysql.Hosts = @() }
                '*FROM mysql.user*' { $mysql.Hosts }
                '*information_schema.schemata*' { $mysql.Databases | Where-Object { $_ -eq 'surrwerk' } }
                '*information_schema.tables*' { $mysql.Tables }
                'SHOW DATABASES*' { $mysql.Databases }
                default { throw "not simulated: $Sql" }
            }
        }
        Mock Get-ProgramCheck { [pscustomobject]@{ config = ''; database = ''; pending = 0 } }
        Mock Invoke-Tool { @{ 'database.host' = '127.0.0.1'; 'database.port' = '3306' }["$($Arguments[2])"] }
        Mock Backup-Database { $null = $events.Add('backup'); Join-Path $TestDrive 'backup.sql' }
        Mock Write-AdminFile { }
        Mock Get-Service { [pscustomobject]@{ Name = $ServiceName; Status = 'Running' } }
        Mock Stop-Service { $null = $events.Add('stop') }
        Mock Start-Service { $null = $events.Add('start') }
        Mock Get-WindowsService { }
        Mock Get-ItemProperty { }
        Mock Get-NetFirewallRule { [pscustomobject]@{ Name = 'SurrwerkTickets' } }
        Mock Remove-NetFirewallRule { $null = $events.Add('firewall') }
        Mock Get-InstalledProgram { [pscustomobject]@{ DisplayVersion = '0.5.0'; PSChildName = '{ID}' } }
        Mock Invoke-Setup { $null = $events.Add('program') }
        Mock Remove-StoredCertificate { $null = $events.Add('certificate') }
        Mock Test-DirectoryModule { $false }
        Mock Resolve-BackupFolder { if ($Folder) { $Folder } else { 'D:\Backup' } }
        Mock Remove-Item { } -ParameterFilter { "$Path" -like 'HKLM:*' }
        $FromMsi = $false
        $said = New-Object System.Collections.ArrayList
        Mock Send-ToMsi { $null = $said.Add("$Kind $Text") }
        Mock Copy-Installer { 'C:\copy' }
    }
    It 'keeps all data if nobody can confirm' {
        Invoke-Uninstall $Setup
        $Setup.Remove | Should -Be 'Program', 'Firewall'
        "$events" | Should -Be 'stop firewall program'
        foreach ($file in 'config.toml', 'logs', 'locales', 'web.pem', 'mysql-root.cnf', 'install-state.json') { "$data\$file" | Should -Exist }
    }
    It 'shows only what exists, with the database selected and MySQL not' {
        $components = Get-Components $Setup
        @($components | Where-Object { $_.Default } | ForEach-Object { $_.Name }) | Should -Be 'Program', 'Firewall', 'Database', 'Configuration', 'Files', 'Logs'
        @($components | Where-Object { -not $_.Default } | ForEach-Object { $_.Name }) | Should -Be 'MySql', 'Backups', 'Certificates', 'Directory'
        $Setup.State.created = @{}
        Remove-Item "$data\locales", "$data\logs", "$data\surrwerk.log", "$data\config.toml.20270201.bak" -Recurse
        (Get-Components $Setup).Name | Should -Be 'Program', 'Database', 'Configuration', 'Logs'
    }
    It 'works in the right order: stop, backup, database, user, and the program last' {
        $GivenAnswers = @{ remove = 'Database,Configuration,Logs'; confirmDatabase = 'surrwerk' }
        Invoke-Uninstall $Setup
        "$events" | Should -Be 'stop backup database user firewall program'
        "$data\config.toml" | Should -Not -Exist
        "$data\logs" | Should -Not -Exist
        "$data\surrwerk.log" | Should -Not -Exist
        "$data\locales\fr.toml" | Should -Exist
        # MySQL stays, and so does the only password for it.
        "$data\mysql-root.cnf" | Should -Exist
        (Read-State $Setup.StatePath).created.ContainsKey('mysql') | Should -BeTrue
        (Read-State $Setup.StatePath).created.ContainsKey('database') | Should -BeFalse
    }
    It 'deletes nothing without the exact name of the database' {
        foreach ($name in '', 'Surrwerk', 'other') {
            $GivenAnswers = @{ remove = 'everything'; confirmDatabase = $name }
            { Invoke-Uninstall $Setup } | Should -Throw '*was not confirmed*'
        }
        $GivenAnswers = @{ remove = 'everything' }
        { Invoke-Uninstall $Setup } | Should -Throw '*was not confirmed*'
        $events.Count | Should -Be 0
        $Setup.ConfigPath | Should -Exist
    }
    It 'changes nothing with -WhatIf' {
        $WhatIf = $true
        $GivenAnswers = @{ remove = 'everything' }
        Invoke-Uninstall $Setup
        $events.Count | Should -Be 0
        $Setup.ConfigPath | Should -Exist
    }
    It 'stops before the first deletion if the backup fails, and starts the program again' {
        Mock Backup-Database { throw 'disk full' }
        $GivenAnswers = @{ remove = 'everything'; confirmDatabase = 'surrwerk' }
        { Invoke-Uninstall $Setup } | Should -Throw 'disk full'
        "$events" | Should -Be 'stop start'
        $Setup.ConfigPath | Should -Exist
    }
    It 'removes everything, but no group or OU without the module for Active Directory' {
        $GivenAnswers = @{ remove = 'everything'; confirmDatabase = 'surrwerk'; backup = 'no' }
        Mock Remove-OwnItem { $null = $events.Add('mysqldata') } -ParameterFilter { $Path -like '*MySQL Server*' }
        Invoke-Uninstall $Setup
        "$events" | Should -Be 'stop database user mysqldata mysqldata certificate firewall program'
        # The list stays, because the OU is still there.
        (Get-ChildItem $data).Name | Should -Be 'install-state.json', 'README.txt'
        $Setup.State.created.Remove('directoryOu')
        Invoke-Uninstall $Setup
        $data | Should -Not -Exist
    }
    It 'keeps MySQL with a database of another program, and names it' {
        $mysql.Databases += 'shop'
        $GivenAnswers = @{ remove = 'Database,MySql'; confirmDatabase = 'surrwerk' }
        Invoke-Uninstall $Setup
        $mysql.Databases | Should -Be 'mysql', 'sys', 'shop'
        ($Setup.Kept | Where-Object { $_.Module -eq 'MySql' }).Detail | Should -BeLike '*shop*'
        "$data\mysql-root.cnf" | Should -Exist
    }
    It 'never deletes a database with tables of another program' {
        $mysql.Tables += 'orders'
        $GivenAnswers = @{ remove = 'Database'; confirmDatabase = 'surrwerk' }
        { Invoke-Uninstall $Setup } | Should -Throw '*another program: orders*'
        $mysql.Tables = 'users', 'settings'
        { Invoke-Uninstall $Setup } | Should -Throw '*does not contain the tables*'
        $events.Count | Should -Be 0
    }
    It 'never deletes a database on another server' {
        Mock Invoke-Tool { 'db.surrwerk.local' }
        $GivenAnswers = @{ remove = 'Database'; confirmDatabase = 'surrwerk' }
        { Invoke-Uninstall $Setup } | Should -Throw '*another server*'
        $events.Count | Should -Be 0
    }
    It 'can continue without the database if it cannot be reached' {
        $mysql.Error = "ERROR 2003 (HY000): Can't connect"
        $GivenAnswers = @{ remove = 'everything'; confirmDatabase = 'surrwerk' }
        { Invoke-Uninstall $Setup } | Should -Throw '*connect*'
        $events.Count | Should -Be 0
        $GivenAnswers.databaseProblem = 'continue'
        Invoke-Uninstall $Setup
        $Setup.Remove | Should -Not -Contain 'Database'
        $Setup.Remove | Should -Not -Contain 'MySql'
        "$events" | Should -Not -Match 'database'
    }
    It 'asks once for the password of root if the stored one no longer works' {
        $mysql.Error = 'mysql.exe ended with code 1. ERROR 1045 (28000): Access denied for user'
        $Unattended = $false
        Mock Read-Secret { $mysql.Error = ''; ConvertTo-SecureString 'x' -AsPlainText -Force }
        $GivenAnswers = @{ remove = 'Database'; confirmDatabase = 'surrwerk'; backup = 'no' }
        Invoke-Uninstall $Setup
        Should -Invoke Read-Secret -Times 1 -Exactly
        "$events" | Should -BeLike '*database*'
    }
    It 'notes a failed step, continues, and can finish later' {
        Mock Remove-StoredCertificate { throw 'store is locked' }
        $GivenAnswers = @{ remove = 'Database,Configuration,Certificates'; confirmDatabase = 'surrwerk' }
        Invoke-Uninstall $Setup
        "$($Setup.Failed)" | Should -BeLike '*store is locked*'
        "$events" | Should -BeLike '*firewall program'
        Mock Remove-StoredCertificate { }
        $Setup.State = Read-State $Setup.StatePath
        Invoke-Uninstall $Setup
        $Setup.Failed | Should -BeNullOrEmpty
        "$data\web.key" | Should -Not -Exist
    }
    It 'leaves the program, the service and MySQL to others in the MSI' {
        $FromMsi = $true
        $GivenAnswers = @{ remove = 'Firewall,Database,Configuration,MySql'; confirmDatabase = 'surrwerk'; window = 'yes' }
        Invoke-Uninstall $Setup
        "$events" | Should -Be 'stop backup database user firewall'
        $said | Should -Contain 'continueWith Firewall,Database,Configuration,MySql'
        $said | Should -Contain 'continue C:\copy'
        $said | Should -Contain 'database surrwerk'
        "$said" | Should -BeLike '*kept MySQL Server and its data folder.*'
        "$said" | Should -BeLike '*kept Backup: *backup.sql*'
        # The window needs both for MySQL.
        "$data\mysql-root.cnf" | Should -Exist
        (Read-State $Setup.StatePath).created.ContainsKey('mysql') | Should -BeTrue
    }
    It 'opens no window if nobody sees it, or if nothing is left to do' {
        $FromMsi = $true
        $GivenAnswers = @{ remove = 'Database,MySql' }
        Invoke-Uninstall $Setup
        "$events" | Should -Be 'stop backup database user firewall'
        "$said" | Should -Not -Match 'continue'
    }
    It 'does not let the MSI roll back after the database is gone' {
        $FromMsi = $true
        $ExitCode = 0
        Mock Invoke-MySql { $null = $events.Add('user failed'); throw 'connection lost' } -ParameterFilter { $Sql -like 'DROP USER*' }
        $GivenAnswers = @{ remove = 'Database,Configuration'; window = 'yes' }
        Invoke-Uninstall $Setup
        "$said" | Should -Match 'failed Database: connection lost'
        "$said" | Should -Match 'continue C:\copy'
        $ExitCode | Should -Be 0
    }
    It 'deletes nothing in the MSI if the page has shown another database' {
        $FromMsi = $true
        $GivenAnswers = @{ remove = 'Database'; confirmDatabase = 'old' }
        { Invoke-Uninstall $Setup } | Should -Throw '*was not confirmed*'
        $events.Count | Should -Be 0
    }
    It 'reads the choice of the pages' {
        $code = { param($Text) [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Text)) }
        $answers = Read-MsiChoice "remove=$(& $code 'Database,Logs')", "backup=$(& $code 'no')", "backupPath=$(& $code 'D:\B=1')", "password=$(& $code 'a"b=c')", 'database='
        $answers.remove, $answers.backup, $answers.backupPath, $answers.mysqlRootPassword | Should -Be 'Database,Logs', 'no', 'D:\B=1', 'a"b=c'
        $answers.ContainsKey('confirmDatabase') | Should -BeFalse
        (Read-MsiChoice @()).remove | Should -Be 'keep'
    }
    It 'can keep the firewall rule' {
        $GivenAnswers = @{ remove = 'KeepFirewall,Logs' }
        Invoke-Uninstall $Setup
        "$events" | Should -Be 'stop program'
    }
    It 'knows the same components as the MSI' {
        $code = Get-Content "$PSScriptRoot/../msi/actions/Actions.cs" -Raw
        $names = [regex]::Matches($code, 'new Component\("(\w+)", "(\w+)", "[^"]+", (\w+)\)')
        $components = @(Get-Components $Setup | Where-Object { $_.Name -ne 'Program' })
        @($names | ForEach-Object { $_.Groups[1].Value } | Sort-Object) | Should -Be @($components.Name | Sort-Object)
        foreach ($name in $names) { "$(($components | Where-Object { $_.Name -eq $name.Groups[1].Value }).Default)" | Should -Be $name.Groups[3].Value }
        $pages = Get-Content "$PSScriptRoot/../msi/Uninstall.wxs" -Raw
        foreach ($name in $names) { $pages | Should -Match "Property=`"$($name.Groups[2].Value)`" CheckBoxValue" }
        # An upgrade removes the old version, too. Data may only be removed in a real uninstall.
        [regex]::Matches($pages, 'Action="(PrepareRemoval|RemoveData)" [^>]*UPGRADINGPRODUCTCODE').Count | Should -Be 2
    }
    It 'removes MySQL only together with the database' {
        $GivenAnswers = @{ remove = 'MySql' }
        { Invoke-Uninstall $Setup } | Should -Throw '*Choose Database too*'
        $GivenAnswers = @{ remove = 'Databse' }
        { Invoke-Uninstall $Setup } | Should -Throw "*no component 'Databse'*"
    }
    It 'lets a person switch components in the menu' {
        $script:keys = New-Object System.Collections.Queue
        '4', '7', 'x', '1', '' | ForEach-Object { $script:keys.Enqueue($_) }
        Mock Read-Host { $script:keys.Dequeue() }
        Read-Components @(Get-Components $Setup) | Should -Be 'Program', 'Firewall', 'Database', 'Files', 'Logs', 'MySql'
        '3', '' | ForEach-Object { $script:keys.Enqueue($_) }
        Read-Components @(Get-Components $Setup) | Should -Be 'Program', 'Firewall', 'Configuration', 'Files', 'Logs'
        'k', '' | ForEach-Object { $script:keys.Enqueue($_) }
        Read-Components @(Get-Components $Setup) | Should -Be 'Program', 'Firewall'
        $script:keys.Enqueue('q')
        Read-Components @(Get-Components $Setup) | Should -BeNullOrEmpty
    }
    It 'knows every table of the program' {
        $created = Get-ChildItem "$PSScriptRoot/../../migrations" -Filter *.sql | Get-Content | Select-String '^CREATE TABLE IF NOT EXISTS (\w+)' | ForEach-Object { $_.Matches[0].Groups[1].Value }
        @($created).Count | Should -BeGreaterThan 20
        $created | Where-Object { $OwnTables -notcontains $_ } | Should -BeNullOrEmpty
    }
}

Describe 'Backup folder and removed files' {
    BeforeEach { $Setup = New-TestSetup }
    It 'refuses a backup inside a folder that is removed' {
        foreach ($folder in $Setup.DataFolder, "$($Setup.DataFolder)\deep\backup", $Setup.ProgramFolder, "$MySqlData\x", "$($Setup.DataFolder)\..\$(Split-Path $Setup.DataFolder -Leaf)\x") {
            { Resolve-BackupFolder $Setup $folder } | Should -Throw '*cannot be in*'
        }
        { Resolve-BackupFolder $Setup 'backup' } | Should -Throw '*full path*'
        Resolve-BackupFolder $Setup "$($Setup.DataFolder)-backup" | Should -Be "$($Setup.DataFolder)-backup"
    }
    It 'removes nothing outside its folders' {
        $outside = Join-Path $TestDrive 'outside.txt'
        Set-Content $outside 'x'
        { Remove-OwnItem $Setup $outside } | Should -Throw '*not in a folder*'
        { Remove-OwnItem $Setup "$($Setup.DataFolder)\..\outside.txt" } | Should -Throw '*not in a folder*'
        $outside | Should -Exist
    }
    It 'does not follow links' {
        $target = Join-Path $TestDrive 'target'
        $null = New-Item -ItemType Directory $target, "$($Setup.DataFolder)\logs"
        Set-Content "$target\precious.txt" 'x'
        $null = New-Item -ItemType Junction -Path "$($Setup.DataFolder)\logs\link" -Value $target
        { Remove-OwnItem $Setup "$($Setup.DataFolder)\logs\link\precious.txt" } | Should -Throw '*is a link*'
        Remove-OwnItem $Setup "$($Setup.DataFolder)\logs"
        "$($Setup.DataFolder)\logs" | Should -Not -Exist
        "$target\precious.txt" | Should -Exist
    }
    It 'copies the scripts to a folder that only administrators can change' {
        $folder = Copy-Installer (Split-Path $PSScriptRoot)
        try {
            "$folder\modules\Uninstall.ps1" | Should -Exist
            $rules = (Get-Acl $folder).GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])
            @($rules | ForEach-Object { $_.IdentityReference.Value } | Sort-Object) | Should -Be 'S-1-5-18', 'S-1-5-32-544'
        } finally { Remove-Item -LiteralPath $folder -Recurse -Force }
    }
    It 'takes the parameters as answers' {
        $KeepData, $RemoveAll, $Remove, $ConfirmDatabaseName, $BackupPath, $SkipBackup = $false, $false, @('Database', 'Logs'), 'surrwerk', 'D:\Backup', $false
        $answers = @{}
        Add-UninstallAnswers $answers
        "$($answers.remove)" | Should -Be 'Database Logs'
        $answers.confirmDatabase, $answers.backup, $answers.backupPath | Should -Be 'surrwerk', 'yes', 'D:\Backup'
        $KeepData = $true
        { Add-UninstallAnswers @{} } | Should -Throw '*only one*'
    }
}
