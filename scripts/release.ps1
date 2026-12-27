# Builds a release: archo.exe and RimArcho.exe (pure Go, no cgo, no runtime to install; the same
# program, RimArcho.exe linked as a Windows GUI so a double click opens the window, 16 §8.1)
# with the version stamped in through -ldflags, plus README, CHANGELOG and LICENSE, and from
# 1.0.6 on README.zh-CN.md and skills/.
# Archo Monitor, the in-game companion mod (19 §6), is
# built by monitor/build.ps1 (needs the .NET SDK 10; game references come from NuGet) and
# shipped under monitor/ArchoMonitor/.
#
#   pwsh scripts/release.ps1 -Version 0.5.0            # tests, then dist/archo-0.5.0-windows-amd64.zip and .zip.sha256
#   pwsh scripts/release.ps1 -Version 0.5.0 -SkipTests
#
# Outputs go to -OutputDir (default dist/); the script never pushes or publishes.
# -GOOS linux builds only the Linux tarball. The default builds both platforms.
# -LinuxGUI puts rimarcho, the Linux GUI, in the tarball (17 §5); without it the Linux build is
# refused (-NoLinuxGUI allows one for a test build). It needs cgo and GTK, so CI's
# linux-gui job builds it. Pass the downloaded artifact's path, or "ci" to download it with gh
# from the workflow_dispatch run of this commit (gh workflow run ci.yml -f version=<version>).
# -AppImage adds RimArcho-<version>-x86_64.AppImage (17 §5): the window with GTK and WebKitGTK
# inside, built by scripts/release-appimage.sh in CI's linux-appimage job. Pass its path (its
# .sha256 beside it) or "ci"; like -LinuxGUI it is required (-NoLinuxGUI skips both for a test build).
#
# The Windows ZIP can come from CI as well (17 §5): CI's windows-release job runs this script
# with -StageOnly (the folder, no archive), has SignPath sign the executables and Monitor's DLLs
# once signing is set up (the SIGNPATH_* repository variables, 17 §5), then runs it
# with -PackageOnly (archive and checksum of that folder). -FromCI downloads that ZIP for HEAD instead of building it here,
# and implies -LinuxGUI ci, -AppImage ci and -MacApp ci. The local build stays the fallback.
# -MacApp adds the macOS release (17 §5): archo-<version>-darwin-arm64.zip with RimArcho.app,
# built on a Mac by scripts/release-mac.sh (the window needs cgo and Apple's SDK) or by CI's
# macos job. Pass that zip's path (its .sha256 beside it), or "ci" for the artifact of the
# workflow_dispatch run of this commit. It must be this version, built from this commit.
#
#   gh workflow run ci.yml --ref <branch> -f version=1.2.0     # after pushing the release commit
#   pwsh scripts/release.ps1 -Version 1.2.0 -FromCI
param(
    [Parameter(Mandatory = $true)][string]$Version,
    [ValidateSet("windows", "linux")][string]$GOOS = "windows",
    [ValidateSet("amd64")][string]$GOARCH = "amd64",
    [string]$OutputDir = "dist",
    [string]$LinuxGUI = "",
    [switch]$NoLinuxGUI,
    [string]$AppImage = "",
    [string]$MacApp = "",
    [switch]$SkipTests,
    [switch]$StageOnly,
    [switch]$PackageOnly,
    [switch]$FromCI
)
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

if ($Version -notmatch '^\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?$') { throw "Version must look like 1.2.3 or 1.2.3-rc1" }
. (Join-Path $PSScriptRoot "publish-preflight.ps1")
$rollback = Get-NetworkBase $Version
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $local = Join-Path $env:LOCALAPPDATA "Programs\go\bin"
    if (Test-Path (Join-Path $local "go.exe")) { $env:Path = "$local;$env:Path" } else { throw "go not found on PATH" }
}

