using System.Net;
using SteamKit2;
using SteamKit2.CDN;

// Synthetic timings and an in-memory HTTP handler only; no Steam connection.
internal static class CdnPoolTests
{
    static void Check(bool ok, string rule)
    {
        if (!ok) throw new InvalidOperationException(rule);
    }

    internal static async Task Run()
    {
        var near = new Server();
        var fast = new Server();
        var pool = new Pool([near, fast]);
        Task<Server> Sample(Server s)
        {
            var attempt = CdnTiming.Current.Value!;
            attempt.HeadersMs = s == near ? 10 : 16;
            attempt.Bytes = 1 << 20;
            attempt.BodyMs = s == near ? 800 : 40;
            return Task.FromResult(s);
        }
        await pool.Fetch(Sample, default);
        await pool.Fetch(Sample, default);
        Check(await pool.Fork().Fetch(Sample, default, 256) == near, "latency for small files");
        Check(await pool.Fetch(Sample, default, 1 << 20) == fast, "compressed throughput for large files");
        var release = new TaskCompletionSource<Server>(TaskCreationOptions.RunContinuationsAsynchronously);
        var busy = pool.Fetch(_ => release.Task, default, 256);
        Check(await pool.Fork().Fetch(Sample, default, 256) == fast, "shared outstanding work");
        release.SetResult(near);
        await busy;

        long now = 1;
        var cooldown = new Pool([near, fast], () => now);
        var lane = cooldown.Fork();
        Check(await lane.Fetch(s => s == near ? throw new TimeoutException() : Sample(s), default) == fast,
            "switch on timeout");
        Check(lane.Retries == 1 && lane.Switches == 1 && cooldown.Retries == 0, "independent item counts");
        Check(await cooldown.Fetch(Sample, default) == fast, "shared cooldown");
        now += 2001;
        Check(await cooldown.Fetch(Sample, default) == near, "single probe after cooldown");

        var fresh = new Pool([near, fast, new Server()]);
        await fresh.Fetch(Sample, default);
        Check(await fresh.Fetch(s => s == fast ? throw new IOException() : Sample(s), default) == near,
            "retry prefers a healthy host to another cold probe");

        using var limit = new HttpResponseMessage(HttpStatusCode.TooManyRequests);
        limit.Headers.RetryAfter = new(TimeSpan.FromMinutes(1));
        int calls = 0;
        Task<int> Limited(Server server)
        {
            calls++;
            throw new SteamKitWebRequestException("fixture", limit);
        }
        foreach (var p in new[] { cooldown, cooldown.Fork() })
        {
            try { await p.Fetch(Limited, default); throw new InvalidOperationException("limit ignored"); }
            catch (IOException) { }
            now += 30000;
        }
        Check(calls == 1 && await cooldown.Fetch(Sample, default) != null, "Retry-After across lanes");
        using var cancel = new CancellationTokenSource();
        var cancelled = new Pool([near, fast]);
        try
        {
            await cancelled.Fetch(s =>
            {
                cancel.Cancel();
                return Task.FromCanceled<int>(cancel.Token);
            }, cancel.Token);
            throw new InvalidOperationException("caller cancellation ignored");
        }
        catch (OperationCanceledException) when (cancel.IsCancellationRequested) { }
        Check(cancelled.Retries == 0 && await cancelled.Fetch(Sample, default) == near, "cancellation is not node failure");
        await DrainBeforeRetry();
    }

    sealed class Reply(Stream stalled) : HttpMessageHandler
    {
        internal int Calls;
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken ct)
        {
            HttpContent content = ++Calls == 1 ? new StreamContent(stalled) : new ByteArrayContent([42]);
            content.Headers.ContentLength = 1;
            return Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK) { Content = content });
        }
    }

    sealed class Stalled : MemoryStream
    {
        internal readonly TaskCompletionSource Cancelled = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly TaskCompletionSource Release = new(TaskCreationOptions.RunContinuationsAsynchronously);
        public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken ct = default)
        {
            try { await Task.Delay(Timeout.Infinite, ct); }
            finally
            {
                Cancelled.SetResult();
                await Release.Task;
                buffer.Span[0] = 99; // A late write during cancellation cleanup.
            }
            return 0;
        }
    }

    static async Task DrainBeforeRetry()
    {
        using var deadline = new CancellationTokenSource(TimeSpan.FromSeconds(5));
        using var stalled = new Stalled();
        var http = new Reply(stalled);
        int activity = 0;
        var timing = new CdnTiming { Activity = () => activity++ };
        using var client = new HttpClient(new CdnTiming.StampHandler(timing, http, TimeSpan.FromMilliseconds(40)));
        var pool = new Pool([new Server(), new Server()]);
        var buffer = new byte[1];
        var download = pool.Fetch(async _ =>
        {
            using var response = await client.GetAsync("https://fixture.invalid/", HttpCompletionOption.ResponseHeadersRead);
            using var stream = await response.Content.ReadAsStreamAsync();
            await stream.ReadExactlyAsync(buffer);
            return (response.Content.Headers.ContentLength, CdnTiming.Current.Value!.Bytes);
        }, deadline.Token);
        try
        {
            await stalled.Cancelled.Task.WaitAsync(deadline.Token);
            Check(http.Calls == 1 && !download.IsCompleted && activity == 0, "no activity during stalled read");
        }
        finally { stalled.Release.SetResult(); }
        var result = await download.WaitAsync(deadline.Token);
        Check(activity == 1, "only a positive body read refreshes game idle");
        Check(http.Calls == 2 && buffer[0] == 42 && result == (1, 1) && pool.Switches == 1,
            "retry owns buffer after drained timeout");
    }
}
