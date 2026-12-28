# Publishes a release built by scripts/release.ps1 to GitHub Releases (17 §5 step 7, maintainer
# only): creates tag v<version> on GitHub at the current commit and uploads the Windows ZIP, the
# Linux tarball, the Linux AppImage, the macOS zip when release.ps1 -MacApp put it in -OutputDir (17 §5), and their
# .sha256 files. The notes are CHANGELOG.md's "## <version>" section.
# A prerelease (-rc1 and the like) is marked as one. release.ps1 itself never publishes.
#
#   pwsh scripts/publish-github.ps1 -Version 1.1.0 -DryRun   # every check, nothing created
#   pwsh scripts/publish-github.ps1 -Version 1.1.0
#
# Refuses: a dirty working tree, a commit GitHub does not have yet (push it first), a tag or
# release that already exists, a missing or mismatched asset, binaries built from another
# commit, a stable release without a passing update rehearsal of this ZIP
# (scripts/vm/update-rehearsal.ps1), and a CHANGELOG whose newest version heading is not this version
# (flake.nix reads it). Needs gh, signed in (gh auth login).
param(
    [Parameter(Mandatory = $true)][string]$Version,
    [string]$OutputDir = "dist",
    [string]$Repo = "ToumanLin/RimArcho",
    [string]$NotesFile,
    [switch]$WithDelivery,
    [string]$SteamApiDll,
    [switch]$DryRun
)
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

if ($Version -notmatch '^\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?$') { throw "Version must look like 1.2.3 or 1.2.3-rc1" }
. (Join-Path $PSScriptRoot "publish-preflight.ps1")
$rollback = Get-NetworkBase $Version
if ($WithDelivery) {
    if ($Repo -cne "ToumanLin/RimArcho") { throw "Delivery only supports the official repository" }
    if (!$rollback -and $Version -match '[-+]') { throw 'Delivery requires stable or Network Beta' }
    if (!$DryRun -or $SteamApiDll) { Assert-SteamPath $SteamApiDll }
}
$prerelease = $Version -match '-'
$tag = "v$Version"
if (-not (Get-Command gh -ErrorAction SilentlyContinue)) { throw "gh (GitHub CLI) not found on PATH" }

# flake.nix stamps a Nix build with CHANGELOG.md's newest version heading: the release must be
# that heading, or a Nix build of this commit would name another version (17 §5).
$newest = (Get-Content -LiteralPath CHANGELOG.md -Encoding utf8 | Where-Object { $_ -match '^## (\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?)(\s|$)' } | Select-Object -First 1)
if (-not $newest -or $newest -notmatch "^## $([regex]::Escape($Version))(\s|$)") { throw "CHANGELOG.md's newest version heading is '$newest', not $Version; rename 'Unreleased' to the version first" }

# The release is the commit the binaries were built from, and nothing uncommitted.
$changes = git status --porcelain
if ($LASTEXITCODE -or $changes) { throw "the working tree has uncommitted changes; commit them, rebuild with scripts/release.ps1, then publish" }
$commit = (git rev-parse HEAD).Trim()
$short = $commit.Substring(0, 12)
gh api "repos/$Repo/commits/$commit" --silent 2>$null
if ($LASTEXITCODE -ne 0) { throw "GitHub does not have commit $short yet; push it first (the tag is created there at this commit)" }
if (git tag --list $tag) { throw "tag $tag already exists locally" }
$remote = git ls-remote --tags origin "refs/tags/$tag"
if ($LASTEXITCODE) { throw "Cannot check remote tags" }
if ($remote) { throw "tag $tag already exists on GitHub" }
gh release view $tag --repo $Repo *> $null
if ($LASTEXITCODE -eq 0) { throw "release $tag already exists on GitHub" }