if (@($StageOnly, $PackageOnly, $FromCI | Where-Object { $_ }).Count -gt 1) { throw "-StageOnly, -PackageOnly and -FromCI exclude each other" }
if (($StageOnly -or $PackageOnly -or $FromCI) -and $GOOS -ne "windows") { throw "-StageOnly, -PackageOnly and -FromCI are for the Windows ZIP only" }
if ($FromCI -and -not $LinuxGUI) { $LinuxGUI = "ci" }
if ($FromCI -and -not $MacApp) { $MacApp = "ci" }
if ($FromCI -and -not $AppImage) { $AppImage = "ci" }
if ($MacApp -and $GOOS -ne "windows") { throw "-MacApp goes with the Windows build (the default)" }
if ($AppImage -and $GOOS -ne "windows") { throw "-AppImage goes with the Windows build (the default)" }
# What the end of the build refuses is refused before it starts: a release without -AppImage or
# -LinuxGUI used to throw only after the tests and the finished Windows ZIP (regression round
# 2026-12-11 W1). -StageOnly and -PackageOnly make the Windows folder or ZIP alone.
if (-not $NoLinuxGUI -and -not $StageOnly -and -not $PackageOnly) {
    if ($GOOS -eq "windows" -and -not $AppImage) { throw "the release needs the AppImage: pass -AppImage ci (after gh workflow run ci.yml -f version=$Version) or -AppImage <path>; -NoLinuxGUI only for a test build" }
    if (-not $LinuxGUI) { throw "the Linux tarball needs rimarcho, the window: pass -LinuxGUI ci (after gh workflow run ci.yml -f version=$Version) or -LinuxGUI <path>; -NoLinuxGUI only for a test build" }
}

$commit = (git rev-parse --short=12 HEAD 2>$null)
if (-not $commit) { $commit = "unknown" }
if (git status --porcelain 2>$null) { $commit += "-dirty" }
$date = (Get-Date).ToUniversalTime().ToString("yyyy-MM-dd")

if (-not $SkipTests -and -not $PackageOnly -and -not $FromCI) {
    # Test product code and build helpers, plus the maintained corpus-tool suites.
    # tmp/ is disposable diagnostics; other spikes are development/measurement programs.
    # Keep tested spikes explicit so local experiments cannot enter the release gate.
    # Scale checks run only with RIMARCHO_SCALE_TESTS=1; set it for scan or TUI speed changes.
    # -count=1 reruns tests without recording the costly Windows file-access test cache.
    # On Windows, scripts/preflight.ps1 runs CI's check and linux jobs locally (gofmt, vet,
    # staticcheck, every tracked package's tests, Linux in WSL); it covers the list below.
    if ($GOOS -eq "windows" -and $env:OS -eq "Windows_NT") {
        Write-Host "scripts/preflight.ps1"
        & (Join-Path $PSScriptRoot "preflight.ps1")
        if ($LASTEXITCODE -ne 0) { throw "preflight failed" }
    } else {
        Write-Host "go test -count=1 ./internal/... ./cmd/... ./scripts/... ./spikes/hugslogs ./spikes/corpuslabel"
        go test -count=1 ./internal/... ./cmd/... ./scripts/... ./spikes/hugslogs ./spikes/corpuslabel
        if ($LASTEXITCODE -ne 0) { throw "tests failed" }
    }
}

$name = "archo-$Version-$GOOS-$GOARCH"
$OutputDir = [IO.Path]::GetFullPath($OutputDir, $PWD.Path)
$out = Join-Path $OutputDir $name
# -PackageOnly archives the folder -StageOnly built (and SignPath signed), so it keeps it.
if ($PackageOnly -and -not (Test-Path -LiteralPath (Join-Path $out "archo.exe"))) { throw "-PackageOnly needs the folder -StageOnly builds: $out" }
if (-not $PackageOnly -and (Test-Path $out)) { Remove-Item -Recurse -Force $out }
# A rebuild of the same version (after committing) replaces the archive and its checksum too.
foreach ($old in "$out.zip", "$out.zip.sha256", "$out.tar.gz", "$out.tar.gz.sha256") {
    if (Test-Path -LiteralPath $old) { Remove-Item -LiteralPath $old }
}
New-Item -ItemType Directory -Force $out | Out-Null

