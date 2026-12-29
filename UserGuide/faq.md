English | [&#31616;&#20307;&#20013;&#25991;](faq.zh-CN.md)

# FAQ

<details>
<summary><b>Windows says "Windows protected your PC".</b></summary>

That release is not code-signed (see [Code signing policy](../README.md#code-signing-policy)). Choose **More
info**, then **Run anyway**. You can compare the download with its `.sha256` file or build it
yourself from source.
</details>

<details>
<summary><b>RimArcho.exe won't start: "no permission", even as administrator.</b></summary>

RimArcho asks for no special permissions and never needs administrator rights. When an unsigned
program that was just downloaded is blocked, Windows or your antivirus says "Windows cannot access
the specified device, path, or file. You may not have the appropriate permissions", and running as
administrator does not get past it. In order:

1. **Extract the ZIP first.** Don't run the exe from inside the ZIP window. Before extracting,
   right-click the ZIP, choose **Properties**, tick **Unblock** (if it is there) and choose **OK**.
   Extract to a normal folder such as `D:\Games\RimArcho`, not `Program Files`.
2. **Antivirus.** If your antivirus quarantined or blocked `RimArcho.exe` or `archo.exe`, restore
   them and allow the RimArcho folder. Compare the ZIP with its `.sha256` file first if you want to
   be sure it is mine.
3. **Smart App Control** (Windows 11: Settings › Privacy & security › Windows Security › App & browser
   control). When it is on, it blocks every unsigned program with no way to allow one, and Windows
   cannot turn it back on without a reset. I am applying for free code signing so this stops
   happening; until then, RimArcho cannot run while it is on.

Still blocked? Send me the exact message (a screenshot is best) and your Windows version on
[GitHub issues](https://github.com/ToumanLin/RimArcho/issues) or Discord.
</details>

<details>
<summary><b>Do I have to give up RimSort, RimCrow, RimPy or RimStack?</b></summary>

No. The window previews imports from RimSort, RimCrow, RimPy and RimStack.
In the terminal, try `archo import rimcrow --dry-run`, `archo import rimsort --db <path> --dry-run` or `archo import rimstack --dry-run`. Your old files stay as they are.
</details>

<details>
<summary><b>Will it break my saves or my Mod list?</b></summary>

List edits reach the game only when you save or launch; Mod options are written when you change them.
The last 100 edits of a list can be undone, and its saved versions restored. Diagnostics › Checks tells you whether your last save still loads with the list you are about to play.
</details>

<details>
<summary><b>Can I keep RimWorld 1.6 and 1.7 installed together?</b></summary>

Yes. Add each install as its own Game Config (or download another version with SteamCMD); they share
one set of downloaded Mods, each with its own lists. Close one game before launching the other through RimArcho.
</details>

<details>
<summary><b>Does it need AI?</b></summary>

No. Every feature works without AI. MCP is there for players who want an agent to help diagnose and
fix a Mod list.
</details>

<details>
<summary><b>Why does a Mod called Archo Monitor appear in my list?</b></summary>

It is RimArcho's in-game companion (see [Archo Monitor](../README.md#archo-monitor)). It records evidence for
errors and changes nothing in the game. Settings › Tools › Game log › "add Archo Monitor to lists" turns
off adding it, and you can remove it from any list.
</details>

<details>
<summary><b>Where are my files?</b></summary>

| What | Where |
|---|---|
| RimArcho data | `%APPDATA%\RimArcho\` (database, list history) |
| Managed folder | `%LOCALAPPDATA%\RimArcho\` by default (SteamCMD, tools and decompiled code in `source`) |
| Downloaded Mods, Mod backups, packs and Monitor | On a separate game drive, look under `RimArcho\` at its root. Check Settings › Folders and storage › Folders for actual paths. |
| Game file it writes | `<user data>\Config\ModsConfig.xml`, only when you save, launch or uninstall; a backup is kept next to it |
</details>
