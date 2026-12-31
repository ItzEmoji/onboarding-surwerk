<#
.SYNOPSIS
    Builds two versions of a release for the tests, in releases\0.0.1 and releases\0.0.2.
#>
$ErrorActionPreference = 'Stop'
function Invoke-Checked { & $args[0] $args[1..99]; if ($LASTEXITCODE) { throw "$args ended with $LASTEXITCODE" } }
Set-Location "$PSScriptRoot\..\.."
foreach ($version in '0.0.1', '0.0.2') {
    $env:SURRWERK_VERSION = "v$version"
    Invoke-Checked go run ./tools/dist
    Invoke-Checked dotnet build installer/msi -c Release "-p:MsiVersion=$version"
    Invoke-Checked go run ./tools/dist checksums
    $null = New-Item -ItemType Directory -Force "releases\$version"
    Move-Item out\* "releases\$version"
}
# Higher than every released version, for the upgrade from one of them.
Invoke-Checked dotnet build installer/msi -c Release --no-incremental "-p:MsiVersion=99.0.0"
$null = New-Item -ItemType Directory -Force releases\99.0.0
Move-Item out\*.msi releases\99.0.0
Get-ChildItem releases -Recurse -File | Select-Object FullName, Length | Format-Table -AutoSize