# -FromCI: the ZIP and checksum of CI's windows-release job for HEAD (artifact
# archo-windows-amd64 of the successful workflow_dispatch run), checked against each other and
# extracted into the staging folder, which publish-github.ps1 reads.
function Get-WindowsFromCI {
    $sha = (git rev-parse HEAD)
    $runs = gh run list --workflow ci.yml --commit $sha --event workflow_dispatch --status success --limit 1 --json databaseId | ConvertFrom-Json
    if ($LASTEXITCODE -ne 0 -or -not $runs) { throw "no successful workflow_dispatch CI run for $sha; run: gh workflow run ci.yml --ref <branch> -f version=$Version" }
    $id = $runs[0].databaseId
    $dir = Join-Path ([IO.Path]::GetTempPath()) "archo-windows-$Version-$id"
    if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
    gh run download $id -n archo-windows-amd64 -D $dir
    if ($LASTEXITCODE -ne 0) { throw "gh run download of archo-windows-amd64 from run $id failed (dispatched without -f version?)" }
    $zipName = "$name.zip"
    foreach ($f in $zipName, "$zipName.sha256", "RimArcho.Workshop-win-x64.exe", "RimArcho.Workshop-win-x64.exe.sha256") {
        if (-not (Test-Path -LiteralPath (Join-Path $dir $f))) { throw "CI run $id has no $f (dispatched with another version?)" }
        Copy-Item -LiteralPath (Join-Path $dir $f) (Join-Path $OutputDir $f)
    }
    Remove-Item -Recurse -Force $dir
    $zip = Join-Path $OutputDir $zipName
    $want = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant())  $zipName"
    if ((Get-Content -LiteralPath "$zip.sha256" -Raw).Trim() -ne $want) { throw "$zipName from CI run $id does not match its .sha256" }
    Expand-Archive -LiteralPath $zip -DestinationPath $out
    Write-Host "Windows ZIP from CI run $id"
    foreach ($f in "archo.exe", "RimArcho.exe") {
        $sig = Get-AuthenticodeSignature -LiteralPath (Join-Path $out $f)
        Write-Host ("  {0}: {1}{2}" -f $f, $sig.Status, $(if ($sig.SignerCertificate) { ", " + $sig.SignerCertificate.Subject } else { "" }))
    }
}

