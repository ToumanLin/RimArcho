# Rebuilds the fixtures of the broken reference check (05 §5.2 "Broken references").
# Output: testdata/dotnet/bin/xml (committed, so tests need no .NET SDK).
#   Assembly-CSharp.dll  the game's classes the tests' XML uses
#   XmlMod.dll           a Mod's Def class and comp
#   Hidden.dll, Loader.dll, Rename.dll  the ways a Mod's class can be there unseen
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$out = "$here/bin/xml"
$tmp = "$here/obj-out"
New-Item -ItemType Directory -Force $out | Out-Null
function Build($proj, $dir, [string[]]$props) {
  Remove-Item -Recurse -Force "$here/$proj/obj" -ErrorAction SilentlyContinue
  dotnet build "$here/$proj/$proj.csproj" -c Release -o $dir @props --nologo -v q | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "build $proj failed" }
}
Build XmlGame "$tmp/game" @()
Build XmlMod "$tmp/mod" @("-p:GameDir=$tmp/game")
foreach ($n in 'Hidden', 'Loader', 'Rename') {
  Build XmlExtra "$tmp/extra" @("-p:GameDir=$tmp/game", "-p:Name=$n", "-p:DefineConstants=$($n.ToUpper())")
}
Copy-Item "$tmp/game/Assembly-CSharp.dll", "$tmp/mod/XmlMod.dll", "$tmp/extra/Hidden.dll", "$tmp/extra/Loader.dll", "$tmp/extra/Rename.dll" $out -Force
Remove-Item -Recurse -Force $tmp, "$here/Xml*/obj", "$here/Xml*/bin" -ErrorAction SilentlyContinue
