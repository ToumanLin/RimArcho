using System.Diagnostics;
using System.Text.Json;
using SteamKit2;
using SteamKit2.Internal;
using SteamKit2.CDN;

// Anonymous batches may share a connection. Account actions always start separately. Only the parent chooses the working
// directory, and only numeric item names are written beneath it.
internal static class Program
{
    const uint App = 294100;
    static async Task<int> Main(string[] args)
    {
#if WINDOWS
        if (args is ["--game-ui"])
        {
            try
            {
                using var request = JsonDocument.Parse(Console.ReadLine() ?? "");
                var input = request.RootElement;
                if (!input.GetProperty("embedded").GetBoolean()) return 2;
                var source = input.GetProperty("source").GetString();
                return await GameProbe.Install(input.GetProperty("dir").GetString()!, "--game-install",
                    input.GetProperty("branch").GetString()!, string.IsNullOrEmpty(source) ? null : source, true);
            }
            catch (Exception) { return 2; }
        }
        if (args is ["--game-branches"]) return await GameProbe.Catalog();
        if (args.Length is 3 or 4 && (args[0] is "--game-install" or "--game-repair"))
            return await GameProbe.Install(args[1], args[0], args[2], args.Length == 4 ? args[3] : null);
        if (args is ["--game-install" or "--game-repair", var folder])
            return await GameProbe.Install(folder, args[0]);
#endif
#if RSC_GAME_PROBE
        if (args is ["--game-test-drop", var faultTarget])
            return await GameProbe.Install(faultTarget, args[0]);
        if (args is ["--game-probe"]) return await GameProbe.Run();
        if (args is ["--game-fixtures"]) { GameProbe.Test(); await GameTree.Tests(); return 0; }
#endif
        if (args is ["--licenses"])
        {
            var assembly = typeof(Program).Assembly;
            foreach (var name in assembly.GetManifestResourceNames())
            {
                using var text = new StreamReader(assembly.GetManifestResourceStream(name)!);
                Console.WriteLine(text.ReadToEnd());
            }
            return 0;
        }
        if (args is ["--self-test"])
        {
#if WINDOWS
            var stdout = Console.Out;
            try
            {
                Console.SetOut(TextWriter.Null);
                GameProbe.Test();
                await GameTree.Tests();
            }
            finally { Console.SetOut(stdout); }
#endif
            await PublicCacheTests.Run();
            return await Fixtures.Run();
        }
        if (args.Length != 0 || !Console.IsInputRedirected) return 2;
        using var stop = new CancellationTokenSource(TimeSpan.FromMinutes(20));
        var ct = stop.Token;
        var timing = new CdnTiming();
        var directory = new DirectoryCache(Path.Combine(AppContext.BaseDirectory, "steam-cm-v1.bin"));
        var defaults = SteamConfiguration.Create(_ => { });
        var config = SteamConfiguration.Create(b => b.WithHttpClientFactory(purpose =>
            purpose == HttpClientPurpose.CDN ? timing.Client() : HttpFor(purpose, defaults, directory)));
        var client = new SteamClient(config);
        bool connecting = false;
        bool playerSession = false;
        string? accountStage = null;
        try
        {
            var line = await Console.In.ReadLineAsync(ct);
            if (line is null || line.Length > 16384) return 2;
            using var msg = JsonDocument.Parse(line);
            var request = msg.RootElement;
            var op = request.GetProperty("op").GetString();
            if (op == "verify" && !VerifyRevision.Valid(request)) return 2;
            var ids = request.GetProperty("items").EnumerateArray().Select(v => v.GetUInt64()).ToArray();
            bool collection = CollectionActions.IsAction(op);
            bool loginOnly = op == "account-login";
            bool prewarm = op == "prewarm";
            if (loginOnly || prewarm ? ids.Length != 0 : (!collection && op is not ("download" or "details" or "verify" or "history" or "compare" or "snapshot" or "account-download")) || ids.Length is < 1 or > 25 ||
                ids.Contains(0UL) || ids.Distinct().Count() != ids.Length) return 2;
            bool embedded = request.TryGetProperty("embedded", out var flag) && flag.ValueKind == JsonValueKind.True;
            bool warm = request.TryGetProperty("warm", out var keep) && keep.GetBoolean();
            if (prewarm ? !warm : warm && op is not ("history" or "download" or "details")) return 2;
            if (!warm && (op is "history" or "compare" or "snapshot" or "account-download") && ids.Length != 1) return 2;
            var title = request.TryGetProperty("title", out var text) ? text.GetString() : null;
            if (collection && !CollectionActions.Valid(op!, ids, title)) return 2;
            if (op is "download" or "account-download" or "verify" or "snapshot") SteamMetrics.Begin();
            var callbacks = new CallbackManager(client);
            var logged = new TaskCompletionSource<uint>(TaskCreationOptions.RunContinuationsAsynchronously);
            var online = new InitialConnection(op is "download" or "details" or "history" or "prewarm", stop);
            using var connected = callbacks.Subscribe<SteamClient.ConnectedCallback>(_ => online.Connected());
            using var disconnected = callbacks.Subscribe<SteamClient.DisconnectedCallback>(d => online.Dropped(d.UserInitiated));
            Func<EResult, bool>? rejectSaved = null;
            using var login = callbacks.Subscribe<SteamUser.LoggedOnCallback>(l => {
                if (l.Result == EResult.OK) logged.TrySetResult(l.CellID);
                else {
                    if (warm && Versions.Limited((uint)l.Result)) Emit(new { stage = "cm-limit" });
                    try { if (rejectSaved?.Invoke(l.Result) == true) accountStage = "expired"; }
                    catch { accountStage = "sign-in"; }
                    logged.TrySetException(new IOException());
                }
            });
            var pump = Task.Run(async () => {
                try { while (!ct.IsCancellationRequested) await callbacks.RunWaitCallbackAsync(ct); }
                finally { stop.Cancel(); }
            }, ct);
            var timer = Stopwatch.StartNew();
            var cached = await directory.Prepare(config, ct, warm && op is ("prewarm" or "details" or "history"));
            var directoryMs = timer.ElapsedMilliseconds;
            connecting = true;
            await online.Start(() => client.Connect());
            var connectedMs = timer.ElapsedMilliseconds;
            connecting = false;
            bool account = loginOnly || op == "account-download" || collection;
            Action? saveLogin = null;
            if (account)
            {
                accountStage = "approval";
                PlayerLogin.Result result;
                using (SteamMetrics.Pause())
                    result = await PlayerLogin.Start(client, loginOnly ? "Save a Steam Connector login on this device" : collection ? CollectionActions.Purpose(op!, ids, title) :
                        $"Download Workshop item {ids[0]} to a separate folder", ct, loginOnly, embedded, reject => {
                            accountStage = "sign-in";
                            rejectSaved = reject;
                        });
                if (result.Stop != null) {
                    Emit(new { stage = "account-error", phase = result.Stop });
                    return 3;
                }
                saveLogin = result.Save;
                if (accountStage == "approval") accountStage = "sign-in";
            }
            else
                client.GetHandler<SteamUser>()!.LogOnAnonymous();
            var cell = await logged.Task.WaitAsync(TimeSpan.FromSeconds(18), ct);
            SteamMetrics.Mark("login");
            playerSession = account;
            if (saveLogin != null) accountStage = "remember";
            saveLogin?.Invoke();
            saveLogin = null;
            accountStage = null;
            if (!prewarm) Emit(new { stage = "login", ms = timer.ElapsedMilliseconds, cached, directoryMs, connectedMs });
            if (loginOnly) return 0;
            var content = client.GetHandler<SteamContent>()!;
            using var cdn = new Client(client);
            PublicBlocks? blocks = null;
            (uint, byte[], Pool, ServerAccess)? setup = null;
            async Task<(uint, byte[], Pool, ServerAccess)> PrepareDepot()
            {
                var apps = client.GetHandler<SteamApps>()!;
                var directoryTask = content.GetServersForSteamPipe(cell, 20);
                var product = await apps.PICSGetProductInfo(new SteamApps.PICSRequest(App), null)
                    .ToTask().WaitAsync(TimeSpan.FromSeconds(12), ct);
                var info = product.Results?.SelectMany(r => r.Apps.Values).FirstOrDefault(a => a.ID == App);
                var depot = info?.KeyValues["depots"]["workshopdepot"].AsUnsignedInteger() ?? 0;
                if (depot == 0) depot = App;
                var key = await apps.GetDepotDecryptionKey(depot, App).ToTask().WaitAsync(TimeSpan.FromSeconds(15), ct);
                if (key.Result != EResult.OK || key.DepotKey.Length != 32) throw new IOException();
                var servers = await directoryTask.WaitAsync(TimeSpan.FromSeconds(15), ct);
                var pool = Pool.ForApp(servers, App);
                if (!account && depot == App) blocks = new PublicBlocks(servers, h => content.GetCDNAuthToken(App, depot, h));
                return (depot, key.DepotKey, pool, new ServerAccess(host => content.GetCDNAuthToken(App, depot, host), ct));
            }

            var cache = PublicCache.ForSession(account);
            if (warm)
            {
                var work = request;
                if (prewarm) Emit(new { stage = "ready", ms = timer.ElapsedMilliseconds, cached, directoryMs, connectedMs });
                for (int batch = prewarm ? 1 : 0; ; batch++)
                {
                    if (batch != 0)
                    {
                        using var idle = CancellationTokenSource.CreateLinkedTokenSource(ct);
                        idle.CancelAfter(TimeSpan.FromMinutes(5));
                        var input = await Console.In.ReadLineAsync(idle.Token);
                        if (input == null) return 0;
                        if (input.Length > 16384) return 2;
                        using var parsedWork = JsonDocument.Parse(input);
                        work = parsedWork.RootElement.Clone();
                    }
                    stop.CancelAfter(TimeSpan.FromMinutes(20)); // Per job, not cumulative session age.
                    var action = work.GetProperty("op").GetString();
                    var keys = work.GetProperty("items").EnumerateArray().Select(x => x.GetUInt64()).ToArray();
                    if (action is not ("history" or "download" or "details") ||
                        keys.Length is < 1 or > 25 || keys.Any(k => k is 0 or ulong.MaxValue) ||
                        keys.Distinct().Count() != keys.Length || work.TryGetProperty("basis", out _)) return 2;
                    int result = 0;
                    if (action == "history")
                    {
                        if (keys.Length > 4) return 2;
                        await Task.WhenAll(keys.Select(async key => {
                            int status;
                            try { status = await Process(work, [key], "history", Environment.CurrentDirectory); }
                            catch (Versions.LimitException) { Emit(new { stage = "read-limit" }); status = 3; }
                            catch when (!ct.IsCancellationRequested) { status = 3; }
                            Emit(new { stage = "end", id = key, code = status });
                        }));
                    }
                    else
                    {
                        string target = Environment.CurrentDirectory;
                        if (action == "download")
                        {
                            target = work.GetProperty("output").GetString()!;
                            if (!Path.IsPathFullyQualified(target) || Path.GetFullPath(target) != target ||
                                !Path.GetFileName(target).StartsWith(".archo-tmp-", StringComparison.Ordinal) ||
                                !uint.TryParse(Path.GetFileName(target).AsSpan(11), out _) ||
                                !Directory.Exists(target) || File.GetAttributes(target).HasFlag(FileAttributes.ReparsePoint) ||
                                Directory.EnumerateFileSystemEntries(target).Any()) return 2;
                        }
                        if (batch != 0 && action == "download") SteamMetrics.Begin(warm: true);
                        try { result = await Process(work, keys, action, target); }
                        catch (Versions.LimitException) { Emit(new { stage = "read-limit" }); result = 3; }
                        catch when (!ct.IsCancellationRequested) { result = 3; }
                        finally { SteamMetrics.End(); }
                    }
                    Emit(new { stage = "batch-end", code = result });
                }
            }

            if (op is not ("verify" or "history") || !request.TryGetProperty("session", out var shared) || !shared.GetBoolean())
                return await Process(request, ids, op!, Environment.CurrentDirectory);

            // Anonymous sessions are pinned to the first operation. Never mix account actions.
            var job = request;
            for (int index = 0; index < 25; index++)
            {
                if (job.GetProperty("op").GetString() != op) return 2;
                var id = job.GetProperty("items").EnumerateArray().Single().GetUInt64();
                if (id is 0 or ulong.MaxValue) return 2;
                var output = Environment.CurrentDirectory;
                if (op == "verify")
                {
                    if (!job.TryGetProperty("basis", out _) || !VerifyRevision.Valid(job)) return 2;
                    var leaf = job.GetProperty("stageDir").GetString()!;
                    if (!leaf.StartsWith(".archo-tmp-", StringComparison.Ordinal) ||
                        !uint.TryParse(leaf.AsSpan(11), out _) || leaf.Any(c => c is '/' or '\\')) return 2;
                    output = Path.Combine(output, leaf);
                    if (!Directory.Exists(output) || File.GetAttributes(output).HasFlag(FileAttributes.ReparsePoint)) return 2;
                }
                int code;
                if (index != 0 && op == "verify") SteamMetrics.Begin(warm: true);
                try { code = await Process(job, [id], op!, output); }
                catch when (!ct.IsCancellationRequested) { code = 3; }
                finally { SteamMetrics.End(); }
                Emit(new { stage = "end", id, code });
                if (index == 24) break;
                var next = await Console.In.ReadLineAsync(ct);
                if (next == null) break;
                if (next.Length > 16384) return 2;
                using var parsed = JsonDocument.Parse(next);
                job = parsed.RootElement.Clone();
            }
            return 0;

            async Task<int> Process(JsonElement request, ulong[] ids, string op, string output)
            {
                bool reuse = op == "download" && request.TryGetProperty("reuse", out var reuseFlag) && reuseFlag.ValueKind == JsonValueKind.True;
                bool details = op == "details";
                var requestDetails = DetailsRequest(request, ids, details);
                var service = client.GetHandler<SteamUnifiedMessages>()!.CreateService<PublishedFile>();
                if (collection)
                    return await CollectionActions.Run(service, client.SteamID!.ConvertToUInt64(), op!, ids, title, ct);
                bool preview = warm && op == "history" && ids.Length == 1 &&
                    request.GetProperty("items").GetArrayLength() == 1 &&
                    !request.TryGetProperty("index", out _) && !request.TryGetProperty("offset", out _);
                var (response, firstPage) = await Versions.WithPreview(
                    service.GetDetails(requestDetails).ToTask().WaitAsync(TimeSpan.FromSeconds(15), ct),
                    preview ? () => Versions.Read(service, ids[0], 0, 30, ct) : null);
                if (warm && op is ("details" or "history") &&
                    (Versions.Limited((uint)response.Result) || response.Body.publishedfiledetails.Any(d => Versions.Limited(d.result))))
                    throw new Versions.LimitException();
                if (response.Result != EResult.OK) return 3;
                SteamMetrics.Mark("metadata");
                var items = response.Body.publishedfiledetails.Where(d => Eligible(d, ids, account)).ToDictionary(d => d.publishedfileid);
                var requested = request.TryGetProperty("manifest", out var revision) ? revision.GetUInt64() : 0;
                string? basis = null;
                if (request.TryGetProperty("basis", out var existing))
                {
                    basis = existing.GetString();
                    if (ids.Length != 1 || op is not ("snapshot" or "verify") || requested == 0 ||
                        string.IsNullOrEmpty(basis) || !Path.IsPathFullyQualified(basis) ||
                        !Directory.Exists(basis) || File.GetAttributes(basis).HasFlag(FileAttributes.ReparsePoint))
                        return 2;
                }
                if (op is "history" or "compare" or "snapshot" || (op == "verify" && requested != 0))
                {
                    if (ids.Length != 1 || !items.TryGetValue(ids[0], out var item)) return 3;
                    if (op == "history")
                    {
                        var offset = request.TryGetProperty("offset", out var at) ? at.GetUInt32() : 0;
                        // Full-text search is explicit. Fetch notes only, with one anonymous session.
                        bool index = request.TryGetProperty("index", out var all) && all.GetBoolean();
                        uint? total = null;
                        do
                        {
                            var page = firstPage ?? await Versions.Read(service, ids[0], offset, index ? 50u : 30u, ct);
                            firstPage = null;
                            if (total.HasValue && total.Value != page.Total || index && page.Total > 3000) return 3;
                            total = page.Total;
                            foreach (var row in page.Rows)
                                Emit(new { stage = "revision", id = ids[0], version = row.Time, manifest = row.Manifest, notes = row.Notes });
                            offset = checked(offset + (uint)page.Rows.Count);
                        } while (index && offset < total.Value);
                        Emit(new { stage = "history", id = ids[0], manifest = item.hcontent_file, version = item.time_updated, total = total.Value });
                        return 0;
                    }
                    if (op == "compare")
                    {
                        var other = request.GetProperty("compare").GetUInt64();
                        if (other != item.hcontent_file)
                            await Versions.Find(other, start => Versions.Read(service, ids[0], start, 50, ct),
                                offset => Emit(new { stage = "search", offset }));
                    }
                    var selected = op == "verify"
                        ? await VerifyRevision.Resolve(requested, new(item.time_updated, item.hcontent_file),
                            start => Versions.Read(service, ids[0], start, 50, ct),
                            offset => Emit(new { stage = "search", offset }), ct)
                        : requested == item.hcontent_file
                        ? new Versions.Revision(item.time_updated, item.hcontent_file)
                        : await Versions.Find(requested, start => Versions.Read(service, ids[0], start, 50, ct),
                            offset => Emit(new { stage = "search", offset }));
                    item.hcontent_file = selected.Manifest;
                    item.time_updated = selected.Time;
                    item.file_size = 0;
                }
                foreach (var d in items.Values)
                    Console.WriteLine(DetailsLine(d, details));
                if (op == "account-download" && items.Count != 1)
                {
                    Emit(new { stage = "account-error", phase = "access" });
                    return 3;
                }
                if (op == "details" || items.Count == 0) return 0;

                var (depot, depotKey, template, access) = setup ??= await PrepareDepot();
                var pool = template.Fork();
                bool publicBlocks = PublicBlocks.Enabled(request, op, account);
                async Task<DepotManifest> Load(ulong gid, Pool source)
                {
                    if (cache?.Find(depot, gid) is { } hit) return hit;
                    var code = await content.GetManifestRequestCode(depot, App, gid).WaitAsync(TimeSpan.FromSeconds(15), ct);
                    if (code == 0) throw new IOException();
                    var manifest = await source.Fetch(s => access.Request(s.Host!, token => cdn.DownloadManifestAsync(depot, gid, code, s, depotKey, cdnAuthToken: token)), ct);
                    if (cache == null) PublicCache.CheckIdentity(depot, gid, manifest);
                    else cache.Remember(depot, gid, manifest);
                    return manifest;
                }
                if (op == "compare")
                {
                    var other = request.GetProperty("compare").GetUInt64();
                    var prior = await Load(other, pool);
                    var next = requested == other ? prior : await Load(requested, pool);
                    var delta = Files.Compare(prior.Files!, next.Files!);
                    foreach (var name in delta.Paths.Take(1000))
                        Emit(new { stage = "path", id = ids[0], name });
                    Emit(new { stage = "compared", id = ids[0], manifest = requested, version = other,
                        added = delta.Added, modified = delta.Modified, removed = delta.Removed, bytes = delta.Bytes });
                    return 0;
                }
                var queue = ids.Where(items.ContainsKey).ToArray();
                var ahead = pool.Fork();
                var prefetch = new Lookahead<DepotManifest>(async next => {
                    timing.Speculative.Value = true;
                    return await Load(items[next].hcontent_file, ahead);
                });
                using var budget = new TransferWindow(Files.Parallelism);
                using var manifestTurn = new SemaphoreSlim(1);
                int cursor = 0;
                async Task Lane(Pool lane)
                {
                    while (true)
                    {
                        await manifestTurn.WaitAsync(ct);
                        if (cursor == queue.Length) { manifestTurn.Release(); return; }
                        int index = cursor++;
                        var id = queue[index];
                        var d = items[id];
                        var stage = "manifest";
                        var progress = new ProgressLog(id);
                        var elapsed = Stopwatch.StartNew();
                        lane.ResetCounters();
                        timing.BeginItem();
                        try
                        {
                            DepotManifest manifest;
                            try
                            {
                                var prepared = await prefetch.Take(id);
                                ct.ThrowIfCancellationRequested();
                                manifest = prepared ?? await Load(d.hcontent_file, lane);
                                SteamMetrics.Mark("manifest");
                                if (index + 1 < queue.Length) prefetch.Start(queue[index + 1]);
                                Emit(new { stage, id, ms = elapsed.ElapsedMilliseconds, prefetched = prepared != null });
                            }
                            finally { manifestTurn.Release(); }
                            string? repairSource = basis;
                            HashSet<string>? repairNames = null;
                            IReadOnlyCollection<DepotManifest.FileData> wanted = manifest.Files!;
                            if (op == "verify")
                            {
                                var installed = basis ?? (request.TryGetProperty("verifyLibrary", out var library)
                                    ? Files.WorkshopFolder(library.GetString()!, id) ?? throw new InvalidDataException()
                                    : Files.Previous(output, id));
                                if (requested == 0 || requested != d.hcontent_file || requested != manifest.ManifestGID || installed == null)
                                    throw new InvalidDataException();
                                var changes = new System.Collections.Concurrent.ConcurrentBag<DepotManifest.FileData>();
                                var result = await Files.Inspect(Path.Combine(output,id.ToString()), wanted, installed, ct,
                                    (file, kind, before) => {
                                        changes.Add(file);
                                        Emit(new { stage = "difference", id, manifest = requested, name = file.FileName, kind, before,
                                            expected = Convert.ToHexString(file.FileHash!), bytes = file.TotalSize });
                                    });
                                Emit(new { stage = "verified", id, manifest = d.hcontent_file, files = wanted.Count(f => !f.Flags.HasFlag(EDepotFileFlag.Directory)),
                                    bytes = result.Total, reused = result.Reuse, damaged = result.Damaged });
                                if (changes.IsEmpty || (request.TryGetProperty("inspectOnly", out var readOnly) && readOnly.GetBoolean())) continue;
                                repairSource = installed;
                                repairNames = changes.Select(file => file.FileName).ToHashSet(StringComparer.Ordinal);
                            }
                            stage = "chunks";
                            progress.Start();
                            var partial = new Partial(output, id, reuse);

                            await Files.Materialize(partial.Output, wanted,
                                async (chunk, data) => {
                                    bool fallbackBlock = false;
                                    if (blocks != null && publicBlocks && d.visibility == 0) {
                                        int received = await blocks.Try(chunk, data, depotKey, ct);
                                        if (received > 0) {
                                            SteamMetrics.Block(true, false, chunk.CompressedLength);
                                            return received;
                                        }
                                        fallbackBlock = received < 0;
                                    }
                                    int tries = 0;
                                    int verified = 0;
                                    try {
                                        int length = await lane.Fetch(s => {
                                            if (++tries > 1) { budget.Retry(); progress.Retry(data.Length); }
                                            return access.Request(s.Host!, token => cdn.DownloadDepotChunkAsync(depot, chunk, s, data, depotKey, cdnAuthToken: token));
                                        }, ct, chunk.CompressedLength);
                                        if (publicBlocks && PublicBlocks.Verified(chunk, data, length)) verified = length;
                                        return length;
                                    }
                                    finally {
                                        if (publicBlocks) SteamMetrics.Block(false, fallbackBlock, verified > 0 ? chunk.CompressedLength : 0);
                                    }
                                }, progress.Add, ct, repairSource ?? (reuse ? Files.Previous(output, id) : null), progress.Reuse, partial.Sources, budget, repairNames, cache);
                            ct.ThrowIfCancellationRequested();
                            partial.Publish();
                            Emit(new { stage = "complete", id, manifest = manifest.ManifestGID, bytes = progress.Bytes, chunks = progress.Chunks, repeated = progress.Repeated, reused = progress.Reused, ms = elapsed.ElapsedMilliseconds, retries = lane.Retries, switches = lane.Switches, connectMs = timing.ReadyMs });
                        }
                        catch (Exception ex) when (!ct.IsCancellationRequested)
                        {
                            Emit(new { stage = "failed", id, phase = ex is InvalidDataException ? "integrity" : stage, chunks = progress.Chunks, repeated = progress.Repeated, reused = progress.Reused, ms = elapsed.ElapsedMilliseconds, retries = lane.Retries, switches = lane.Switches, connectMs = timing.ReadyMs });
                        }
                    }
                }
                if (queue.Length > 1 && op == "download")
                    await Task.WhenAll(Lane(pool), Lane(pool.Fork()));
                else await Lane(pool);
                return 0;
            }
        }
        catch {
            if (accountStage != null) Emit(new { stage = "account-error", phase = accountStage });
            if (connecting) directory.Invalidate();
            return 3;
        } // never print authenticated URLs or Steam exceptions
        finally {
            SteamMetrics.End();
            try { if (playerSession) client.GetHandler<SteamUser>()!.LogOff(); }
            catch { /* Always disconnect, never log Steam exceptions. */ }
            stop.Cancel();
            client.Disconnect();
        }
    }

