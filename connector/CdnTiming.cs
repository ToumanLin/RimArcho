using System.Diagnostics;
using SteamKit2;

// Only the CDN HttpClient is instrumented. Recording a fresh connection at
// PlaintextStreamFilter observes readiness after proxy/TLS negotiation, with
// the default dialer, certificate checks and stream left intact. A pooled
// connection produces no sample. Never retain endpoints or request headers.
sealed class CdnTiming
{
    internal Action? Activity { get; set; }
    // SteamKit's CDN methods don't take a caller token. Pass it to the actual
    // HTTP operations, not WaitAsync on a download that still owns a buffer.
    internal sealed class Attempt(CancellationToken token)
    {
        internal readonly CancellationToken Token = token;
        internal double HeadersMs, BodyMs;
        internal long Bytes;
    }
    internal static readonly AsyncLocal<Attempt?> Current = new();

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

    internal sealed class StampHandler(CdnTiming owner, HttpMessageHandler inner, TimeSpan idle) : DelegatingHandler(inner)
    {
        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken token)
        {
            long start = Stopwatch.GetTimestamp();
            if (!owner.Speculative.Value) request.Options.Set(TimingKey, new Stamp(owner.active, start));
            if (Current.Value is not { } attempt) return await base.SendAsync(request, token);

            using var headers = CancellationTokenSource.CreateLinkedTokenSource(token, attempt.Token);
            headers.CancelAfter(idle);
            var response = await base.SendAsync(request, headers.Token);
            if (!response.IsSuccessStatusCode) return response;
            attempt.HeadersMs = Stopwatch.GetElapsedTime(start).TotalMilliseconds;
            try
            {
                var original = response.Content;
                var stream = await original.ReadAsStreamAsync(headers.Token);
                var content = new StreamContent(new Body(stream, original, attempt, idle, owner.Activity));
                foreach (var header in original.Headers.NonValidated)
                    content.Headers.TryAddWithoutValidation(header.Key, header.Value);
                response.Content = content;
                return response;
            }
            catch { response.Dispose(); throw; }
        }
    }

    // Restart the idle deadline on each read. A large, progressing response
    // retains SteamKit's longer overall body budget. Count compressed bytes
    // before decoding, excluding token lookup, header wait and disk writes.
    sealed class Body(Stream source, HttpContent original, Attempt attempt, TimeSpan idle, Action? activity) : Stream
    {
        readonly long start = Stopwatch.GetTimestamp();
        public override bool CanRead => true;
        public override bool CanSeek => false;
        public override bool CanWrite => false;
        public override long Length => throw new NotSupportedException();
        public override long Position { get => throw new NotSupportedException(); set => throw new NotSupportedException(); }
        public override void Flush() { }
        public override long Seek(long offset, SeekOrigin origin) => throw new NotSupportedException();
        public override void SetLength(long value) => throw new NotSupportedException();
        public override void Write(byte[] buffer, int offset, int count) => throw new NotSupportedException();
        public override int Read(byte[] buffer, int offset, int count) =>
            ReadAsync(buffer, offset, count, default).GetAwaiter().GetResult();
        public override Task<int> ReadAsync(byte[] buffer, int offset, int count, CancellationToken ct) =>
            ReadAsync(buffer.AsMemory(offset, count), ct).AsTask();
        public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken ct = default)
        {
            using var read = CancellationTokenSource.CreateLinkedTokenSource(ct, attempt.Token);
            read.CancelAfter(idle);
            int n = await source.ReadAsync(buffer, read.Token).ConfigureAwait(false);
            attempt.Bytes += n;
            attempt.BodyMs = Stopwatch.GetElapsedTime(start).TotalMilliseconds;
            if (n > 0) activity?.Invoke();
            return n;
        }
        protected override void Dispose(bool disposing)
        {
            if (disposing) original.Dispose();
            base.Dispose(disposing);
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
        return new HttpClient(new StampHandler(this, sockets, TimeSpan.FromSeconds(8)));
    }
}
