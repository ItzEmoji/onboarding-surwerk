# Helpers for all modules of the installer. Everything here runs in Windows PowerShell 5.1 and in PowerShell 7,
# so there is no ?:, no ?? and no utf8NoBOM. ASCII only: 5.1 reads files without a byte order mark as ANSI.

$ServiceName = 'SurrwerkTickets'
$ServiceAccount = "NT SERVICE\$ServiceName"
# The fixed ID of the service account ("sc.exe showsid SurrwerkTickets"). It works before the service exists.
$ServiceSid = 'S-1-5-80-614654774-774272703-1077987199-3818764122-1348022839'

# --- Findings: what a module has found, and what it would do about it -------------------------------------------------

# State: OK, Create, Change, Remove, Keep, Note (nothing happens), Blocked (the installer cannot continue)
function New-Finding([string] $Module, [string] $State, [string] $What, [string] $Detail) {
    [pscustomobject]@{ Module = $Module; State = $State; What = $What; Detail = $Detail }
}

$FindingLook = @{
    OK = '=', 'Unchanged', 'Gray'; Create = '+', 'Create', 'Green'; Change = '~', 'Change', 'Yellow'; Remove = '-', 'Remove', 'Red'
    Keep = '=', 'Keep', 'Gray'; Note = '!', 'Note', 'Cyan'; Blocked = 'x', 'Not possible', 'Red'
}

function Show-Plan($Findings) {
    foreach ($finding in $Findings) {
        $symbol, $word, $colour = $FindingLook[$finding.State]
        $detail = ''
        if ($finding.Detail) { $detail = " ($($finding.Detail))" }
        Write-Host ('  {0}  {1,-12} {2}{3}' -f $symbol, $word, $finding.What, $detail) -ForegroundColor $colour
        Write-Log "plan: $symbol $word $($finding.What)$detail"
    }
}

# --- Log ---------------------------------------------------------------------------------------------------------------

# Lines wait here until the protected folder exists, because the installer writes nothing before the plan is confirmed.
$LogLines = New-Object System.Collections.ArrayList
$LogTarget = @{ Path = '' }

function Hide-Secret([string] $Text) {
    $Text = $Text -replace '(temporary password is generated for \S+ )\S+', '$1******'
    $Text -replace "(?i)((password|secret_key|IDENTIFIED BY)\s*[=:]?\s*[""'])[^""']+", '$1******'
}

function Write-Log([string] $Text) {
    $line = '{0:yyyy-MM-dd HH:mm:ss}  {1}' -f (Get-Date), (Hide-Secret $Text)
    if ($LogTarget.Path) { [IO.File]::AppendAllText($LogTarget.Path, "$line`r`n") } else { $null = $LogLines.Add($line) }
}

function Start-Log([string] $Folder) {
    $null = New-Item -ItemType Directory -Force -Path $Folder
    $LogTarget.Path = Join-Path $Folder ('installer-{0:yyyyMMdd-HHmmss}.log' -f (Get-Date))
    foreach ($line in $LogLines) { [IO.File]::AppendAllText($LogTarget.Path, "$line`r`n") }
    $LogLines.Clear()
}

# During an uninstall in the MSI, its custom action reads these lines and shows them on its pages.
function Send-ToMsi([string] $Kind, [string] $Text) { if ($FromMsi) { [Console]::Out.WriteLine("@$Kind $Text") } }

# One visible line per step: what, result, duration. The details are in the log.
function Invoke-Step([string] $What, [scriptblock] $Action) {
    Send-ToMsi step $What
    Write-Host ('  {0,-62}' -f $What) -NoNewline
    Write-Log "step: $What"
    $watch = [Diagnostics.Stopwatch]::StartNew()
    try {
        & $Action | Out-Null
    } catch {
        Write-Host 'failed' -ForegroundColor Red
        Write-Log "failed: $($_ | Out-String) $($_.ScriptStackTrace)"
        throw
    }
    $seconds = $watch.Elapsed.TotalSeconds.ToString('0.0', [Globalization.CultureInfo]::InvariantCulture)
    Write-Host "done  $seconds s" -ForegroundColor Green
    Write-Log "done after $seconds s"
}

# --- Programs ----------------------------------------------------------------------------------------------------------

# Runs a program and returns its output as text. Secrets go through -InputText or a protected file, never into -Arguments.
function Invoke-Native([string] $File, [string[]] $Arguments = @(), [string] $InputText, [int[]] $Success = @(0)) {
    $ErrorActionPreference = 'Continue' # 5.1 turns every line on the error output into an error otherwise
    Write-Log "run: $File $($Arguments -join ' ')"
    if ($PSBoundParameters.ContainsKey('InputText')) { $output = $InputText | & $File @Arguments 2>&1 } else { $output = & $File @Arguments 2>&1 }
    $code = $LASTEXITCODE
    $lines = @($output | ForEach-Object { "$_" })
    if ($Success -notcontains $code) {
        Write-Log "exit code ${code}: $($lines -join ' | ')"
        $end = @($lines | Where-Object { $_.Trim() } | Select-Object -Last 3) -join ' '
        throw "$(Split-Path $File -Leaf) ended with code $code. $(Hide-Secret $end)"
    }
    $lines
}

