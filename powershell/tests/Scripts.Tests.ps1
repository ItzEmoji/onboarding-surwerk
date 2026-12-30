#Requires -Version 7.0
#Requires -Modules @{ ModuleName = 'Pester'; ModuleVersion = '5.0.0' }

# Start in the root of the repository: Invoke-Pester powershell/tests

BeforeDiscovery {
    $ibans = Get-Content "$PSScriptRoot/../../testdata/ibans.json" -Raw | ConvertFrom-Json |
        ForEach-Object { @{ Iban = $_.iban; Valid = $_.valid; Why = $_.why } }
    $scripts = Get-ChildItem "$PSScriptRoot/.." -Recurse -Filter *.ps1 | Where-Object Name -NotLike '*.Tests.ps1' |
        ForEach-Object { @{ Name = $_.Name; Path = $_.FullName } }
}

BeforeAll {
    $folder = Resolve-Path "$PSScriptRoot/.."
    . "$folder/Test-Iban.ps1"
    $token = ConvertTo-SecureString 'swt_test' -AsPlainText -Force
    $env:SURRWERK_API_TOKEN = 'swt_environment'

    # Builds the error that Invoke-RestMethod throws when the server refuses.
    function New-ApiError([string] $Message) {
        $record = [Management.Automation.ErrorRecord]::new([Exception]::new('Response status code does not indicate success'), 'Api', 'NotSpecified', $null)
        $record.ErrorDetails = [Management.Automation.ErrorDetails]::new((@{ error = @{ code = 'invalid'; message = $Message } } | ConvertTo-Json))
        $record
    }

    $person = @{
        FirstName = 'Lea'; LastName = 'Müller'; EntryDate = '2027-02-01'; Function = 'Administrative assistant'; Department = 'Finance'
        Supervisor = 'hans.meier'; Workload = '80'; Location = 'Headquarters'; Iban = 'CH9300762011623852957'
    }
}

Describe 'Test-Iban' {
    It 'gives the same result as the server: <Why>' -TestCases $ibans {
        (Test-Iban $Iban).Valid | Should -Be $Valid
    }
    It 'explains the problem without repeating the number' {
        $result = Test-Iban 'CH9300762011623852958'
        $result.Reason | Should -BeLike '*checksum*'
        $result.Reason | Should -Not -BeLike '*0076*'
    }
}

AfterAll { Remove-Item Env:SURRWERK_API_TOKEN -ErrorAction Ignore }

