using System.Net;
using System.Security.Cryptography;
using SteamKit2;
using SteamKit2.CDN;

// An untrusted byte cache for anonymous public Workshop chunks only.
// Never send a manifest code, session, or account request.
internal sealed class PublicBlocks
{
    static readonly HttpClient client = new(new SocketsHttpHandler {
        AllowAutoRedirect = false, UseCookies = false, UseProxy = false,
        MaxResponseHeadersLength = 16, MaxConnectionsPerServer = 6,
        PooledConnectionIdleTimeout = TimeSpan.FromSeconds(30)
    }) { Timeout = Timeout.InfiniteTimeSpan };
    readonly string[] hosts;
    readonly Lazy<Task<string>>[] permits;
    readonly SemaphoreSlim[] slots;
    int index;
    readonly System.Collections.Concurrent.ConcurrentDictionary<string, bool> blocked = new();
    internal PublicBlocks(IEnumerable<Server> servers, Func<string,Task<SteamContent.CDNAuthToken>> issue)
    {
        hosts = servers.Where(s => !s.UseAsProxy && !s.SteamChinaOnly && s.Port == 80 && s.Type == "CDN" &&
            s.Protocol == Server.ConnectionProtocol.HTTP && s.Host == s.VHost &&
            (s.AllowedAppIds is not { Length: > 0 } || s.AllowedAppIds.Contains(294100u)) &&
            Allowed(s.Host)).Select(s => s.Host!).Distinct().Take(2).ToArray();
        slots = hosts.Select(_ => new SemaphoreSlim(6)).ToArray();
        permits = hosts.Select(host => new Lazy<Task<string>>(async () => {
            var auth = await issue(host).WaitAsync(TimeSpan.FromSeconds(3));
            if (auth.Result != EResult.OK || string.IsNullOrEmpty(auth.Token) || auth.Token == "?" || auth.Token.Length > 4096 ||
                auth.Token.Any(c => c < 33 || c > 126 || c == '#')) throw new InvalidDataException();
            return auth.Token;
        })).ToArray();
    }
    internal static bool Enabled(System.Text.Json.JsonElement request, string op, bool account) =>
        !account && op == "download" && request.TryGetProperty("publicBlocks", out var opt) &&
        opt.ValueKind == System.Text.Json.JsonValueKind.True;

    internal static bool Allowed(string? h) => h is "st.dl.eccdnx.com" or "xz.pphimalayanrt.com" or "dl.steam.clngaa.com";

    internal async Task<int> Try(DepotManifest.ChunkData chunk, byte[] data, byte[] key, CancellationToken ct)
    {
        if (hosts.Length == 0 || chunk.ChunkID?.Length != 20 ||
            chunk.CompressedLength is < 32 or > 8388608 || chunk.CompressedLength % 16 != 0 ||
            chunk.UncompressedLength is 0 or > 8388608 || data.Length < chunk.UncompressedLength) return 0;
        var slot = (uint)Interlocked.Increment(ref index) % hosts.Length;
        var host = hosts[slot];
        if (blocked.ContainsKey(host)) return 0;
        var uri = new Uri($"http://{host}/depot/294100/chunk/{Convert.ToHexString(chunk.ChunkID).ToLowerInvariant()}");
        await slots[slot].WaitAsync(ct);
        try {
            if (blocked.ContainsKey(host)) return 0;
            using var stop = CancellationTokenSource.CreateLinkedTokenSource(ct);
            stop.CancelAfter(TimeSpan.FromSeconds(6));
            if (!HttpClient.DefaultProxy.IsBypassed(uri)) return 0;
            // Only the anonymous depot delivery query for this specific host.
            var target = new UriBuilder(uri) { Query = await permits[slot].Value.WaitAsync(stop.Token) }.Uri;
            using var res = await client.GetAsync(target, HttpCompletionOption.ResponseHeadersRead, stop.Token);
            if (res.StatusCode != HttpStatusCode.OK || res.Content.Headers.ContentLength != chunk.CompressedLength ||
                res.Content.Headers.ContentEncoding.Count != 0) throw new InvalidDataException();
            var wire = new byte[chunk.CompressedLength];
            var stream = await res.Content.ReadAsStreamAsync(stop.Token);
            await stream.ReadExactlyAsync(wire, stop.Token);
            var n = DepotChunk.Process(chunk, wire, data, key);
            if (!Verified(chunk, data, n)) throw new InvalidDataException();
            return n;
        }
        catch (Exception ex) when (!ct.IsCancellationRequested && ex is not OutOfMemoryException) {
            blocked.TryAdd(host, true);
            return -1; // attempted the cache; distinguish a miss from a skip
        }
        finally { slots[slot].Release(); }
    }
    internal static bool Verified(DepotManifest.ChunkData chunk, byte[] data, int n) =>
        n > 0 && n == chunk.UncompressedLength && n <= data.Length &&
        SHA1.HashData(data.AsSpan(0,n)).AsSpan().SequenceEqual(chunk.ChunkID);
}