# The Windows ZIP and the Linux tarball, each checked against its .sha256.
$OutputDir = [IO.Path]::GetFullPath($OutputDir, $PWD.Path)
. (Join-Path $PSScriptRoot "workshop-component.ps1")
$helper = Join-Path $OutputDir $component
$digest = (Get-FileHash -LiteralPath $helper -Algorithm SHA256).Hash.ToLowerInvariant()
$kept = Get-WorkshopPin
if ($kept) {
    # RSC's program stays where it is: it must be there, the very file this build pins.
    $there = gh release view $kept.release --repo $Repo --json assets --jq ".assets[]|select(.name==`"$component`")|.digest"
    if ($digest -ne $kept.sha256 -or $there -ne "sha256:$digest") { throw "RSC's program: this build pins $digest, connector/pin.json $($kept.sha256), release $($kept.release) has '$there'" }
    Write-Host "RSC:      unchanged, stays in $($kept.release)"
    $assets = @()
} else {
    $assets = @($helper, "$helper.sha256")
}
foreach ($archive in "archo-$Version-windows-amd64.zip", "archo-$Version-linux-amd64.tar.gz") {
    $path = Join-Path $OutputDir $archive
    $sum = "$path.sha256"
    foreach ($f in $path, $sum) { if (-not (Test-Path -LiteralPath $f -PathType Leaf)) { throw "$f is missing; run scripts/release.ps1 -Version $Version" } }
    $want = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $path).Hash.ToLowerInvariant())  $archive"
    $got = (Get-Content -LiteralPath $sum -Raw).Trim()
    if ($got -ne $want) { throw "$sum does not match $archive" }
    $assets += $path, $sum
}
& (Join-Path $PSScriptRoot "check-workshop-pin.ps1") -Helper $helper -WindowsBuild (Join-Path $OutputDir "archo-$Version-windows-amd64.zip")
# Both programs in the Linux tarball: 1.1.10 went out without the window, rimarcho (17 §5).
$tarball = Join-Path $OutputDir "archo-$Version-linux-amd64.tar.gz"
$names = @(tar -tzf $tarball)
if ($LASTEXITCODE -ne 0) { throw "cannot list $tarball" }
foreach ($prog in "archo", "rimarcho") { if ($names -notcontains $prog) { throw "$tarball has no $prog; rebuild with scripts/release.ps1 -LinuxGUI ci" } }

# The AppImage (17 §5): the window with GTK and WebKitGTK inside, for players without them.
# Required like the window in the tarball; release.ps1 -AppImage put it here.
$appImage = Join-Path $OutputDir "RimArcho-$Version-x86_64.AppImage"
foreach ($f in $appImage, "$appImage.sha256") { if (-not (Test-Path -LiteralPath $f -PathType Leaf)) { throw "$f is missing; rebuild with scripts/release.ps1 -AppImage ci" } }
$want = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $appImage).Hash.ToLowerInvariant())  $(Split-Path -Leaf $appImage)"
if ((Get-Content -LiteralPath "$appImage.sha256" -Raw).Trim() -ne $want) { throw "$appImage.sha256 does not match" }
$fs = [IO.File]::OpenRead($appImage)
try { $b = New-Object byte[] 20; [void]$fs.Read($b, 0, 20) } finally { $fs.Dispose() }
if ($b[0] -ne 0x7F -or $b[1] -ne 0x45 -or $b[2] -ne 0x4C -or $b[3] -ne 0x46 -or $b[4] -ne 2 -or $b[8] -ne 0x41 -or $b[9] -ne 0x49 -or $b[10] -ne 2 -or $b[18] -ne 0x3E) {
    throw "$appImage is not an x86_64 type-2 AppImage"
}
$assets += $appImage, "$appImage.sha256"

# The macOS zip is optional while macOS is experimental; release.ps1 -MacApp checked its
# programs' version and commit when it copied it here.
$mac = Join-Path $OutputDir "archo-$Version-darwin-arm64.zip"
if (Test-Path -LiteralPath $mac) {
    if (-not (Test-Path -LiteralPath "$mac.sha256")) { throw "$mac.sha256 is missing" }
    $want = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $mac).Hash.ToLowerInvariant())  $(Split-Path -Leaf $mac)"
    if ((Get-Content -LiteralPath "$mac.sha256" -Raw).Trim() -ne $want) { throw "$mac.sha256 does not match" }
    # Built from this commit, not left over from another build of the version.
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $z = [IO.Compression.ZipFile]::OpenRead($mac)
    try {
        $e = $z.GetEntry("RimArcho.app/Contents/MacOS/archo")
        if (-not $e) { throw "$mac has no RimArcho.app/Contents/MacOS/archo" }
        $ms = New-Object IO.MemoryStream
        $st = $e.Open(); $st.CopyTo($ms); $st.Close()
        $text = [Text.Encoding]::Latin1.GetString($ms.ToArray())
    } finally { $z.Dispose() }
    if (-not $text.Contains($Version) -or -not $text.Contains($short)) { throw "$mac was not built as $Version from $short; rerun release.ps1 -MacApp with a new Mac build" }
    $assets += $mac, "$mac.sha256"
} else {
    Write-Host "no macOS zip in $OutputDir (release.ps1 -MacApp); publishing without it"
}

if ($rollback) { Assert-GitHubBase $Repo $Version $rollback $assets }
$zip = Join-Path $OutputDir "archo-$Version-windows-amd64.zip"
Assert-WindowsStage $zip (Join-Path $OutputDir "archo-$Version-windows-amd64")

# The Windows build must report this version and commit, not a dirty or older one.
$exe = Join-Path $OutputDir "archo-$Version-windows-amd64\archo.exe"
if (-not (Test-Path -LiteralPath $exe)) { throw "$exe is missing; run scripts/release.ps1 -Version $Version" }
# A built program never runs against the player's real data folder (17 §4): an unreleased
# schema would lock released RimArcho out of it.
function Invoke-Isolated([string]$Exe, [string[]]$Arguments) {
    $saved = $env:RIMARCHO_HOME
    $env:RIMARCHO_HOME = Join-Path ([IO.Path]::GetTempPath()) ("rimarcho-release-" + [guid]::NewGuid().ToString("N"))
    try { & $Exe @Arguments } finally {
        Remove-Item -LiteralPath $env:RIMARCHO_HOME -Recurse -Force -ErrorAction SilentlyContinue
        $env:RIMARCHO_HOME = $saved
    }
}
$built = @(Invoke-Isolated $exe @("version"))[0]
if ($LASTEXITCODE -or $built -cnotmatch "^archo $([regex]::Escape($Version)) \($short, ") { throw "the built archo.exe says '$built', not $Version at $short; rebuild with scripts/release.ps1" }

# A stable release has passed the update rehearsal (17 §5): this very ZIP updated itself in
# the VM. scripts/vm/update-rehearsal.ps1 writes the record beside the ZIP on a pass.
if (-not $prerelease) {
    $zip = Join-Path $OutputDir "archo-$Version-windows-amd64.zip"
    $rec = Join-Path $OutputDir "update-rehearsal-$Version.json"
    $again = "run: pwsh scripts/vm/update-rehearsal.ps1 -Candidate $zip"
    if (-not (Test-Path -LiteralPath $rec)) { throw "no update rehearsal for $Version ($rec); $again" }
    $r = Get-Content -Raw -LiteralPath $rec | ConvertFrom-Json
    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
    if ($r.passed -isnot [bool] -or -not $r.passed -or $r.version -ne $Version -or $r.commit -ne $short -or $r.sha256 -ne $hash) {
        throw "the update rehearsal record does not match this ZIP (passed $($r.passed), $($r.version) at $($r.commit)); $again"
    }
    Write-Host "rehearsal: passed $($r.date) ($Version -> $($r.rehearsal))"
}

# Notes: CHANGELOG.md's section for this version, or -NotesFile.
if ($NotesFile) {
    $notes = Get-Content -LiteralPath $NotesFile -Raw -Encoding utf8
} else {
    $lines = Get-Content -LiteralPath CHANGELOG.md -Encoding utf8
    $start = -1
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match "^## $([regex]::Escape($Version))(\s|$)") { $start = $i + 1; break }
    }
    if ($start -lt 0) { throw "CHANGELOG.md has no '## $Version' section; rename 'Unreleased' to the version first" }
    $end = $lines.Count
    for ($i = $start; $i -lt $lines.Count; $i++) { if ($lines[$i] -match '^## ') { $end = $i; break } }
    if ($end -le $start) { throw "the release notes are empty" }
    $notes = ($lines[$start..($end - 1)] -join "`n").Trim()
}
if ([string]::IsNullOrWhiteSpace($notes)) { throw "the release notes are empty" }
# SignPath Foundation's terms ask for "Code signing policy" on the release pages too (17 §5).
$notes = $notes.TrimEnd() + "`n`n---`n[Code signing policy](https://github.com/$Repo#code-signing-policy) · [Privacy: what goes over the network](https://github.com/$Repo/blob/master/docs/privacy.md#what-goes-over-the-network)"
$notesPath = Join-Path ([IO.Path]::GetTempPath()) "rimarcho-notes-$([guid]::NewGuid()).md"
$ghArgs = @("release", "create", $tag) + $assets + @("--repo", $Repo, "--target", $commit, "--title", "RimArcho $Version", "--notes-file", $notesPath)
if ($prerelease) { $ghArgs += "--prerelease" } else { $ghArgs += "--latest" }
Write-Host "release:  $tag on $Repo at $short$(if ($prerelease) { ' (prerelease)' })"
$assets | ForEach-Object { Write-Host ("asset:    {0} ({1:N0} bytes)" -f (Split-Path -Leaf $_), (Get-Item -LiteralPath $_).Length) }
Write-Host ("notes:    {0} lines from {1}" -f ($notes -split "`n").Count, $(if ($NotesFile) { $NotesFile } else { "CHANGELOG.md" }))
$delivery = Join-Path $PSScriptRoot "publish-delivery.ps1"
if ($DryRun) {
    if ($WithDelivery) { & $delivery -Version $Version -OutputDir $OutputDir -SteamApiDll $SteamApiDll -DryRun }
    Write-Host "dry run: would run gh $($ghArgs -join ' ')"
    return
}
# A combined release creates GitHub only after delivery has prepared the exact
# signed feed, Worker and both Steam upload directories it will use.
$create = {
    gh @ghArgs
    if ($LASTEXITCODE -ne 0) { throw "gh release create failed; check https://github.com/$Repo/releases before retrying" }
    Write-Host "published: https://github.com/$Repo/releases/tag/$tag"
}
try {
    [IO.File]::WriteAllText($notesPath, $notes + "`n", [Text.UTF8Encoding]::new($false))
    if ($WithDelivery) {
        & $delivery -Version $Version -OutputDir $OutputDir -SteamApiDll $SteamApiDll -Apply -CreateGitHub $create
    } else {
        & $create
    }
} finally {
    Remove-Item -LiteralPath $notesPath -ErrorAction SilentlyContinue
}
if (-not $kept -and -not $prerelease) {
    Save-WorkshopPin $tag $digest
    Write-Host "RSC changed: commit connector/pin.json to master, and upload its ZIP to Lanzou (scripts/workshop-zip.ps1)"
}
if (-not $prerelease) {
    $zip = Join-Path $OutputDir "archo-$Version-windows-amd64.zip"
    Write-Host "next (spec 17, section 5, steps 8-10):"
    Write-Host "  ego-browser nodejs -e `"await import('file:///$(($PSScriptRoot -replace '\\', '/'))/publish-lanzou.mjs?zip=$($zip -replace '\\', '/')')`""
    Write-Host "  $exe monitor publish --version $Version   (from $(Get-Location))"
}
