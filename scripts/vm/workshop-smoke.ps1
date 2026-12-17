# Run under Windows PowerShell 5.1 or pwsh. No network unless -Item is given.
param(
    [Parameter(Mandatory)][string]$Helper,
    [Parameter(Mandatory)][ValidatePattern('^[0-9a-fA-F]{64}$')][string]$Sha256,
    [uint64]$Item = 0
)
$ErrorActionPreference = 'Stop'
# Windows PowerShell can prepend a UTF-8 BOM when piping to a native exe.
$OutputEncoding = [Text.UTF8Encoding]::new($false)
if ($Item -and (([Environment]::MachineName -ne 'WIN11-PLAYER') -or
    (Get-CimInstance Win32_ComputerSystem).Model -notlike '*VMware*')) {
    throw 'Live Workshop checks require the Player test guest.'
}
$exe = (Get-Item -LiteralPath $Helper).FullName
if ((Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash -ne $Sha256) {
    throw 'Unexpected Workshop Connector build.'
}
& $exe --self-test
if ($LASTEXITCODE -ne 0) { throw 'Offline Connector tests failed.' }
if (!$Item) { return }

function Invoke-ItemCheck([string]$op) {
    $request = '{"op":"' + $op + '","items":[' + $Item + ']}'
    $events = @($request | & $exe | ForEach-Object { ConvertFrom-Json -InputObject $_ })
    if ($LASTEXITCODE -ne 0) { throw "$op exited $LASTEXITCODE after $($events[-1].stage)" }
    $expected = if ($op -eq 'details') { 'login details' } else { 'login details manifest complete' }
    $stages = ($events | Where-Object stage -ne 'progress' | ForEach-Object stage) -join ' '
    if ($stages -ne $expected) { throw "$op returned '$stages', expected '$expected'." }
    foreach ($event in $events) {
        if ($event.stage -ne 'login' -and $event.id -ne $Item) { throw 'Unexpected Workshop item.' }
    }
    if (!$events[1].manifest -or !$events[1].version) { throw 'Incomplete Workshop metadata.' }
    return $events
}

$dir = Join-Path ([IO.Path]::GetTempPath()) ('RSWC smoke ' + [guid]::NewGuid().ToString('N'))
New-Item -Path $dir -ItemType Directory | Out-Null
Push-Location -LiteralPath $dir
try {
    $details = Invoke-ItemCheck 'details'
    if (Get-ChildItem -Force) { throw 'Metadata lookup wrote files.' }
    $download = Invoke-ItemCheck 'download'
    if ([string]$details[1].manifest -ne [string]$download[1].manifest) {
        throw 'Manifest changed during the check.'
    }
    $receipt = $download[-1]
    $root = Join-Path $dir ([string]$Item)
    $about = Get-Item -LiteralPath (Join-Path $root 'About\About.xml')
    $files = Get-ChildItem -LiteralPath $root -File -Recurse -Force | Measure-Object -Property Length -Sum
    if ($about.Length -le 0 -or $receipt.chunks -le 0 -or $files.Sum -ne $receipt.bytes) {
        throw 'Incomplete Workshop files or inconsistent receipt.'
    }
    [pscustomobject]@{ Build=$Sha256; Files=$files.Count; Bytes=$files.Sum; Chunks=$receipt.chunks;
        Retries=$receipt.retries; Switches=$receipt.switches; TransferMS=$receipt.ms } | ConvertTo-Json -Compress
} finally {
    Pop-Location
    $actual = (Resolve-Path -LiteralPath $dir).ProviderPath
    if ($actual -ne $dir -or (Split-Path $actual -Leaf) -notmatch '^RSWC smoke [a-f0-9]{32}$') {
        throw 'Unexpected staging path; cleanup stopped.'
    }
    Remove-Item -LiteralPath $actual -Recurse -Force
}
