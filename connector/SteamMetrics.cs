using System.Diagnostics;

// First milestones of a logical batch. Never collect an item, path, user, URL or node.
// The CLI can run sequential warm batches; late callbacks retain the old scope.
internal sealed class SteamMetrics
{
    static readonly AsyncLocal<SteamMetrics?> current = new();
    readonly Stopwatch clock = Stopwatch.StartNew();
    readonly bool warm;
    readonly object gate = new();
    long login = -1, metadata = -1, manifest = -1, first = -1;
    int retry, switches, stalls, verifying;
    long verifyStart, verify = -1;
    bool closed;
    long local, https, miss, recovered, bytes;

    internal static void Block(bool domestic, bool fallback, uint size)
    {
        if (current.Value is not { } m) return;
        lock (m.gate)
        {
            if (m.closed) return;
            if (fallback) m.miss++;
            if (size == 0) return;
            if (domestic) m.local++;
            else m.https++;
            if (fallback) m.recovered++;
            m.bytes += size;
        }
    }

    SteamMetrics(bool warm) { this.warm = warm; }

    internal static void Begin(bool warm = false) => current.Value = new(warm);

    internal static void Mark(string step)
    {
        if (current.Value is { } m)
            lock (m.gate) m.Record(step, m.clock.ElapsedMilliseconds);
    }

    void Record(string step, long now)
    {
        if (closed) return;
        switch (step)
        {
            case "login" when login < 0 && !warm: login = now; break;
            case "metadata" when metadata < 0: metadata = now; break;
            case "manifest" when manifest < 0: manifest = now; break;
            case "first" when first < 0: first = now; break;
        }
    }

    internal static void Count(string kind)
    {
        if (current.Value is not { } m) return;
        lock (m.gate)
        {
            if (m.closed) return;
            if (kind == "retry") m.retry++;
            if (kind == "switch") m.switches++;
            if (kind == "stall") m.stalls++;
        }
    }

    sealed class Scope(Action end) : IDisposable
    {
        public void Dispose() => end();
    }

    internal static IDisposable? Pause()
    {
        if (current.Value is not { } m) return null;
        m.clock.Stop();
        return new Scope(m.clock.Start);
    }

    internal static IDisposable? Verify()
    {
        if (current.Value is not { } m) return null;
        lock (m.gate)
            if (m.verifying++ == 0) m.verifyStart = m.clock.ElapsedMilliseconds;
        return new Scope(() =>
        {
            lock (m.gate)
                if (--m.verifying == 0)
                    m.verify = Math.Max(0, m.verify) + (m.clock.ElapsedMilliseconds - m.verifyStart);
        });
    }

    static long Between(long start, long end) => start < 0 || end < start ? -1 : end - start;

    internal static void End()
    {
        if (current.Value is not { } m) return;
        current.Value = null;
        lock (m.gate)
        {
            if (m.closed) return;
            m.closed = true;
            Program.Emit(new
            {
                stage = "steam-metrics", login = m.login,
                blocks = new { m.local, m.https, m.miss, m.recovered, m.bytes },
                metadata = Between(m.warm ? 0 : m.login, m.metadata),
                manifest = Between(m.metadata, m.manifest), first = Between(m.manifest, m.first),
                verify = m.verify, retry = m.retry, @switch = m.switches, stall = m.stalls
            });
        }
    }

    internal static void Test()
    {
        var m = new SteamMetrics(false);
        m.Record("login", 150);
        m.Record("metadata", 350);
        m.Record("metadata", 480);
        m.Record("manifest", 600);
        if (Between(m.login, m.metadata) != 200 || Between(m.metadata, m.manifest) != 250 ||
            Between(m.manifest, m.first) != -1 || Between(-1, 0) != -1) throw new InvalidDataException();
        current.Value = new(true);
        try
        {
            Mark("login");
            Count("switch");
            using (Verify()) using (Verify()) { }
            Block(true, false, 10);
            Block(false, true, 12);
            Block(false, true, 0);
            var w = current.Value;
            if (w.local != 1 || w.https != 1 || w.miss != 2 || w.recovered != 1 || w.bytes != 22)
                throw new InvalidDataException();
            if (w.login != -1 || w.verify < 0 || w.verifying != 0 || w.switches != 1) throw new InvalidDataException();
        }
        finally { current.Value = null; }
    }
}
