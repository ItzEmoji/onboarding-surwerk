# config.toml, and the answers about Active Directory for the settings in the database. The program itself writes the
# file, so installer, first-run setup and administration show the same differences and make the same backups.

$ShortcutPath = "$env:ProgramData\Microsoft\Windows\Start Menu\Programs\Surrwerk Tickets.url"

# Entries that have to change. Working entries never do. The password is only a marker here.
function Get-ConfigurationChanges($Setup) {
    $answers = $Setup.Answers
    $own = Join-Path $Setup.DataFolder 'web.pem'
    $exists = Test-Path -LiteralPath $Setup.ConfigPath
    $changes = [ordered]@{}
    $read = { param($Key) if ($exists) { "$(Invoke-Tool $Setup @('config', 'get', $Key))" } }
    if ($exists -and (Get-ProgramCheck $Setup).config) { return $changes } # cannot be read, so nothing in it is touched

    $certificate = & $read 'server.tls_cert'
    if (-not $exists) {
        $changes['log.path'] = Join-Path $Setup.DataFolder 'surrwerk.log'
        $changes['database.name'] = $answers.database
        $changes['database.user'] = $answers.databaseUser
        $server = Get-MySqlServer
        if ($server) { $changes['database.port'] = "$($server.Port)" } else { $changes['database.port'] = "$($answers.mysqlPort)" }
        $changes['server.listen'] = "127.0.0.1:$($answers.port)"
    }
    if ($answers.access -eq 'network' -and (-not $certificate -or -not (Test-Path -LiteralPath $certificate))) {
        $changes['server.listen'] = ":$($answers.port)"
        $changes['server.tls_cert'] = $own
        $changes['server.tls_key'] = Join-Path $Setup.DataFolder 'web.key'
    }
    if ($Setup.DatabasePassword -and $Setup.DatabasePassword -ne (& $read 'database.password')) { $changes['database.password'] = '-' }
    $changes
}

function Test-DirectoryPending($Setup) { $Setup.Answers.directory -eq 'yes' -and -not $Setup.State.directoryPassedOn }

function Test-Configuration($Setup) {
    $file = $Setup.ConfigPath
    if (-not (Test-Path -LiteralPath $file)) { New-Finding Configuration Create $file 'with random keys; keep a copy in a safe place' }
    else {
        $problem = (Get-ProgramCheck $Setup).config
        if ($problem) {
            $backup = Get-ChildItem "$file.*.bak" -ErrorAction SilentlyContinue | Sort-Object LastWriteTime | Select-Object -Last 1
            $advice = 'correct the entry in the file'
            if ($backup) { $advice += ", or copy the latest backup back: $($backup.FullName)" }
            New-Finding Configuration Blocked $file "$problem $advice"
        } elseif ((Get-ConfigurationChanges $Setup).Count) { New-Finding Configuration Change $file }
        else { New-Finding Configuration OK $file }
    }
    # Install asks for this password, Repair and Status do not.
    $asked = $Setup.Answers.servicePassword -or $Setup.Answers.resetServicePassword -or $Setup.State.created.serviceAccount
    if ((Test-DirectoryPending $Setup) -and -not $asked -and (-not $Setup.Answers.createDirectoryObjects -or (Find-Account $Setup.Answers.serviceAccount))) {
        New-Finding Configuration Blocked 'Connection to Active Directory in the settings' "the password of $($Setup.Answers.serviceAccount) is not known yet; choose Install, which asks for it"
    } elseif (Test-DirectoryPending $Setup) { New-Finding Configuration Create 'Connection to Active Directory in the settings' $Setup.Answers.directoryServer }
    if (-not (Test-Path -LiteralPath $ShortcutPath)) { New-Finding Configuration Create 'Start menu entry for the web interface' }
}

# The difference for the plan. Nothing is written.
function Show-ConfigurationDiff($Setup) {
    if (-not (Test-Path -LiteralPath $Setup.ConfigPath)) { return }
    $changes = Get-ConfigurationChanges $Setup
    $pairs = @(foreach ($key in $changes.Keys) { if ($changes[$key] -ne '-') { $key; $changes[$key] } })
    if ($pairs) { Show-Diff (Invoke-Tool $Setup (@('config', 'set') + $pairs + '--dry-run')) }
}

function ConvertTo-AsciiJson($Value) {
    [regex]::Replace(($Value | ConvertTo-Json), '[^\x00-\x7f]', { param($match) '\u{0:x4}' -f [int] $match.Value[0] })
}

function Send-DirectorySettings($Setup) {
    $answers = $Setup.Answers
    $domain = $answers.baseDn -replace '^DC=' -replace ',DC=', '.'
    $login = $answers.serviceAccount
    if ($login -notmatch '[@=\\]') { $login = "$login@$domain" }
    $settings = [ordered]@{
        'ldap.simulation' = 'false'; 'ldap.host' = $answers.directoryServer; 'ldap.port' = '636'; 'ldap.base_dn' = $answers.baseDn
        'ldap.target_ou' = Get-TargetOu $Setup; 'ldap.bind_user' = $login; 'ldap.bind_password' = ConvertTo-PlainText $answers.servicePassword
        'ldap.mail_domain' = $domain
    }
    Invoke-Tool $Setup @('settings', 'import') -InputText (ConvertTo-AsciiJson $settings) | Out-Null
    $Setup.State.directoryPassedOn = $true
    Save-State $Setup
}

