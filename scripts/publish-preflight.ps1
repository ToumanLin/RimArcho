# The updater reads the first 30 releases. Leave room for the new prerelease.
function Get-NetworkBase([string]$Version) {
    if ($Version -notmatch '-network') { return }
    if ($Version -cnotmatch '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.([1-9][0-9]*)-network\.[1-9][0-9]*\z' -or $Version.Length -gt 40) {
        throw 'Expected X.Y.Z-network.N with positive patch and sequence'
    }
    $rollback = "$($Matches[1]).$($Matches[2]).$([long]$Matches[3] - 1)"
    if ([version]$rollback -lt [version]'1.3.3') { throw 'Network Beta needs a stable base of at least 1.3.3' }
    return $rollback
}

function Assert-GitHubBase($Repo, $Version, $rollback, $assets) {
    $latest = gh release view --repo $Repo --json tagName --jq .tagName
    if ($LASTEXITCODE -or $latest -cne "v$rollback") { throw "Network Beta needs v$rollback as latest stable" }
    $listing = gh api "repos/$Repo/releases?per_page=30" | ConvertFrom-Json
    if ($LASTEXITCODE -or !$listing) { throw 'Cannot verify the GitHub rollback listing' }
    $stable = @($listing | Select-Object -First 29 | Where-Object {
        $_.tag_name -ceq "v$rollback" -and $_.draft -eq $false -and $_.prerelease -eq $false
    })
    if ($stable.Count -ne 1) { throw "v$rollback must remain in the first 30 releases after publishing" }
    $prefix, $sequence = $Version -split '-network\.'
    foreach ($entry in $listing) {
        if ($entry.tag_name -cmatch "^v$([regex]::Escape($prefix))-network\.([1-9][0-9]*)$" -and [bigint]$Matches[1] -ge [bigint]$sequence) {
            throw "Increase the Network Beta sequence beyond $($entry.tag_name)"
        }
    }
    foreach ($path in $assets) {
        $name = Split-Path -Leaf $path
        if (!$name.Contains($Version)) { continue } # separately pinned RSC
        $required = $name.Replace($Version, $rollback)
        $found = @($stable[0].assets | Where-Object { $_.name -ceq $required -and $_.browser_download_url -and $_.size -gt 0 })
        if ($found.Count -ne 1) { throw "Missing rollback asset $required" }
    }
}

function Assert-WindowsStage($zip, $folder) {
    $archive = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        foreach ($name in 'archo.exe','RimArcho.exe') {
            $entries = @($archive.Entries | Where-Object FullName -eq $name)
            if ($entries.Count -ne 1 -or $entries[0].FullName -cne $name) { throw "Missing or duplicate program $name" }
            $stream = $entries[0].Open()
            try { $actual = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($stream)) } finally { $stream.Dispose() }
            if ($actual -ne (Get-FileHash -LiteralPath (Join-Path $folder $name) -Algorithm SHA256).Hash) {
                throw "Archive differs from build: $name"
            }
        }
    } finally { $archive.Dispose() }
}

function Assert-SteamPath([string]$Path) {
    if (!$Path -or ![IO.Path]::IsPathFullyQualified($Path) -or (Split-Path -Leaf $Path) -ne 'steam_api64.dll' -or
        !(Test-Path -LiteralPath $Path -PathType Leaf) -or !(Get-Item -LiteralPath $Path).Length) {
        throw 'Supply -SteamApiDll with the absolute path to a nonempty steam_api64.dll'
    }
}