$pkg = "github.com/ToumanLin/RimArcho/internal/buildinfo"
$ldflags = "-s -w -X $pkg.Version=$Version -X $pkg.Commit=$commit -X $pkg.Date=$date"
. (Join-Path $PSScriptRoot "workshop-component.ps1")
$helper = Join-Path $OutputDir $component
# The optional Workshop engine ships as a separate release asset. Both Go
# programs pin its digest; no runtime, installer or helper in the main zip. It is built only
# when connector/ changed since the release connector/pin.json names (workshop-component.ps1).
if ($GOOS -eq "windows" -and $GOARCH -eq "amd64" -and -not $PackageOnly -and -not $FromCI) {
    $kept = Get-WorkshopPin
    if ($kept) {
        Write-Host "connector/ unchanged: RSC's program of $($kept.release)"
        Get-WorkshopComponent $kept $helper
        $carrier = $kept.release
    } else {
        Write-Host "connector/ changed: this release carries RSC's program"
        dotnet restore connector/Workshop.csproj --locked-mode
        if ($LASTEXITCODE) { throw "Workshop restore failed" }
        dotnet publish connector/Workshop.csproj --no-restore -c Release -o (Join-Path $OutputDir "connector-build")
        if ($LASTEXITCODE) { throw "Workshop build failed" }
        Copy-Item (Join-Path $OutputDir "connector-build/RimArcho.Workshop.exe") $helper -Force
        $carrier = "v$Version"
    }
    if ($IsWindows) {
        & $helper --self-test
        if ($LASTEXITCODE) { throw "Workshop offline checks failed" }
    }
    $pin = (Get-FileHash -LiteralPath $helper -Algorithm SHA256).Hash.ToLowerInvariant()
    "$pin  $component" | Set-Content "$helper.sha256" -Encoding ascii
    $ldflags += " -X github.com/ToumanLin/RimArcho/internal/app.workshopDigest=$pin -X github.com/ToumanLin/RimArcho/internal/app.workshopRelease=$carrier"
}
# -buildvcs=false: Go would otherwise stamp a module pseudo-version derived from the nearest git
# tag, which differs between CI's shallow clone and a local clone, so the same commit would not
# build the same bytes. The commit is stamped above; only dev builds read the VCS stamp.
$exe = if ($GOOS -eq "windows") { "archo.exe" } else { "archo" }
# Windows resources (16 §8.6): the keystone icon and the version information, written as a
# .syso next to main.go before each build (the two exes differ in their description) and
# removed afterwards; the .syso is never committed.
$syso = "cmd/archo/rsrc_windows_$GOARCH.syso"
function Write-Res([string]$file, [string]$desc) {
    if ($GOOS -ne "windows" -or $GOARCH -ne "amd64") { return }
    Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
    go run ./scripts/winres -version $Version -exe $file -desc $desc -o $syso
    if ($LASTEXITCODE -ne 0) { throw "winres failed" }
    $env:GOOS = $GOOS; $env:GOARCH = $GOARCH
}
if ($FromCI) {
    Get-WindowsFromCI
} elseif (-not $PackageOnly) {
$env:CGO_ENABLED = "0"; $env:GOOS = $GOOS; $env:GOARCH = $GOARCH
try {
    Write-Res $exe "RimArcho command line"
    Write-Host "go build $exe ($Version, $commit, $date)"
    go build -trimpath -buildvcs=false -ldflags $ldflags -o (Join-Path $out $exe) ./cmd/archo
    if ($LASTEXITCODE -ne 0) { throw "build failed" }
    if ($GOOS -eq "windows") {
        Write-Res "RimArcho.exe" "RimArcho"
        Write-Host "go build RimArcho.exe (Windows GUI)"
        go build -trimpath -buildvcs=false -ldflags "$ldflags -H windowsgui -X $pkg.GUI=1" -o (Join-Path $out "RimArcho.exe") ./cmd/archo
        if ($LASTEXITCODE -ne 0) { throw "build failed" }
    }
} finally {
    if (Test-Path $syso) { Remove-Item $syso }
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}

# rimarcho, the Linux GUI (16 §8.1), comes from CI: it links GTK and WebKitGTK through cgo,
# which this script cannot build. It must be this version, built from this commit.
function Get-LinuxGUI([string]$from) {
    if ($from -eq "ci") {
        $sha = (git rev-parse HEAD)
        $runs = gh run list --workflow ci.yml --commit $sha --event workflow_dispatch --status success --limit 1 --json databaseId | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0 -or -not $runs) { throw "no successful workflow_dispatch CI run for $sha; run: gh workflow run ci.yml --ref <branch> -f version=$Version" }
        $dir = Join-Path ([IO.Path]::GetTempPath()) "rimarcho-$Version-$($runs[0].databaseId)"
        if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
        gh run download $runs[0].databaseId -n rimarcho-linux-amd64 -D $dir
        if ($LASTEXITCODE -ne 0) { throw "gh run download failed" }
        $from = Join-Path $dir "rimarcho"
    }
    if (-not (Test-Path -LiteralPath $from -PathType Leaf)) { throw "rimarcho not found: $from" }
    $text = [Text.Encoding]::Latin1.GetString([IO.File]::ReadAllBytes((Resolve-Path -LiteralPath $from).Path))
    if (-not $text.StartsWith("$([char]0x7F)ELF")) { throw "$from is not a Linux program" }
    if (-not $text.Contains($Version)) { throw "$from does not carry version $Version (dispatch CI with -f version=$Version)" }
    $clean = $commit -replace '-dirty$', ''
    if ($clean -ne "unknown" -and -not $text.Contains($clean)) { throw "$from was not built from commit $clean" }
    return $from
}
if ($GOOS -eq "linux" -and $LinuxGUI) {
    $gui = Get-LinuxGUI $LinuxGUI
    Write-Host "rimarcho (Linux GUI, from CI): $gui"
    Copy-Item -LiteralPath $gui (Join-Path $out "rimarcho")
} elseif ($GOOS -eq "linux" -and $NoLinuxGUI) {
    Write-Host "-NoLinuxGUI: the Linux tarball has archo only, without the window (rimarcho); not for a release"
} elseif ($GOOS -eq "linux") {
    # 1.1.10 went out without rimarcho after a printed note: the Linux window is part of every
    # release (17 §5), so a tarball without it is refused, not noted.
    throw "the Linux tarball needs rimarcho, the window: pass -LinuxGUI ci (after gh workflow run ci.yml -f version=$Version) or -LinuxGUI <path>; -NoLinuxGUI only for a test build"
}

Copy-Item README.md, CHANGELOG.md, LICENSE $out

