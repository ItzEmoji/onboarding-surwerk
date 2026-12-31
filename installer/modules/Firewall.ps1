# One rule for the port of the web interface, only in the domain network.

function Get-WantedFirewallPort($Setup) {
    if (Test-Path -LiteralPath $Setup.ConfigPath) {
        $listen = "$(Invoke-Tool $Setup @('config', 'get', 'server.listen'))"
        if ($listen -match '^(localhost|127\.[\d.]+|\[::1\]):') { return 0 } # nobody else can reach the program anyway
        return [int] ($listen -replace '^.*:', '')
    }
    if ($Setup.Answers.access -eq 'network') { [int] $Setup.Answers.port } else { 0 }
}

function Test-Firewall($Setup) {
    $port = Get-WantedFirewallPort $Setup
    $rule = Get-NetFirewallRule -Name $ServiceName -ErrorAction SilentlyContinue
    if (-not $port) {
        if ($rule) { New-Finding Firewall Note "Firewall rule $ServiceName" 'not needed, because the program is only reachable on this server' }
        return
    }
    $what = "Firewall port $port"
    if (-not $rule) { return New-Finding Firewall Create $what 'domain network only' }
    $open = @(($rule | Get-NetFirewallPortFilter).LocalPort) -contains "$port"
    if ($open -and "$($rule.Enabled)" -eq 'True') { New-Finding Firewall OK $what } else { New-Finding Firewall Change $what 'the rule is switched off or for another port' }
}

function Install-Firewall($Setup) {
    $port = Get-WantedFirewallPort $Setup
    if (-not $port) { return }
    if (Get-NetFirewallRule -Name $ServiceName -ErrorAction SilentlyContinue) {
        # The networks of an existing rule stay as they are: somebody may have chosen them on purpose.
        Invoke-Step "Adjust the firewall rule for port $port" { Set-NetFirewallRule -Name $ServiceName -LocalPort $port -Protocol TCP -Program $Setup.Program -Enabled True }
        return
    }
    Invoke-Step "Open port $port in the domain network" {
        New-NetFirewallRule -Name $ServiceName -DisplayName 'Surrwerk Tickets' -Direction Inbound -Action Allow -Protocol TCP `
            -LocalPort $port -Program $Setup.Program -Profile Domain
        Add-Created $Setup firewall @{ rule = $ServiceName }
    }
}

function Repair-Firewall($Setup) { Install-Firewall $Setup }

function Uninstall-Firewall($Setup, [switch] $Preview) {
    if (-not (Get-NetFirewallRule -Name $ServiceName -ErrorAction SilentlyContinue)) { return }
    if ($Setup.Remove -notcontains 'Firewall') { return New-Finding Firewall Keep 'Firewall rule' }
    if ($Preview) { return New-Finding Firewall Remove 'Firewall rule' }
    Invoke-Step 'Remove the firewall rule' { Remove-NetFirewallRule -Name $ServiceName; Remove-Created $Setup firewall }
}
