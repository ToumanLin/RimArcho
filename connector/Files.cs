using System.Security.Cryptography;
using SteamKit2;

internal static class Files
{
    internal const int Parallelism = 16;
    const ulong Limit = 8UL << 30;
    internal static string Local(string root, string name)
    {
        var parts = name.Replace('\\','/').TrimEnd('/').Split('/');
        foreach (var p in parts)
        {
            var stem = p.Split('.')[0].TrimEnd().ToUpperInvariant();
            if (p.Length == 0 || p.EndsWith('.') || p.EndsWith(' ') || p.IndexOfAny(Path.GetInvalidFileNameChars()) >= 0 ||
                stem is "NUL" or "CON" or "AUX" or "PRN" or "CONIN$" or "CONOUT$" ||
                (stem.Length == 4 && (stem.StartsWith("COM") || stem.StartsWith("LPT")) && "0123456789¹²³".Contains(stem[3])) ||
                p.Equals(".rimarcho", StringComparison.OrdinalIgnoreCase)) throw new InvalidDataException();
        }
        return Path.Combine(root, Path.Combine(parts));
    }

    internal static async Task Materialize(string root, IReadOnlyCollection<DepotManifest.FileData> files,
        Func<DepotManifest.ChunkData,byte[],Task<int>> fetch, Action<int> progress, CancellationToken ct)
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
        using var slots = new SemaphoreSlim(Parallelism);
        var options = new ParallelOptions { MaxDegreeOfParallelism = Parallelism, CancellationToken = ct };
        // Most Workshop items contain many files smaller than a single chunk.
        // Share a single request budget across files rather than serializing those files.
        await Parallel.ForEachAsync(plan, options, async (entry, fileToken) =>
        {
            var (path, f) = entry;
            fileToken.ThrowIfCancellationRequested();
            Directory.CreateDirectory(Path.GetDirectoryName(path)!);
            using var handle = File.OpenHandle(path, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None, FileOptions.Asynchronous);
            await Parallel.ForEachAsync(f.Chunks, new ParallelOptions { MaxDegreeOfParallelism = Parallelism, CancellationToken = fileToken }, async (c, token) => {
                await slots.WaitAsync(token);
                try
                {
                    var data = new byte[c.UncompressedLength];
                    if (await fetch(c,data) != data.Length || !SHA1.HashData(data).SequenceEqual(c.ChunkID!)) throw new InvalidDataException();
                    await RandomAccess.WriteAsync(handle, data, (long)c.Offset, token);
                    progress(data.Length);
                }
                finally { slots.Release(); }
            });
            await using var stream = new FileStream(handle, FileAccess.Read);
            // Steam also uses an all-zero sentinel for an empty file with no chunks.
            if (f.TotalSize == 0 && f.Chunks.Count == 0 && stream.Length == 0 && f.FileHash!.All(b => b == 0)) return;
            if (!(await SHA1.HashDataAsync(stream, fileToken)).SequenceEqual(f.FileHash!)) throw new InvalidDataException();
        });
    }
}