    static HttpClient HttpFor(HttpClientPurpose purpose, SteamConfiguration defaults, DirectoryCache directory)
    {
        if (purpose == HttpClientPurpose.WebAPI) return new HttpClient(new DirectoryDeadline(new SocketsHttpHandler { UseCookies = false }, directory));
        return defaults.HttpClientFactory(purpose);
    }

    internal static CPublishedFile_GetDetails_Request DetailsRequest(JsonElement job, ulong[] ids, bool details)
    {
        var request = new CPublishedFile_GetDetails_Request();
        request.publishedfileids.AddRange(ids);
        if (!details) return request;

        request.includechildren = request.includetags = true;
        request.short_description = request.strip_description_bbcode = false;
        if (job.TryGetProperty("language", out var language) && language.ValueKind == JsonValueKind.String)
        {
            // Steam ELanguage. Leave the protobuf field absent for unknown names.
            int? code = language.GetString() switch {
                "english" => 0, "koreana" => 4, "schinese" => 6,
                "tchinese" => 7, "russian" => 8, "japanese" => 10,
                _ => null
            };
            if (code.HasValue) request.language = code.Value;
        }
        return request;
    }

    internal static string DetailsLine(PublishedFileDetails d, bool details)
    {
        // The one-shot Go scanner allows 64 KiB including CRLF. Default JSON
        // escaping produces ASCII, so measure the serialized line, not the input.
        const int limit = 64 * 1024 - 2;
        var receipt = new Dictionary<string, object?> {
            ["stage"] = "details", ["id"] = d.publishedfileid, ["version"] = d.time_updated,
            ["manifest"] = d.hcontent_file, ["bytes"] = d.file_size, ["title"] = details ? d.title : null
        };
        var basic = JsonSerializer.Serialize(receipt);
        if (basic.Length > limit)
        {
            receipt["title"] = "";
            return JsonSerializer.Serialize(receipt);
        }
        if (!details || !d.ShouldSerializefile_description() || d.creator == 0 ||
            !d.ShouldSerializesubscriptions() || (d.ShouldSerializenum_children() && d.num_children != d.children.Count) ||
            d.children.Any(child => child.publishedfileid == 0) || d.tags.Any(tag => string.IsNullOrEmpty(tag.tag)))
            return basic;

        receipt["rich"] = true;
        receipt["description"] = d.file_description;
        receipt["creator"] = d.creator.ToString();
        receipt["children"] = d.children.Select(child => child.publishedfileid.ToString());
        receipt["tags"] = d.tags.Select(tag => tag.tag);
        receipt["subs"] = d.subscriptions;
        receipt["preview"] = d.preview_url ?? "";
        var rich = JsonSerializer.Serialize(receipt);
        return rich.Length <= limit ? rich : basic;
    }

