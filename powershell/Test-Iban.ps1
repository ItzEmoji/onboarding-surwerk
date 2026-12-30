#Requires -Version 7.0

# This file only contains the function. New-Onboarding.ps1 loads it with a dot:
#   . ./Test-Iban.ps1
# internal/iban/iban.go contains the same check for the server. Both are tested
# with the numbers in testdata/ibans.json.

function Test-Iban {
    <#
    .SYNOPSIS
        Checks an IBAN mathematically.
    .DESCRIPTION
        It checks the characters, the length for the country and the checksum according to ISO 13616 (modulo 97).
        A passed check only means that the number is well formed. Only the bank knows whether the account exists.
    .PARAMETER Iban
        The number, with or without spaces.
    .OUTPUTS
        An object with Valid (true or false) and Reason (if invalid).
    .EXAMPLE
        . ./Test-Iban.ps1
        Test-Iban 'CH93 0076 2011 6238 5295 7'
    .EXAMPLE
        if (-not (Test-Iban $number).Valid) { Write-Warning 'Please check' }
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, Position = 0)]
        [AllowEmptyString()]
        [string] $Iban
    )

    # Total length per country from the IBAN registry.
    $lengths = @{
        AD = 24; AE = 23; AL = 28; AT = 20; AZ = 28; BA = 20; BE = 16; BG = 22; BH = 22; BI = 27
        BR = 29; BY = 28; CH = 21; CR = 22; CY = 28; CZ = 24; DE = 22; DJ = 27; DK = 18; DO = 28
        EE = 20; EG = 29; ES = 24; FI = 18; FK = 18; FO = 18; FR = 27; GB = 22; GE = 22; GI = 23
        GL = 18; GR = 27; GT = 28; HN = 28; HR = 21; HU = 28; IE = 22; IL = 23; IQ = 23; IS = 26
        IT = 27; JO = 30; KW = 30; KZ = 20; LB = 28; LC = 32; LI = 21; LT = 20; LU = 20; LV = 21
        LY = 25; MC = 27; MD = 24; ME = 22; MK = 19; MN = 20; MR = 27; MT = 31; MU = 30; NI = 28
        NL = 18; NO = 15; OM = 23; PK = 24; PL = 28; PS = 29; PT = 25; QA = 29; RO = 24; RS = 22
        RU = 33; SA = 24; SC = 31; SD = 18; SE = 24; SI = 19; SK = 24; SM = 27; SO = 23; ST = 25
        SV = 28; TL = 23; TN = 24; TR = 26; UA = 29; VA = 22; VG = 24; XK = 20; YE = 30
    }

    $number = ($Iban -replace '\s').ToUpperInvariant()
    $country = if ($number.Length -ge 2) { $number.Substring(0, 2) }

    $reason = if ($number -eq '') {
        'The IBAN is missing'
    } elseif ($number -cnotmatch '^[A-Z0-9]+$') {
        'The IBAN contains invalid characters'
    } elseif ($number -cnotmatch '^..[0-9]{2}') {
        'The IBAN must start with a country code and two check digits'
    } elseif (-not $lengths.ContainsKey($country)) {
        'The country code of the IBAN is unknown'
    } elseif ($number.Length -ne $lengths[$country]) {
        "The IBAN must have exactly $($lengths[$country]) characters for $country, but has $($number.Length)"
    } else {
        # Move the first four characters to the end, read letters as numbers
        # (A = 10, Z = 35) and calculate the rest of a division by 97.
        $rest = 0
        foreach ($char in ($number.Substring(4) + $number.Substring(0, 4)).ToCharArray()) {
            $rest = if ([char]::IsDigit($char)) {
                ($rest * 10 + [int]$char - [int][char]'0') % 97
            } else {
                ($rest * 100 + [int]$char - [int][char]'A' + 10) % 97
            }
        }
        if ($rest -ne 1) { 'The checksum of the IBAN is wrong' }
    }

    [pscustomobject]@{ Valid = -not $reason; Reason = $reason }
}
