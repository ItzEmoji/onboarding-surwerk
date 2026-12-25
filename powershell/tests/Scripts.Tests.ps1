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

    # Builds the error that Invoke-RestMethod throws when the server refuses.
    function New-ApiError([string] $Message) {
        $record = [Management.Automation.ErrorRecord]::new([Exception]::new('Response status code does not indicate success'), 'Api', 'NotSpecified', $null)
        $record.ErrorDetails = [Management.Automation.ErrorDetails]::new((@{ error = @{ code = 'invalid'; message = $Message } } | ConvertTo-Json))
        $record
    }

    $person = @{
        FirstName = 'Lea'; LastName = 'Müller'; EntryDate = '2027-02-01'; Function = 'Sachbearbeiterin'; Department = 'Finanzen'
        Supervisor = 'hans.meier'; Workload = '80'; Location = 'Hauptsitz'; Iban = 'CH9300762011623852957'
    }
}

Describe 'Test-Iban' {
    It 'gives the same result as the server: <Why>' -TestCases $ibans {
        (Test-Iban $Iban).Valid | Should -Be $Valid
    }
    It 'explains the problem without repeating the number' {
        $result = Test-Iban 'CH9300762011623852958'
        $result.Reason | Should -BeLike '*Prüfsumme*'
        $result.Reason | Should -Not -BeLike '*0076*'
    }
}

Describe 'New-Onboarding.ps1' {
    BeforeEach {
        Mock Invoke-RestMethod { [pscustomobject]@{ caseNumber = 'EIN-2027-0001'; url = 'http://localhost:8080/vorgaenge/EIN-2027-0001'; warnings = @() } }
    }

    It 'sends the master data once and returns number and link' {
        $case = & "$folder/New-Onboarding.ps1" @person -WarningVariable warnings
        $case.CaseNumber | Should -Be 'EIN-2027-0001'
        $case.Url | Should -Be 'http://localhost:8080/vorgaenge/EIN-2027-0001'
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
        "$warnings" | Should -BeLike '*Prüfsumme*'
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly
    }
    It 'sends nothing with -WhatIf' {
        $null = & "$folder/New-Onboarding.ps1" @person -WhatIf
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
    }
    It 'shows the message of the server and ends with an error' {
        Mock Invoke-RestMethod { throw (New-ApiError 'Für Lea Müller läuft bereits der Vorgang EIN-2027-0001') }
        $null = & "$folder/New-Onboarding.ps1" @person -ErrorVariable problems 2>$null
        $LASTEXITCODE | Should -Be 1
        "$problems" | Should -BeLike '*EIN-2027-0001*'
    }

    Context 'with a CSV file' {
        It 'starts one case per row and names the row with a problem (separator <Separator>)' -TestCases @{ Separator = ';' }, @{ Separator = ',' } {
            $csv = Join-Path $TestDrive 'eintritte.csv'
            'FirstName;LastName;EntryDate;Iban', 'Jürg;Zürcher;2027-03-01;CH9300762011623852957', 'Mia;Falsch;2027-03-01;CH93' |
                ForEach-Object { $_ -replace ';', $Separator } | Set-Content $csv
            $cases = & "$folder/New-Onboarding.ps1" -CsvPath $csv -WarningVariable warnings -WarningAction SilentlyContinue
            $cases.Name | Should -Be 'Jürg Zürcher', 'Mia Falsch'
            $warnings.Count | Should -Be 1
            "$warnings" | Should -BeLike 'Zeile 3 (Mia Falsch)*'
            Should -Invoke Invoke-RestMethod -Times 2 -Exactly
        }
        It 'continues after a rejected row' {
            Mock Invoke-RestMethod { throw (New-ApiError 'Pensum') } -ParameterFilter { $Body -like '*Tom*' }
            $csv = Join-Path $TestDrive 'eintritte.csv'
            'FirstName,LastName,Iban', 'Tom,Test,CH9300762011623852957', 'Lea,Test,CH9300762011623852957' | Set-Content $csv
            $cases = & "$folder/New-Onboarding.ps1" -CsvPath $csv -ErrorVariable problems 2>$null
            @($cases).Count | Should -Be 1
            "$problems" | Should -BeLike '*Zeile 2 (Tom Test): Pensum*'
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
        Mock Invoke-RestMethod { [pscustomobject]@{ caseNumber = 'AUS-2027-0001'; url = 'http://localhost:8080/vorgaenge/AUS-2027-0001'; warnings = @() } }
    }

    It 'sends <Person> as <Field>' -TestCases @(
        @{ Person = '10042'; Field = 'personnelNumber' }
        @{ Person = 'lea.mueller'; Field = 'login' }
    ) {
        $case = & "$folder/Start-Offboarding.ps1" $Person 2027-06-30 2027-06-25 -BaseUrl 'http://server:9000'
        $case.CaseNumber | Should -Be 'AUS-2027-0001'
        Should -Invoke Invoke-RestMethod -Times 1 -Exactly -ParameterFilter {
            $sent = $Body | ConvertFrom-Json
            $Uri -eq 'http://server:9000/api/v1/offboardings' -and $sent.$Field -eq $Person -and
            $sent.exitDate -eq '2027-06-30' -and $sent.lastWorkDay -eq '2027-06-25'
        }
    }
    It 'sends nothing with -WhatIf' {
        $null = & "$folder/Start-Offboarding.ps1" 10042 2027-06-30 2027-06-25 -WhatIf
        Should -Invoke Invoke-RestMethod -Times 0 -Exactly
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
        $help = if ($Name -eq 'Test-Iban.ps1') { Get-Help Test-Iban } else { Get-Help $Path }
        $help.Synopsis | Should -Not -BeNullOrEmpty
        $help.examples.example | Should -Not -BeNullOrEmpty
    }
}
