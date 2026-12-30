using SteamKit2;
using SteamKit2.Internal;

// Restrict a snapshot to a manifest Steam actually associates with this
// item. Never treat a depot-wide manifest number as a Workshop identity.
internal static class Versions
{
    internal record Revision(uint Time, ulong Manifest, string Notes = "");

    internal static string Notes(string? raw)
    {
        if (string.IsNullOrEmpty(raw)) return "";
        var text = new System.Text.StringBuilder();
        foreach (var rune in raw.EnumerateRunes())
        {
            if (text.Length + rune.Utf16SequenceLength > 8192) break;
            if (!System.Text.Rune.IsControl(rune) || rune.Value == 10) text.Append(rune);
        }
        return text.ToString().Trim();
    }

    internal static Revision Select(IEnumerable<Revision> rows, ulong manifest)
    {
        if (manifest is 0 or ulong.MaxValue) throw new InvalidDataException();
        return rows.FirstOrDefault(r => r.Manifest == manifest) ?? throw new InvalidDataException();
    }

    internal sealed class LimitException : IOException { }
    internal static bool Limited(uint result) => result is 25 or 84;

    internal record Page(List<Revision> Rows, uint Total);

    // Overlap two independent public reads, observing both even on failure.
    // The caller must validate the details before emitting any history.
    internal static async Task<(T, Page?)> WithPreview<T>(Task<T> details, Func<Task<Page>>? preview)
    {
        if (preview == null) return (await details, null);
        var first = preview();
        await Task.WhenAll(details, first);
        return (await details, await first);
    }

    internal static async Task<Page> Read(PublishedFile service, ulong id, uint start, uint count, CancellationToken ct)
    {
        var result = await service.GetChangeHistory(new CPublishedFile_GetChangeHistory_Request {
            publishedfileid = id, startindex = start, count = count
        }).ToTask().WaitAsync(TimeSpan.FromSeconds(12), ct);
        if (Limited((uint)result.Result)) throw new LimitException();
        if (result.Result != EResult.OK) throw new IOException();
        var changes = result.Body.changes;
        if (changes.Count > count || (changes.Count == 0 && start < result.Body.total)) throw new InvalidDataException();
        return new(changes.Select(c => new Revision(c.timestamp, c.manifest_id, Notes(c.change_description))).ToList(), result.Body.total);
    }

    internal static async Task<Revision> Find(ulong manifest, Func<uint,Task<Page>> load, Action<uint>? progress = null)
    {
        if (manifest is 0 or ulong.MaxValue) throw new InvalidDataException();
        uint start = 0;
        while (true)
        {
            var page = await load(start);
            var match = page.Rows.FirstOrDefault(r => r.Manifest == manifest);
            if (match != null) return match;
            if (page.Rows.Count == 0) throw new InvalidDataException();
            start = checked(start + (uint)page.Rows.Count);
            if (start >= page.Total) throw new InvalidDataException();
            progress?.Invoke(start);
        }
    }
}
