using SteamKit2;
using SteamKit2.Internal;

// Restrict a snapshot to a manifest Steam actually associates with this
// item. Never treat a depot-wide manifest number as a Workshop identity.
internal static class Versions
{
    internal record Revision(uint Time, ulong Manifest);

    internal static Revision Select(IEnumerable<Revision> rows, ulong manifest)
    {
        if (manifest is 0 or ulong.MaxValue) throw new InvalidDataException();
        return rows.FirstOrDefault(r => r.Manifest == manifest) ?? throw new InvalidDataException();
    }

    internal static async Task<List<Revision>> Read(PublishedFile service, ulong id, CancellationToken ct)
    {
        var rows = new List<Revision>();
        // Bound one interactive history request, even for very long-lived items.
        uint start = 0;
        for (int page = 0; page < 4 && start < 200; page++)
        {
            var result = await service.GetChangeHistory(new CPublishedFile_GetChangeHistory_Request {
                publishedfileid = id, startindex = start, count = 50
            }).ToTask().WaitAsync(TimeSpan.FromSeconds(12), ct);
            if (result.Result != EResult.OK) throw new IOException();
            var changes = result.Body.changes;
            if (changes.Count == 0) break;
            if (changes.Count > 50) throw new InvalidDataException();
            foreach (var change in changes)
                rows.Add(new(change.timestamp, change.manifest_id));
            start += (uint)changes.Count;
            if (start >= result.Body.total) break;
        }
        return rows;
    }
}
