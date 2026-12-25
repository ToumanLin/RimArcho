# RSC's program ships apart from RimArcho and changes seldom. connector/pin.json names the
# release that carries it, its digest and the state of connector/ it was built from. While
# connector/ is unchanged a release goes on using that file, so players do not download the
# same 52 MB again after each update; when it changed, the release builds and carries its own
# and publish-github.ps1 then writes the new pin. Dot-source this file from the repository root.
$component = "RimArcho.Workshop-win-x64.exe"

# The sources as git holds them (the same on every system); notes do not count.
function Get-WorkshopSource {
    $rows = @(git ls-files -s connector | Where-Object { $_ -notmatch '\t(.*\.md|connector/\.gitignore|connector/pin\.json)$' })
    if ($LASTEXITCODE -ne 0 -or $rows.Count -eq 0) { throw "git ls-files connector found nothing" }
    $bytes = [Text.Encoding]::UTF8.GetBytes(($rows -join "`n") + "`n")
    return [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($bytes)).ToLowerInvariant()
}

# The pin when it still fits connector/, else $null: the release then carries its own build.
function Get-WorkshopPin {
    if (-not (Test-Path -LiteralPath connector/pin.json)) { return $null }
    $pin = Get-Content -LiteralPath connector/pin.json -Raw | ConvertFrom-Json
    if ($pin.release -notmatch '^v\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?$' -or $pin.sha256 -notmatch '^[0-9a-f]{64}$') { throw "connector/pin.json is not a pin" }
    if ($pin.source -ne (Get-WorkshopSource)) { return $null }
    return $pin
}

function Save-WorkshopPin([string]$Release, [string]$Sha256) {
    $json = [ordered]@{ release = $Release; sha256 = $Sha256; source = Get-WorkshopSource } | ConvertTo-Json
    [IO.File]::WriteAllText((Join-Path (Get-Location) "connector/pin.json"), ($json -replace "`r", "") + "`n")
}

# Downloads the pinned file and checks it.
function Get-WorkshopComponent($Pin, [string]$Path) {
    Invoke-WebRequest "https://github.com/ToumanLin/RimArcho/releases/download/$($Pin.release)/$component" -OutFile $Path -MaximumRetryCount 3 -RetryIntervalSec 5
    $got = (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($got -ne $Pin.sha256) { Remove-Item -LiteralPath $Path; throw "$component of $($Pin.release) is $got, connector/pin.json says $($Pin.sha256)" }
}
