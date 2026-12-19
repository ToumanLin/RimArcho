using System.Security.Cryptography;
using SteamKit2;

// Session-local: the cache never turns a writable disk file into authority for
// executable Mod content. Program still checks live item eligibility every job.
internal sealed class PublicCache(int manifestBytes = 8 << 20, int chunkBytes = 32 << 20)
{
    internal static PublicCache? ForSession(bool account) => account ? null : new();

    readonly Recent<(uint, ulong), DepotManifest> manifests = new(manifestBytes, 64);
    readonly Recent<(string, uint), byte[]> chunks = new(chunkBytes, 16384);
    readonly Dictionary<(string, uint), Lazy<Task<byte[]>>> pending = new();

    internal DepotManifest? Find(uint depot, ulong gid) => manifests.Get((depot, gid));

    internal static void CheckIdentity(uint depot, ulong gid, DepotManifest manifest)
    {
        if (manifest.ManifestGID != gid || manifest.DepotID != depot || manifest.FilenamesEncrypted || manifest.Files == null)
            throw new InvalidDataException();
    }

    // Only retain Steam responses after the same layout checks as installation.
    // Charge names and records as well as bounding the number of manifests.
    internal void Remember(uint depot, ulong gid, DepotManifest manifest)
    {
        CheckIdentity(depot, gid, manifest);
        long cost = 512;
        foreach (var file in manifest.Files!)
        {
            cost += 512L + 2L * file.FileName.Length + 192L * file.Chunks.Count;
            if (cost > manifestBytes) return;
        }
        Files.Validate(manifest.Files);
        manifests.Put((depot, gid), manifest, cost);
    }

    // Callers hold a transfer permit, so the pending set is bounded by the
    // batch window. Never run a CDN request or hash a buffer under the lock.
    internal async Task<byte[]> Chunk(DepotManifest.ChunkData chunk, Func<Task<byte[]>> fetch, Action<int>? reused)
    {
        var key = (Convert.ToHexString(chunk.ChunkID!), chunk.UncompressedLength);
        Lazy<Task<byte[]>>? flight = null;
        bool owner = false;
        byte[]? data;
        lock (pending)
        {
            data = chunks.Get(key);
            if (data == null && !pending.TryGetValue(key, out flight))
            {
                owner = true;
                pending[key] = flight = new(fetch);
            }
        }
        if (owner)
        {
            try
            {
                data = await flight!.Value;
                if (!Matches(data, chunk)) throw new InvalidDataException();
                chunks.Put(key, data, data.Length);
                return data;
            }
            finally { lock (pending) pending.Remove(key); }
        }
        if (data == null)
        {
            data = await flight!.Value;
            if (!Matches(data, chunk)) throw new InvalidDataException();
        }
        else if (!Matches(data, chunk))
        {
            chunks.Remove(key);
            return await Chunk(chunk, fetch, reused);
        }
        reused?.Invoke(data.Length);
        return data;
    }

    internal static bool Matches(byte[] data, DepotManifest.ChunkData chunk) =>
        data.Length == chunk.UncompressedLength && SHA1.HashData(data).SequenceEqual(chunk.ChunkID!);

    sealed class Recent<K, V>(int budget, int limit) where K : notnull where V : class
    {
        readonly LinkedList<K> order = new();
        readonly Dictionary<K, (V Value, long Cost, LinkedListNode<K> Node)> entries = new();
        long used;

        internal V? Get(K key)
        {
            lock (order)
            {
                if (!entries.TryGetValue(key, out var entry)) return null;
                order.Remove(entry.Node);
                order.AddLast(entry.Node);
                return entry.Value;
            }
        }

        internal void Remove(K key)
        {
            lock (order)
            {
                if (!entries.Remove(key, out var entry)) return;
                order.Remove(entry.Node);
                used -= entry.Cost;
            }
        }

        internal void Put(K key, V value, long cost)
        {
            if (cost > budget) return;
            lock (order)
            {
                Remove(key);
                while (entries.Count >= limit || used + cost > budget) Remove(order.First!.Value);
                entries.Add(key, (value, cost, order.AddLast(key)));
                used += cost;
            }
        }
    }
}
