# The helper has a version-independent filename. A newer build in the same
# output directory can replace it AND its checksum without updating the ZIP.
param(
    [Parameter(Mandatory)][string]$Helper,
    [Parameter(Mandatory)][string]$WindowsBuild
)
$ErrorActionPreference = "Stop"
$component = Split-Path -Leaf $Helper
$file = Get-Item -LiteralPath $Helper
if ($file.Length -eq 0 -or $file.Length -gt 128MB) { throw "Workshop component outside connector size limit" }
$pin = (Get-FileHash -LiteralPath $Helper -Algorithm SHA256).Hash.ToLowerInvariant()
if ((Get-Content -LiteralPath "$Helper.sha256" -Raw).Trim() -cne "$pin  $component") { throw "Workshop component digest mismatch" }

# Go's -X stores the ASCII string followed by a zero byte. Scan in blocks
# with overlap, including signed executables, without running either program.
function Assert-Pin([IO.Stream]$stream, [string]$name) {
    $reader = [IO.StreamReader]::new($stream, [Text.Encoding]::ASCII, $false)
    try {
        $block = [char[]]::new(1MB)
        $tail = ""
        while (($n = $reader.ReadBlock($block, 0, $block.Length)) -gt 0) {
            $chunk = $tail + [string]::new($block, 0, $n)
            if ($chunk.Contains($pin + [char]0)) { return }
            $tail = $chunk.Substring([Math]::Max(0, $chunk.Length - $pin.Length))
        }
        throw "$name does not contain the Workshop pin $pin"
    } finally { $reader.Dispose() }
}

$zip = $null
try {
    if (Test-Path -LiteralPath $WindowsBuild -PathType Container) {
        $files = Get-ChildItem -LiteralPath $WindowsBuild -File -Recurse
    } else {
        $zip = [IO.Compression.ZipFile]::OpenRead($WindowsBuild)
        $files = $zip.Entries
    }
    if ($files.Name -match '^RimArcho\.Workshop.*\.exe$') { throw "Workshop component must ship separately" }
    foreach ($name in "archo.exe", "RimArcho.exe") {
        if ($zip) {
            $entry = $zip.GetEntry($name)
            if (-not $entry) { throw "missing $name in $WindowsBuild" }
            Assert-Pin $entry.Open() $name
        } else {
            Assert-Pin ([IO.File]::OpenRead((Join-Path $WindowsBuild $name))) $name
        }
    }
} finally { if ($zip) { $zip.Dispose() } }
Write-Host "Workshop pin in both Windows programs: $pin"
