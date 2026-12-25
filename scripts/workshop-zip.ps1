# Packs RSC's program for the Lanzou folder (17 §5): RimArcho downloads it there when GitHub
# and the mirrors fail. The name carries the digest (app.ConnectorLanzouName), so one upload
# serves every release that uses the same file.
#
#   pwsh scripts/workshop-zip.ps1 -Helper <dir>\RimArcho.Workshop-win-x64.exe [-OutputDir <dir>]
param(
    [Parameter(Mandatory)][string]$Helper,
    [string]$OutputDir = (Split-Path -Parent $Helper)
)
$ErrorActionPreference = "Stop"
if ((Split-Path -Leaf $Helper) -cne "RimArcho.Workshop-win-x64.exe") { throw "not RSC's program: $Helper" }
$digest = (Get-FileHash -LiteralPath $Helper -Algorithm SHA256).Hash.ToLowerInvariant()
$zip = Join-Path $OutputDir "RimArcho-RSC-$($digest.Substring(0, 12)).zip"
if (Test-Path -LiteralPath $zip) { Remove-Item -LiteralPath $zip }
Compress-Archive -LiteralPath $Helper -DestinationPath $zip
Write-Host ("{0} ({1:N0} bytes)" -f $zip, (Get-Item -LiteralPath $zip).Length)
