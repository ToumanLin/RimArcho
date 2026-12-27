param([Parameter(Mandatory)][string]$Root)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $Root
if ((Get-ChildItem -Force) -or !(Split-Path -Leaf $Root).StartsWith('publish test ')) { throw 'Expected empty fixture' }
$env:LOCALAPPDATA = $Root
$env:RIMARCHO_HOME = "$Root/synthetic"
$env:TEMP = $env:TMP = $Root
$env:PATH = ''
$null = mkdir scripts,dist,RimArchoPublisher,connector
Copy-Item "$PSScriptRoot/publish-*.ps1","$PSScriptRoot/workshop-component.ps1","$PSScriptRoot/check-workshop-pin.ps1","$PSScriptRoot/network-worker.toml" scripts
foreach ($script in 'scripts/publish-delivery.ps1','scripts/publish-github.ps1') {
    (Get-Content $script -Raw).Replace('& $exe ', '& FakeClient ').Replace('& $Exe ', '& FakeClient ') | Set-Content $script
}
. ./scripts/publish-preflight.ps1
function Reject($pattern, $action) {
    try { & $action } catch {
        if ($_.Exception.Message -notmatch $pattern) { throw }
        return
    }
    throw "Expected rejection: $pattern"
}
function git {
    $global:LASTEXITCODE = 0
    switch ($args[0]) {
        'rev-parse' { 'abcdef1234567890' }
        'ls-files' { 'feedback-relay/wrangler.toml' }
    }
}
function tar { $global:LASTEXITCODE = 0; 'archo'; 'rimarcho' }
function gh {
    $global:LASTEXITCODE = 0
    if ($args[0] -eq 'api') {
        if ($args[1] -like '*/releases*') { ConvertTo-Json -InputObject $listing -Depth 5 }
    } elseif ($args[1] -eq 'create') {
        $events.Add('create')
        if (!(Test-Path $args[$args.IndexOf('--notes-file')+1])) { throw 'missing notes' }
        if (($args -contains '--prerelease') -ne $isBeta -or ($args -contains '--latest') -eq $isBeta) { throw 'wrong channel' }
        foreach ($item in $ids) {
            $req = Get-Content "$stage/$item.json" -Raw | ConvertFrom-Json
            if ($req.id -ne $item -or $req.visibility -ne 3 -or @(Get-ChildItem $req.content).Count -ne 1) { throw 'bad staged content' }
        }
    } elseif ($args -contains 'tagName') { $latestTag }
    elseif ($args -contains 'isDraft,isPrerelease,assets') {
        @{isDraft=$false;isPrerelease=$false;assets=@(@{name="$base.zip";digest="sha256:$sha"})} | ConvertTo-Json -Depth 4
    } else { $global:LASTEXITCODE = 1 }
}
function go {
    $global:LASTEXITCODE = 0
    if ($args[1] -eq './scripts/publishcheck') {
        if ((Get-Content $args[2]) -ne 'fixture') { $global:LASTEXITCODE = 1 }
        return
    }
    switch ($args[2]) {
        'check-base' { if ($failBase) { $global:LASTEXITCODE = 1 } }
        'check-package' { if ($args[4] -eq 'rsc' -and !$events.Contains('steam')) { $global:LASTEXITCODE = 1 } }
        'check-feed' {}
        default { 'fixture' | Set-Content $args[5] }
    }
}
function node {
    $global:LASTEXITCODE = 0
    if ($failStage) { $global:LASTEXITCODE = 1 }
    $events.Add('stage')
}
function npx { $global:LASTEXITCODE = 0; $events.Add('deploy') }
function FakeClient {
    $global:LASTEXITCODE = 0
    if ($args[0] -eq 'version') { "archo $v (abcdef123456, today)"; return }
    if (!(Test-Path steam_api64.dll) -or (Get-Content steam_appid.txt) -ne '294100') { throw 'wrong Steam runtime' }
    $events.Add('steam')
    $req = Get-Content $args[2] -Raw | ConvertFrom-Json
    "PUBLISHED $($req.id) 0"
    'DONE publish 1'
}
function Sum($path) {
    $hash = (Get-FileHash $path).Hash.ToLowerInvariant()
    "$hash  $(Split-Path -Leaf $path)" | Set-Content "$path.sha256"
    return $hash
}
foreach ($bad in '1.3.4-network.01','1.3.4-network.0','1.3.4-Network.1','1.3.3-network.1','1.4.0-network.1') {
    Reject 'Network|positive' { Get-NetworkBase $bad }
}
$events = [Collections.Generic.List[string]]::new()
$dll = "$Root/steam_api64.dll"
'fixture' | Set-Content RimArchoPublisher/stable-v1.dpapi
$null = mkdir feedback-relay
'fixture' | Set-Content feedback-relay/wrangler.toml
'helper' | Set-Content dist/RimArcho.Workshop-win-x64.exe
$hash = Sum dist/RimArcho.Workshop-win-x64.exe
foreach ($v in '1.3.4-network.2','1.3.4') {
    $events.Clear()
    $isBeta = $v -match '-'
    $ids = if ($isBeta) { 3864369932L,3864369965L } else { 3864250545L,3864250492L }
    $latestTag = if ($isBeta) { 'v1.3.3' } else { "v$v" }
    "## $v`nNotes" | Set-Content CHANGELOG.md
    $base = "archo-$v-windows-amd64"
    $folder = "$Root/dist/$base"
    $null = mkdir $folder
    foreach ($name in 'archo.exe','RimArcho.exe') { "$name $hash`0" | Set-Content "$folder/$name" }
    [IO.Compression.ZipFile]::CreateFromDirectory($folder, "$folder.zip")
    $sha = Sum "$folder.zip"
    $tar = "dist/archo-$v-linux-amd64.tar.gz"
    'tar' | Set-Content $tar
    $null = Sum $tar
    $image = "$Root/dist/RimArcho-$v-x86_64.AppImage"
    [IO.File]::WriteAllBytes($image, [byte[]](127,69,76,70,2,0,0,0,65,73,2,0,0,0,0,0,0,0,62,0))
    $null = Sum $image
    $publish = './scripts/publish-github.ps1'
    $delivery = './scripts/publish-delivery.ps1'
    Reject 'SteamApiDll' { & $publish -Version $v -WithDelivery }
    Reject 'SteamApiDll' { & $delivery -Version $v -Apply -SteamApiDll "$Root/missing/steam_api64.dll" }
    Reject 'SteamApiDll' { & $publish -Version $v -WithDelivery -SteamApiDll $image }
    $listing = @(@{tag_name='v1.3.3';draft=$false;prerelease=$false;assets=@()})
    if ($isBeta) {
        Reject 'rollback asset' { & $publish -Version $v -DryRun }
        $listing[0].assets = @(Get-ChildItem dist -File | Where-Object Name -like "*$v*" | ForEach-Object {
            @{name=$_.Name.Replace($v,'1.3.3');size=1;browser_download_url='https://example.invalid'}
        })
        $listing += @{tag_name='v1.3.4-network.10'}
        Reject 'sequence' { Assert-GitHubBase repo $v 1.3.3 @() }
        $listing = @(@{draft=$true}) * 29 + @($listing[0])
        Reject 'first 30' { Assert-GitHubBase repo $v 1.3.3 @() }
        $listing = @($listing[-1])
    } else {
        @{passed=$true;version=$v;commit='abcdef123456';sha256=$sha} | ConvertTo-Json | Set-Content "dist/update-rehearsal-$v.json"
    }
    & $delivery -Version $v -DryRun
    & $publish -Version $v -WithDelivery -DryRun
    'invalid' | Set-Content $dll
    Reject 'Valve-signed' { & $publish -Version $v -WithDelivery -SteamApiDll $dll }
    'fixture' | Set-Content $dll
    if ($isBeta) {
        $failBase = $true
        Reject 'check-base' { & $publish -Version $v -WithDelivery -SteamApiDll $dll }
        $failBase = $false
    }
    $failStage = $true
    Reject 'staging failed|Worker tests failed' { & $publish -Version $v -WithDelivery -SteamApiDll $dll }
    if (($events -join ',') -ne 'stage') { throw "Early write: $events" }
    $failStage = $false
    $events.Clear()
    & $publish -Version $v -WithDelivery -SteamApiDll $dll
    if (($events -join ',') -ne 'stage,create,steam,steam,deploy') { throw "Order: $events" }
    if ((Get-ChildItem -Filter 'rimarcho-*') -or $env:RIMARCHO_HOME -ne "$Root/synthetic") { throw 'leaked stage' }
    'stale' | Set-Content "$folder/RimArcho.exe"
    Reject 'Archive differs' { Assert-WindowsStage "$folder.zip" $folder }
}
'fixture passed'
