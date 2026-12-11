# Builds the mainland ingress for Linux and installs it on the VPS over SSH (README.md).
# Idempotent: run it again after any change. It opens no firewall port: the Tencent console
# does that (TCP and UDP 443).
#
#   pwsh feedback-relay/ingress/deploy.ps1                                   # 127.0.0.1:8443, self-signed
#   pwsh feedback-relay/ingress/deploy.ps1 -Listen :443 -Acme <host>          # public, Let's Encrypt
#   pwsh feedback-relay/ingress/deploy.ps1 ... -WorkerSecret                  # also give the Worker INGRESS_SECRET
param(
    [string]$SshHost = "lighthouse",
    [string]$Listen = "127.0.0.1:8443",
    [string]$Upstream = "https://feedback.zixianz.com",
    [string]$Acme = "",
    [switch]$WorkerSecret
)
$ErrorActionPreference = "Stop"
if ($Listen -notmatch '^(127\.0\.0\.1|\[::1\]):\d+$' -and $Listen -notmatch '^:443$') {
    throw "-Listen is a loopback address, or :443"
}
if (($Listen -eq ':443') -ne ($Acme -ne '')) { throw "-Listen :443 goes with -Acme <host>, and only with it" }
if ($Acme -and $Acme -notmatch '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$') { throw "-Acme is a host name" }
$here = $PSScriptRoot
$out = Join-Path ([IO.Path]::GetTempPath()) ("rimarcho-ingress-" + [guid]::NewGuid().ToString("n"))
New-Item -ItemType Directory $out | Out-Null
try {
    $env:GOOS = "linux"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
    go build -trimpath -buildvcs=false -ldflags "-s -w" -o (Join-Path $out "rimarcho-ingress") $here
    if ($LASTEXITCODE) { throw "go build failed" }
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
    Copy-Item (Join-Path $here "rimarcho-ingress.service"), (Join-Path $here "install.sh") $out
    # install.sh must keep LF endings whatever git checked out.
    $sh = Join-Path $out "install.sh"
    [IO.File]::WriteAllText($sh, ([IO.File]::ReadAllText($sh) -replace "`r`n", "`n"))
    $remote = "/tmp/rimarcho-ingress-deploy"
    ssh $SshHost "rm -rf $remote && mkdir -m 0700 $remote"
    if ($LASTEXITCODE) { throw "ssh failed" }
    scp -q (Join-Path $out "*") "${SshHost}:$remote/"
    if ($LASTEXITCODE) { throw "scp failed" }
    ssh $SshHost "sudo sh $remote/install.sh $remote '$Listen' '$Upstream' '$Acme'"
    if ($LASTEXITCODE) { throw "install failed" }
    if ($WorkerSecret) {
        # The secret goes from the VPS straight into wrangler's standard input, never to disk here.
        Push-Location (Join-Path $here "..")
        try {
            ssh $SshHost "sudo cat /etc/rimarcho-ingress/secret" | npx wrangler secret put INGRESS_SECRET
            if ($LASTEXITCODE) { throw "wrangler secret put failed" }
        } finally { Pop-Location }
    }
    if ($Acme) {
        # The first request makes autocert ask Let's Encrypt; give it a moment.
        ssh $SshHost "sleep 2; /usr/local/bin/rimarcho-ingress check -addr 127.0.0.1:443 -name $Acme || (sleep 15; /usr/local/bin/rimarcho-ingress check -addr 127.0.0.1:443 -name $Acme)"
    } else {
        ssh $SshHost "sudo /usr/local/bin/rimarcho-ingress check -addr $Listen -ca /etc/rimarcho-ingress/cert.pem"
    }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $out
}
