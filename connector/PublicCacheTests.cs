using System.Security.Cryptography;
using SteamKit2;

internal static class PublicCacheTests
{
    static void Check(bool ok)
    {
        if (!ok) throw new InvalidOperationException("Public content cache fixture failed");
    }

    static async Task Reject(Func<Task> run)
    {
        try { await run(); }
        catch (InvalidDataException) { return; }
        throw new InvalidOperationException("Accepted corrupt content");
    }

    // Only eligible anonymous sessions share verified public content, never
    // accounts. Eviction and damaged buffers must fall back to normal fetches.
    internal static async Task Run()
    {
        Check(PublicCache.ForSession(true) == null);
        var cache = PublicCache.ForSession(false)!;
        byte[] bytes = "<ModMetaData/>"u8.ToArray();
        var hash = SHA1.HashData(bytes);
        var file = new DepotManifest.FileData("About/About.xml", new byte[20], 0, (ulong)bytes.Length, hash, "", false, 1);
        var chunk = new DepotManifest.ChunkData(hash, 0, 0, 0, (uint)bytes.Length);
        file.Chunks.Add(chunk);

        // SteamKit normally fills these private setters during deserialization.
        DepotManifest Manifest(ulong gid)
        {
            var type = typeof(DepotManifest);
            var m = (DepotManifest)Activator.CreateInstance(type, true)!;
            type.GetProperty("DepotID")!.SetValue(m, 42u);
            type.GetProperty("ManifestGID")!.SetValue(m, gid);
            type.GetProperty("Files")!.SetValue(m, new List<DepotManifest.FileData> { file });
            return m;
        }
        var manifest = Manifest(7);
        cache.Remember(42, 7, manifest);
        Check(cache.Find(42, 7) == manifest && cache.Find(43, 7) == null && cache.Find(42, 8) == null);
        await Reject(() => { cache.Remember(42, 8, manifest); return Task.CompletedTask; });
        var invalid = Manifest(9);
        invalid.Files!.Clear();
        await Reject(() => { cache.Remember(42, 9, invalid); return Task.CompletedTask; });
        Check(cache.Find(42, 9) == null);
        var small = new PublicCache(1500, bytes.Length);
        small.Remember(42, 7, manifest);
        small.Remember(42, 8, Manifest(8));
        Check(small.Find(42, 7) == null && small.Find(42, 8) != null);

        var root = Directory.CreateTempSubdirectory();
        try
        {
            int fetched = 0, reused = 0;
            Task Install(string id) => Files.Materialize(Path.Combine(root.FullName, id), [file], (_, buffer) => {
                fetched++;
                bytes.CopyTo(buffer, 0);
                return Task.FromResult(bytes.Length);
            }, _ => {}, default, reused: n => reused += n, cache: cache);
            await Install("101");
            await Install("202");
            Check(fetched == 1 && reused == bytes.Length);
            Check(File.ReadAllBytes(Path.Combine(root.FullName, "202", file.FileName)).SequenceEqual(bytes));
            var hit = await cache.Chunk(chunk, () => throw new InvalidOperationException(), null);
            hit[0] ^= 1;
            await Install("303");
            Check(fetched == 2 && reused == bytes.Length);
        }
        finally { root.Delete(true); }

        await Reject(() => small.Chunk(chunk, () => Task.FromResult(new byte[bytes.Length]), null));
        var gate = new TaskCompletionSource<byte[]>(TaskCreationOptions.RunContinuationsAsynchronously);
        var first = small.Chunk(chunk, () => gate.Task, null);
        var other = small.Chunk(chunk, () => throw new InvalidOperationException(), null);
        gate.SetResult(bytes);
        Check(await first == bytes && await other == bytes);
        byte[] one = [1];
        await small.Chunk(new(SHA1.HashData(one), 0, 0, 0, 1), () => Task.FromResult(one), null);
        var fresh = bytes.ToArray();
        Check(await small.Chunk(chunk, () => Task.FromResult(fresh), null) == fresh);
    }
}
