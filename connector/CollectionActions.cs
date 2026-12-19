using SteamKit2;
using SteamKit2.Internal;

// Only private creation and single-child edits. Never replace the full list
// of an existing collection: the owner might be editing it in Steam too.
internal static class CollectionActions
{
    const uint App = 294100, Collection = 2, Private = 2;
    internal static bool IsAction(string? op) => op is "collection-create" or "collection-add" or "collection-remove";

    internal static bool Valid(string op, ulong[] ids, string? title) =>
        IsAction(op) && ids.All(id => id is not (0 or ulong.MaxValue)) &&
        (op == "collection-create" ? ids.Length == 1 && !string.IsNullOrWhiteSpace(title) &&
            System.Text.Encoding.UTF8.GetByteCount(title) <= 100 && !title.Any(char.IsControl)
            : ids.Length == 2 && ids[0] != ids[1] && string.IsNullOrEmpty(title));

    internal static string Purpose(string op, ulong[] ids, string? title) => op switch {
        "collection-create" => $"Create a private RimWorld collection with item {ids[0]}: {title}",
        "collection-add" => $"Add item {ids[1]} to your Steam collection {ids[0]}",
        "collection-remove" => $"Remove item {ids[1]} from your Steam collection {ids[0]}",
        _ => throw new ArgumentException()
    };

    internal static bool Owned(PublishedFileDetails d, ulong owner) =>
        owner != 0 && d.creator == owner && d.consumer_appid == App && d.file_type == Collection &&
        d.result == (uint)EResult.OK && !d.banned;

    internal static async Task<int> Run(PublishedFile service, ulong owner, string op, ulong[] ids,
        string? title, CancellationToken ct)
    {
        if (!Valid(op, ids, title) || owner == 0) return 2;
        var delay = TimeSpan.FromSeconds(15);
        return await Apply(owner, op, ids, title, async read => {
            var response = await service.GetDetails(read).ToTask().WaitAsync(delay, ct);
            if (response.Result != EResult.OK) throw new IOException();
            return response.Body.publishedfiledetails;
        }, async request => {
            var result = await service.Publish(request).ToTask().WaitAsync(delay, ct);
            return result.Result == EResult.OK ? result.Body.publishedfileid : 0;
        }, async (parent, child, add) => {
            if (add)
                return (await service.AddChild(new CPublishedFile_AddChild_Request {
                    publishedfileid = parent, child_publishedfileid = child
                }).ToTask().WaitAsync(delay, ct)).Result;
            return (await service.RemoveChild(new CPublishedFile_RemoveChild_Request {
                publishedfileid = parent, child_publishedfileid = child
            }).ToTask().WaitAsync(delay, ct)).Result;
        }, (stage, id) => Program.Emit(new { stage, id }));
    }

    internal static async Task<int> Apply(ulong owner, string op, ulong[] ids, string? title,
        Func<CPublishedFile_GetDetails_Request, Task<List<PublishedFileDetails>>> fetch,
        Func<CPublishedFile_Publish_Request, Task<ulong>> publish,
        Func<ulong, ulong, bool, Task<EResult>> change,
        Action<string, ulong> receipt)
    {
        if (!Valid(op, ids, title) || owner == 0) return 2;
        var child = ids[^1];
        var read = new CPublishedFile_GetDetails_Request { includechildren = true };
        read.publishedfileids.AddRange(ids);
        var items = await fetch(read);
        if (op != "collection-remove" && !items.Any(d => d.publishedfileid == child &&
            d.consumer_appid == App && d.result == (uint)EResult.OK && !d.banned && d.file_type == 0)) return 3;
        ulong parent;
        bool add = op != "collection-remove";
        if (op == "collection-create")
        {
            parent = await publish(new CPublishedFile_Publish_Request {
                appid = App, consumer_appid = App, file_type = Collection, visibility = Private,
                title = title!, collection_type = "collection"
            });
            if (parent is 0 or ulong.MaxValue || parent == child) return 3;
            // Preserve the link if the second call fails; never retry creation.
            receipt("created", parent);
        }
        else
        {
            parent = ids[0];
            var existing = items.SingleOrDefault(d => d.publishedfileid == parent);
            if (existing == null || !Owned(existing, owner)) return 3;
            if (existing.children.Any(x => x.publishedfileid == child) == add)
            {
                receipt("unchanged", parent);
                return 0;
            }
        }
        if (await change(parent, child, add) != EResult.OK) return 3;
        receipt("changed", parent);
        return 0;
    }
}