# README.zh-CN.md and skills/ (agent skills, such as rimworld-probe) from 1.0.6 on: 1.0.0's
# own update rejects a zip with top-level entries it does not know, and 1.0.5 knows these
# (selfupdate.Files). Updaters up to 1.0.x accept only selfupdate.Files, so the first release
# after 1.0.x packs nothing else; from the next one a new top-level entry may be added here
# directly (17 §5.1 step 3). Only files tracked by git go in, never local build output.
if ([version]($Version -replace '[-+].*$', '') -ge [version]"1.0.6") {
    Copy-Item README.zh-CN.md $out
    $skillFiles = @(git ls-files skills)
    if ($LASTEXITCODE -ne 0 -or $skillFiles.Count -eq 0) { throw "git ls-files skills found nothing" }
    foreach ($f in $skillFiles) {
        $dest = Join-Path $out $f
        New-Item -ItemType Directory -Force (Split-Path -Parent $dest) | Out-Null
        Copy-Item $f $dest
    }
} else {
    Write-Host "README.zh-CN.md and skills/ are packed from 1.0.6 on (older updaters reject them)"
}
# The READMEs link to docs/ and UserGuide/, which the release does not carry: to GitHub.
go run ./scripts/readmelinks -dir $out -version $Version
if ($LASTEXITCODE -ne 0) { throw "README links failed" }

# Archo Monitor (19 §6): built for 1.5, 1.6 and 1.7 with monitor/VERSION and shipped as
# monitor/ArchoMonitor/, where RimArcho finds it next to the exe.
Write-Host "building Archo Monitor"
& (Join-Path $PSScriptRoot "..\monitor\build.ps1") -Out (Join-Path $out "monitor\ArchoMonitor")
if (-not (Test-Path (Join-Path $out "monitor\ArchoMonitor\About\About.xml"))) { throw "Archo Monitor build produced no About.xml" }
}

if ($GOOS -eq "windows") {
    & (Join-Path $PSScriptRoot "check-workshop-pin.ps1") -Helper $helper -WindowsBuild $out
}
if ($StageOnly) {
    Get-ChildItem -LiteralPath $out -Recurse -File | ForEach-Object { "  {0}  {1:N0}" -f $_.FullName, $_.Length }
    Write-Host "staged $out (no archive: -StageOnly; sign, then run with -PackageOnly)"
    return
}

if ($GOOS -eq "linux") {
    $archive = "$out.tar.gz"
    go run ./scripts/releasetar -dir $out -out $archive
    if ($LASTEXITCODE -ne 0) { throw "tar.gz packaging failed" }
} elseif ($FromCI) {
    $archive = "$out.zip"
} else {
    $archive = "$out.zip"
    Compress-Archive -Path (Join-Path $out "*") -DestinationPath $archive
    Assert-WindowsStage $archive $out
}

