#if WINDOWS
using System.Security.Cryptography;
using SteamKit2;
using F = SteamKit2.DepotManifest.FileData;
using C = SteamKit2.DepotManifest.ChunkData;

// All depot paths are validated together before the first content write.
// A partial lives beside the installation on the same volume. Never modify an
// existing file through a handle: even a hard link is replaced, not written.
sealed partial class GameTree
{
    internal string Root { get; }
    readonly string state;
    readonly string marker;
    readonly bool repair;
    readonly string? source;
    bool claimed;
    internal GameTree(string folder, bool repair, string? reuse = null)
    {
        if (!Path.IsPathFullyQualified(folder) || folder.StartsWith(@"\\") || folder.Contains('~'))
            throw new InvalidDataException();
        Root = Path.TrimEndingDirectorySeparator(Path.GetFullPath(folder));
        this.repair = repair;
        state = Path.Combine(Root, ".rimarcho");
        marker = Path.Combine(state, "game-294100");
        if (Root == Path.GetPathRoot(Root) || Root[2..].Contains(':')) throw new InvalidDataException();
        Safe(Root);
        if (reuse != null)
        {
            var previous = new GameTree(reuse, true);
            source = previous.Root;
            if (!File.Exists(previous.marker + ".ready") ||
                (Root + "\\").StartsWith(source + "\\", StringComparison.OrdinalIgnoreCase) ||
                (source + "\\").StartsWith(Root + "\\", StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException();
        }
        claimed = File.Exists(marker);
        CheckDestination();
    }

    // Repeat after approval. A new install may inherit only the empty state
    // directory or interrupted identity writes, never an arriving installation.
    void CheckDestination(string? identity = null)
    {
        Safe(state);
        Safe(marker);
        Safe(marker + ".ready");
        if (claimed)
        {
            if (!File.Exists(marker) || new FileInfo(marker).Length > 65536) throw new InvalidDataException();
            if (!repair && File.Exists(marker + ".ready")) throw new InvalidDataException();
            if (identity != null && File.ReadAllText(marker) != identity) throw new InvalidDataException("Different revision");
            return;
        }
        if (repair || Directory.Exists(Root) && Directory.EnumerateFileSystemEntries(Root)
            .Any(p => !p.Equals(state, StringComparison.OrdinalIgnoreCase)))
            throw new InvalidDataException();
        if (!Directory.Exists(state)) return;
        foreach (var p in Directory.EnumerateFileSystemEntries(state))
        {
            Safe(p);
            if (!Guid.TryParseExact(Path.GetFileName(p), "N", out _) || !File.Exists(p) ||
                new FileInfo(p).Length > 65536) throw new InvalidDataException();
        }
    }

    static void Safe(string path)
    {
        for (var p = path; p != null; p = Path.GetDirectoryName(p))
        {
            var name = Path.GetFileName(p);
            if (name.Equals("steamapps", StringComparison.OrdinalIgnoreCase) ||
                name.EndsWith(' ') || name.EndsWith('.') || Directory.Exists(Path.Combine(p, "steamapps")) ||
                File.Exists(Path.Combine(p, "steam.exe"))) throw new InvalidDataException();
            try { if ((File.GetAttributes(p) & FileAttributes.ReparsePoint) != 0) throw new InvalidDataException(); }
            catch (FileNotFoundException) { }
            catch (DirectoryNotFoundException) { }
        }
    }

    internal sealed record Part(uint Depot, ulong Gid, IReadOnlyList<F> Files, Func<C, byte[], Task<int>> Fetch);
    sealed record Item(string Path, F File, Part Source);
    List<Item> Plan(List<Part> parts, out HashSet<string> dirs)
    {
        Dictionary<string, Item> files = new(StringComparer.OrdinalIgnoreCase);
        dirs = new(StringComparer.OrdinalIgnoreCase);
        ulong total = 0;
        foreach (var part in parts)
            foreach (var f in part.Files)
            {
                var name = f.FileName.Replace('\\', '/').TrimEnd('/');
                string path;
                try { path = Files.Local(Root, name); }
                catch (InvalidDataException) { throw new InvalidDataException("invalid-path"); }
                if (f.Flags.HasFlag(EDepotFileFlag.Symlink) || !string.IsNullOrEmpty(f.LinkTarget) ||
                    name.Contains('~') || name.Split('/').Any(p => p.Equals("steamapps", StringComparison.OrdinalIgnoreCase) ||
                    p.StartsWith("appmanifest_", StringComparison.OrdinalIgnoreCase))) throw new InvalidDataException("unsafe-path");
                bool directory = f.Flags.HasFlag(EDepotFileFlag.Directory);
                if (name.Split('/')[0].Equals("Mods", StringComparison.OrdinalIgnoreCase))
                {
                    // Legacy releases can ship a text placeholder under Mods.
                    // Leave the entire player-owned tree alone, including that file.
                    if (!directory && !(name.Count(c => c == '/') == 1 && name.EndsWith(".txt", StringComparison.OrdinalIgnoreCase)))
                        throw new InvalidDataException("mods-content");
                    continue;
                }
                for (var parent = Path.GetDirectoryName(path); parent != null && parent != Root; parent = Path.GetDirectoryName(parent)) dirs.Add(parent);
                if (directory) { dirs.Add(path); continue; }
                if (f.FileHash?.Length != 20 || f.TotalSize > (128UL << 30) - total) throw new InvalidDataException("file-size");
                ulong next = 0;
                foreach (var c in f.Chunks.OrderBy(c => c.Offset))
                {
                    if (c.ChunkID?.Length != 20 || c.Offset != next || c.UncompressedLength is 0 or > 8388608) throw new InvalidDataException("chunk-offset");
                    next += c.UncompressedLength;
                }
                if (next != f.TotalSize) throw new InvalidDataException("chunk-total");
                if (files.TryGetValue(path, out var other))
                {
                    if (other.File.TotalSize != f.TotalSize || !other.File.FileHash!.SequenceEqual(f.FileHash)) throw new InvalidDataException("overlap");
                    continue;
                }
                total += next;
                files.Add(path, new(path, f, part));
            }
        if (files.Count == 0 || dirs.Overlaps(files.Keys)) throw new InvalidDataException("conflict");
        foreach (var dir in dirs) { Safe(dir); if (File.Exists(dir)) throw new InvalidDataException("directory"); }
        foreach (var path in files.Keys)
        {
            if (Directory.Exists(path) || File.Exists(path) && File.GetAttributes(path).HasFlag(FileAttributes.ReparsePoint)) throw new InvalidDataException("file");
        }
        return files.Values.OrderByDescending(x => x.File.TotalSize).ToList();
    }

    static async Task<bool> Matches(string path, F f, Action<long, long> progress, CancellationToken ct)
    {
        if (!File.Exists(path) || new FileInfo(path).Length != (long)f.TotalSize) return false;
        await using var input = File.OpenRead(path);
        if (f.TotalSize == 0 && f.FileHash!.All(b => b == 0)) return true;
        using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA1);
        var buffer = System.Buffers.ArrayPool<byte>.Shared.Rent(65536);
        try
        {
            int n;
            while ((n = await input.ReadAsync(buffer.AsMemory(), ct)) > 0)
            {
                hash.AppendData(buffer, 0, n);
                progress(0, 0); // Activity, not another copy of the file's bytes.
            }
            return hash.GetHashAndReset().SequenceEqual(f.FileHash!);
        }
        finally { System.Buffers.ArrayPool<byte>.Shared.Return(buffer); }
    }

    internal async Task Apply(List<Part> parts, Action<long, long> progress, CancellationToken ct)
    {
        try { await Apply(parts, progress, ct, null); }
        // The volume can fill after preflight. Do not reconnect to Steam for
        // ERROR_DISK_FULL or ERROR_HANDLE_DISK_FULL.
        catch (IOException ex) when (ex.HResult is unchecked((int)0x80070070) or unchecked((int)0x80070027))
        {
            throw new InvalidDataException("Not enough disk space", ex);
        }
    }

    async Task Apply(List<Part> parts, Action<long, long> progress, CancellationToken ct, long? free)
    {
        ct.ThrowIfCancellationRequested();
        var identity = string.Join("\n", parts.OrderBy(p => p.Depot).Select(p => $"{p.Depot}:{p.Gid}"));
        CheckDestination(identity);
        var plan = Plan(parts, out var dirs);
        var pending = plan.Where(x => !File.Exists(x.Path)).Sum(x => (long)x.File.TotalSize);
        free ??= new DriveInfo(Path.GetPathRoot(Root)!).AvailableFreeSpace;
        if (free < pending + (16L << 20)) throw new InvalidDataException("Not enough disk space");
        ct.ThrowIfCancellationRequested();
        using var pins = new GameDirectories();
        pins.Pin(Root);
        pins.Pin(state);
        CheckDestination(identity);
        bool replace = claimed;
        if (!claimed)
        {
            var tmp = Path.Combine(state, Guid.NewGuid().ToString("N"));
            using (var writer = new StreamWriter(new FileStream(tmp, FileMode.CreateNew, FileAccess.Write)))
                writer.Write(identity);
            CheckDestination();
            File.Move(tmp, marker);
            claimed = true;
        }
        foreach (var dir in dirs) pins.Pin(dir);
        var index = LoadIndex();
        long moved = 0;
        Program.Emit(new { stage = "plan", files = plan.Count, bytes = plan.Sum(x => (long)x.File.TotalSize) });
        if (File.Exists(marker + ".ready")) File.Delete(marker + ".ready");
        long network = 0, reused = 0;
        int replaced = 0;
        var options = new ParallelOptions { MaxDegreeOfParallelism = 12, CancellationToken = ct };
        await Parallel.ForEachAsync(plan, options, async (item, token) =>
        {
            var (path, f, part) = item;
            var tag = Convert.ToHexString(SHA256.HashData(System.Text.Encoding.UTF8.GetBytes(f.FileName)));
            var previous = Directory.GetFiles(state, tag + ".*.part")
                .Where(p => Guid.TryParseExact(Path.GetFileName(p).Split('.')[1], "N", out _)).ToArray();
            foreach (var prior in previous) Safe(prior);
            if (await Matches(path, f, progress, token))
            {
                Interlocked.Add(ref reused, (long)f.TotalSize);
                progress(0, (long)f.TotalSize);
            }
            else
            {
                var temp = Path.Combine(state, tag + "." + Guid.NewGuid().ToString("N") + ".part");
                await using (var output = new FileStream(temp, FileMode.CreateNew, FileAccess.Write, FileShare.None, 65536, true))
                {
                    var old = source == null ? null : Path.Combine(source, Path.GetRelativePath(Root, path));
                    using var donor = OpenDonor(old);
                    using var original = File.Exists(path) ? File.OpenHandle(path) : null;
                    foreach (var chunk in f.Chunks.OrderBy(c => c.Offset))
                    {
                        token.ThrowIfCancellationRequested();
                        byte[]? bytes = original == null ? null : await Files.ReadOld(original, chunk, token);
                        if (bytes == null && donor != null) bytes = await Files.ReadOld(donor, chunk, token);
                        if (bytes == null && index.TryGetValue(Key(chunk), out var hint))
                        {
                            bytes = await Moved(hint, old, chunk, token);
                            if (bytes != null) Interlocked.Add(ref moved, bytes.Length);
                        }
                        foreach (var prior in previous)
                        {
                            if (bytes != null) break;
                            if (!File.Exists(prior)) continue;
                            using var handle = File.OpenHandle(prior);
                            bytes = await Files.ReadOld(handle, chunk, token);
                        }
                        bool fetched = bytes == null;
                        if (fetched)
                        {
                            bytes = new byte[chunk.UncompressedLength];
                            int n = await part.Fetch(chunk, bytes);
                            if (n != bytes.Length || !SHA1.HashData(bytes).SequenceEqual(chunk.ChunkID!))
                                throw new InvalidDataException("Chunk mismatch");
                            Interlocked.Add(ref network, n);
                        }
                        else Interlocked.Add(ref reused, bytes!.Length);
                        await output.WriteAsync(bytes!, token);
                        if (previous.Length > 0)
                        {
                            await output.FlushAsync(token);
                            foreach (var prior in previous)
                                if (File.Exists(prior) && new FileInfo(prior).Length <= output.Position) File.Delete(prior);
                        }
                        progress(fetched ? bytes!.Length : 0, fetched ? 0 : bytes!.Length);
                    }
                    await output.FlushAsync(token);
                }
                token.ThrowIfCancellationRequested();
                using (SteamMetrics.Verify())
                    if (!await Matches(temp, f, progress, token)) throw new InvalidDataException("File mismatch");
                Safe(path);
                Safe(temp);
                // Never clobber a file that arrived during a fresh transfer.
                try { File.Move(temp, path, replace); }
                catch (IOException) when (!replace && File.Exists(path)) { throw new InvalidDataException("file"); }
                Interlocked.Increment(ref replaced);
            }
            foreach (var prior in previous) File.Delete(prior);
        });
        ct.ThrowIfCancellationRequested();
        try { SaveIndex(plan); }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException)
        {
            // The cache is optional; the manifest and completion receipt are not.
            Program.Emit(new { stage = "index-skipped" });
        }
        var receipt = Path.Combine(state, Guid.NewGuid().ToString("N"));
        File.WriteAllText(receipt, identity);
        File.Move(receipt, marker + ".ready", true);
        Program.Emit(new { stage = "tree-ok", network, reused, moved, replaced });
    }
}
#endif
