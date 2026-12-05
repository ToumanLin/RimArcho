# Rebuilds the missing-API fixtures used by internal/analyze tests (05 §5.3 "Missing game API").
# Output: testdata/dotnet/bin/api (committed, so tests need no .NET SDK).
#   old/  Assembly-CSharp.dll, Facade.dll, LibMod.dll as ApiMod was compiled against them
#   new/  the same after an update: removed and changed members, Verse.Fwd forwarded from Facade
#   mod/ApiMod.dll  built against old/; soft/SoftDep.dll an optional Mod it references
#   base/BaseLib.dll, base-nohello/BaseLib.dll  the Mod LibMod's Derived derives from, with and without Hello()
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$out = "$here/bin/api"
$tmp = "$here/obj-out"
New-Item -ItemType Directory -Force "$out/old", "$out/new", "$out/mod", "$out/soft", "$out/base", "$out/base-nohello" | Out-Null
function Build($proj, $dir, [string[]]$props) {
  Remove-Item -Recurse -Force "$here/$proj/obj" -ErrorAction SilentlyContinue
  dotnet build "$here/$proj/$proj.csproj" -c Release -o $dir @props --nologo -v q | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "build $proj failed" }
}
Build ApiGame "$tmp/old" @()
Build ApiGame "$tmp/new" @('-p:DefineConstants=NEW')
Build ApiFacade "$tmp/old" @()
Build ApiFacade "$tmp/new" @('-p:DefineConstants=NEW', "-p:GameDir=$tmp/new")
Build ApiBase "$tmp/old" @()
Build ApiBase "$tmp/nohello" @('-p:DefineConstants=NOHELLO')
Copy-Item "$tmp/old/BaseLib.dll" "$tmp/new/" -Force
Build ApiLib "$tmp/old" @("-p:BaseDir=$tmp/old")
Build ApiLib "$tmp/new" @('-p:DefineConstants=NEW', "-p:BaseDir=$tmp/old")
Build ApiSoft "$tmp/old" @()
Build ApiMod "$tmp/mod" @("-p:OldDir=$tmp/old")
foreach ($v in 'old', 'new') {
  foreach ($f in 'Assembly-CSharp', 'Facade', 'LibMod') { Copy-Item "$tmp/$v/$f.dll" "$out/$v/" -Force }
}
Copy-Item "$tmp/mod/ApiMod.dll" "$out/mod/" -Force
Copy-Item "$tmp/old/SoftDep.dll" "$out/soft/" -Force
Copy-Item "$tmp/old/BaseLib.dll" "$out/base/" -Force
Copy-Item "$tmp/nohello/BaseLib.dll" "$out/base-nohello/" -Force
Remove-Item -Recurse -Force $tmp, "$here/Api*/obj", "$here/Api*/bin" -ErrorAction SilentlyContinue
