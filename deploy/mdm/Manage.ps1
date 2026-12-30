[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('install','verify','uninstall')][string]$Action,
    [Parameter(Mandatory)][string]$Root,
    [Parameter(Mandatory)][string]$Workspace
)
$ErrorActionPreference = 'Stop'
if ($Root -notmatch '^[A-Za-z]:[\\/]') { throw 'Provide an absolute local managed directory' }
$arguments = @($Action.ToLowerInvariant(), '-root', $Root, '-workspace', $Workspace,
    '-public', (Join-Path $PSScriptRoot 'signing.pub'))
# previous.pub is present only while the signing key is being replaced.
$previous = Join-Path $PSScriptRoot 'previous.pub'
if (Test-Path -LiteralPath $previous -PathType Leaf) { $arguments += @('-previous', $previous) }
if ($Action -eq 'install') {
    [void][System.IO.Directory]::CreateDirectory($Root)
    $arguments += @('-bundle', (Join-Path $PSScriptRoot 'release.json'))
}
& (Join-Path $PSScriptRoot 'agent.exe') @arguments
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
if ($Action -eq 'verify') { Write-Output 'Managed configuration verified' }
exit 0
