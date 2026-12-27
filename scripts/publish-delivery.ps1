# Called by publish-github.ps1 -WithDelivery. Standalone -Apply also supports
# retrying an existing release or shipping a Windows Network Beta without gh.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Version,
    [string]$OutputDir = 'dist',
    [string]$SteamApiDll,
    [switch]$Apply,
    [switch]$DryRun
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
if ($Apply -and $DryRun) { throw 'Choose either a plan or an upload' }
$beta = $Version -cmatch '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.([1-9]\d*)-network\.[1-9]\d*$'
if (!$beta -and $Version -cnotmatch '^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$') { throw 'Expected a stable or Network Beta version' }
$channel = if ($beta) {'network'} else {'stable'}
$OutputDir = [IO.Path]::GetFullPath($OutputDir)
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
function Publish-Item($id,$file,$title,$sha,$itemVersion) {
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
if (!$Apply) { return }

# Never sign arbitrary local output on a retry.
if (!$IsWindows -or !(Test-Path -LiteralPath "$env:LOCALAPPDATA/RimArchoPublisher/stable-v1.dpapi")) { throw 'Use the Windows publisher account' }
$commit = (git rev-parse HEAD).Trim()
if ($LASTEXITCODE -or (git status --porcelain)) { throw 'Commit local changes first' }
$stage = [IO.Directory]::CreateTempSubdirectory('rimarcho-delivery-').FullName
$oldHome = $env:RIMARCHO_HOME
try {
    $env:RIMARCHO_HOME = "$stage/home"
    $built = @(& $exe version)[0]
    if ($LASTEXITCODE -or $built -notmatch "^archo $([regex]::Escape($Version)) \($($commit.Substring(0,12)), ") { throw 'Wrong version or commit' }
    $archive = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        foreach ($name in 'archo.exe','RimArcho.exe') {
            $entries = @($archive.Entries | Where-Object FullName -eq $name)
            if ($entries.Count -ne 1) { throw "Missing or duplicate program $name" }
            $stream = $entries[0].Open()
            try { $actual = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($stream)) } finally { $stream.Dispose() }
            if ($actual -ne (Digest "$OutputDir/$base/$name")) { throw 'Archive differs from build' }
            if (![Text.Encoding]::Latin1.GetString([IO.File]::ReadAllBytes("$OutputDir/$base/$name")).Contains($pin)) { throw 'RSC pin differs from build' }
        }
    } finally { $archive.Dispose() }
    if ($beta) {
        SignTool check-base $Version 'unused' 'unused'
    } else {
        $record = Get-Content "$OutputDir/update-rehearsal-$Version.json" -Raw | ConvertFrom-Json
        if (!$record.passed -or $record.version -ne $Version -or $record.commit -ne $commit.Substring(0,12) -or $record.sha256 -ne $sha) { throw 'Missing stable update rehearsal' }
        $latest = gh release view --repo ToumanLin/RimArcho --json tagName --jq .tagName
        if ($LASTEXITCODE -or $latest -cne "v$Version") { throw 'Refusing to replace the latest stable build with another release' }
        $release = gh release view "v$Version" --repo ToumanLin/RimArcho --json isDraft,isPrerelease,assets | ConvertFrom-Json
        if ($LASTEXITCODE -or $release.isDraft -or $release.isPrerelease -or !($release.assets | Where-Object { $_.name -ceq "$base.zip" -and $_.digest -ceq "sha256:$sha" })) { throw 'Not the published stable ZIP' }
    }
    if ((Split-Path -Leaf $SteamApiDll) -ne 'steam_api64.dll') { throw 'Supply the publisher Steam API library' }
        Copy-Item -LiteralPath $SteamApiDll -Destination "$stage/steam_api64.dll"
        '294100' | Set-Content "$stage/steam_appid.txt" -Encoding ascii
    SignTool $Version $zip $sha "$stage/feed.json"
    if ($beta) {
        node scripts/network-assets.mjs "$stage/public" "$stage/feed.json" $zip $sha $rsc $pin
        if ($LASTEXITCODE) { throw 'Asset staging failed' }
        Copy-Item scripts/network-worker.toml "$stage/wrangler.toml"
        & go run ./scripts/signfeed check-package beta-steam rsc $pin 2>$null
        if ($LASTEXITCODE) {
            Publish-Item 3864369932L $rsc 'RimArcho Steam Connector Network Beta' $pin $Version
            SignTool check-package beta-steam rsc $pin
        }
        Publish-Item 3864369965L $zip 'RimArcho Network Beta' $sha $Version
        SignTool check-package beta-steam client $sha
        Deploy "$stage/wrangler.toml"
    } else {
        $componentVersion = $Version
        $saved = Get-Content connector/pin.json -Raw | ConvertFrom-Json
        if ($saved.sha256 -eq $pin) { $componentVersion = $saved.release.TrimStart('v') }
        & go run ./scripts/signfeed check-package stable rsc $pin 2>$null
        if ($LASTEXITCODE) {
            Publish-Item 3864250545L $rsc 'RimArcho Steam Connector' $pin $componentVersion
            SignTool check-package stable rsc $pin
        }
        Publish-Item 3864250492L $zip 'RimArcho' $sha $Version
        SignTool check-package stable client $sha
        $body = [IO.File]::ReadAllText("$stage/feed.json")
        [IO.File]::WriteAllText("$PWD/feedback-relay/stable-release.mjs", "export default $body;" + [char]10)
        node --test --test-reporter=./scripts/quiet-reporter.mjs 'feedback-relay/*.test.mjs'
        if ($LASTEXITCODE) { throw 'Worker tests failed' }
        Deploy feedback-relay/wrangler.toml
    }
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