function Install-Configuration($Setup) {
    $file = $Setup.ConfigPath
    $isNew = -not (Test-Path -LiteralPath $file)
    $changes = Get-ConfigurationChanges $Setup
    if ($changes.Count) {
        $script:diff = @()
        Invoke-Step "Write $file" {
            $arguments = @('config', 'set') + @(foreach ($key in $changes.Keys) { $key; $changes[$key] })
            if ($changes.Contains('database.password')) { $script:diff = Invoke-Tool $Setup $arguments -InputText $Setup.DatabasePassword }
            else { $script:diff = Invoke-Tool $Setup $arguments }
            if ($isNew) { Add-Created $Setup configuration @{ path = $file } }
        }
        if ($isNew) { $script:diff = $script:diff | Where-Object { $_ -notmatch '^\+(#|$)' } } # the comments are not interesting
        Show-Diff ($script:diff | Where-Object { $_ -notlike 'Saved.*' })
        $Setup.NeedsRestart = $true
    }
    if (Test-DirectoryPending $Setup) {
        # The program must not update the tables at the same time.
        Stop-Service $ServiceName -ErrorAction SilentlyContinue
        Invoke-Step 'Pass the connection to Active Directory on to the program' { Send-DirectorySettings $Setup }
        $Setup.NeedsRestart = $true
    }
    if (-not (Test-Path -LiteralPath $ShortcutPath)) {
        Invoke-Step 'Create the Start menu entry' {
            Write-TextFile $ShortcutPath "[InternetShortcut]`r`nURL=$(Get-WebAddress $Setup)`r`n"
            Add-Created $Setup shortcut @{ path = $ShortcutPath }
        }
    }
}

function Repair-Configuration($Setup) { Install-Configuration $Setup }

# Files in the data folder, for each component. What is in no list belongs to somebody else and stays.
function Get-DataFiles($Setup, [string] $Component) {
    $data = $Setup.DataFolder
    $patterns = switch ($Component) {
        'Configuration' { 'config.toml', 'setup-code.txt', 'mysql-temporary.cnf' }
        'Files' { 'locales' }
        'Logs' { 'logs', 'surrwerk.log*' }
        'Backups' { 'config.toml*.bak', 'backups' }
    }
    foreach ($pattern in $patterns) { (Get-ChildItem -Path (Join-Path $data $pattern) -Force -ErrorAction SilentlyContinue -Directory:($pattern -eq 'locales' -or $pattern -eq 'logs' -or $pattern -eq 'backups')).FullName }
}

function Uninstall-Configuration($Setup, [switch] $Preview) {
    if ($Setup.State.created.shortcut) {
        if ($Preview) { New-Finding Configuration Remove 'Start menu entry' }
        else { Invoke-Step 'Remove the Start menu entry' { Remove-Item -LiteralPath $ShortcutPath -ErrorAction SilentlyContinue; Remove-Created $Setup shortcut } }
    }
    $texts = [ordered]@{ Configuration = 'Configuration files'; Files = 'Own language files'; Backups = 'Backups of the configuration, and of the database before updates'; Logs = 'Logs' }
    foreach ($component in $texts.Keys) {
        $files = @(Get-DataFiles $Setup $component | Where-Object { $_ })
        if (-not $files) { continue }
        if ($Setup.Remove -notcontains $component) { New-Finding Configuration Keep $texts[$component] $Setup.DataFolder; continue }
        if ($Preview) { New-Finding Configuration Remove $texts[$component]; continue }
        if ($component -eq 'Logs') { $LogTarget.Path = '' } # the log of this run is among them
        Invoke-Step "Remove: $($texts[$component])" {
            foreach ($file in $files) { Remove-OwnItem $Setup $file }
            if ($component -eq 'Configuration') { $Setup.State.created.Remove('configuration') }
        }
    }
}

# The very last step. The list of what the installer has created stays as long as something of it is left.
function Remove-EmptyDataFolder($Setup) {
    $data = $Setup.DataFolder
    if (-not (Test-Path -LiteralPath $data) -or $Setup.Failed) { return }
    if ($Setup.Remove -contains 'Configuration') {
        $left = @($Setup.State.created.Keys | Where-Object { 'program', 'configuration', 'rootFile', 'directoryRights' -notcontains $_ -and @($Setup.State.created[$_] | Where-Object { $_ }).Count })
        if (-not $left) { Remove-OwnItem $Setup $Setup.StatePath }
    }
    $others = @(Get-ChildItem -LiteralPath $data -Force | Where-Object { $_.Name -ne 'README.txt' })
    if (-not $others) { Invoke-Step "Remove $data" { Remove-OwnItem $Setup $data }; return }
    $known = @(foreach ($component in 'Configuration', 'Files', 'Logs', 'Backups') { Get-DataFiles $Setup $component })
    $rest = @($others | Where-Object { $known -notcontains $_.FullName } | ForEach-Object { $_.Name })
    if ($rest) { New-Finding Configuration Keep "In ${data}: $($rest -join ', ')" }
}
