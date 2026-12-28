using System.Security.Cryptography;
using SteamKit2;

internal static class Files
{
    internal const int Parallelism = 24;
    const ulong Limit = 8UL << 30;
    internal static string Local(string root, string name)
    {
        var parts = name.Replace('\\','/').TrimEnd('/').Split('/');
        foreach (var p in parts)
        {
            var stem = p.Split('.')[0].TrimEnd().ToUpperInvariant();
            // Steam paths must remain portable even when the helper runs on Linux,
            // where a colon is legal but would denote a drive or an NTFS stream on Windows.
            if (p.Length == 0 || p.Contains(':') || p.EndsWith('.') || p.EndsWith(' ') || p.IndexOfAny(Path.GetInvalidFileNameChars()) >= 0 ||
                stem is "NUL" or "CON" or "AUX" or "PRN" or "CONIN$" or "CONOUT$" ||
                (stem.Length == 4 && (stem.StartsWith("COM") || stem.StartsWith("LPT")) && "0123456789¹²³".Contains(stem[3])) ||
                p.Equals(".rimarcho", StringComparison.OrdinalIgnoreCase)) throw new InvalidDataException();
        }
        return Path.Combine(root, Path.Combine(parts));
    }

    // Reuse only ordinary files in this item's previous SteamCMD installation.
    // A missing, locked or linked path is a cache miss, never an install error.
    internal static string? Previous(string staging, ulong id)
    {
        var parent = Directory.GetParent(staging);
        if (parent == null || !Path.GetFileName(staging).StartsWith(".archo-tmp-", StringComparison.Ordinal)) return null;
        return WorkshopFolder(parent.FullName, id);
    }

    internal static string? WorkshopFolder(string library, ulong id)
    {
        if (!Path.IsPathFullyQualified(library) || !Ordinary(library)) return null;
        var path = library;
        foreach (var part in new[] { "steamapps", "workshop", "content", "294100", id.ToString() })
        {
            path = Path.Combine(path, part);
            if (!Directory.Exists(path) || !Ordinary(path)) return null;
        }
        return path;
    }

    static bool Ordinary(string path)
    {
        try { return (File.GetAttributes(path) & FileAttributes.ReparsePoint) == 0; }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { return false; }
    }

    static Microsoft.Win32.SafeHandles.SafeFileHandle? OpenOld(string? previous, string name)
    {
        if (previous == null || !Ordinary(previous)) return null;
        var path = previous;
        foreach (var part in Path.GetRelativePath(previous, Local(previous, name)).Split(Path.DirectorySeparatorChar))
        {
            path = Path.Combine(path, part);
            if (!Ordinary(path)) return null;
        }
        try { return File.OpenHandle(path, FileMode.Open, FileAccess.Read, FileShare.Read, FileOptions.Asynchronous | FileOptions.RandomAccess); }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { return null; }
    }

    internal static async Task<byte[]?> ReadOld(Microsoft.Win32.SafeHandles.SafeFileHandle file, DepotManifest.ChunkData c, CancellationToken ct, long? at = null)
    {
        try
        {
            var offset = at ?? (long)c.Offset;
            if (RandomAccess.GetLength(file) < offset + c.UncompressedLength) return null;
            var data = new byte[c.UncompressedLength];
            int pos = 0;
            while (pos < data.Length)
            {
                int n = await RandomAccess.ReadAsync(file, data.AsMemory(pos), offset + pos, ct);
                if (n == 0) return null;
                pos += n;
            }
            return SHA1.HashData(data).SequenceEqual(c.ChunkID!) ? data : null;
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { return null; }
    }

    internal static async Task<(long Total, long Reuse, int Damaged)> Inspect(
        string root, IReadOnlyCollection<DepotManifest.FileData> files, string? previous, CancellationToken ct,
        Action<DepotManifest.FileData, string, string>? difference = null)
    {
        var plan = Plan(root, files);
        long total = 0, reuse = 0;
        int damaged = 0;
        await Parallel.ForEachAsync(plan, new ParallelOptions { MaxDegreeOfParallelism = 4, CancellationToken = ct }, async (entry, token) =>
        {
            var f = entry.file;
            using var old = OpenOld(previous, f.FileName);
            long match = 0;
            if (old != null)
            {
                using var verification = SteamMetrics.Verify();
                using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA1);
                foreach (var c in f.Chunks.OrderBy(c => c.Offset))
                {
                    var data = await ReadOld(old, c, token);
                    if (data == null) continue;
                    hash.AppendData(data);
                    match += data.Length;
                }
                // All chunks matched: a contradictory file hash is a bad
                // manifest, not damage that redownloading could fix.
                if (match == (long)f.TotalSize && !(match == 0 && f.FileHash!.All(b => b == 0)) &&
                    !hash.GetHashAndReset().SequenceEqual(f.FileHash!)) throw new InvalidDataException();
            }
            Interlocked.Add(ref total, (long)f.TotalSize);
            Interlocked.Add(ref reuse, match);
            if (old == null || match != (long)f.TotalSize || RandomAccess.GetLength(old) != match)
            {
                Interlocked.Increment(ref damaged);
                if (difference != null)
                {
                    var hash = "";
                    if (old != null)
                    {
                        await using var stream = new FileStream(old, FileAccess.Read);
                        hash = Convert.ToHexString(await SHA256.HashDataAsync(stream, token));
                    }
                    difference(f, old == null ? "missing" : "modified", hash);
                }
            }
        });
        return (total, reuse, damaged);
    }

