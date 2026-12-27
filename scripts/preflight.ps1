# Runs CI's check and linux jobs locally, so a pushed commit does not come back
# with a gofmt, vet, staticcheck or Linux-only failure (17 §5, "Before pushing").
#
#   pwsh scripts/preflight.ps1             # everything (about 10 minutes)
#   pwsh scripts/preflight.ps1 -Quick      # gofmt, vet, staticcheck, Linux vet: no tests
#   pwsh scripts/preflight.ps1 -SkipLinux  # no WSL: Linux is only cross-vetted
#
# Packages are the folders that hold git-tracked .go files, the same set a CI checkout
# has, so ignored scratch folders (tmp/) never fail the run. Linux tests run in WSL
# (-Distro) with its own Go, on a copy of this checkout on WSL's own disk
# (~/.local/share/rimarcho-preflight): over /mnt the same tests take ten times as long. The copy is
# this commit plus uncommitted and new files. A distribution without Go fails the run unless -SkipLinux is given. Exit code 0 only when every step passed.
param(
    [switch]$Quick,
    [switch]$SkipLinux,
    [string]$Distro = "Ubuntu-22.04"
)

$ErrorActionPreference = "Stop"
$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Set-Location $root

$failed = @()
function Invoke-Step([string]$name, [scriptblock]$body) {
    Write-Host "== $name"
    $sw = [Diagnostics.Stopwatch]::StartNew()
    & $body
    $ok = $LASTEXITCODE -eq 0
    Write-Host ("== {0}: {1} ({2:n0} s)" -f $name, $(if ($ok) { "ok" } else { "FAILED" }), $sw.Elapsed.TotalSeconds)
    if (-not $ok) { $script:failed += $name }
    $global:LASTEXITCODE = 0
}

$goFiles = @(git ls-files '*.go')
$pkgs = @($goFiles | ForEach-Object { "./" + (Split-Path $_ -Parent).Replace('\', '/') } |
    ForEach-Object { if ($_ -eq "./") { "." } else { $_ } } | Sort-Object -Unique)
# CI's linux job leaves out the Windows/cgo GUI, Windows-only release tools and the spikes.
$linuxPkgs = @($pkgs | Where-Object { $_ -notmatch '^\./(internal/surface/gui|scripts/(publishcheck|signfeed)|spikes)(/|$)' })
$staticcheck = (Select-String -Path .github/workflows/ci.yml -Pattern 'staticcheck@[\w.\-]+' |
    Select-Object -First 1).Matches[0].Value

Invoke-Step "gofmt" {
    $out = @()
    for ($i = 0; $i -lt $goFiles.Count; $i += 200) { $out += @(gofmt -l $goFiles[$i..([Math]::Min($i + 199, $goFiles.Count - 1))]) }
    if ($out.Count) { Write-Host "These files need gofmt:"; $out | ForEach-Object { Write-Host "  $_" }; $global:LASTEXITCODE = 1 }
}
Invoke-Step "go vet" { go vet @pkgs }
Invoke-Step "staticcheck" { go run "honnef.co/go/tools/cmd/$staticcheck" @pkgs }
if (-not $Quick) {
    # Quiet runners: one line when it passes, the failing tests when it does not (17 §4).
    Invoke-Step "go test" { node scripts/gotest.mjs -timeout 20m @pkgs }
    Invoke-Step "node --test" { node --test --test-reporter=./scripts/quiet-reporter.mjs "scripts/*.test.mjs" "scripts/vm/*.test.mjs" "feedback-relay/*.test.mjs" }
    # Archo Monitor's C# tests (19 §7). go test skips them without dotnet or its cached
    # packages; here a missing dotnet fails the run instead of skipping it.
    Invoke-Step "monitor/test (dotnet)" {
        if (-not (Get-Command dotnet -ErrorAction SilentlyContinue)) {
            Write-Host "no dotnet on PATH: install the .NET 10 SDK (monitor/build.ps1)"; $global:LASTEXITCODE = 1; return
        }
        Push-Location monitor/test
        try { dotnet run -c Release -p:GameVersion=1.7 } finally { Pop-Location }
    }
}

# Linux: cross-vet always; vet, staticcheck and tests in WSL unless skipped.
Invoke-Step "go vet (GOOS=linux, cross)" {
    $env:GOOS = "linux"; $env:CGO_ENABLED = "0"
    try { go vet @linuxPkgs } finally { Remove-Item Env:GOOS, Env:CGO_ENABLED -ErrorAction SilentlyContinue }
}
if (-not $SkipLinux) {
    function ConvertTo-WslPath([string]$p) { "/mnt/" + $p.Substring(0, 1).ToLower() + $p.Substring(2).Replace('\', '/') }
    $wslRoot = ConvertTo-WslPath $root
    # A worktree's .git names a Windows path WSL cannot follow: fetch from the repository itself.
    $gitDir = ConvertTo-WslPath (Resolve-Path (git rev-parse --path-format=absolute --git-common-dir)).Path
    $head = git rev-parse HEAD
    $changed = [IO.Path]::GetTempFileName()
    # Git's NUL-separated names, whatever is in them: what differs from HEAD, then new files.
    cmd /c "(git diff -z --name-only HEAD & git ls-files -z -o --exclude-standard) > `"$changed`""
    $list = ($linuxPkgs -join ' ')
    # Only failures and their packages' lines: the ok lines say nothing (go test's status decides).
    $tests = if ($Quick) { "" } else { "&& { `$GO test -count=1 -timeout 20m $list 2>&1 | { grep -vE '^(ok|\?) ' || true; }; }" }
    $script = "set -eo pipefail; GO=`$(command -v go || echo ~/sdk/go/bin/go); [ -x `"`$GO`" ] || { echo 'no Go in $Distro (install it or pass -SkipLinux)'; exit 2; }; " +
        "bash '$wslRoot/scripts/preflight-copy.sh' '$gitDir' $head '$wslRoot' '$(ConvertTo-WslPath $changed)' && cd ~/.local/share/rimarcho-preflight && export CGO_ENABLED=0 && `$GO vet $list && `$GO run honnef.co/go/tools/cmd/$staticcheck $list $tests"
    Invoke-Step "Linux in WSL ($Distro)" { wsl -d $Distro -e bash -lc $script }
    Remove-Item $changed -ErrorAction SilentlyContinue
} else {
    Write-Host "== Linux tests skipped (-SkipLinux): CI's linux job is the only check for them"
}

if ($failed.Count) {
    Write-Host "preflight FAILED: $($failed -join ', ')"
    exit 1
}
Write-Host "preflight ok"