# Setup programs return before they are done, so Start-Process has to wait for them.
function Invoke-Setup([string] $File, [string] $Arguments, [int[]] $Success = @(0, 3010)) {
    # Without its own log, Windows Installer only returns a number such as 1603.
    $details = ''
    if ((Split-Path $File -Leaf) -eq 'msiexec.exe' -and $LogTarget.Path) {
        $details = $LogTarget.Path -replace '\.log$', ('-msi-{0:HHmmss}.log' -f (Get-Date))
        $Arguments += " /l*v `"$details`""
    }
    Write-Log "run: $File $Arguments"
    $process = Start-Process -FilePath $File -ArgumentList $Arguments -Wait -PassThru
    if ($Success -notcontains $process.ExitCode) { throw "$(Split-Path $File -Leaf) ended with code $($process.ExitCode). $details".Trim() }
    if ($process.ExitCode -eq 3010) { Write-Log 'Windows asks for a restart.' }
}

# The program itself changes TOML files, compares files and creates the certificate.
function Invoke-Tool($Setup, [string[]] $Arguments, [string] $InputText) {
    $all = @('--config', $Setup.ConfigPath) + $Arguments
    if ($PSBoundParameters.ContainsKey('InputText')) { Invoke-Native $Setup.Tool $all -InputText $InputText } else { Invoke-Native $Setup.Tool $all }
}

function Show-Diff([string[]] $Lines) {
    foreach ($line in $Lines) {
        $colour = 'Gray'
        if ($line -match '^(---|\+\+\+) ') { $colour = 'White' }
        elseif ($line -match '^\+') { $colour = 'Green' }
        elseif ($line -match '^-') { $colour = 'Red' }
        elseif ($line -match '^@@') { $colour = 'Cyan' }
        Write-Host "    $line" -ForegroundColor $colour
    }
}

# --- Files and secrets -------------------------------------------------------------------------------------------------

function New-Secret([int] $Bytes = 24) {
    $random = New-Object byte[] $Bytes
    $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($random) } finally { $generator.Dispose() }
    [Convert]::ToBase64String($random)
}

function ConvertTo-PlainText([securestring] $Secret) { (New-Object Net.NetworkCredential('', $Secret)).Password }

# Without a byte order mark, which TOML, MySQL and JSON readers do not expect.
function Write-TextFile([string] $Path, [string] $Text) { [IO.File]::WriteAllText($Path, $Text) }

# A file that not even the service account can read. S-1-5-32-544 are the administrators, S-1-5-18 is SYSTEM.
function Write-AdminFile([string] $Path, [string] $Text) {
    Write-TextFile $Path ''
    Invoke-Native icacls.exe @($Path, '/inheritance:r', '/grant', '*S-1-5-32-544:F', '*S-1-5-18:F') | Out-Null
    Write-TextFile $Path $Text
}

# Protects the folder before a secret gets into it, with the same rules as the MSI. They replace the whole list, so
# that nobody else keeps access. icacls.exe cannot do this: it refuses the account of a service that does not exist yet.
function Initialize-DataFolder([string] $Folder) {
    $null = New-Item -ItemType Directory -Force -Path $Folder
    $rules = Get-Acl -LiteralPath $Folder
    $rules.SetSecurityDescriptorSddlForm("D:PAI(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1301bf;;;$ServiceSid)", 'Access')
    Set-Acl -LiteralPath $Folder -AclObject $rules
}

function Test-DataFolder([string] $Folder) {
    $rules = @((Get-Acl -LiteralPath $Folder).GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier]))
    $wanted = 'S-1-5-32-544', 'S-1-5-18', $ServiceSid
    $extra = @($rules | Where-Object { $wanted -notcontains $_.IdentityReference.Value })
    $service = @($rules | Where-Object { $_.IdentityReference.Value -eq $ServiceSid -and ($_.FileSystemRights -band 'Modify') -eq 'Modify' })
    $extra.Count -eq 0 -and $service.Count -gt 0
}

# --- State: what the installer has created, so that uninstalling removes nothing else -----------------------------------

function ConvertTo-Table($Value) {
    if ($Value -is [Management.Automation.PSCustomObject]) {
        $table = @{}
        foreach ($property in $Value.PSObject.Properties) { $table[$property.Name] = ConvertTo-Table $property.Value }
        return $table
    }
    if ($Value -is [Object[]]) { return , @($Value | ForEach-Object { ConvertTo-Table $_ }) }
    $Value
}

function Read-State([string] $Path) {
    if (-not (Test-Path -LiteralPath $Path)) { return @{ created = @{}; answers = @{} } }
    $state = ConvertTo-Table (Get-Content -LiteralPath $Path -Raw | ConvertFrom-Json)
    foreach ($part in 'created', 'answers') { if (-not $state[$part]) { $state[$part] = @{} } }
    $state
}

function Save-State($Setup) { Write-TextFile $Setup.StatePath ($Setup.State | ConvertTo-Json -Depth 6) }

# Is called directly after something was created, so that an interruption forgets nothing.
function Add-Created($Setup, [string] $Name, $Value) {
    $Setup.State.created[$Name] = $Value
    Save-State $Setup
}

function Remove-Created($Setup, [string] $Name) {
    $Setup.State.created.Remove($Name)
    if (Test-Path -LiteralPath (Split-Path $Setup.StatePath)) { Save-State $Setup }
}

# --- Downloads ---------------------------------------------------------------------------------------------------------

function Test-Checksum([string] $Path, [string] $Sha256) { (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash -eq $Sha256 }

function Save-WebFile([string] $Url, [string] $Path) {
    if ($Url -notlike 'https://*') { throw "Refused, because it is not HTTPS: $Url" }
    $ProgressPreference = 'SilentlyContinue' # the progress bar makes 5.1 many times slower
    # Older versions of Windows Server offer TLS 1.0 first. Certificates are always checked.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    Write-Log "download: $Url"
    # The message of the web server can be a whole page.
    try { Invoke-WebRequest -Uri $Url -OutFile $Path -UseBasicParsing }
    catch { throw "The download failed: $Url. $($_.Exception.Message)" }
}

# Returns the path of a checked file, from the offline folder or from its official address.
function Get-VerifiedFile($Setup, [string] $File, [string] $Url, [string] $Sha256) {
    if ($Setup.Offline) {
        $path = Join-Path $Setup.Offline $File
        if (-not (Test-Path -LiteralPath $path)) { throw "$File is missing in $($Setup.Offline). Download it from $Url" }
    } else {
        $path = Join-Path $Setup.TempFolder $File
        if (-not (Test-Path -LiteralPath $path)) { Save-WebFile $Url $path }
    }
    if (-not (Test-Checksum $path $Sha256)) {
        if (-not $Setup.Offline) { Remove-Item -LiteralPath $path }
        throw "The checksum of $File is wrong. The file was not used. It may be damaged or changed; get it again from $Url"
    }
    $path
}

function Get-Dependency($Setup, [string] $Name) {
    $entry = $Setup.Dependencies.$Name
    Get-VerifiedFile $Setup $entry.file $entry.url $entry.sha256
}

# Reads "<hash>  <file>" lines.
function Read-ChecksumFile([string] $Path) {
    $sums = @{}
    foreach ($line in Get-Content -LiteralPath $Path) { if ($line -match '^([0-9a-fA-F]{64})\s+\*?(.+)$') { $sums[$Matches[2].Trim()] = $Matches[1] } }
    $sums
}

# --- Network -----------------------------------------------------------------------------------------------------------

function Test-TcpPort([string] $Computer, [int] $Port, [int] $Milliseconds = 3000) {
    $client = New-Object Net.Sockets.TcpClient
    try { $client.ConnectAsync($Computer, $Port).Wait($Milliseconds) -and $client.Connected } catch { $false } finally { $client.Dispose() }
}

function Get-PortOwner([int] $Port) {
    $listener = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($listener) { (Get-Process -Id $listener.OwningProcess -ErrorAction SilentlyContinue).ProcessName }
}

function Get-FullComputerName { [Net.Dns]::GetHostEntry('localhost').HostName.ToLowerInvariant() }

function Get-WindowsService([string] $Name) { Get-CimInstance Win32_Service -Filter "Name='$Name'" }

# Where the web interface answers, according to config.toml.
function Get-WebAddress($Setup) {
    if (-not (Test-Path -LiteralPath $Setup.ConfigPath)) { return 'http://127.0.0.1:8080' }
    $listen = "$(Invoke-Tool $Setup @('config', 'get', 'server.listen'))"
    $port = $listen -replace '^.*:', ''
    if ("$(Invoke-Tool $Setup @('config', 'get', 'server.tls_cert'))") { "https://localhost:$port" } else { "http://localhost:$port" }
}

function Wait-WebServer([string] $Address, [int] $Seconds = 60) {
    $ProgressPreference = 'SilentlyContinue'
    $end = (Get-Date).AddSeconds($Seconds)
    do {
        try {
            if ((Invoke-WebRequest "$Address/healthz" -UseBasicParsing -TimeoutSec 5).StatusCode -eq 200) { return }
        } catch { $problem = $_.Exception.Message }
        Start-Sleep -Milliseconds 500
    } while ((Get-Date) -lt $end)
    throw "$Address does not answer: $problem See the log of the program, $env:ProgramData\SurrwerkTickets\surrwerk.log, and the event log."
}
