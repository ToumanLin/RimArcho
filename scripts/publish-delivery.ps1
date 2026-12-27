# Called by publish-github.ps1 -WithDelivery. Standalone -Apply also supports
# retrying an existing release or shipping a Windows Network Beta without gh.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Version,
    [string]$OutputDir = 'dist',
    [string]$SteamApiDll,
    [scriptblock]$CreateGitHub,
    [switch]$Apply,
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
if ($Apply -and $DryRun) { throw 'Choose either a plan or an upload' }
. (Join-Path $PSScriptRoot "publish-preflight.ps1")
$beta = Get-NetworkBase $Version
if ($Apply -or $SteamApiDll) { Assert-SteamPath $SteamApiDll }
if (!$beta -and $Version -cnotmatch '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$') { throw 'Expected a stable or Network Beta version' }
$channel = if ($beta) {'network'} else {'stable'}
$OutputDir = [IO.Path]::GetFullPath($OutputDir, $PWD.Path)
$base = "archo-$Version-windows-amd64"
$zip = Join-Path $OutputDir "$base.zip"
$exe = Join-Path $OutputDir "$base/archo.exe"
$rsc = Join-Path $OutputDir 'RimArcho.Workshop-win-x64.exe'
function Digest($file) { (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant() }
function Check-Sum($file) {
    $hash = Digest $file
    if ((Get-Content -Raw -LiteralPath "$file.sha256").Trim() -cne "$hash  $(Split-Path -Leaf $file)") { throw "Wrong checksum for $file" }
    return $hash
}
function SignTool {
    & go run ./scripts/signfeed @args
    if ($LASTEXITCODE) { throw "Signing or delivery verification failed: $($args[0])" }
}
function Stage-Item($id,$file,$title,$sha,$itemVersion) {
    $allowed = if ($beta) { @(3864369965L,3864369932L) } else { @(3864250492L,3864250545L) }
    if ($id -notin $allowed) { throw 'Unknown Workshop ID' }
    $content = (New-Item -ItemType Directory -Path "$stage/$id").FullName
    $copy = Join-Path $content (Split-Path -Leaf $file)
    Copy-Item -LiteralPath $file -Destination $copy
    if ((Digest $copy) -ne $sha) { throw 'Staged file changed' }
    $request = "$stage/$id.json"
    @{id=$id;content=$content;id_file="$stage/$id.id";title=$title;version=$itemVersion;tags=@('Utility');visibility=3;
      description="Official Windows x64 distribution package for $title. Not a playable Mod. Do not subscribe.";note="Official release $itemVersion"
    } | ConvertTo-Json | Set-Content -LiteralPath $request -Encoding utf8NoBOM
    return $request
}
function Publish-Item($id, $request) {
    Push-Location $stage
    try {
        $receipt = @(& $exe steam-worker publish $request)
        if ($LASTEXITCODE -or !($receipt -contains "PUBLISHED $id 0") -or !($receipt -contains 'DONE publish 1')) {
            throw "No confirmed update of $id. Check Steam before retrying."
        }
    } finally { Pop-Location }
}
function Deploy($config) {
    & npx --yes wrangler deploy --config $config --message "$channel delivery $Version"
    if ($LASTEXITCODE) { throw 'Worker deployment failed' }
}
$sha = Check-Sum $zip
$pin = Digest $rsc
$size = (Get-Item -LiteralPath $zip).Length
if ($size -le 0 -or $size -gt 200MB) { throw 'Invalid archive size' }
if (Test-Path -LiteralPath "$rsc.sha256") { $null = Check-Sum $rsc }
Write-Host "Plan: $channel $Version, archive $sha, RSC $pin"
if ($beta) { Write-Host 'Update Unlisted 3864369932 and 3864369965, verify anonymously, then deploy Network Worker fallback' }
else { Write-Host 'Update Unlisted 3864250545 and 3864250492, verify anonymously, deploy the stable Worker' }
if (!$Apply) {
    Write-Host 'Plan only: apply requires -SteamApiDll (Valve x64), publisher key, clean build and live rollback/release checks.'
    return
}

# Never sign arbitrary local output on a retry.
if (!$IsWindows -or !(Test-Path -LiteralPath "$env:LOCALAPPDATA/RimArchoPublisher/stable-v1.dpapi")) { throw 'Use the Windows publisher account' }
$commit = (git rev-parse HEAD).Trim()
if ($LASTEXITCODE -or !$commit) { throw 'Cannot read HEAD' }
$changes = git status --porcelain
if ($LASTEXITCODE -or $changes) { throw 'Commit local changes first' }
$stage = [IO.Directory]::CreateTempSubdirectory('rimarcho-delivery-').FullName
$oldHome = $env:RIMARCHO_HOME
try {
    $env:RIMARCHO_HOME = "$stage/home"
    foreach ($tool in 'go','node','npx') { $null = Get-Command $tool -ErrorAction Stop }
    $dll = Join-Path $stage 'steam_api64.dll'
    Copy-Item -LiteralPath $SteamApiDll -Destination $dll
    & go run ./scripts/publishcheck $dll
    if ($LASTEXITCODE) { throw 'Expected Valve-signed x64 steam_api64.dll' }
    '294100' | Set-Content -LiteralPath "$stage/steam_appid.txt" -Encoding ascii
    Assert-WindowsStage $zip (Join-Path $OutputDir $base)
    & "$PSScriptRoot/check-workshop-pin.ps1" -Helper $rsc -WindowsBuild $zip
    $built = @(& $exe version)[0]
    if ($LASTEXITCODE -or $built -cnotmatch "^archo $([regex]::Escape($Version)) \($($commit.Substring(0,12)), ") { throw 'Wrong version or commit' }
    if ($beta) {
        SignTool check-base $Version 'unused' 'unused'
    } else {
        $record = Get-Content -LiteralPath "$OutputDir/update-rehearsal-$Version.json" -Raw | ConvertFrom-Json
        if ($record.passed -isnot [bool] -or !$record.passed -or $record.version -ne $Version -or $record.commit -ne $commit.Substring(0,12) -or $record.sha256 -ne $sha) { throw 'Missing stable update rehearsal' }
    }
    SignTool $Version $zip $sha "$stage/feed.json"
    if ($beta) {
        node scripts/network-assets.mjs "$stage/public" "$stage/feed.json" $zip $sha $rsc $pin
        if ($LASTEXITCODE) { throw 'Asset staging failed' }
        Copy-Item scripts/network-worker.toml "$stage/wrangler.toml"
        $config = "$stage/wrangler.toml"
        $packageChannel = 'beta-steam'
        $rscID = 3864369932L
        $clientID = 3864369965L
        $helperRequest = Stage-Item $rscID $rsc 'RimArcho Steam Connector Network Beta' $pin $Version
        $clientRequest = Stage-Item $clientID $zip 'RimArcho Network Beta' $sha $Version
    } else {
        $componentVersion = $Version
        if (Test-Path -LiteralPath connector/pin.json) {
            $saved = Get-Content -LiteralPath connector/pin.json -Raw | ConvertFrom-Json
            if ($saved.sha256 -eq $pin) { $componentVersion = $saved.release.TrimStart('v') }
        }
        $packageChannel = 'stable'
        $rscID = 3864250545L
        $clientID = 3864250492L
        $helperRequest = Stage-Item $rscID $rsc 'RimArcho Steam Connector' $pin $componentVersion
        $clientRequest = Stage-Item $clientID $zip 'RimArcho' $sha $Version

        # Test the candidate Worker without changing the reviewed checkout.
        $files = git ls-files feedback-relay scripts/suspect-verdict.mjs scripts/quiet-reporter.mjs
        if ($LASTEXITCODE -or !$files) { throw 'Cannot list Worker files' }
        foreach ($file in $files) {
            $dest = Join-Path $stage $file
            [void][IO.Directory]::CreateDirectory((Split-Path -Parent $dest))
            Copy-Item -LiteralPath $file -Destination $dest
        }
        $config = "$stage/feedback-relay/wrangler.toml"
        $module = "$stage/feedback-relay/stable-release.mjs"
        $body = [IO.File]::ReadAllText("$stage/feed.json")
        [IO.File]::WriteAllText($module, "export default $body;" + [char]10)
        Push-Location $stage
        try {
            node --test --test-reporter=./scripts/quiet-reporter.mjs 'feedback-relay/*.test.mjs'
            if ($LASTEXITCODE) { throw 'Worker tests failed' }
        } finally { Pop-Location }
    }

    if ($CreateGitHub) { & $CreateGitHub }
    if (!$beta) {
        $latest = gh release view --repo ToumanLin/RimArcho --json tagName --jq .tagName
        if ($LASTEXITCODE -or $latest -cne "v$Version") { throw 'Refusing to replace the latest stable build with another release' }
        $release = gh release view "v$Version" --repo ToumanLin/RimArcho --json 'isDraft,isPrerelease,assets' | ConvertFrom-Json
        if ($LASTEXITCODE -or $release.isDraft -or $release.isPrerelease -or !($release.assets | Where-Object { $_.name -ceq "$base.zip" -and $_.digest -ceq "sha256:$sha" })) { throw 'Not the published stable ZIP' }
    }
    & go run ./scripts/signfeed check-package $packageChannel rsc $pin 2>$null
    if ($LASTEXITCODE) {
        Publish-Item $rscID $helperRequest
        SignTool check-package $packageChannel rsc $pin
    }
    Publish-Item $clientID $clientRequest
    SignTool check-package $packageChannel client $sha
    Deploy $config
    if (!$beta) { Copy-Item -LiteralPath $module -Destination feedback-relay/stable-release.mjs }
    SignTool check-feed $Version $sha $size
    if ($beta) {
        SignTool check-package network rsc $pin
        SignTool check-package network client $sha
    }
    Write-Host "Verified $channel delivery $Version"
} finally {
    $env:RIMARCHO_HOME = $oldHome
    if ((Resolve-Path -LiteralPath $stage).Path -eq $stage -and [IO.Path]::GetDirectoryName($stage) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath()) -and (Split-Path -Leaf $stage) -like 'rimarcho-delivery-*') {
        Remove-Item -LiteralPath $stage -Recurse -Force
    }
}
