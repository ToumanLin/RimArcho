# Rebuilds the Mod security scan fixtures used by internal/modsec and internal/app tests
# (05 §5.7). Output: testdata/dotnet/bin/sec (committed, so tests need no .NET SDK). Each DLL
# only references the APIs and strings one rule looks for; hosts are example.invalid.
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$out = "$here/bin/sec"
New-Item -ItemType Directory -Force $out | Out-Null
# MEMLOAD carries 40 KB of fixed pseudo-random bytes as its "encrypted" resource (nothing to run).
$blob = New-Object byte[] 40960; (New-Object System.Random 1).NextBytes($blob); [IO.File]::WriteAllBytes("$here/SecMods/blob.bin", $blob)
foreach ($c in "DOWNLOADRUN", "STEALER", "FAKELETTER", "HIDDEN", "INJECT", "INJECTNAME", "INJECTBYNAME", "BENIGN", "COPYBASE", "COPYEXTRA", "COPYLIB", "TOOLKIT", "NAMEDTYPE", "COMPUTEDTYPE", "PERSIST", "THEFTSPLIT", "NOISY", "DECODED", "DYNAMIC", "CHAIN", "NETSTART", "NETLOAD", "MEMLOAD", "MEMBIND") {
  $name = "Sec" + $c.Substring(0, 1) + $c.Substring(1).ToLower()
  Remove-Item -Recurse -Force "$here/SecMods/obj" -ErrorAction SilentlyContinue
  dotnet build "$here/SecMods/SecMods.csproj" -c Release -o "$here/obj-out/$c" "-p:SecName=$name" "-p:SecCase=$c" --nologo -v q | Out-Null
  Copy-Item "$here/obj-out/$c/$name.dll" "$out/" -Force
}
Remove-Item -Recurse -Force "$here/obj-out", "$here/Sec*/obj", "$here/Sec*/bin", "$here/SecMods/blob.bin" -ErrorAction SilentlyContinue
