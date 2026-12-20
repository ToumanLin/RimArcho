using System.Text.Json;

internal static class VerifyRevisionTests
{
    internal static async Task Run()
    {
        var current = new Versions.Revision(200, 99);
        const ulong historical = ulong.MaxValue - 1;
        foreach (ulong pin in new ulong[] { 0, ulong.MaxValue, historical })
        {
            var job = JsonSerializer.SerializeToElement(new { items = new[] { 42 }, manifest = pin, basis = "fixture" });
            if (VerifyRevision.Valid(job) != (pin == historical)) throw new InvalidOperationException();
        }
        if (VerifyRevision.Valid(JsonSerializer.SerializeToElement(new { items = new[] { 42 }, basis = "fixture" })))
            throw new InvalidOperationException();
        Task<Versions.Page> Read(uint start) => Task.FromResult(new Versions.Page(
            start == 0 ? [current] : [new(100, historical)], 2));
        var old = await VerifyRevision.Resolve(historical, current, Read, null, default);
        if (old.Manifest != historical || old.Time != 100) throw new InvalidOperationException();
        if (await VerifyRevision.Resolve(99, current, _ => throw new InvalidOperationException(), null, default) != current)
            throw new InvalidOperationException();
        try {
            await VerifyRevision.Resolve(88, current, Read, null, default);
            throw new InvalidOperationException("unavailable revision substituted");
        } catch (InvalidDataException) { }
        using var stop = new CancellationTokenSource();
        try {
            await VerifyRevision.Resolve(historical, current, Read, _ => stop.Cancel(), stop.Token);
            throw new InvalidOperationException("cancelled revision lookup continued");
        } catch (OperationCanceledException) { }
    }
}
