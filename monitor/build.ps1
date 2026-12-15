# Builds Archo Monitor (docs/specs 17 §5, 19 §6): the same source for 1.5 and 1.6 (net472,
# Mono, Harmony 2.x) and 1.7 (net10.0, .NET 10, Harmony 3.x), then assembles the mod folder:
#
#   monitor/out/ArchoMonitor/
#     About/About.xml        modVersion = monitor/VERSION (or explicit -Version)
#     About/ModIcon.png      crayon Archo's head (committed, 256 px)
#     About/Preview.png      a still of the Workshop preview GIF (committed, 640x360)
#     LoadFolders.xml
#     Strings/<language>/*.xml  Monitor's own texts; no Languages folder (GitHub #83)
#     LICENSE
#     1.5/Assemblies/ArchoMonitor.dll
#     1.6/Assemblies/ArchoMonitor.dll
#     1.7/Assemblies/ArchoMonitor.dll
#     Corpus/corpus.json.gz  with -Corpus: the weekly log-corpus bundle (05 §4.6); the game
#                            never loads this folder, and a data-only update keeps modVersion
#     Corpus/translationmap.json.gz  with -Corpus: the translation map (05 §5.8), built now
#                            from RimSort's steamDB by scripts/translationmap, or the file
#                            -TranslationMap names; players who cannot reach GitHub get it here
#     Corpus/known-bad.json, Corpus/known-bad.json.sig  with -Corpus: the signed known-bad
#                            list (05 §5.7) from the folder -KnownBad names, else the current
#                            assets of the GitHub release known-bad (gh release download);
#                            checked with scripts/knownbad.mjs verify, the build fails if not valid
#     Corpus/modtext.<lang>.json.gz  with -Corpus: suggested names and summaries (07 §6.1),
#                            data/modtext/<lang>.json of this checkout gzipped, every language;
#                            players who cannot reach GitHub get them here
#
# Game assemblies come from NuGet (Krafs.Rimworld.Ref); -RimWorldDir builds the version that
# game folder holds (read from its Version.txt) against the local game instead. Nothing is
# committed: the output is ignored by git.
#
#   pwsh monitor/build.ps1
#   pwsh monitor/build.ps1 -Version 0.9.0 -RimWorldDir D:\SteamLibrary\steamapps\common\RimWorld
#   pwsh monitor/build.ps1 -Corpus <RimArcho-corpus>\weekly\out\corpus.json.gz
#   pwsh monitor/build.ps1 -Corpus <corpus.json.gz> -TranslationMap <translationmap.json.gz>
#   pwsh monitor/build.ps1 -Corpus <corpus.json.gz> -KnownBad <folder with known-bad.json and .sig>
param(
    [string]$Version = "",
    [string]$RimWorldDir = "",
    [string]$Out = "",
    [string]$Corpus = "",
    [string]$TranslationMap = "",
    [string]$KnownBad = ""
)
if ($Corpus -and -not (Test-Path -LiteralPath $Corpus)) { throw "-Corpus $Corpus not found" }
if ($TranslationMap -and -not $Corpus) { throw "-TranslationMap goes with -Corpus: both are the weekly data" }
if ($TranslationMap -and -not (Test-Path -LiteralPath $TranslationMap)) { throw "-TranslationMap $TranslationMap not found" }
if ($KnownBad -and -not $Corpus) { throw "-KnownBad goes with -Corpus: the list rides with the weekly data" }
if ($KnownBad -and -not (Test-Path -LiteralPath (Join-Path $KnownBad "known-bad.json.sig"))) { throw "-KnownBad $KnownBad must hold known-bad.json and known-bad.json.sig (node scripts/knownbad.mjs prepare --out <folder>)" }
if ($TranslationMap -and $TranslationMap -notmatch '\.gz$') { throw "-TranslationMap must be the gzip file (go run ./scripts/translationmap -out <file>.json.gz)" }
$ErrorActionPreference = "Stop"
$here = $PSScriptRoot
$repo = Split-Path -Parent $here
if (-not $Out) { $Out = Join-Path $here "out\ArchoMonitor" }
if (!$Version) { $Version = (Get-Content -LiteralPath (Join-Path $here 'VERSION') -Raw).Trim() }
if ($Version -notmatch '^\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?$') { throw "Version must look like 1.2.3 or 1.2.3-dev" }
if (-not (Get-Command dotnet -ErrorAction SilentlyContinue)) { throw "dotnet not found; install the .NET SDK 10 (17 §5)" }

$localMM = ""
if ($RimWorldDir) {
    $vt = Join-Path $RimWorldDir "Version.txt"
    if (-not (Test-Path $vt)) { throw "$vt not found: -RimWorldDir must be the game folder" }
    if ((Get-Content $vt -Raw) -match '^(\d+\.\d+)') { $localMM = $Matches[1] }
}