    static List<(string path, DepotManifest.FileData file)> Plan(string root, IReadOnlyCollection<DepotManifest.FileData> files)
    {
        if (files.Count > 100000 || Directory.Exists(root) || File.Exists(root)) throw new InvalidDataException();
        ulong total = 0;
        var seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        var plan = new List<(string path, DepotManifest.FileData file)>();
        foreach (var f in files)
        {
            var path = Local(root, f.FileName);
            if (!seen.Add(path) || f.Flags.HasFlag(EDepotFileFlag.Symlink) || !string.IsNullOrEmpty(f.LinkTarget)) throw new InvalidDataException();
            if (f.Flags.HasFlag(EDepotFileFlag.Directory)) continue;
            if (f.TotalSize > Limit - total || f.FileHash?.Length != 20) throw new InvalidDataException();
            total += f.TotalSize;
            ulong next = 0;
            foreach (var c in f.Chunks.OrderBy(c => c.Offset))
            {
                if (c.ChunkID?.Length != 20 || c.Offset != next || c.UncompressedLength is 0 or > 8388608) throw new InvalidDataException();
                next += c.UncompressedLength;
            }
            if (next != f.TotalSize) throw new InvalidDataException();
            plan.Add((path, f));
        }
        if (!plan.Any(x => x.path.Equals(Path.Combine(root,"About","About.xml"), StringComparison.OrdinalIgnoreCase) && x.file.TotalSize > 0))
            throw new InvalidDataException();
        return plan;
    }

    internal static void Validate(IReadOnlyCollection<DepotManifest.FileData> files) =>
        Plan(Path.Combine(Environment.CurrentDirectory, Guid.NewGuid().ToString()), files);

    internal record Delta(int Added, int Modified, int Removed, long Bytes, List<string> Paths);

    // Mirror ReadOld: only identical chunks at the same path and offset can be reused.
    internal static Delta Compare(IReadOnlyCollection<DepotManifest.FileData> before, IReadOnlyCollection<DepotManifest.FileData> after)
    {
        var root = Path.Combine(Environment.CurrentDirectory, Guid.NewGuid().ToString());
        var old = Plan(root, before).ToDictionary(x => x.path, x => x.file, StringComparer.OrdinalIgnoreCase);
        var paths = new List<string>();
        int added = 0, modified = 0;
        long missing = 0;
        foreach (var (path, file) in Plan(root, after))
        {
            if (!old.Remove(path, out var previous))
            {
                added++;
                missing += checked((long)file.TotalSize);
                paths.Add("+ " + file.FileName);
                continue;
            }
            if (file.TotalSize == previous.TotalSize && file.FileHash!.SequenceEqual(previous.FileHash!)) continue;
            modified++;
            paths.Add("~ " + file.FileName);
            var chunks = previous.Chunks.ToDictionary(c => c.Offset);
            foreach (var c in file.Chunks)
                if (!chunks.TryGetValue(c.Offset, out var prev) || c.UncompressedLength != prev.UncompressedLength ||
                    !c.ChunkID!.SequenceEqual(prev.ChunkID!)) missing += c.UncompressedLength;
        }
        paths.AddRange(old.Values.Select(f => "- " + f.FileName));
        return new(added, modified, old.Count, missing, paths);
    }

