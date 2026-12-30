#Requires -Version 7.0

function Invoke-TicketApi {
    <#
    .SYNOPSIS
        Sends a request to the REST API of the ticket system and returns the answer.
    .DESCRIPTION
        The other scripts load this file. The token comes from the parameter or from the environment variable
        SURRWERK_API_TOKEN. It is never printed, logged or stored. Without HTTPS, it is only sent to this computer.

        If the server refuses the request, the function throws its message. The exception then has the entries
        Status, Code and CaseNumber in Data.
    .PARAMETER Path
        Address of the endpoint, e.g. /api/v1/cases.
    .PARAMETER Body
        Content of a POST request. Without it, the function sends a GET request.
    .PARAMETER Token
        API token. Create one in the ticket system under API tokens.
    .PARAMETER BaseUrl
        Address of the ticket system.
    .EXAMPLE
        . ./Invoke-TicketApi.ps1
        (Invoke-TicketApi /api/v1/cases -Token (Read-Host 'API token' -AsSecureString)).cases
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, Position = 0)] [string] $Path,
        [Collections.IDictionary] $Body,
        [AllowNull()] [securestring] $Token,
        [string] $BaseUrl = 'http://localhost:8080'
    )
    if (-not $Token) {
        if (-not $env:SURRWERK_API_TOKEN) {
            throw 'There is no API token. Use the parameter -Token or the environment variable SURRWERK_API_TOKEN.'
        }
        $Token = ConvertTo-SecureString $env:SURRWERK_API_TOKEN -AsPlainText -Force
    }
    $address = [uri] ($BaseUrl.TrimEnd('/') + $Path)
    if ($address.Scheme -ne 'https' -and -not $address.IsLoopback) {
        throw "The token is not sent to $BaseUrl without encryption. Use an address with https://."
    }
    $request = @{ Uri = $address.AbsoluteUri; Authentication = 'Bearer'; Token = $Token; MaximumRedirection = 0
        AllowUnencryptedAuthentication = $address.IsLoopback; ErrorAction = 'Stop' }
    if ($Body) {
        $request += @{ Method = 'Post'; ContentType = 'application/json; charset=utf-8'; Body = $Body | ConvertTo-Json -Depth 5 }
    }
    try {
        Invoke-RestMethod @request
    } catch {
        # The server explains the problem in JSON. Without an answer, the message of PowerShell must do.
        $problem = try { ($_.ErrorDetails.Message | ConvertFrom-Json).error } catch { $null }
        $exception = [InvalidOperationException]::new($problem.message ?? $_.Exception.Message, $_.Exception)
        $exception.Data['Status'] = try { [int] $_.Exception.Response.StatusCode } catch { 0 }
        $exception.Data['Code'] = $problem.code
        $exception.Data['CaseNumber'] = $problem.caseNumber
        throw $exception
    }
}