# sha256sum format is shared by both platforms (17 §5.1); -FromCI keeps CI's, checked above.
$archiveName = Split-Path -Leaf $archive
if (-not $FromCI) {
    $hash = (Get-FileHash -Algorithm SHA256 $archive).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText("$archive.sha256", "$hash  $archiveName`n", [Text.Encoding]::ASCII)
}
Write-Host ("dist: {0} ({1:N0} bytes)" -f $archive, (Get-Item $archive).Length)
Get-ChildItem -LiteralPath $out -Recurse -File | ForEach-Object { "  {0}  {1:N0}" -f $_.FullName, $_.Length }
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
if ($GOOS -eq "windows" -and $env:OS -eq "Windows_NT") {
    $built = (Invoke-Isolated (Join-Path $out $exe) @("version") | Select-Object -First 1)
    Write-Host $built
    $clean = $commit -replace '-dirty$', ''
    if ($FromCI -and $built -notmatch "^archo $([regex]::Escape($Version)) \($([regex]::Escape($clean)), ") { throw "the CI build says '$built', not $Version at $clean" }
}
# The macOS zip (17 §5): checked against its .sha256, RimArcho.app alone at its top, both
# programs Mach-O arm64, archo carrying this version and commit; copied into -OutputDir.
function Add-MacApp([string]$from) {
    $zipName = "archo-$Version-darwin-arm64.zip"
    if ($from -eq "ci") {
        $sha = (git rev-parse HEAD)
        $runs = gh run list --workflow ci.yml --commit $sha --event workflow_dispatch --status success --limit 1 --json databaseId | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0 -or -not $runs) { throw "no successful workflow_dispatch CI run for $sha; run: gh workflow run ci.yml --ref <branch> -f version=$Version" }
        $dir = Join-Path ([IO.Path]::GetTempPath()) "archo-darwin-$Version-$($runs[0].databaseId)"
        if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
        gh run download $runs[0].databaseId -n archo-darwin-arm64 -D $dir
        if ($LASTEXITCODE -ne 0) { throw "gh run download of archo-darwin-arm64 failed (dispatched without -f version?)" }
        $from = Join-Path $dir $zipName
    }
    if ((Split-Path -Leaf $from) -ne $zipName) { throw "-MacApp must be $zipName, not $from" }
    foreach ($f in $from, "$from.sha256") { if (-not (Test-Path -LiteralPath $f -PathType Leaf)) { throw "$f not found" } }
    $want = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $from).Hash.ToLowerInvariant())  $zipName"
    if ((Get-Content -LiteralPath "$from.sha256" -Raw).Trim() -ne $want) { throw "$zipName does not match its .sha256" }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $z = [IO.Compression.ZipFile]::OpenRead((Resolve-Path -LiteralPath $from).Path)
    try {
        $tops = @($z.Entries | ForEach-Object { ($_.FullName -split '/')[0] } | Sort-Object -Unique)
        if ($tops.Count -ne 1 -or $tops[0] -ne "RimArcho.app") { throw "$zipName must hold RimArcho.app alone, not: $($tops -join ', ')" }
        foreach ($p in "archo", "RimArcho") {
            $e = $z.GetEntry("RimArcho.app/Contents/MacOS/$p")
            if (-not $e) { throw "$zipName has no RimArcho.app/Contents/MacOS/$p" }
            $ms = New-Object IO.MemoryStream
            $s = $e.Open(); $s.CopyTo($ms); $s.Close()
            $b = $ms.ToArray()
            if ($b.Length -lt 8 -or $b[0] -ne 0xCF -or $b[1] -ne 0xFA -or $b[2] -ne 0xED -or $b[3] -ne 0xFE -or $b[4] -ne 0x0C -or $b[7] -ne 0x01) { throw "$p in $zipName is not an arm64 Mac program" }
            $text = [Text.Encoding]::Latin1.GetString($b)
            if (-not $text.Contains($Version)) { throw "$p in $zipName does not carry version $Version" }
            $clean = $commit -replace '-dirty$', ''
            if ($clean -ne "unknown" -and -not $text.Contains($clean)) { throw "$p in $zipName was not built from commit $clean" }
        }
    } finally { $z.Dispose() }
    $to = Join-Path $OutputDir $zipName
    if ([IO.Path]::GetFullPath($from, $PWD.Path) -ne [IO.Path]::GetFullPath($to)) {
        Copy-Item -LiteralPath $from $to -Force
        Copy-Item -LiteralPath "$from.sha256" "$to.sha256" -Force
    }
    Write-Host ("macOS: {0} ({1:N0} bytes)" -f $to, (Get-Item -LiteralPath $to).Length)
}

# The AppImage (17 §5): checked against its .sha256, an x86_64 ELF with the AppImage type-2
# magic; copied into -OutputDir. CI built it from the rimarcho that -LinuxGUI ci checks.
function Add-AppImage([string]$from) {
    $fileName = "RimArcho-$Version-x86_64.AppImage"
    if ($from -eq "ci") {
        $sha = (git rev-parse HEAD)
        $runs = gh run list --workflow ci.yml --commit $sha --event workflow_dispatch --status success --limit 1 --json databaseId | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0 -or -not $runs) { throw "no successful workflow_dispatch CI run for $sha; run: gh workflow run ci.yml --ref <branch> -f version=$Version" }
        $dir = Join-Path ([IO.Path]::GetTempPath()) "rimarcho-appimage-$Version-$($runs[0].databaseId)"
        if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
        gh run download $runs[0].databaseId -n rimarcho-appimage-x86_64 -D $dir
        if ($LASTEXITCODE -ne 0) { throw "gh run download of rimarcho-appimage-x86_64 failed (dispatched without -f version?)" }
        $from = Join-Path $dir $fileName
    }
    if ((Split-Path -Leaf $from) -ne $fileName) { throw "-AppImage must be $fileName, not $from" }
    foreach ($f in $from, "$from.sha256") { if (-not (Test-Path -LiteralPath $f -PathType Leaf)) { throw "$f not found" } }
    Test-AppImage $from $fileName
    $to = Join-Path $OutputDir $fileName
    if ([IO.Path]::GetFullPath($from, $PWD.Path) -ne [IO.Path]::GetFullPath($to)) {
        Copy-Item -LiteralPath $from $to -Force
        Copy-Item -LiteralPath "$from.sha256" "$to.sha256" -Force
    }
    Write-Host ("AppImage: {0} ({1:N0} bytes)" -f $to, (Get-Item -LiteralPath $to).Length)
}
# publish-github.ps1 repeats these checks before it uploads the AppImage.
function Test-AppImage([string]$path, [string]$fileName) {
    $want = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $path).Hash.ToLowerInvariant())  $fileName"
    if ((Get-Content -LiteralPath "$path.sha256" -Raw).Trim() -ne $want) { throw "$fileName does not match its .sha256" }
    $fs = [IO.File]::OpenRead((Resolve-Path -LiteralPath $path).Path)
    try { $b = New-Object byte[] 20; [void]$fs.Read($b, 0, 20) } finally { $fs.Dispose() }
    # ELF, 64-bit, "AI" 2 at byte 8 (AppImage type 2), e_machine 0x3E (x86-64)
    if ($b[0] -ne 0x7F -or $b[1] -ne 0x45 -or $b[2] -ne 0x4C -or $b[3] -ne 0x46 -or $b[4] -ne 2 -or $b[8] -ne 0x41 -or $b[9] -ne 0x49 -or $b[10] -ne 2 -or $b[18] -ne 0x3E) {
        throw "$fileName is not an x86_64 type-2 AppImage"
    }
}

