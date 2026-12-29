#if WINDOWS
using System.Text.Json;
using C = SteamKit2.DepotManifest.ChunkData;

// Hints only: neither paths nor hashes from the local index authorize content.
// The requested length and hash always come from the new Steam manifest.
sealed partial class GameTree
{
    sealed record Hint(string File, long Offset);
    static string Key(C c) => Convert.ToHexString(c.ChunkID!);
    const string IndexName = "game-chunks-v1.json";

    static Microsoft.Win32.SafeHandles.SafeFileHandle? OpenDonor(string? path)
    {
        if (path == null) return null;
        try
        {
            Safe(path);
            return File.Exists(path) ? File.OpenHandle(path) : null;
        }
        catch (Exception ex) when (ex is IOException or UnauthorizedAccessException or InvalidDataException) { return null; }
    }

    void SaveIndex(List<Item> plan)
    {
        var index = new Dictionary<string, Hint>();
        foreach (var item in plan)
        {
            var name = Path.GetRelativePath(Root, item.Path);
            foreach (var c in item.File.Chunks)
                index.TryAdd(Key(c), new Hint(name, (long)c.Offset));
        }
        var path = Path.Combine(state, IndexName);
        Safe(path);
        var tmp = Path.Combine(state, Guid.NewGuid().ToString("N"));
        using (var output = new FileStream(tmp, FileMode.CreateNew, FileAccess.Write))
            JsonSerializer.Serialize(output, index);
        File.Move(tmp, path, true);
    }

    Dictionary<string, Hint> LoadIndex()
    {
        if (source == null) return [];
        try
        {
            var path = Path.Combine(source, ".rimarcho", IndexName);
            Safe(path);
            using var input = File.OpenRead(path);
            if (input.Length > 16 << 20) return [];
            return JsonSerializer.Deserialize<Dictionary<string, Hint>>(input) ?? [];
        }
        catch (Exception ex) when (ex is IOException or UnauthorizedAccessException or InvalidDataException or JsonException) { return []; }
    }

    async Task<byte[]?> Moved(Hint? hint, string? old, C chunk, CancellationToken ct)
    {
        if (source == null || hint == null || hint.Offset < 0 || hint.Offset > 128L << 30 ||
            string.IsNullOrEmpty(hint.File) || hint.File.Length > 1024 || hint.File.Contains('~')) return null;
        try
        {
            var name = hint.File.Replace('\\', '/');
            if (name.Split('/').Any(p => p.Equals("Mods", StringComparison.OrdinalIgnoreCase) ||
                p.StartsWith("appmanifest_", StringComparison.OrdinalIgnoreCase))) return null;
            var path = Files.Local(source, name);
            if (path == old && hint.Offset == (long)chunk.Offset) return null;
            using var h = OpenDonor(path);
            return h == null ? null : await Files.ReadOld(h, chunk, ct, hint.Offset);
        }
        catch (Exception ex) when (ex is IOException or UnauthorizedAccessException or InvalidDataException or ArgumentException) { return null; }
    }
}
#endif