Describe 'API token' {
    BeforeEach {
        $env:SURRWERK_API_TOKEN = 'swt_environment'
        Mock Invoke-RestMethod { [pscustomobject]@{ caseNumber = 'EIN-2027-0001'; url = 'x'; warnings = @() } }
    }
    It 'comes from the parameter first, then from the environment' {
        $null = & "$folder/New-Onboarding.ps1" @person -Token $token
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter {
            $Authentication -eq 'Bearer' -and [Net.NetworkCredential]::new('', $Token).Password -ceq 'swt_test' -and "$Uri" -notmatch 'swt_'
        }
        $null = & "$folder/New-Onboarding.ps1" @person
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter { [Net.NetworkCredential]::new('', $Token).Password -ceq 'swt_environment' }
    }
    It 'is required, but not with -WhatIf' {
        Remove-Item Env:SURRWERK_API_TOKEN
        $null = & "$folder/New-Onboarding.ps1" @person -ErrorVariable problems 2>$null
        "$problems" | Should -BeLike '*SURRWERK_API_TOKEN*'
        $null = & "$folder/New-Onboarding.ps1" @person -WhatIf -ErrorVariable problems
        $problems | Should -BeNullOrEmpty
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
    It 'does not leave this computer without HTTPS' {
        $null = & "$folder/New-Onboarding.ps1" @person -BaseUrl 'http://server:8080' -ErrorVariable problems 2>$null
        "$problems" | Should -BeLike '*without encryption*'
        "$problems" | Should -Not -BeLike '*swt_*'
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
}

Describe 'New-Onboarding.ps1' {
    BeforeEach {
        Mock Invoke-RestMethod { [pscustomobject]@{ caseNumber = 'EIN-2027-0001'; url = 'http://localhost:8080/cases/EIN-2027-0001'; warnings = @() } }
    }

    It 'sends the master data once and returns number and link' {
        $case = & "$folder/New-Onboarding.ps1" @person -WarningVariable warnings
        $case.CaseNumber | Should -Be 'EIN-2027-0001'
        $case.Url | Should -Be 'http://localhost:8080/cases/EIN-2027-0001'
        $warnings | Should -BeNullOrEmpty
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter {
            $sent = $Body | ConvertFrom-Json
            $Method -eq 'Post' -and $Uri -eq 'http://localhost:8080/api/v1/onboardings' -and
            $ContentType -eq 'application/json; charset=utf-8' -and $sent.lastName -eq 'Müller' -and $sent.workload -eq '80'
        }
    }
    It 'warns about an invalid IBAN and still starts the case' {
        $person.Iban = 'CH9300762011623852958'
        $null = & "$folder/New-Onboarding.ps1" @person -WarningVariable warnings -WarningAction SilentlyContinue
        "$warnings" | Should -BeLike '*checksum*'
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly
    }
    It 'sends nothing with -WhatIf' {
        $null = & "$folder/New-Onboarding.ps1" @person -WhatIf
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
    It 'shows the message of the server and ends with an error' {
        Mock Invoke-RestMethod { throw (New-ApiError 'The case EIN-2027-0001 is already running for Lea Müller') }
        $null = & "$folder/New-Onboarding.ps1" @person -ErrorVariable problems 2>$null
        $LASTEXITCODE | Should -Be 1
        "$problems" | Should -BeLike '*EIN-2027-0001*'
    }

    Context 'with a CSV file' {
        It 'starts one case per row and names the row with a problem (separator <Separator>)' -TestCases @{ Separator = ';' }, @{ Separator = ',' } {
            $csv = Join-Path $TestDrive 'onboardings.csv'
            'FirstName;LastName;EntryDate;Iban', 'Jürg;Zürcher;2027-03-01;CH9300762011623852957', 'Mia;Wrong;2027-03-01;CH93' |
                ForEach-Object { $_ -replace ';', $Separator } | Set-Content $csv
            $cases = & "$folder/New-Onboarding.ps1" -CsvPath $csv -WarningVariable warnings -WarningAction SilentlyContinue
            $cases.Name | Should -Be 'Jürg Zürcher', 'Mia Wrong'
            $warnings.Count | Should -Be 1
            "$warnings" | Should -BeLike 'Row 3 (Mia Wrong)*'
            Should -Invoke Invoke-RestMethod -Times 2 -Exactly
        }
        It 'continues after a rejected row' {
            Mock Invoke-RestMethod { throw (New-ApiError 'Workload') } -ParameterFilter { $Body -like '*Tom*' }
            $csv = Join-Path $TestDrive 'onboardings.csv'
            'FirstName,LastName,Iban', 'Tom,Test,CH9300762011623852957', 'Lea,Test,CH9300762011623852957' | Set-Content $csv
            $cases = & "$folder/New-Onboarding.ps1" -CsvPath $csv -ErrorVariable problems 2>$null
            @($cases).Count | Should -Be 1
            "$problems" | Should -BeLike '*Row 2 (Tom Test): Workload*'
        }
        It 'refuses a file that is not UTF-8' {
            $csv = Join-Path $TestDrive 'ansi.csv'
            [IO.File]::WriteAllBytes($csv, [Text.Encoding]::Latin1.GetBytes("FirstName;LastName`nJürg;Meier"))
            { & "$folder/New-Onboarding.ps1" -CsvPath $csv } | Should -Throw '*UTF-8*'
            Should -Invoke Invoke-RestMethod -Times 0 -Exactly
        }
    }
}

Describe 'Start-Offboarding.ps1' {
    BeforeEach {
        Mock Invoke-RestMethod { [pscustomobject]@{ caseNumber = 'AUS-2027-0001'; url = 'http://localhost:8080/cases/AUS-2027-0001'; warnings = @() } }
    }

    It 'sends <Person> as <Field>' -TestCases @(
        @{ Person = '10042'; Field = 'personnelNumber' }
        @{ Person = 'lea.mueller'; Field = 'login' }
    ) {
        $case = & "$folder/Start-Offboarding.ps1" $Person 2027-06-30 2027-06-25 -BaseUrl 'https://server:9000'
        $case.CaseNumber | Should -Be 'AUS-2027-0001'
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter {
            $sent = $Body | ConvertFrom-Json
            $Uri -eq 'https://server:9000/api/v1/offboardings' -and $sent.$Field -eq $Person -and
            $sent.exitDate -eq '2027-06-30' -and $sent.lastWorkDay -eq '2027-06-25'
        }
    }
    It 'sends nothing with -WhatIf' {
        $null = & "$folder/Start-Offboarding.ps1" 10042 2027-06-30 2027-06-25 -WhatIf
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
}

Describe 'New-WebCertificate' {
    BeforeEach {
        $config = Join-Path $TestDrive 'config.toml'
        Copy-Item "$folder/../config.example.toml" $config -Force
        Remove-Item "$TestDrive/web.*" -ErrorAction Ignore
    }
    It 'creates a matching certificate and key and switches HTTPS on' {
        $null = & "$folder/setup/New-WebCertificate.ps1" -ConfigPath $config -DnsName srv01.surrwerk.local, SRV01
        $certificate = [Security.Cryptography.X509Certificates.X509Certificate2]::new("$TestDrive/web.pem")
        $names = ($certificate.Extensions | Where-Object { $_.Oid.Value -eq '2.5.29.17' }).Format($false)
        $names | Should -Match 'srv01\.surrwerk\.local'
        $names | Should -MatchExactly 'srv01$'
        $key = [Security.Cryptography.RSA]::Create()
        $base64 = (Get-Content "$TestDrive/web.key" | Where-Object { $_ -notlike '-----*' }) -join ''
        $key.ImportPkcs8PrivateKey([Convert]::FromBase64String($base64), [ref]0)
        $key.ExportRSAPublicKey() | Should -Be $certificate.GetPublicKey()
        $text = Get-Content $config -Raw
        $text | Should -Match '(?m)^listen = ":8443"'
        $text | Should -Match '(?m)^tls_cert = .+web\.pem'
        $text | Should -Match '(?m)^name = "surrwerk"'
    }
    It 'keeps an existing certificate and changes nothing with -WhatIf' {
        $before = Get-Content $config -Raw
        $null = & "$folder/setup/New-WebCertificate.ps1" -ConfigPath $config -WhatIf
        "$TestDrive/web.pem" | Should -Not -Exist
        Get-Content $config -Raw | Should -Be $before
        'mine' | Set-Content "$TestDrive/web.pem"
        $null = & "$folder/setup/New-WebCertificate.ps1" -ConfigPath $config
        Get-Content "$TestDrive/web.pem" | Should -Be 'mine'
    }
}

Describe 'Import-FormsRequests.ps1' {
    BeforeAll {
        # The module of Microsoft is not needed for the tests.
        function global:Connect-MgGraph { param($TenantId, $ClientId, $Certificate, $ContextScope, [switch] $NoWelcome) }
        function global:Invoke-MgGraphRequest { param($Uri, $Method, $Headers, $OutputType, $Body, $ContentType) }
        $import = @{ TenantId = [guid]::Empty; ClientId = [guid]::Empty; CertificateThumbprint = 'AB'; SiteId = 'site'; BaseUrl = 'https://server' }
        $lea = @{ Status = 'New'; RequestType = 'Onboarding'; FirstName = 'Lea'; LastName = 'Müller'; EntryDate = '2027-02-01'; Workload = '80'; Supervisor = 'hans.meier'; JobFunction = 'Clerk' }

        function New-HttpError([int] $Status, $Problem) {
            $response = [Net.Http.HttpResponseMessage]::new($Status)
            $exception = [Microsoft.PowerShell.Commands.HttpResponseException]::new('refused', $response)
            $record = [Management.Automation.ErrorRecord]::new($exception, 'Api', 'NotSpecified', $null)
            $record.ErrorDetails = [Management.Automation.ErrorDetails]::new((@{ error = $Problem } | ConvertTo-Json))
            $record
        }
    }
    AfterAll { Remove-Item Function:\Connect-MgGraph, Function:\Invoke-MgGraphRequest -ErrorAction Ignore }
    BeforeEach {
        $script:written = [Collections.Generic.List[object]]::new()
        $script:listed = @(@{ id = '1'; eTag = '"a,1"'; fields = $lea })
        Mock Get-Item { 'certificate' } -ParameterFilter { "$Path" -like 'Cert:*' }
        Mock Connect-MgGraph { }
        Mock Invoke-MgGraphRequest {
            if ($Method -eq 'PATCH') { $written.Add(@{ Uri = $Uri; Headers = $Headers; Body = $Body | ConvertFrom-Json -AsHashtable }); return '{}' }
            $status = "$Uri" -replace "^.*eq%20'(\w+)'$", '$1'
            @{ value = @($listed | Where-Object { $_.fields.Status -eq $status }) } | ConvertTo-Json -Depth 5
        }
        Mock Invoke-RestMethod { [pscustomobject]@{ caseNumber = 'EIN-2027-0001'; url = 'x'; warnings = @('HR must confirm.') } }
    }
    It 'claims an entry, starts the case and stores its number' {
        $result = & "$folder/Import-FormsRequests.ps1" @import
        $result.CaseNumber | Should -Be 'EIN-2027-0001'
        $written.Count | Should -Be 2
        $written[0].Body.Status | Should -Be 'Sending'
        $written[0].Headers['If-Match'] | Should -Be '"a,1"'
        $written[1].Uri | Should -Be 'v1.0/sites/site/lists/HR%20requests/items/1/fields'
        $written[1].Body.Status | Should -Be 'Done'
        $written[1].Body.CaseNumber | Should -Be 'EIN-2027-0001'
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter {
            $sent = $Body | ConvertFrom-Json
            "$Uri" -eq 'https://server/api/v1/onboardings' -and $sent.lastName -eq 'Müller' -and $sent.function -eq 'Clerk' -and $sent.entryDate -eq '2027-02-01'
        }
    }
    It 'continues an interrupted entry and stores the existing case number' {
        $listed[0].fields = $lea + @{}
        $listed[0].fields.Status = 'Sending'
        Mock Invoke-RestMethod { throw (New-HttpError 409 @{ code = 'conflict'; message = 'Already running'; caseNumber = 'EIN-2027-0007' }) }
        $null = & "$folder/Import-FormsRequests.ps1" @import
        $written[-1].Body.Status | Should -Be 'Exists'
        $written[-1].Body.CaseNumber | Should -Be 'EIN-2027-0007'
    }
    It 'leaves an entry alone that somebody has just changed' {
        Mock Invoke-MgGraphRequest { throw 'Precondition Failed' } -ParameterFilter { $Method -eq 'PATCH' }
        $null = & "$folder/Import-FormsRequests.ps1" @import -WarningAction SilentlyContinue
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
    It 'stores a readable error and continues with the next entry' {
        $script:listed += @{ id = '2'; eTag = 'b'; fields = @{ Status = 'New'; RequestType = 'Offboarding'; Login = 'lea.mueller'; ExitDate = '2027-06-30'; LastWorkDay = '2027-06-25' } }
        Mock Invoke-RestMethod { throw (New-HttpError 422 @{ code = 'invalid'; message = 'Unknown department' }) } -ParameterFilter { "$Uri" -like '*onboardings' }
        $null = & "$folder/Import-FormsRequests.ps1" @import
        $written[1].Body.Status | Should -Be 'Error'
        $written[1].Body.Result | Should -Be 'Unknown department'
        $written[3].Body.Status | Should -Be 'Done'
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter { "$Uri" -like '*offboardings' -and ($Body | ConvertFrom-Json).login -eq 'lea.mueller' }
    }
    It 'stops and lets the entries wait if the ticket system answers <Status>' -TestCases @{ Status = 401 }, @{ Status = 403 }, @{ Status = 503 } {
        $script:listed += @{ id = '2'; eTag = 'b'; fields = $lea }
        Mock Invoke-RestMethod { throw (New-HttpError $Status @{ code = 'x'; message = 'Not now' }) }
        $null = & "$folder/Import-FormsRequests.ps1" @import 2>$null
        $LASTEXITCODE | Should -Be 1
        $written.Count | Should -Be 2
        $written[1].Body.Status | Should -Be 'New'
    }
    It 'stops with a message if Microsoft Graph cannot be reached' {
        Mock Connect-MgGraph { throw 'No such host is known' }
        $null = & "$folder/Import-FormsRequests.ps1" @import -ErrorVariable problems 2>$null
        $LASTEXITCODE | Should -Be 1
        "$problems" | Should -BeLike '*next run tries again*No such host*'
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
    It 'changes nothing with -WhatIf' {
        $null = & "$folder/Import-FormsRequests.ps1" @import -WhatIf
        $written.Count | Should -Be 0
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
    It 'keeps the token encrypted and uses it' {
        Mock Read-Host { $token }
        $file = Join-Path $TestDrive 'token.bin'
        & "$folder/Import-FormsRequests.ps1" -SaveToken -TokenPath $file -Account ([Security.Principal.WindowsIdentity]::GetCurrent().Name)
        [Text.Encoding]::UTF8.GetString([IO.File]::ReadAllBytes($file)) | Should -Not -BeLike '*swt_*'
        (Get-Acl $file).Access.Count | Should -Be 3
        $null = & "$folder/Import-FormsRequests.ps1" @import -TokenPath $file
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter { [Net.NetworkCredential]::new('', $Token).Password -ceq 'swt_test' }
    }
}

Describe 'All scripts' {
    It '<Name> has no syntax error and needs PowerShell 7.0, not a later version' -TestCases $scripts {
        $problems = $null
        $syntax = [Management.Automation.Language.Parser]::ParseFile($Path, [ref]$null, [ref]$problems)
        $problems | Should -BeNullOrEmpty
        $syntax.ScriptRequirements.RequiredPSVersion | Should -Be ([version]'7.0')
    }
    It '<Name> has help with an example' -TestCases $scripts {
        $help = if ($Name -in 'Test-Iban.ps1', 'Invoke-TicketApi.ps1') { . $Path; Get-Help $Name.Replace('.ps1', '') } else { Get-Help $Path }
        $help.Synopsis | Should -Not -BeNullOrEmpty
        $help.examples.example | Should -Not -BeNullOrEmpty
    }
}
