# Rebuilds the startup hook that keeps RimWorld 1.7 test runs offline and answers their requests (docs/specs 20 §2).
# Output: ArchoTestRun.dll and source.sha256 (both committed, so `go build` needs no .NET SDK;
# TestTestHookBuilt fails when StartupHook.cs changed without a rebuild).
#
#   pwsh internal/gametest/testhook/build.ps1
$ErrorActionPreference = "Stop"
$here = $PSScriptRoot
$out = Join-Path $here "obj-out"
dotnet build (Join-Path $here "ArchoTestRun.csproj") -c Release -o $out --nologo -v q
if ($LASTEXITCODE -ne 0) { throw "dotnet build failed" }
Copy-Item (Join-Path $out "ArchoTestRun.dll") $here -Force
# Hash with LF line endings, as the Go test does, whatever the checkout's line endings.
$src = [System.IO.File]::ReadAllText((Join-Path $here "StartupHook.cs")).Replace("`r`n", "`n")
$bytes = [System.Security.Cryptography.SHA256]::HashData([System.Text.Encoding]::UTF8.GetBytes($src))
$hash = [System.Convert]::ToHexString($bytes).ToLowerInvariant()
[System.IO.File]::WriteAllText((Join-Path $here "source.sha256"), "$hash`n")
Remove-Item -Recurse -Force $out, (Join-Path $here "obj"), (Join-Path $here "bin") -ErrorAction SilentlyContinue
