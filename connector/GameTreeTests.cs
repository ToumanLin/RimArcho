#if WINDOWS
using System.Security.Cryptography;
using SteamKit2;
using F = SteamKit2.DepotManifest.FileData;
using C = SteamKit2.DepotManifest.ChunkData;

sealed partial class GameTree
{
    internal static async Task Tests()
    {
        string root = Directory.CreateTempSubdirectory("rsc-game-").FullName;
        void Check(bool ok) { if (!ok) throw new Exception("game tree fixture failed"); }
        try
        {
            byte[] bytes = [1, 2, 3, 4, 5, 6];
            F FileData(string name)
            {
                var f = new F(name, new byte[20], 0, 6, SHA1.HashData(bytes), "", false, 2);
                foreach (var i in new[] { 0, 3 })
                    f.Chunks.Add(new C(SHA1.HashData(bytes[i..(i + 3)]), 0, (ulong)i, 3, 3));
                return f;
            }
            int n = 0;
            bool corrupt = false;
            Task<int> Fetch(C c, byte[] dst)
            {
                if (++n == 2) throw new IOException();
                Array.Copy(bytes, (int)c.Offset, dst, 0, 3);
                if (corrupt) dst[1]++;
                return Task.FromResult(3);
            }
            var path = Path.Combine(root, "data", "base");
            var part = new Part(123, 567, [FileData("data/base")], Fetch);
            var tree = new GameTree(root, false);
            foreach (var name in new[] { "../x", "data/BASE/other", "Mods/test", "steamapps/test", "appmanifest_294100.acf" })
            {
                try { tree.Plan([part, part with { Files = [FileData(name)] }], out _); throw new Exception("unsafe path"); }
                catch (InvalidDataException) { }
            }
            // Approval is not permission to take over a folder populated during sign-in.
            var core = Path.Combine(root, "Data", "Core");
            var late = Path.Combine(core, "example");
            var install = part with { Files = [FileData("Data/Core/example")] };
            try { await tree.Apply([install], (_, _) => { }, default, 15L << 20); throw new Exception("ignored reserve"); }
            catch (InvalidDataException ex) when (ex.Message == "Not enough disk space") { }
            Check(n == 0 && !Directory.EnumerateFileSystemEntries(root).Any());
            Directory.CreateDirectory(core);
            File.WriteAllText(late, "backup");
            try { await tree.Apply([install], (_, _) => { }, default); throw new Exception("claimed backup"); }
            catch (InvalidDataException) { }
            Check(n == 0 && File.ReadAllText(late) == "backup" && !Directory.Exists(tree.state));
            File.Delete(late);
            Directory.Delete(core);
            Directory.Delete(Path.GetDirectoryName(core)!);

            // Crash before marker publication: only empty state or GUID scratch files are recoverable.
            Directory.CreateDirectory(tree.state);
            _ = new GameTree(root, false);
            var unrelated = Path.Combine(tree.state, "keep");
            File.WriteAllText(unrelated, "player");
            try { _ = new GameTree(root, false); throw new Exception("claimed unrelated state"); }
            catch (InvalidDataException) { }
            File.Delete(unrelated);
            File.WriteAllText(Path.Combine(tree.state, Guid.NewGuid().ToString("N")), "123:");
            async Task Apply(bool repair) => await new GameTree(root, repair).Apply([part], (_, _) => { }, default);
            try { await Apply(false); throw new Exception("no interruption"); } catch (IOException) { }
            Check(!File.Exists(path) && File.Exists(tree.marker));
            var retry = new GameTree(root, false);
            try { await retry.Apply([part with { Gid = 999 }], (_, _) => { }, default); throw new Exception("revision changed"); }
            catch (InvalidDataException ex) when (ex.Message == "Different revision") { }
            bool hashActivity = false, held = false;
            await retry.Apply([part], (network, local) =>
            {
                if (network != 0 || local != 0) return;
                hashActivity = true;
                // A sync tool cannot move the destination parent away during final verification.
                try { Directory.Move(Path.GetDirectoryName(path)!, Path.Combine(root, "away")); }
                catch (IOException) { held = true; }
                catch (UnauthorizedAccessException) { held = true; }
            }, default);
            Check(hashActivity && held);
            Check(n == 3 && File.ReadAllBytes(path).SequenceEqual(bytes));
            Directory.CreateDirectory(Path.Combine(root, "Mods"));
            var keep = Path.Combine(root, "Mods", "keep");
            File.WriteAllText(keep, "player");
            File.WriteAllBytes(path, [1, 2, 3, 0, 0, 0]);
            corrupt = true;
            try { await Apply(true); throw new Exception("corrupt data accepted"); } catch (InvalidDataException) { }
            Check(File.ReadAllBytes(path)[5] == 0);
            corrupt = false;
            await Apply(true);
            await Apply(true);
            Check(n == 5 && File.ReadAllBytes(path).SequenceEqual(bytes) && File.ReadAllText(keep) == "player");
            var sibling = Directory.CreateTempSubdirectory("rsc-switch-").FullName;
            try
            {
                var changed = new GameTree(sibling, false, root);
                bytes[4] = 8;
                await changed.Apply([new Part(123, 568, [FileData("data/base"), FileData("Mods/Place mods here.txt")], Fetch)], (_, _) => { }, default);
                Check(n == 6 && File.ReadAllBytes(path)[4] == 5 && File.ReadAllBytes(Path.Combine(sibling, "data", "base"))[4] == 8);
                Check(!Directory.Exists(Path.Combine(sibling, "Mods")));
                var more = Path.Combine(sibling, "shift");
                bytes = [4,5,6,1,2,3];
                var shift = new GameTree(more, false, root);
                await shift.Apply([new Part(123, 569, [FileData("moved/file")], Fetch)], (_, _) => { }, default);
                Check(n == 6 && File.ReadAllBytes(Path.Combine(more, "moved", "file")).SequenceEqual(bytes));
                var hint = new Hint("data/base", 0);
                var expected = FileData("moved/file").Chunks.First(c => c.Offset == 0);
                Check(await shift.Moved(hint, null, expected, default) == null);
                Check(await shift.Moved(new Hint("../other", 0), null, expected, default) == null);
                File.WriteAllText(Path.Combine(root, ".rimarcho", IndexName), "{");
                Check(shift.LoadIndex().Count == 0);
                var busy = new GameTree(Path.Combine(sibling, "busy"), false, root);
                bytes = [1, 2, 3, 4, 5, 6];
                using (File.Open(path, FileMode.Open, FileAccess.Read, FileShare.None))
                    await busy.Apply([part], (_, _) => { }, default);
                Check(n == 8 && File.ReadAllBytes(Path.Combine(busy.Root, "data", "base")).SequenceEqual(bytes));
                var full = new GameTree(Path.Combine(sibling, "full"), false);
                var failed = part with { Fetch = (_, _) => throw new IOException("fixture", unchecked((int)0x80070070)) };
                try { await full.Apply([failed], (_, _) => { }, default); throw new Exception("disk failure ignored"); }
                catch (InvalidDataException ex) when (ex.Message == "Not enough disk space") { }
                Check(!File.Exists(full.marker + ".ready"));
            }
            finally { Directory.Delete(sibling, true); }
            Program.Emit(new { stage = "game-fixtures-ok" });
        }
        finally { Directory.Delete(root, true); }
    }
}
#endif
