#if WINDOWS
using SteamKit2;
using SteamKit2.CDN;
using System.Security.Cryptography;

// Fixed game, depot list and manifest IDs from Steam, no caller-supplied credentials.
// Developer-only probe and licensed transfers use the same authorization checks.
internal static partial class GameProbe
{
    const uint Game = 294100;
    const int Limit = 1024 * 1024;
    record Depot(uint Id, uint Dlc, ulong Manifest, ulong Size, string Status);

    static bool Owned(ELicenseFlags flags, ELicenseType type, uint owner, uint account) =>
        account != 0 && owner == account && type == ELicenseType.SinglePurchase &&
        (flags & ~(ELicenseFlags.LowViolenceContent | ELicenseFlags.ImportedFromSteam2 |
                   ELicenseFlags.PreferredOwner | ELicenseFlags.RegionRestrictionExpired)) == 0;

    static Depot? ReadDepot(KeyValue node, HashSet<uint> apps, HashSet<uint> depots, string selected = "public")
    {
        if (!uint.TryParse(node.Name, out var id) || id == 0) return null;
        var config = node["config"];
        var os = config["oslist"].Value ?? "";
        var dlc = node["dlcappid"].AsUnsignedInteger();
        var manifest = node["manifests"][selected];
        var gid = manifest["gid"].AsUnsignedLong();
        var status = !apps.Contains(Game) ? "base-not-owned" :
            node["dlcappid"].Value != null && dlc == 0 ? "unknown-dlc" :
            dlc != 0 && !apps.Contains(dlc) ? "no-direct-dlc-license" :
            !depots.Contains(id) ? "no-direct-depot-license" :
            os != "" && !os.Split(',').Contains("windows") ? "other-platform" :
            config["osarch"].Value is "32" ? "other-platform" :
            node["depotfromapp"].Value != null ? "shared-depot" :
            gid is 0 or ulong.MaxValue ? "no-public-manifest" : "eligible";
        return new Depot(id, dlc, gid, manifest["size"].AsUnsignedLong(), status);
    }

    static async Task<(HashSet<uint>, HashSet<uint>)> Rights(SteamApps apps, uint account,
        SteamApps.LicenseListCallback licenses, CancellationToken ct)
    {
        if (licenses.Result != EResult.OK) throw new IOException();
        HashSet<uint> entitled = [], depots = [];
        var packagesToCheck = licenses.LicenseList.OrderByDescending(l => Owned(l.LicenseFlags, l.LicenseType, l.OwnerAccountID, account))
            .DistinctBy(l => l.PackageID).ToArray();
        bool anyList = false, missing = false;
        foreach (var batch in packagesToCheck.Chunk(100))
        {
            var packages = batch.Select(l => new SteamApps.PICSRequest(l.PackageID, l.AccessToken));
            var result = await apps.PICSGetProductInfo(Array.Empty<SteamApps.PICSRequest>(), packages)
                .ToTask().WaitAsync(TimeSpan.FromSeconds(25), ct);
            var found = result.Results!.SelectMany(r => r.Packages.Values).ToDictionary(p => p.ID);
            foreach (var license in batch)
            {
                bool direct = Owned(license.LicenseFlags, license.LicenseType, license.OwnerAccountID, account);
                if (!found.TryGetValue(license.PackageID, out var p) || p.MissingToken)
                {
                    missing |= direct;
                    continue;
                }
                var root = p.KeyValues;
                if (root["appids"].Children.Count == 0)
                    root = root.Children.FirstOrDefault(x => x["appids"].Children.Count > 0) ?? root;
                anyList |= root["appids"].Children.Count > 0;
                var appIds = root["appids"].Children.Select(v => v.AsUnsignedInteger()).ToArray();
#if RSC_GAME_PROBE
                if (appIds.Contains(Game))
                    Program.Emit(new {stage="base-license",direct,owner=license.OwnerAccountID==0?"unset":
                        license.OwnerAccountID==account?"self":"other",type=license.LicenseType.ToString(),flags=license.LicenseFlags.ToString()});
#endif
                if (!direct) continue;
                foreach (var id in appIds) entitled.Add(id);
                foreach (var v in root["depotids"].Children) depots.Add(v.AsUnsignedInteger());
            }
        }
        Program.Emit(new { stage = "catalog-check", anyList, missing, knownApps = entitled.Count > 0, knownDepots = depots.Count > 0 });
        if (missing || !anyList) throw new InvalidDataException();
        return (entitled, depots);
    }

    public static Task<int> Run() => Session(null, CancellationToken.None);