    internal static bool Eligible(PublishedFileDetails d, ulong[] ids, bool account = false) =>
        d.result == (uint)EResult.OK && d.consumer_appid == App && (d.visibility == 0 || account) && !d.banned &&
        d.hcontent_file is not (0 or ulong.MaxValue) && ids.Contains(d.publishedfileid);

    internal static void Emit(object value) => Console.WriteLine(JsonSerializer.Serialize(value));
}

sealed class ProgressLog(ulong id)
{
    readonly Stopwatch clock = Stopwatch.StartNew();
    long last = -1;
    public long Bytes { get; private set; }
    public int Chunks { get; private set; }
    public long Reused { get; private set; }
    public void Reuse(int n) { lock (clock) Reused += n; }
    public long Repeated { get; private set; }
    public void Retry(int n) { lock (clock) Repeated += n; }
    public void Start() => clock.Restart();
    public void Add(int n)
    {
        lock (clock)
        {
            Bytes += n;
            Chunks++;
            var ms = clock.ElapsedMilliseconds;
            if (last >= 0 && ms - last < 500) return;
            Program.Emit(new { stage = "progress", id, bytes = Bytes, ms });
            last = ms;
        }
    }
}

// Ask Steam for a short-lived token only if an assigned host requests one.
// One lookup per host per batch; credentials never leave this process.
sealed class ServerAccess(Func<string,Task<SteamContent.CDNAuthToken>> get, CancellationToken ct)
{
    readonly System.Collections.Concurrent.ConcurrentDictionary<string,Lazy<Task<string>>> tokens = new();
    async Task<string> Token(string host)
    {
        var response = await get(host).WaitAsync(TimeSpan.FromSeconds(10), ct);
        if (response.Result != EResult.OK || string.IsNullOrEmpty(response.Token)) throw new IOException();
        return response.Token;
    }
    public async Task<T> Request<T>(string host, Func<string?,Task<T>> request)
    {
        if (tokens.TryGetValue(host, out var known))
        {
            try { return await request(await known.Value); }
            catch (SteamKitWebRequestException e) when (e.StatusCode == System.Net.HttpStatusCode.Forbidden)
            {
                tokens.TryRemove(new KeyValuePair<string, Lazy<Task<string>>>(host, known));
                var renewed = tokens.GetOrAdd(host, h => new Lazy<Task<string>>(() => Token(h)));
                return await request(await renewed.Value);
            }
        }
        try { return await request(null); }
        catch (SteamKitWebRequestException e) when (e.StatusCode == System.Net.HttpStatusCode.Forbidden)
        {
            var lazy = tokens.GetOrAdd(host, h => new Lazy<Task<string>>(() => Token(h)));
            return await request(await lazy.Value);
        }
    }
}
