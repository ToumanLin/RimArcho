using SteamKit2;

// A private sibling survives both cancellation and the parent's staging cleanup.
// Only a fully verified tree moves into the directory watched by the parent.
internal sealed class Partial
{
    internal string Output { get; }
    internal string[] Sources { get; } = [];
    readonly string destination;

    internal Partial(string staging, ulong id, bool resume)
    {
        destination = Path.Combine(staging, id.ToString());
        Output = destination;
        var parent = Directory.GetParent(staging);
        if (!resume || parent == null || !Path.GetFileName(staging).StartsWith(".archo-tmp-", StringComparison.Ordinal)) return;
        string prefix = $".rswc-{id}-";
        try
        {
            var old = parent.GetDirectories(prefix + "*.partial")
                .Where(d => d.Name.Length == prefix.Length + 40 &&
                    Guid.TryParseExact(d.Name.Substring(prefix.Length, 32), "N", out _) &&
                    (d.Attributes & FileAttributes.ReparsePoint) == 0)
                .OrderByDescending(d => d.LastWriteTimeUtc).Select(d => d.FullName).ToArray();
            Sources = old.Take(2).ToArray();
            foreach (var path in old.Skip(2)) Discard(path);
            Output = Path.Combine(parent.FullName, prefix + Guid.NewGuid().ToString("N") + ".partial");
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
    }

    static void Discard(string path)
    {
        try
        {
            if ((File.GetAttributes(path) & FileAttributes.ReparsePoint) == 0)
                Directory.Delete(path, true);
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
    }

    internal void Publish()
    {
        if (Output != destination) Directory.Move(Output, destination);
        foreach (var path in Sources) Discard(path);
    }
}

// Keep exactly one speculative request. A failed prefetch is retried normally.
internal sealed class Lookahead<T>(Func<ulong, Task<T>> load) where T : class
{
    Task<T?>? next;
    ulong expected;
    async Task<T?> TryLoad(ulong id)
    {
        try { return await load(id); }
        catch (Exception) { return null; }
    }
    internal void Start(ulong id)
    {
        if (next != null) throw new InvalidOperationException();
        expected = id;
        next = TryLoad(id);
    }
    internal async Task<T?> Take(ulong id)
    {
        if (next == null) return null;
        if (id != expected) throw new InvalidOperationException();
        var pending = next;
        next = null;
        return await pending;
    }
}