$proj = Join-Path $here "ArchoMonitor.csproj"
foreach ($gv in "1.5", "1.6", "1.7") {
    $a = @("build", $proj, "-c", "Release", "-nologo", "-v", "q", "-p:GameVersion=$gv", "-p:MonitorVersion=$Version")
    $from = "Krafs.Rimworld.Ref"
    if ($localMM -eq $gv) { $a += "-p:RimWorldDir=$RimWorldDir"; $from = $RimWorldDir }
    Write-Host "dotnet build ArchoMonitor for $gv ($from)"
    & dotnet @a
    if ($LASTEXITCODE -ne 0) { throw "dotnet build for $gv failed" }
}

if (Test-Path $Out) { Remove-Item -Recurse -Force $Out }
$about = Join-Path $Out "About"
New-Item -ItemType Directory -Force $about | Out-Null
$utf8 = New-Object System.Text.UTF8Encoding($false)
$xml = [System.IO.File]::ReadAllText((Join-Path $here "About\About.xml"), $utf8).Replace('$VERSION$', $Version)
[System.IO.File]::WriteAllText((Join-Path $about "About.xml"), $xml, $utf8)
Copy-Item (Join-Path $here "LoadFolders.xml") $Out
# Monitor's texts live in Strings/, never Languages/ (GitHub #83, 19 §9).
Copy-Item -LiteralPath (Join-Path $here "Strings") -Destination $Out -Recurse
Copy-Item (Join-Path $repo "LICENSE") $Out
foreach ($gv in "1.5", "1.6", "1.7") {
    $dir = Join-Path $Out "$gv\Assemblies"
    New-Item -ItemType Directory -Force $dir | Out-Null
    Copy-Item (Join-Path $here "bin\$gv\ArchoMonitor.dll") $dir
}
if ($Corpus) {
    $cd = Join-Path $Out "Corpus"
    New-Item -ItemType Directory -Force $cd | Out-Null
    Copy-Item -LiteralPath $Corpus (Join-Path $cd "corpus.json.gz")
    $tm = Join-Path $cd "translationmap.json.gz"
    if ($TranslationMap) {
        Copy-Item -LiteralPath $TranslationMap $tm
    } else {
        Write-Host "building the translation map from RimSort's steamDB"
        Push-Location $repo
        try { & go run ./scripts/translationmap -out $tm } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { throw "scripts/translationmap failed" }
    }
    foreach ($lang in "zh", "zh-TW", "ja", "ko", "ru") {
        $src = Join-Path $repo "data\modtext\$lang.json"
        if (-not (Test-Path -LiteralPath $src)) { throw "$src not found: suggested names ride with the weekly data" }
        $in = [System.IO.File]::OpenRead($src)
        $outF = [System.IO.File]::Create((Join-Path $cd "modtext.$lang.json.gz"))
        $gz = [System.IO.Compression.GZipStream]::new($outF, [System.IO.Compression.CompressionLevel]::SmallestSize)
        try { $in.CopyTo($gz) } finally { $gz.Dispose(); $outF.Dispose(); $in.Dispose() }
    }
    $kb = $KnownBad
    if (-not $kb) {
        if (-not (Get-Command gh -ErrorAction SilentlyContinue)) { throw "gh not found: pass -KnownBad <folder>, or install the GitHub CLI to download the known-bad release" }
        $kb = Join-Path ([System.IO.Path]::GetTempPath()) ("archo-known-bad-" + [guid]::NewGuid().ToString("N"))
        New-Item -ItemType Directory -Force $kb | Out-Null
        Write-Host "downloading the signed known-bad list from the GitHub release known-bad"
        & gh release download known-bad --repo ToumanLin/RimArcho --pattern known-bad.json --pattern known-bad.json.sig --dir $kb
        if ($LASTEXITCODE -ne 0) { Remove-Item -Recurse -Force $kb, $Out; throw "gh release download known-bad failed; pass -KnownBad <folder>" }
    }
    try {
        # The embedded public key checks the list before it ships, as RimArcho will. A list
        # that fails leaves no Monitor folder behind that `archo monitor publish` could take.
        & node (Join-Path $repo "scripts\knownbad.mjs") verify (Join-Path $kb "known-bad.json") (Join-Path $kb "known-bad.json.sig")
        if ($LASTEXITCODE -ne 0) {
            Remove-Item -Recurse -Force $Out
            throw "the known-bad list is not valid (scripts/knownbad.mjs verify); the Monitor is not built"
        }
        foreach ($f in "known-bad.json", "known-bad.json.sig") {
            Copy-Item -LiteralPath (Join-Path $kb $f) (Join-Path $cd $f)
        }
    } finally {
        if (-not $KnownBad) { Remove-Item -Recurse -Force $kb }
    }
}
foreach ($png in "ModIcon.png", "Preview.png") {
    Copy-Item -LiteralPath (Join-Path $here "About\$png") (Join-Path $about $png)
}
Write-Host "Archo Monitor $Version -> $Out"