    internal static Task<int> Catalog() => Session(null, CancellationToken.None, true);

    static async Task<int> Session(Job? job, CancellationToken lifetime, bool catalogOnly = false)
    {
        using var stop = CancellationTokenSource.CreateLinkedTokenSource(lifetime);
        stop.CancelAfter(TimeSpan.FromMinutes(5));
        var ct = stop.Token;
        var defaults = SteamConfiguration.Create(_ => { });
        var timing = new CdnTiming();
        var client = new SteamClient(SteamConfiguration.Create(b => b.WithHttpClientFactory(purpose =>
            purpose == HttpClientPurpose.CDN ? timing.Client() : defaults.HttpClientFactory(purpose))));
        var cb = new CallbackManager(client);
        var online = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var login = new TaskCompletionSource<SteamUser.LoggedOnCallback>(TaskCreationOptions.RunContinuationsAsynchronously);
        var licenses = new TaskCompletionSource<SteamApps.LicenseListCallback>(TaskCreationOptions.RunContinuationsAsynchronously);
        using var connected = cb.Subscribe<SteamClient.ConnectedCallback>(_ => online.TrySetResult());
        using var disconnected = cb.Subscribe<SteamClient.DisconnectedCallback>(_ =>
        {
            if (job != null) job.Disconnected = true;
            stop.Cancel();
        });
        using var logged = cb.Subscribe<SteamUser.LoggedOnCallback>(x => login.TrySetResult(x));
        using var licensed = cb.Subscribe<SteamApps.LicenseListCallback>(x => licenses.TrySetResult(x));
        var pump = Task.Run(async () =>
        {
            try { while (!ct.IsCancellationRequested) await cb.RunWaitCallbackAsync(ct); }
            finally { stop.Cancel(); }
        });
        string phase = "connect";
        void Stage(string name) { phase = name; Program.Emit(new { stage = name }); }
        try
        {
            client.Connect();
            await online.Task.WaitAsync(TimeSpan.FromSeconds(20), ct);
            Func<EResult, bool>? rejectSaved = null;
            Action? save = null;
            if (catalogOnly) client.GetHandler<SteamUser>()!.LogOnAnonymous();
            else if (job?.SessionLogin is { } prior)
            {
                Stage("resume-login");
                client.GetHandler<SteamUser>()!.LogOn(new SteamUser.LogOnDetails
                {
                    Username = prior.Account,
                    AccessToken = prior.Refresh,
                    ShouldRememberPassword = false,
                    LoginID = (uint)RandomNumberGenerator.GetInt32(1, int.MaxValue)
                });
            }
            else
            {
                bool embedded = job?.Embedded == true;
                if (!embedded) Stage("qr");
                else phase = "approval";
                var purpose = job == null ? "RimWorld license check and one small file (memory only)" :
                    (job.Repair ? "Repair" : "Download") + " RimWorld (" + job.Branch + ") and owned DLC: " + job.Tree.Root;
                using var waitForPlayer = SteamMetrics.Pause();
                var approval = await PlayerLogin.Start(client, purpose, ct, false, embedded, fn => rejectSaved = fn,
                    onceOnly: !embedded, transient: value => { if (job != null) job.SessionLogin = value; });
                if (approval.Stop != null)
                {
                    Program.Emit(new { stage = "account-error", phase = approval.Stop });
                    return 3;
                }
                save = approval.Save;
            }
            Stage("login");
            var session = await login.Task.WaitAsync(TimeSpan.FromSeconds(20), ct);
            if (session.Result != EResult.OK)
            {
                if (rejectSaved?.Invoke(session.Result) == true)
                    Program.Emit(new { stage = "account-error", phase = "expired" });
                else if (job?.Embedded == true)
                    Program.Emit(new { stage = "account-error", phase = "sign-in" });
                return 3;
            }
            save?.Invoke();
            if (job != null) job.Login();
            var apps = client.GetHandler<SteamApps>()!;
            if (catalogOnly)
            {
                var catalog = await apps.PICSGetProductInfo(new SteamApps.PICSRequest(Game), null).ToTask().WaitAsync(ct);
                var game = catalog.Results!.SelectMany(r => r.Apps.Values).Single(a => a.ID == Game);
                if (game.MissingToken) return 4;
                foreach (var b in game.KeyValues["depots"]["branches"].Children)
                    if (b["pwdrequired"].Value is null or "0" && b["buildid"].AsUnsignedLong() != 0)
                        Program.Emit(new { stage = "branch", name = b.Name, build = b["buildid"].Value, updated = b["timeupdated"].AsUnsignedLong() });
                return 0;
            }
            Stage("licenses");
            var (owned, depots) = await Rights(apps, client.SteamID!.AccountID,
                await licenses.Task.WaitAsync(TimeSpan.FromSeconds(20), ct), ct);
            Program.Emit(new { stage = "base", owned = owned.Contains(Game) });
            if (!owned.Contains(Game)) return 4;
            Stage("catalog");
            var tokens = await apps.PICSGetAccessTokens(Game, null).ToTask().WaitAsync(ct);
            var info = await apps.PICSGetProductInfo(new SteamApps.PICSRequest(Game, tokens.AppTokens.GetValueOrDefault(Game)), null)
                .ToTask().WaitAsync(ct);
            var product = info.Results!.SelectMany(r => r.Apps.Values).Single(a => a.ID == Game);
            if (product.MissingToken) throw new IOException();
            var table = product.KeyValues["depots"];
#if RSC_GAME_PROBE
            foreach (var branch in table["branches"].Children.Where(b=>b["pwdrequired"].Value is null or "0"))
                Program.Emit(new {stage="branch",branch=branch.Name,build=branch["buildid"].AsUnsignedLong()});
#endif
            var selected = job?.Branch ?? "public";
            var release = table["branches"].Children.SingleOrDefault(b => b.Name == selected);
            if (release == null || release["pwdrequired"].Value is not (null or "0") ||
                release["buildid"].AsUnsignedLong() == 0) throw new InvalidDataException("Unknown or private branch");
            Program.Emit(new { stage = "release", branch = selected, build = release["buildid"].AsUnsignedLong() });
            var rows = table.Children.Select(n => ReadDepot(n, owned, depots, selected)).OfType<Depot>().ToList();
            // Earlier releases predate some DLC. Never substitute their current files.
            if (selected != "public") rows.RemoveAll(r => r.Dlc != 0 && r.Status == "no-public-manifest");
#if RSC_GAME_PROBE
            foreach (var row in rows) Program.Emit(new {stage="depot",row});
#endif
            var content = client.GetHandler<SteamContent>()!;
            using var cdn = new Client(client);
            var candidates = await content.GetServersForSteamPipe(session.CellID, 20).WaitAsync(ct);
            var pool = Pool.ForApp(candidates, Game);
            bool verified = false, incomplete = rows.Any(r => r.Status is "no-direct-depot-license" or "no-public-manifest" or "shared-depot" or "unknown-dlc");
            if (job != null)
            {
                if (incomplete) throw new InvalidDataException();
                SteamMetrics.Mark("metadata");
                Stage("transfer");
                return await job.Transfer(client, apps, content, cdn, pool, rows, stop, timing);
            }
            foreach (var row in rows.Where(r => r.Status == "eligible").OrderBy(r => r.Dlc))
            {
                var id = row.Id;
                Stage("depot-access");
                var key = await apps.GetDepotDecryptionKey(id, Game).ToTask().WaitAsync(ct);
                if (key.Result != EResult.OK || key.DepotKey.Length != 32)
                {
                    Program.Emit(new { stage = "denied", id, result = key.Result.ToString() });
                    incomplete = true;
                    continue;
                }
                try
                {
                    Stage("manifest");
                    var code = await content.GetManifestRequestCode(id, Game, row.Manifest, "public").WaitAsync(ct);
                    if (code == 0) throw new IOException();
                    var access = new ServerAccess(h => content.GetCDNAuthToken(Game, id, h), ct);
                    var m = await pool.Fork().Fetch(s => access.Request(s.Host!, t => cdn.DownloadManifestAsync(id, row.Manifest, code, s, key.DepotKey, cdnAuthToken: t)), ct);
                    PublicCache.CheckIdentity(id, row.Manifest, m);
                    Program.Emit(new { stage = "manifest-ok", id, files = m.Files!.Count, bytes = m.TotalUncompressedSize });
                    if (verified || row.Dlc != 0) continue;
                    var file = m.Files.Where(f => f.Flags == 0 && string.IsNullOrEmpty(f.LinkTarget) && f.TotalSize is > 0 and <= Limit &&
                        f.FileHash?.Length == 20 && f.Chunks.Count == 1 && f.Chunks[0].Offset == 0 &&
                        f.Chunks[0].ChunkID?.Length == 20 && f.Chunks[0].UncompressedLength == f.TotalSize &&
                        f.Chunks[0].CompressedLength is > 0 and <= Limit).MinBy(f => f.TotalSize);
                    if (file == null) continue;
                    Stage("sample");
                    var chunk = file.Chunks[0];
                    var data = new byte[file.TotalSize];
                    var n = await pool.Fork().Fetch(s => access.Request(s.Host!, t => cdn.DownloadDepotChunkAsync(id, chunk, s, data, key.DepotKey, cdnAuthToken: t)), ct, chunk.CompressedLength);
                    Check(data, n, chunk.ChunkID!, file.FileHash!);
                    verified = true;
                    Program.Emit(new { stage = "verified", id, bytes = n });
                }
                finally { CryptographicOperations.ZeroMemory(key.DepotKey); }
            }
            Program.Emit(new { stage = "done", verified, incomplete });
            return verified && !incomplete ? 0 : 5;
        }
        catch (Exception ex)
        {
            if (job?.Embedded == true && phase == "approval")
                Program.Emit(new { stage = "account-error", phase });
            Program.Emit(new { stage = "stopped", phase, reason = ex.GetType().Name, detail = StopDetail(ex) });
            if (job != null && !lifetime.IsCancellationRequested && phase is not ("qr" or "approval") &&
                (job.Disconnected || ex is HttpRequestException or TimeoutException or TaskCanceledException ||
                 phase == "connect" || ex.GetType() == typeof(IOException) && phase == "transfer")) return 6;
            return 3;
        }
        finally
        {
            client.Disconnect();
            stop.Cancel();
            try { await pump; } catch { }
        }
    }

