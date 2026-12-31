# The program: MSI, folder permissions and service.

# The MSI has two entries: the one of Windows, whose name is the product code, and the visible one from Package.wxs.
function Get-InstalledProgram {
    Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' |
        Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'Surrwerk Tickets' -and $_.PSChildName -like '{*}' } | Select-Object -First 1
}

# The MSI of a version: from the release that was just downloaded, the offline folder, or the release page.
function Get-ProgramMsi($Setup, [string] $Version) {
    $file = "SurrwerkTickets-$Version.msi"
    foreach ($folder in $Setup.ReleaseFolder, $Setup.Offline) {
        if ($folder -and (Test-Path (Join-Path $folder $file)) -and (Test-Path (Join-Path $folder 'SHA256SUMS'))) {
            $path = Join-Path $folder $file
            if (-not (Test-Checksum $path (Read-ChecksumFile (Join-Path $folder 'SHA256SUMS'))[$file])) { throw "The checksum of $file is wrong. The file was not used." }
            return (Resolve-Path $path).ProviderPath
        }
    }
    if ($Setup.Offline) { throw "$file and SHA256SUMS are missing in $($Setup.Offline)." }
    $address = "$($Setup.Dependencies.releases)/download/v$Version"
    $sums = Join-Path $Setup.TempFolder 'SHA256SUMS'
    Save-WebFile "$address/SHA256SUMS" $sums
    Get-VerifiedFile $Setup $file "$address/$file" (Read-ChecksumFile $sums)[$file]
}

# files.sha256 lists every file of the program folder.
function Get-DamagedFiles($Setup) {
    $list = Join-Path $Setup.ProgramFolder 'files.sha256'
    if (-not (Test-Path -LiteralPath $list)) { return 'files.sha256' }
    $sums = Read-ChecksumFile $list
    foreach ($file in $sums.Keys) {
        $path = Join-Path $Setup.ProgramFolder $file
        if (-not (Test-Path -LiteralPath $path) -or -not (Test-Checksum $path $sums[$file])) { $file }
    }
}

function Test-ServiceSettings($Setup) {
    $service = Get-WindowsService $ServiceName
    if (-not $service) { return 'is missing' }
    if ($service.PathName -ne "`"$($Setup.Program)`" --config `"$($Setup.ConfigPath)`"") { return 'starts another program' }
    if ($service.StartName -ne $ServiceAccount) { return "uses the account $($service.StartName)" }
    if ($service.StartMode -ne 'Auto') { return 'does not start automatically' }
}

function Test-Application($Setup) {
    $installed = Get-InstalledProgram
    $wanted = $Setup.Version
    if (-not $installed) {
        New-Finding Application Create "Surrwerk Tickets $wanted" $Setup.ProgramFolder
        if (Get-WindowsService $ServiceName) { New-Finding Application Change "Windows service $ServiceName" 'replace the one of the earlier scripts' }
        else { New-Finding Application Create "Windows service $ServiceName" 'own account without administrator rights' }
    } else {
        $version = $installed.DisplayVersion
        if ($Setup.Action -eq 'Update' -and [version] $wanted -gt [version] $version) { New-Finding Application Change "Surrwerk Tickets $version" "update to $wanted" }
        else {
            $damaged = @(Get-DamagedFiles $Setup)
            if ($damaged) { New-Finding Application Change "Surrwerk Tickets $version" "missing or damaged files ($($damaged.Count)): $(($damaged | Select-Object -First 3) -join ', ')" }
            else { New-Finding Application OK "Surrwerk Tickets $version" }
            $problem = Test-ServiceSettings $Setup
            if ($problem) { New-Finding Application Change "Windows service $ServiceName" $problem }
            elseif ((Get-WindowsService $ServiceName).State -ne 'Running') { New-Finding Application Change "Windows service $ServiceName" 'start it' }
            else { New-Finding Application OK "Windows service $ServiceName" 'running' }
        }
    }
    if (-not (Test-Path -LiteralPath $Setup.DataFolder)) { New-Finding Application Create $Setup.DataFolder 'access only for administrators and the service' }
    elseif (-not (Test-DataFolder $Setup.DataFolder)) { New-Finding Application Change "Permissions of $($Setup.DataFolder)" 'access only for administrators and the service' }
}

function Install-Application($Setup) {
    if (-not (Test-DataFolder $Setup.DataFolder)) { Invoke-Step "Protect $($Setup.DataFolder)" { Initialize-DataFolder $Setup.DataFolder } }
    $installed = Get-InstalledProgram
    if (-not $installed -or ($Setup.Action -eq 'Update' -and [version] $Setup.Version -gt [version] $installed.DisplayVersion)) {
        Invoke-Step "Install Surrwerk Tickets $($Setup.Version)" {
            $msi = Get-ProgramMsi $Setup $Setup.Version
            if (-not $installed -and (Get-WindowsService $ServiceName)) {
                Stop-Service $ServiceName
                Invoke-Native sc.exe @('delete', $ServiceName)
            }
            Invoke-Setup msiexec.exe "/i `"$msi`" /qn /norestart INSTALLFOLDER=`"$($Setup.ProgramFolder)`""
            Add-Created $Setup program @{ version = $Setup.Version }
        }
        return
    }
    if (@(Get-DamagedFiles $Setup).Count -or -not (Get-WindowsService $ServiceName)) {
        Invoke-Step "Repair Surrwerk Tickets $($installed.DisplayVersion)" {
            $msi = Get-ProgramMsi $Setup $installed.DisplayVersion
            Stop-Service $ServiceName -ErrorAction SilentlyContinue
            # "v" replaces the copy that Windows keeps, because the folder of the first installation is gone.
            Invoke-Setup msiexec.exe "/fav `"$msi`" /qn /norestart"
        }
    }
    if (Test-ServiceSettings $Setup) {
        Invoke-Step "Correct the service $ServiceName" {
            Set-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Services\$ServiceName" ImagePath "`"$($Setup.Program)`" --config `"$($Setup.ConfigPath)`""
            Invoke-Native sc.exe @('config', $ServiceName, 'start=', 'delayed-auto', 'obj=', $ServiceAccount)
            $Setup.NeedsRestart = $true
        }
    }
}

function Repair-Application($Setup) { Install-Application $Setup }

function Uninstall-Application($Setup, [switch] $Preview) {
    $installed = Get-InstalledProgram
    if (-not $installed -or $FromMsi) { return } # the MSI is just removing it
    if ($Preview) { return New-Finding Application Remove "Surrwerk Tickets $($installed.DisplayVersion) and its service" }
    Invoke-Step 'Remove the program and its service' {
        Invoke-Setup msiexec.exe "/x $($installed.PSChildName) /qn /norestart STARTEDBYSCRIPT=1"
        Remove-Created $Setup program
    }
}
