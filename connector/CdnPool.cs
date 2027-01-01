using System.Net;
using System.Security.Authentication;
using SteamKit2;
using SteamKit2.CDN;

// Lanes, lookahead and warm jobs share health and outstanding work, but not
// item counters. Only sample real requests. Never persist a host or token.
internal sealed class Pool
{
    internal static Pool ForApp(IEnumerable<Server> servers, uint app) => new(SelectHttps(servers
        .Where(s => !string.IsNullOrEmpty(s.Host) && !s.UseAsProxy && s.Type is "SteamCache" or "CDN" &&
            (s.AllowedAppIds is not { Length: > 0 } || s.AllowedAppIds.Contains(app)))));

    // Keep SteamKit's original TLS server (including VHost). An HTTP-only
    // assignment isn't permission to guess port 443 or to use cleartext.
    internal static Server[] SelectHttps(IEnumerable<Server> eligible)
    {
        var nodes = eligible.ToArray();
        var secure = nodes.Where(s => s.Protocol == Server.ConnectionProtocol.HTTPS)
            .OrderBy(s => s.WeightedLoad).DistinctBy(s => s.Host, StringComparer.OrdinalIgnoreCase).Take(4).ToArray();
        if (secure.Length != 0 || nodes.Length == 0) return secure;
        // Same Steam caches as the bootstrap. No fallback for a denied app.
        return [new DnsEndPoint("cache9-lax2.steamcontent.com", 443),
                new DnsEndPoint("cache1-lax2.steamcontent.com", 443)];
    }

    sealed class Node(Server server)
    {
        internal readonly Server Server = server;
        internal int Busy, Failures;
        internal long Until;
        double latency, bytesPerMs;
        internal bool Proven => latency > 0 && Failures == 0;

        // Estimate completion for this payload, not average time per chunk:
        // a slow link serving tiny files must not win every large transfer.
        internal double Score(uint size, bool retry)
        {
            // A single cold probe uses real work. On retry prefer proven nodes.
            if (!Proven) return retry ? double.MaxValue : 0;
            double transfer = size / (bytesPerMs > 0 ? bytesPerMs : 4096);
            return (latency + transfer) * (1 + Busy * .5) + Busy * 5;
        }

        internal void Observe(CdnTiming.Attempt sample)
        {
            Failures = 0;
            double ms = Math.Max(1, sample.HeadersMs);
            latency = latency == 0 ? ms : .7 * latency + .3 * ms;
            // Tiny responses often arrive in the header packet; their rate
            // tells us little about a sustained transfer.
            if (sample.Bytes < 8192) return;
            double rate = sample.Bytes / Math.Max(1, sample.BodyMs);
            double weight = .3 * Math.Min(1, sample.Bytes / 32768d);
            bytesPerMs = bytesPerMs == 0 ? rate : bytesPerMs + weight * (rate - bytesPerMs);
        }
    }

    sealed class Cluster(Server[] servers, Func<long> now)
    {
        internal readonly Node[] Nodes = servers.Select(s => new Node(s)).ToArray();
        internal long Now => now();
        internal long LimitedUntil;
        internal TaskCompletionSource? Changed;
    }

    readonly Cluster cluster;
    internal Pool(Server[] servers, Func<long>? now = null) : this(new Cluster(servers, now ?? (() => Environment.TickCount64))) { }
    Pool(Cluster cluster) => this.cluster = cluster;
    internal Pool Fork() => new(cluster);
    internal int Retries { get; private set; }
    internal int Switches { get; private set; }
    internal void ResetCounters() => Retries = Switches = 0;

    // Don't reconnect a game session just to repeat a rate-limited request.
    sealed class Throttled : IOException { }

    async Task<Node> Acquire(HashSet<Node> tried, uint size, CancellationToken ct)
    {
        while (true)
        {
            ct.ThrowIfCancellationRequested();
            Task wait;
            lock (cluster)
            {
                long now = cluster.Now;
                long pause = cluster.LimitedUntil - now;
                if (pause > 15000) throw new Throttled();
                if (pause > 0) wait = Task.Delay((int)pause, ct);
                else
                {
                    Node? best = null;
                    bool probing = false;
                    foreach (var n in cluster.Nodes)
                    {
                        if (tried.Contains(n) || n.Until > now) continue;
                        if (!n.Proven && n.Busy != 0) { probing = true; continue; }
                        bool retry = tried.Count != 0;
                        if (best == null || n.Score(size, retry) < best.Score(size, retry)) best = n;
                    }
                    if (best != null)
                    {
                        best.Busy++;
                        if (tried.Count > 0) { Retries++; Switches++; }
                        return best;
                    }
                    if (!probing) throw new IOException();
                    wait = (cluster.Changed ??= new(TaskCreationOptions.RunContinuationsAsynchronously)).Task.WaitAsync(ct);
                }
            }
            await wait;
        }
    }

    void Penalize(Node n, Exception error, HttpStatusCode? status)
    {
        if (error is HttpRequestException { InnerException: AuthenticationException })
        {
            n.Until = long.MaxValue;
            return;
        }
        var retry = (error as SteamKitWebRequestException)?.Headers?.RetryAfter;
        var delay = retry?.Delta ?? (retry?.Date - DateTimeOffset.UtcNow);
        long now = cluster.Now;
        // A burst of concurrent failures counts as one backoff round.
        if (n.Until <= now) n.Failures = Math.Min(n.Failures + 1, 5);
        long backoff = 1000L << n.Failures;
        long advertised = (long)Math.Ceiling(delay?.TotalMilliseconds ?? 0);
        n.Until = Math.Max(n.Until, now + Math.Max(backoff, advertised));
        if (status == HttpStatusCode.TooManyRequests)
            cluster.LimitedUntil = Math.Max(cluster.LimitedUntil, now + Math.Max(backoff, delay == null ? 10000 : advertised));
    }

    internal async Task<T> Fetch<T>(Func<Server, Task<T>> request, CancellationToken token, uint size = 0)
    {
        var tried = new HashSet<Node>();
        while (tried.Count < Math.Min(3, cluster.Nodes.Length))
        {
            var node = await Acquire(tried, size, token);
            if (tried.Count != 0) { SteamMetrics.Count("retry"); SteamMetrics.Count("switch"); }
            tried.Add(node);
            var sample = new CdnTiming.Attempt(token);
            CdnTiming.Current.Value = sample;
            try
            {
                // Never race a still-running decoder against the next attempt.
                // Timeouts cancel the underlying send/read; drain it in this slot.
                var result = await request(node.Server);
                token.ThrowIfCancellationRequested();
                lock (cluster)
                    if (node.Until <= cluster.Now) node.Observe(sample);
                return result;
            }
            catch (Exception ex) when (!token.IsCancellationRequested)
            {
                var status = (ex as SteamKitWebRequestException)?.StatusCode ?? (ex as HttpRequestException)?.StatusCode;
                if (ex is TimeoutException or OperationCanceledException || status is HttpStatusCode.RequestTimeout or HttpStatusCode.GatewayTimeout)
                    SteamMetrics.Count("stall");
                lock (cluster) Penalize(node, ex, status);
            }
            finally
            {
                CdnTiming.Current.Value = null;
                lock (cluster)
                {
                    node.Busy--;
                    cluster.Changed?.TrySetResult();
                    cluster.Changed = null;
                }
            }
        }
        token.ThrowIfCancellationRequested();
        lock (cluster)
            if (cluster.LimitedUntil > cluster.Now) throw new Throttled();
        throw new IOException();
    }
}