    static string? StopDetail(Exception ex) => ex is InvalidDataException && ex.Message is
        "mods-content" or "invalid-path" or "unsafe-path" or "file-size" or "chunk-offset" or "chunk-total" or
        "overlap" or "conflict" or "directory" or "file" or "Not enough disk space" or "Different revision"
        ? ex.Message : null;

    static void Check(byte[] data, int n, byte[] chunk, byte[] file)
    {
        if (n <= 0 || n > Limit || n != data.Length || !SHA1.HashData(data).SequenceEqual(chunk) ||
            !chunk.SequenceEqual(file)) throw new InvalidDataException();
    }

    public static void Test()
    {
        foreach (var detail in new[] { "Not enough disk space", "Different revision" })
            if (StopDetail(new InvalidDataException(detail)) != detail) throw new Exception("missing transfer detail");
        if (StopDetail(new InvalidDataException("private path")) != null ||
            StopDetail(new IOException("Different revision")) != null) throw new Exception("unfiltered detail");
        var counts = new TransferBytes();
        counts.Add(60, 0);
        counts.BeginPlan();
        counts.Add(0, 60);
        counts.Add(0, 0);
        if (counts.Received + counts.Reused != 60) throw new Exception("reconnect counted twice");
        counts.Add(40, 0);
        if (counts.Received != 40 || counts.ReceivedTotal != 100) throw new Exception("network accounting");
        if (!Owned(ELicenseFlags.RegionRestrictionExpired, ELicenseType.SinglePurchase, 1, 1) ||
            Owned(ELicenseFlags.RegionRestrictionExpired | ELicenseFlags.Expired, ELicenseType.SinglePurchase, 1, 1) ||
            Owned(ELicenseFlags.Borrowed, ELicenseType.SinglePurchase, 1, 1) ||
            Owned(ELicenseFlags.Expired, ELicenseType.SinglePurchase, 1, 1) ||
            Owned(0, ELicenseType.SinglePurchase, 2, 1) || !Owned(0, ELicenseType.SinglePurchase, 1, 1))
            throw new Exception("ownership");
        var node = new KeyValue("123");
        node["dlcappid"] = new KeyValue("dlcappid", "42");
        var publicInfo = new KeyValue("public");
        publicInfo["gid"] = new KeyValue("gid", "777");
        publicInfo["size"] = new KeyValue("size", "12000000000");
        var manifests = new KeyValue("manifests");
        manifests["public"] = publicInfo;
        node["manifests"] = manifests;
        if (ReadDepot(node, [Game], [123])?.Status != "no-direct-dlc-license" ||
            ReadDepot(node, [Game, 42], [])?.Status != "no-direct-depot-license" ||
            ReadDepot(node, [Game, 42], [123]) is not { Status: "eligible", Size: 12000000000 }) throw new Exception("catalog");
        var good = SHA1.HashData([42]);
        Check([42], 1, good, good);
        try { Check([43], 1, good, good); throw new Exception("bad data accepted"); } catch (InvalidDataException) { }
        Program.Emit(new { stage = "fixtures-ok" });
    }
}
#endif
