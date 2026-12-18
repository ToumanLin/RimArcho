using System.Diagnostics;
using SteamKit2;

// Only the CDN HttpClient is instrumented. Recording a fresh connection at
// PlaintextStreamFilter observes readiness after proxy/TLS negotiation, with
// the default dialer, certificate checks and stream left intact. A pooled
// connection produces no sample. Never retain endpoints or request headers.
sealed class CdnTiming
{
    sealed class Sample
    {
        internal long ReadyMs = -1;
    }
    sealed record Stamp(Sample Sample, long Start);
    static readonly HttpRequestOptionsKey<Stamp> TimingKey = new("rswc.clock");
    internal AsyncLocal<bool> Speculative { get; } = new();
    readonly AsyncLocal<Sample?> current = new();
    Sample active => current.Value ??= new();
    internal void BeginItem() => current.Value = new();
    internal long? ReadyMs
    {
        get
        {
            long ms = Interlocked.Read(ref active.ReadyMs);
            return ms < 0 ? null : ms;
        }
    }

    sealed class StampHandler(CdnTiming owner, HttpMessageHandler inner) : DelegatingHandler(inner)
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken token)
        {
            if (!owner.Speculative.Value) request.Options.Set(TimingKey, new Stamp(owner.active, Stopwatch.GetTimestamp()));
            return base.SendAsync(request, token);
        }
    }

    internal HttpClient Client()
    {
        var sockets = new SocketsHttpHandler {
            UseCookies = false,
            PlaintextStreamFilter = (ctx, _) => {
                if (ctx.InitialRequestMessage.Options.TryGetValue(TimingKey, out var stamp))
                {
                    var ms = (long)Stopwatch.GetElapsedTime(stamp.Start).TotalMilliseconds;
                    Interlocked.CompareExchange(ref stamp.Sample.ReadyMs, ms, -1);
                }
                return ValueTask.FromResult(ctx.PlaintextStream);
            }
        };
        return new HttpClient(new StampHandler(this, sockets));
    }
}