    internal static async Task Materialize(string root, IReadOnlyCollection<DepotManifest.FileData> files,
        Func<DepotManifest.ChunkData,byte[],Task<int>> fetch, Action<int> progress, CancellationToken ct,
        string? previous = null, Action<int>? reused = null, string[]? partials = null, TransferWindow? sharedWindow = null, IReadOnlySet<string>? repairNames = null,
        PublicCache? cache = null)
    {
        var plan = Plan(root, files);
        // Validate the full manifest, even when About.xml itself needs no repair.
        if (repairNames != null)
        {
            plan.RemoveAll(entry => !repairNames.Contains(entry.file.FileName));
            if (plan.Count == 0 || plan.Count != repairNames.Count) throw new InvalidDataException();
        }
        // Only retain verified chunks that actually recur within this manifest.
        // Bound both payload and index size; overflow takes the normal fetch path.
        async Task<byte[]> Verified(DepotManifest.ChunkData chunk)
        {
            bool downloaded = false;
            async Task<byte[]> Download()
            {
                var buffer = new byte[chunk.UncompressedLength];
                if (await fetch(chunk, buffer) != buffer.Length) throw new InvalidDataException();
                downloaded = true;
                return buffer;
            }
            var data = cache != null ? await cache.Chunk(chunk, Download, reused) : await Download();
            if (cache == null && !PublicCache.Matches(data, chunk)) throw new InvalidDataException();
            // Not a disk hit, cache hit or another lane's coalesced request.
            if (downloaded) SteamMetrics.Mark("first");
            return data;
        }
        static (string, uint) Key(DepotManifest.ChunkData chunk) =>
            (Convert.ToHexString(chunk.ChunkID!), chunk.UncompressedLength);
        var shared = new Dictionary<(string, uint), Lazy<Task<byte[]>>>();
        var candidates = new HashSet<(string, uint)>();
        long remaining = 32L << 20;
        int width = Parallelism;
        foreach (var chunk in plan.SelectMany(x => x.file.Chunks))
        {
            if (chunk.UncompressedLength > 1048576) width = 16;
            if (remaining < chunk.UncompressedLength || candidates.Count >= 100000) continue;
            var key = Key(chunk);
            if (candidates.Add(key) || shared.ContainsKey(key)) continue;
            shared[key] = new(() => Verified(chunk));
            remaining -= chunk.UncompressedLength;
        }
        candidates.Clear();
        using var own = sharedWindow == null ? new TransferWindow(width) : null;
        var slots = sharedWindow ?? own!;
        if (width < Parallelism) slots.Clamp(width);
        var options = new ParallelOptions { MaxDegreeOfParallelism = width, CancellationToken = ct };
        // Most Workshop items contain many files smaller than a single chunk.
        // Share a single request budget across files rather than serializing those files.
        await Parallel.ForEachAsync(plan, options, async (entry, fileToken) =>
        {
            var (path, f) = entry;
            fileToken.ThrowIfCancellationRequested();
            Directory.CreateDirectory(Path.GetDirectoryName(path)!);
            using var handle = File.OpenHandle(path, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None, FileOptions.Asynchronous);
            using var old = OpenOld(previous, f.FileName);
            using var saved = OpenOld(partials?.ElementAtOrDefault(0), f.FileName);
            using var earlier = OpenOld(partials?.ElementAtOrDefault(1), f.FileName);
            async ValueTask WriteChunk(DepotManifest.ChunkData c, CancellationToken token)
            {
                await slots.Enter(token);
                long writeMs = 0;
                try
                {
                    var data = old == null ? null : await ReadOld(old, c, token);
                    if (data == null && saved != null) data = await ReadOld(saved, c, token);
                    if (data == null && earlier != null) data = await ReadOld(earlier, c, token);
                    if (data != null) reused?.Invoke(data.Length);
                    else data = await (shared.Count > 0 && shared.TryGetValue(Key(c), out var once)
                        ? once.Value : Verified(c));
                    long start = System.Diagnostics.Stopwatch.GetTimestamp();
                    await RandomAccess.WriteAsync(handle, data, (long)c.Offset, token);
                    writeMs = (long)System.Diagnostics.Stopwatch.GetElapsedTime(start).TotalMilliseconds;
                    progress(data.Length);
                }
                finally { slots.Leave(writeMs); }
            }
            if (f.Chunks.Count == 1) await WriteChunk(f.Chunks[0], fileToken);
            else if (f.Chunks.Count > 1) await Parallel.ForEachAsync(f.Chunks,
                new ParallelOptions { MaxDegreeOfParallelism = width, CancellationToken = fileToken }, WriteChunk);
            await using var stream = new FileStream(handle, FileAccess.Read);
            // Steam also uses an all-zero sentinel for an empty file with no chunks.
            if (f.TotalSize == 0 && f.Chunks.Count == 0 && stream.Length == 0 && f.FileHash!.All(b => b == 0)) return;
            using (SteamMetrics.Verify())
            {
                if (!(await SHA1.HashDataAsync(stream, fileToken)).SequenceEqual(f.FileHash!)) throw new InvalidDataException();
            }
        });
    }
}
