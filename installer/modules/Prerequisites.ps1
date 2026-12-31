# Checks Windows itself. It changes nothing, so three of the four functions have nothing to do.

function Test-Prerequisites($Setup) {
    $os = Get-CimInstance Win32_OperatingSystem
    $build = [int] $os.BuildNumber
    if ($build -lt 17763) { New-Finding Prerequisites Blocked $os.Caption 'Windows Server 2019 or later is needed, 2025 is recommended' }
    elseif ($os.Caption -match 'Server 2025') { New-Finding Prerequisites OK $os.Caption }
    else { New-Finding Prerequisites Note $os.Caption 'the installer is made for Windows Server 2025' }

    $drive = (Split-Path $env:ProgramFiles -Qualifier)
    $free = [math]::Round((Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='$drive'").FreeSpace / 1GB, 1)
    if ($free -lt 3) { New-Finding Prerequisites Blocked "Disk space on $drive" "$free GB free, 3 GB needed" }
    else { New-Finding Prerequisites OK "Disk space on $drive" "$free GB free" }

    $pending = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending',
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired' | Where-Object { Test-Path $_ }
    if ($pending) { New-Finding Prerequisites Note 'Windows waits for a restart' 'restart the server first if a step fails' }

    if ($Setup.Answers.port) {
        $owner = Get-PortOwner $Setup.Answers.port
        if ($owner -and $owner -ne 'surrwerk-tickets') { New-Finding Prerequisites Blocked "Port $($Setup.Answers.port)" "used by $owner" }
    }
}

function Install-Prerequisites($Setup) { }

function Repair-Prerequisites($Setup) { }

function Uninstall-Prerequisites($Setup, [switch] $Preview) { }
