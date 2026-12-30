using SteamKit2;
using SteamKit2.Discovery;

// SteamKit replaces HttpClient.Timeout with 100 s and does not pass its
// directory token to SendAsync. Bound the actual HTTP exchange instead.
internal sealed class DirectoryDeadline(HttpMessageHandler inner, DirectoryCache? directory = null) : DelegatingHandler(inner)
{
    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken token)
    {
        using var budget = CancellationTokenSource.CreateLinkedTokenSource(token, directory?.Discovery ?? default);
        budget.CancelAfter(TimeSpan.FromSeconds(5));
        var response = await base.SendAsync(request, budget.Token);
        try
        {
            await response.Content.LoadIntoBufferAsync(1024 * 1024, budget.Token);
            return response;
        }
        catch { response.Dispose(); throw; }
    }
}

// Only Steam's public CM directory, never session data, credentials or CDN tokens.
// A helper may run concurrently with a library check. Publish by atomic rename.
internal sealed class DirectoryCache(string path)
{
    internal async Task<ServerRecord[]> Read()
    {
        try
        {
            var f = new FileInfo(path);
            if (!f.Exists || f.Length is 0 or > 262144 || f.LinkTarget != null ||
                DateTime.UtcNow - f.LastWriteTimeUtc > TimeSpan.FromHours(2)) return [];
            return (await new FileStorageServerListProvider(path).FetchServerListAsync()).ToArray();
        }
        catch (Exception) { return []; }
    }

    internal async Task Save(ServerRecord[] servers)
    {
        if (servers.Length == 0) return;
        string temp = path + "." + Guid.NewGuid().ToString("N");
        try
        {
            await new FileStorageServerListProvider(temp).UpdateServerListAsync(servers);
            File.Move(temp, path, true);
        }
        catch (Exception) { } // Read-only installation: use the in-memory list.
        finally { try { File.Delete(temp); } catch (Exception) { } }
    }

    // Only this helper's startup directory lookup uses the short budget.
    // SteamKit does not propagate the lookup token to its HTTP handler.
    internal CancellationToken Discovery { get; private set; }

    internal async Task<bool> Prepare(SteamConfiguration config, CancellationToken ct, bool preview = false)
    {
        var servers = await Read();
        bool cached = servers.Length > 0;
        ct.ThrowIfCancellationRequested();
        for (int i = 0; servers.Length == 0 && i < (preview ? 1 : 2); i++)
        {
            using var attempt = CancellationTokenSource.CreateLinkedTokenSource(ct);
            attempt.CancelAfter(TimeSpan.FromSeconds(preview ? 2 : 6));
            Discovery = attempt.Token;
            try { servers = (await SteamDirectory.LoadAsync(config, Discovery).WaitAsync(Discovery)).ToArray(); }
            catch (Exception) when (!ct.IsCancellationRequested) { }
            finally { Discovery = default; }
        }
        ct.ThrowIfCancellationRequested();
        if (servers.Length == 0)
        {
            // Use SteamKit's own last-resort endpoints, not a third-party list.
            config.ServerList.ReplaceList([
                ServerRecord.CreateWebSocketServer(SmartCMServerList.DefaultServerWebsocket),
                ServerRecord.CreateDnsSocketServer(SmartCMServerList.DefaultServerNetfilter)
            ], false, DateTime.UtcNow);
            return false;
        }
        config.ServerList.ReplaceList(servers, false, DateTime.UtcNow);
        if (!cached) await Save(servers);
        return cached;
    }

    internal void Invalidate()
    {
        try { File.Delete(path); } catch (Exception) { }
    }
}