if ($GOOS -eq "windows" -and -not $PackageOnly) {
    if ($MacApp) { Add-MacApp $MacApp } else { Write-Host "no -MacApp: no macOS zip (scripts/release-mac.sh on a Mac, or CI's macos job)" }
    if ($AppImage) {
        Add-AppImage $AppImage
    } elseif ($NoLinuxGUI) {
        Write-Host "-NoLinuxGUI: no AppImage; not for a release"
    } else {
        throw "the release needs the AppImage: pass -AppImage ci (after gh workflow run ci.yml -f version=$Version) or -AppImage <path>; -NoLinuxGUI only for a test build"
    }
    & $PSCommandPath -Version $Version -GOOS linux -GOARCH $GOARCH -OutputDir $OutputDir -LinuxGUI $LinuxGUI -NoLinuxGUI:$NoLinuxGUI -SkipTests
    # The publishing steps (17 §5 steps 7-10), in order; this script runs none of them.
    $root = (Get-Location).Path
    $zip = Join-Path $OutputDir "archo-$Version-windows-amd64.zip"
    $built = Join-Path $out "archo.exe"
    $lanzou = "file:///" + ((Join-Path $PSScriptRoot "publish-lanzou.mjs") -replace '\\', '/')
    Write-Host ""
    Write-Host "built $Version; to publish (spec 17, section 5), from $root, after committing and pushing:"
    if ($Version -notmatch '-') {
        Write-Host "  before 7, the update rehearsal (must PASS; publish-github.ps1 refuses without it):"
        Write-Host "           pwsh scripts/vm/update-rehearsal.ps1 -Candidate $zip"
    }
    Write-Host "  7. GitHub:  pwsh scripts/publish-github.ps1 -Version $Version -DryRun   (then without -DryRun)"
    if ($rollback) {
        Write-Host "  Network Beta: GitHub prerelease only over latest stable v$rollback. For combined delivery add -WithDelivery -SteamApiDll <absolute-path-to-steam_api64.dll> to step 7."
        Write-Host "  Network Beta: pwsh scripts/publish-delivery.ps1 -Version $Version -DryRun (replace -DryRun with -Apply -SteamApiDll <absolute-path-to-steam_api64.dll> to publish without GitHub)"
    } elseif ($Version -match '-') {
        Write-Host "  prerelease: GitHub only; no Lanzou, no Workshop"
    } else {
        Write-Host "  For signed delivery include -WithDelivery -SteamApiDll <path-to-steam_api64.dll> in step 7"
        Write-Host "  8. Lanzou:   ego-browser nodejs -e `"await import('$lanzou`?zip=$($zip -replace '\\', '/')')`""
        Write-Host "  9. Workshop: $built monitor publish --version $Version --dry-run   (then without --dry-run)"
        Write-Host " 10. Verify:   an older build's 'archo update --check' lists github, monitor and lanzou with $Version"
    }
    if ($commit -match '-dirty') { Write-Host "warning: built from a dirty tree; publish-github.ps1 refuses it. Commit and rebuild." }
    if (-not $FromCI) { Write-Host "note: built here, not code-signed; a signed ZIP comes from CI (-FromCI, 17 section 5)" }
}
