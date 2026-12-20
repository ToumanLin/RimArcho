using System.Text.Json;

// Verification has no "latest" mode. Check every job, not just the first
// request that established the anonymous session.
internal static class VerifyRevision
{
    internal static bool Valid(JsonElement job) =>
        job.TryGetProperty("manifest", out var value) &&
        value.ValueKind == JsonValueKind.Number && value.TryGetUInt64(out var pin) &&
        pin is not (0 or ulong.MaxValue) &&
        job.GetProperty("items").GetArrayLength() == 1 &&
        job.TryGetProperty("basis", out _) != job.TryGetProperty("verifyLibrary", out _);

    internal static async Task<Versions.Revision> Resolve(ulong pin, Versions.Revision current,
        Func<uint, Task<Versions.Page>> read, Action<uint>? progress, CancellationToken ct)
    {
        ct.ThrowIfCancellationRequested();
        if (pin is 0 or ulong.MaxValue) throw new InvalidDataException();
        if (pin == current.Manifest) return current;
        var selected = await Versions.Find(pin, async offset => {
            ct.ThrowIfCancellationRequested();
            var page = await read(offset);
            ct.ThrowIfCancellationRequested();
            return page;
        }, progress);
        if (selected.Manifest != pin) throw new InvalidDataException();
        return selected;
    }
}
