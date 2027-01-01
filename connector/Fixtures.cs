using System.Security.Cryptography;
using System.Text.Json;
using SteamKit2;
using SteamKit2.Internal;
using SteamKit2.CDN;

// No Steam client, remote requests or real subscriptions. Run the actual
// published single-file binary on a clean host with --self-test.
static class Fixtures
{
    static void Check(bool ok)
    {
        if (!ok) throw new InvalidOperationException("Fixture assertion failed");
    }

    static async Task Reject(Func<Task> run)
    {
        try { await run(); }
        catch (InvalidDataException) { return; }
        throw new InvalidOperationException("Invalid fixture accepted");
    }

    sealed class SlowDirectory : HttpMessageHandler
    {
        internal int Calls;
        internal readonly TaskCompletionSource Canceled = new(TaskCreationOptions.RunContinuationsAsynchronously);
        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken token)
        {
            Interlocked.Increment(ref Calls);
            try { await Task.Delay(Timeout.Infinite, token); }
            finally { Canceled.TrySetResult(); }
            throw new InvalidOperationException();
        }
    }

    static async Task CheckDiscovery(DirectoryCache cache)
    {
        using var slow = new SlowDirectory();
        var config = SteamConfiguration.Create(b => b.WithHttpClientFactory(_ =>
            new HttpClient(new DirectoryDeadline(slow, cache))));
        using var guard = new CancellationTokenSource(TimeSpan.FromSeconds(5));
        Check(!await cache.Prepare(config, guard.Token, preview: true));
        await slow.Canceled.Task.WaitAsync(guard.Token);
        Check(slow.Calls == 1 && !cache.Discovery.CanBeCanceled && (await cache.Read()).Length == 0);
        guard.Cancel();
        try { await cache.Prepare(config, guard.Token, preview: true); Check(false); }
        catch (OperationCanceledException) { }
        Check(slow.Calls == 1);
    }

    static async Task CheckConnectionReuse()
    {
        using var deadline = new CancellationTokenSource(TimeSpan.FromSeconds(6));
        var token = deadline.Token;
        using var server = new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback, 0);
        server.Start();
        var serve = Task.Run(async () => {
            using var peer = await server.AcceptTcpClientAsync(token);
            using var stream = peer.GetStream();
            using var reader = new StreamReader(stream);
            for (int i = 0; i < 2; i++)
            {
                while (await reader.ReadLineAsync(token) is { Length: > 0 }) { }
                await stream.WriteAsync("HTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\nx"u8.ToArray(), token);
            }
        }, token);
        var timing = new CdnTiming();
        using var client = timing.Client();
        var uri = new Uri($"http://{server.LocalEndpoint}/test");
        timing.BeginItem();
        Check(await client.GetStringAsync(uri, token) == "x" && timing.ReadyMs >= 0);
        timing.BeginItem();
        Check(await client.GetStringAsync(uri, token) == "x" && timing.ReadyMs is null);
        await serve;
    }

    static async Task CheckCollections()
    {
        var collection = new PublishedFileDetails { creator = 7, consumer_appid = 294100,
            result = 1, file_type = 2, publishedfileid = 18 };
        var mod = new PublishedFileDetails { consumer_appid = 294100, result = 1, publishedfileid = 42 };
        var events = new List<string>();
        async Task Verify(string action, int expected, string sequence, EResult result = EResult.OK)
        {
            events.Clear();
            bool create = action == "create";
            var code = await CollectionActions.Apply(7, "collection-" + action,
                create ? [42] : [18, 42], create ? "Fixture" : null,
                request => {
                    Check(request.includechildren && request.publishedfileids.Last() == 42);
                    return Task.FromResult(new List<PublishedFileDetails> { collection, mod });
                },
                request => {
                    Check(request.visibility == 2 && request.file_type == 2 && request.appid == 294100
                        && request.consumer_appid == 294100 && request.title == "Fixture");
                    events.Add("publish");
                    return Task.FromResult(18UL);
                },
                (parent, child, add) => {
                    Check(parent == 18 && child == 42);
                    events.Add(add ? "add" : "remove");
                    return Task.FromResult(result);
                },
                (stage, id) => { Check(id == 18); events.Add(stage); });
            Check(code == expected && string.Join(",", events) == sequence);
        }
        await Verify("create", 0, "publish,created,add,changed");
        await Verify("create", 3, "publish,created,add", EResult.AccessDenied);
        await Verify("add", 0, "add,changed");
        await Verify("remove", 0, "unchanged");
        collection.children.Add(new() { publishedfileid = 42 });
        await Verify("add", 0, "unchanged");
        await Verify("remove", 0, "remove,changed");
        collection.creator = 8;
        await Verify("remove", 3, "");
        mod.consumer_appid = 1;
        await Verify("create", 3, "");
    }

#if WINDOWS
    // 11 §1: embedded consent is specific to the displayed login mode.
    static async Task CheckEmbeddedLogin()
    {
        const string purpose = "Fixture action";
        foreach (var (account, setup, store, remember, choices) in new[] {
            ("", false, false, false, "once"),
            ("", false, true, true, "once remember"),
            ("", true, true, true, "remember"),
            ("fixture-player", true, true, true, "remember"),
            ("fixture-player", false, true, false, "saved forget")
        }) {
            foreach (var reply in new[] { "once", "remember", "saved", "forget", "cancel", "Saved", " once", "once ", "0", "" }) {
                var lines = new List<string>();
                using var input = new StringReader(reply.Length == 0 ? "" : reply + "\nremember\n");
                PlayerApproval.Choice? result = null;
                try {
                    result = await EmbeddedLogin.Ask(purpose, account, setup, store, input,
                        value => lines.Add(JsonSerializer.Serialize(value)), CancellationToken.None);
                }
                catch (OperationCanceledException) { }
                Check(lines.Single() == JsonSerializer.Serialize(new {
                    stage = "approval", purpose, account, setup, canRemember = remember
                }));
                Check(result?.ToString().ToLowerInvariant() == (choices.Split(' ').Contains(reply) ? reply : null));
                if (reply.Length != 0) Check(input.ReadLine() == "remember");
            }
        }

        using var blocked = new BlockedInput();
        using var timeout = new CancellationTokenSource(TimeSpan.FromMilliseconds(100));
        try {
            await EmbeddedLogin.Ask(purpose, "", false, false, blocked, _ => { }, timeout.Token);
            Check(false);
        }
        catch (OperationCanceledException) { Check(timeout.IsCancellationRequested); }
        finally { blocked.Release.SetResult("once"); }

        var events = new List<JsonElement>();
        var qr = new EmbeddedLogin.Qr(value => events.Add(JsonSerializer.SerializeToElement(value)));
        const string url = "https://example.invalid/fixture";
        using (qr) {
            qr.Refresh(url);
            qr.Refresh(url);
            qr.Refresh(url + "2");
        }
        qr.Refresh(url);
        Check(events.Count == 3 && events[2].GetRawText() == "{\"stage\":\"qr-end\"}");
        foreach (var message in events.Take(2)) {
            Check(message.GetProperty("stage").GetString() == "qr" && message.EnumerateObject().Count() == 2);
            Check(!message.GetRawText().Contains(url));
            using var stream = new MemoryStream(message.GetProperty("image").GetBytesFromBase64());
            using var image = Image.FromStream(stream);
            Check(image.RawFormat.Equals(System.Drawing.Imaging.ImageFormat.Png) && image.Width == image.Height);
        }
        Check(events[0].GetRawText() != events[1].GetRawText());
    }

    sealed class BlockedInput : TextReader
    {
        internal readonly TaskCompletionSource<string> Release = new(TaskCreationOptions.RunContinuationsAsynchronously);
        public override string ReadLine() => Release.Task.WaitAsync(TimeSpan.FromSeconds(3)).GetAwaiter().GetResult();
    }
#endif

    // Only a complete, scanner-sized details reply may advertise rich fields.
    static void CheckDetails()
    {
        foreach (var (name, code) in new[] { ("english", 0), ("koreana", 4), ("schinese", 6),
            ("tchinese", 7), ("russian", 8), ("japanese", 10) })
        {
            var job = JsonSerializer.SerializeToElement(new { language = name });
            var request = ProtoBuf.Serializer.DeepClone(Program.DetailsRequest(job, [42], true));
            Check(request.ShouldSerializelanguage() && request.language == code);
            Check(request.publishedfileids.Single() == 42 && request.includechildren && request.includetags &&
                !request.short_description && !request.strip_description_bbcode);
            var other = Program.DetailsRequest(job, [42], false);
            Check(!other.ShouldSerializelanguage() && !other.includechildren && !other.includetags);
        }
        foreach (var job in new[] { JsonSerializer.SerializeToElement(new { }),
            JsonSerializer.SerializeToElement(new { language = "unknown" }) })
            Check(!Program.DetailsRequest(job, [42], true).ShouldSerializelanguage());

        var d = new PublishedFileDetails { publishedfileid = 42, time_updated = 25, hcontent_file = 19,
            file_size = 72, title = "Fixture", creator = 76561198000000001, subscriptions = 23,
            preview_url = "https://example.invalid/image", short_description = "short" };
        var basic = Program.DetailsLine(d, true);
        Check(basic == JsonSerializer.Serialize(new { stage = "details", id = 42, version = 25,
            manifest = 19, bytes = 72, title = "Fixture" }));
        d.file_description = "[b]Full[/b]\r\n\u6d4b\u8bd5";
        d.num_children = 1;
        Check(Program.DetailsLine(d, true) == basic);
        d.children.Add(new() { publishedfileid = 9007199254740993 });
        d.tags.Add(new() { tag = "1.6" });
        d.tags.Add(new() { tag = "Mod" });
        var line = Program.DetailsLine(d, true);
        Check(!line.Contains('\n') && !line.Contains('\r'));
        using var doc = JsonDocument.Parse(line);
        var r = doc.RootElement;
        Check(r.GetProperty("rich").GetBoolean() && r.GetProperty("description").GetString() == d.file_description &&
            r.GetProperty("creator").GetString() == "76561198000000001" &&
            r.GetProperty("children")[0].GetString() == "9007199254740993" &&
            r.GetProperty("tags").EnumerateArray().Select(t => t.GetString()).SequenceEqual(["1.6", "Mod"]) &&
            r.GetProperty("subs").GetInt32() == 23 && r.GetProperty("preview").GetString() == d.preview_url);
        Check(Program.DetailsLine(d, false) == basic.Replace("\"Fixture\"", "null"));
        d.children.Clear();
        d.num_children = 0;
        d.tags.Clear();
        d.Resetpreview_url();
        d.subscriptions = 0;
        d.file_description = "";
        var empty = Program.DetailsLine(d, true);
        using var minimal = JsonDocument.Parse(empty);
        Check(minimal.RootElement.GetProperty("children").GetArrayLength() == 0 &&
            minimal.RootElement.GetProperty("tags").GetArrayLength() == 0 &&
            minimal.RootElement.GetProperty("preview").GetString() == "");
        d.file_description = new string('a', 65534 - empty.Length);
        Check(Program.DetailsLine(d, true).Length == 65534);
        d.file_description += "a";
        Check(Program.DetailsLine(d, true) == basic);
        d.file_description = new string('\u6d4b', 12000);
        Check(Program.DetailsLine(d, true) == basic);
        d.title = d.file_description;
        Check(System.Text.Encoding.UTF8.GetByteCount(Program.DetailsLine(d, true)) + 2 <= 65536);
    }

    internal static async Task<int> Run()
    {
        CheckDetails();
        SteamMetrics.Test();
        await InitialConnection.Test();
        await CdnPoolTests.Run();
        await CheckConnectionReuse();
        await VerifyRevisionTests.Run();
        await CheckCollections();
#if WINDOWS
        await CheckEmbeddedLogin();
        using var matrix = QRCoder.QRCodeGenerator.GenerateQrCode("https://example.invalid/fixture", QRCoder.QRCodeGenerator.ECCLevel.M);
        using var qr = new QRCoder.QRCode(matrix);
        using var rendered = qr.GetGraphic(4);
        Check(rendered.Width > 100 && rendered.Width == rendered.Height);
#endif
        Check(CollectionActions.Valid("collection-create", [42], "Fixture"));
        Check(!CollectionActions.Valid("collection-create", [42], " "));
        Check(!CollectionActions.Valid("collection-remove", [42,42], null));
        Check(!CollectionActions.Valid("collection-add", [11,42], "extra"));
        var owner = new PublishedFileDetails { creator = 7, consumer_appid = 294100, result = 1, file_type = 2 };
        Check(CollectionActions.Owned(owner, 7) && !CollectionActions.Owned(owner, 8));
        owner.file_type = 0;
        Check(!CollectionActions.Owned(owner, 7));
        Check(Versions.Notes(" fix\r\nline\u001b\u0000 ") == "fix\nline");
        Check(Versions.Notes(new string('a', 9000)).Length == 8192);
        Versions.Revision[] history = [new(1, 0), new(2, 99)];
        Check(Versions.Limited(25) && Versions.Limited(84) && !Versions.Limited(1) && !Versions.Limited(3));
        Check(Versions.Select(history, 99).Time == 2);
        var previewReady = new TaskCompletionSource<int>();
        var pair = Versions.WithPreview(previewReady.Task, () => {
            previewReady.SetResult(7);
            return Task.FromResult(new Versions.Page([], 0));
        });
        var (value, preview) = await pair.WaitAsync(TimeSpan.FromSeconds(2));
        Check(value == 7 && preview?.Total == 0);
        Check((await Versions.WithPreview(Task.FromResult(1), null)).Item2 == null);
        await Reject(() => Versions.WithPreview(Task.FromException<int>(new InvalidDataException()),
            () => Task.FromResult(new Versions.Page([], 0))));
        foreach (ulong denied in new ulong[] { 0, 98, ulong.MaxValue })
            await Reject(() => Task.FromResult(Versions.Select(history, denied)));
        var old = await Versions.Find(251, offset => Task.FromResult(new Versions.Page(
            Enumerable.Range((int)offset + 1, 50).Select(n => new Versions.Revision((uint)n,(ulong)n)).ToList(),300)));
        Check(old.Time == 251);
        await Reject(() => Versions.Find(999, _ => Task.FromResult(new Versions.Page([],0))));
        var root = Directory.CreateTempSubdirectory("rswc-fixture-");
        try
        {
            foreach (var name in new[] { "../a", "/root", "a/../../b", @"C:\b", @"a\..\b", "a:stream", "Textures/a:stream.png", "nul.txt", ".rimarcho/source.json", "COM1", "A./a" })
                await Reject(() => Task.FromResult(Files.Local(root.FullName, name)));
#if WINDOWS
            // 11 §1: only opt-in plus successful sign-in persists a protected login.
            var loginPath = Path.Combine(root.FullName, "accounts", "fixture.dpapi");
            var store = new PlayerStore(loginPath);
            var fake = new PlayerCredentials("fixture-player", "fixture-refresh");
            Check(store.Load() == null && store.AfterLogin(fake, false, null) == null);
            var commit = store.AfterLogin(fake, true, null);
            Check(!File.Exists(loginPath));
            commit!();
            var blob = File.ReadAllBytes(loginPath);
            Check(blob.AsSpan().IndexOf("fixture-player"u8) < 0 && blob.AsSpan().IndexOf("fixture-refresh"u8) < 0);
            Check(store.Load() is { Account: "fixture-player", Refresh: "fixture-refresh" });
            // A transient failure or stale approval must not remove a login.
            Check(!PlayerLogin.RejectSaved(store, fake, EResult.Timeout));
            Check(!PlayerLogin.RejectSaved(store, new PlayerCredentials(fake.Account, "other"), EResult.Expired));
            Check(store.Load()?.Refresh == fake.Refresh);
            foreach (var rejection in new[] { EResult.Expired, EResult.Revoked, EResult.InvalidPassword }) {
                Check(PlayerLogin.RejectSaved(store, fake, rejection));
                Check(store.Load() == null);
                commit!();
            }
            // 11 §1: writers and compare-delete share the offline forget lock.
            // A delayed QR must not restore a forgotten or replaced login.
            var newer = new PlayerCredentials(fake.Account, "new-token");
            var replace = store.AfterLogin(newer, true, fake)!;
            static void Busy(Action write) {
                try { write(); }
                catch (IOException) { return; }
                throw new InvalidOperationException("Unexpected credential mutation");
            }
            using (File.Open(Path.Combine(root.FullName, "accounts.rsc-login.lock"),
                FileMode.OpenOrCreate, FileAccess.ReadWrite, FileShare.None)) {
                Busy(replace);
                Check(PlayerLogin.Forget(store, fake).Stop == "forget");
                Busy(() => PlayerLogin.RejectSaved(store, fake, EResult.Expired));
            }
            Check(store.Load()?.Refresh == fake.Refresh);
            replace();
            Busy(commit);
            Check(PlayerLogin.Forget(store, fake).Stop == "changed");
            Check(!PlayerLogin.RejectSaved(store, fake, EResult.Expired));
            Check(store.Load()?.Refresh == newer.Refresh);
            Check(PlayerLogin.Forget(store, newer).Stop == "forgotten");
            Busy(replace);
            Check(!File.Exists(loginPath));
            commit();
            await Task.Run(() => {
                // 11 §1: neither a fresh login nor a remembered one grants implicit approval.
                using (var prompt = PlayerApproval.Dialog("Action & " + new string('W', 100), null)) {
                    Check(prompt.ActiveControl == prompt.CancelButton && prompt.AcceptButton == null);
                    Check(!prompt.Controls.OfType<CheckBox>().Single().Checked);
                    Check(prompt.Controls.OfType<Button>().Single(b => b.DialogResult == DialogResult.OK).Text == "Show QR code");
                }
                using (var saved = PlayerApproval.Dialog("fixture purpose", fake)) {
                    Check(saved.ActiveControl == saved.CancelButton && saved.AcceptButton == null);
                    Check(!saved.Controls.OfType<CheckBox>().Any());
                    Check(saved.Controls.OfType<Button>().Any(b => b.DialogResult == DialogResult.Retry));
                    Check(saved.Controls.OfType<Label>().Any(l => l.Text.Contains(fake.Account)));
                    Check(!saved.Controls.Cast<Control>().Any(c => c.Text.Contains(fake.Refresh)));
                }
                using (var approval = PlayerApproval.Dialog("fixture purpose", null, true)) {
                    Check(approval.CancelButton != null && approval.AcceptButton == null);
                    Check(approval.Controls.OfType<Button>().Any(b => b.Text == "Scan and save"));
                    Check(!approval.Controls.OfType<CheckBox>().Any());
                }
            });
            blob[^1] ^= 1;
            File.WriteAllBytes(loginPath, blob);
            Check(store.Load() == null);
            Check(PlayerLogin.Forget(store, fake).Stop == "changed");
            Check(File.Exists(loginPath));
#endif
            var cachePath = Path.Combine(root.FullName, "cm.bin");
            var cache = new DirectoryCache(cachePath);
            await CheckDiscovery(cache);
            Check((await cache.Read()).Length == 0);
            await cache.Save([SteamKit2.Discovery.ServerRecord.CreateWebSocketServer("test.invalid:443")]);
            Check((await cache.Read()).Length == 1);
            Check(await cache.Prepare(SteamConfiguration.Create(_=>{}), default));
            File.SetLastWriteTimeUtc(cachePath, DateTime.UtcNow.AddHours(-3));
            Check((await cache.Read()).Length == 0);
            File.WriteAllBytes(cachePath, [0xff,0xff]);
            Check((await cache.Read()).Length == 0);
            cache.Invalidate();
            Check(!File.Exists(cachePath));
            var item = new PublishedFileDetails { result = 1, consumer_appid = 294100, publishedfileid = 42, hcontent_file = 19 };
            Check(Program.Eligible(item, [42]));
            item.visibility = 2;
            Check(!Program.Eligible(item, [42]));
            Check(Program.Eligible(item, [42], true));
            item.banned = true;
            Check(!Program.Eligible(item, [42], true));
            item.banned = false;
            item.result = (uint)EResult.AccessDenied;
            Check(!Program.Eligible(item, [42], true));
            item.result = (uint)EResult.OK;
            item.visibility = 0;
            item.consumer_appid = 1;
            Check(!Program.Eligible(item, [42]));

            using (var opt = System.Text.Json.JsonDocument.Parse("""{"publicBlocks":true}""")) {
                Check(PublicBlocks.Enabled(opt.RootElement, "download", false));
                Check(!PublicBlocks.Enabled(opt.RootElement, "download", true));
                Check(!PublicBlocks.Enabled(opt.RootElement, "verify", false));
                Check(!PublicBlocks.Enabled(opt.RootElement, "account-download", false));
            }
            Check(PublicBlocks.Allowed("st.dl.eccdnx.com") && !PublicBlocks.Allowed("st.dl.eccdnx.com.invalid"));
            byte[] sampleBlock = [1, 2, 3];
            var expectedBlock = new DepotManifest.ChunkData(SHA1.HashData(sampleBlock), 0, 0, 32, 3);
            Check(PublicBlocks.Verified(expectedBlock, sampleBlock, 3));
            sampleBlock[0] ^= 1;
            Check(!PublicBlocks.Verified(expectedBlock, sampleBlock, 3) && !PublicBlocks.Verified(expectedBlock, sampleBlock, 2));

            Server plain = new System.Net.DnsEndPoint("test.invalid", 80);
            Server secure = new System.Net.DnsEndPoint("test.invalid", 443);
            Check(Pool.SelectHttps([plain, secure, secure]).Single() == secure);
            Check(Pool.SelectHttps([]).Length == 0);
            var fallback = Pool.SelectHttps([plain]);
            Check(fallback.Length == 2 && fallback.All(s => s.Protocol == Server.ConnectionProtocol.HTTPS &&
                s.Host!.EndsWith(".steamcontent.com", StringComparison.Ordinal)));
            var tls = new Pool([plain, secure!]);
            int rejected = 0;
            Task<int> TryTls(Server s) {
                if (s != plain) return Task.FromResult(1);
                rejected++;
                throw new HttpRequestException("fixture", new System.Security.Authentication.AuthenticationException());
            }
            Check(await tls.Fetch(TryTls, default) == 1);
            Check(await tls.Fetch(TryTls, default) == 1 && rejected == 1);
            var first = new Server();
            var other = new Server();
            var probes = new Pool([first, other]);
            Check(await probes.Fetch(s => Task.FromResult(s == first), default));
            var release = new TaskCompletionSource<int>(TaskCreationOptions.RunContinuationsAsynchronously);
            var probing = probes.Fetch(s => s == other ? release.Task : Task.FromResult(-1), default);
            Check(!probing.IsCompleted);
            var concurrent = Enumerable.Range(0, 8).Select(_ => probes.Fetch(
                s => s == first ? release.Task : Task.FromResult(-1), default)).ToArray();
            release.SetResult(1);
            Check(await probing == 1 && (await Task.WhenAll(concurrent)).All(x => x == 1));
            var pool = new Pool([new Server(), new Server()]);
            int attempts = 0;
            Check(await pool.Fetch(_ => ++attempts == 1 ? Task.FromException<int>(new IOException()) : Task.FromResult(1), default) == 1);
            Check(pool.Retries == 1 && pool.Switches == 1);
            byte[] source = "<ModMetaData/>"u8.ToArray();
            DepotManifest.FileData Make(string name, bool badFile = false, bool gap = false)
            {
                var f = new DepotManifest.FileData(name, new byte[20], 0, (ulong)source.Length,
                    badFile ? new byte[20] : SHA1.HashData(source), "", false, 2);
                f.Chunks.Add(new DepotManifest.ChunkData(SHA1.HashData(source[4..]), 0, gap ? 5UL : 4UL, 0, (uint)source.Length - 4));
                f.Chunks.Add(new DepotManifest.ChunkData(SHA1.HashData(source[..4]), 0, 0, 0, 4));
                return f;
            }
            const string about = "About/About.xml";
            async Task<int> Fetch(DepotManifest.ChunkData c, byte[] data)
            {
                if (c.Offset == 0) await Task.Delay(10);
                Array.Copy(source, (int)c.Offset, data, 0, data.Length);
                return data.Length;
            }
            string Stage() => Path.Combine(root.FullName, Guid.NewGuid().ToString());
            string dir = Stage();
            var good = Make(about);
            var edited = Make(about, true);
            edited.Chunks[1].ChunkID![0] ^= 1;
            var delta = Files.Compare([good, Make("gone")], [edited, Make("new")]);
            Check(delta.Added == 1 && delta.Modified == 1 && delta.Removed == 1 &&
                delta.Bytes == source.Length + 4 && delta.Paths.Count == 3);
            Check(Files.Compare([good], [good]).Bytes == 0);
            await Files.Materialize(dir, [good], Fetch, _=>{}, default);
            Check(File.ReadAllBytes(Path.Combine(dir,about)).SequenceEqual(source));
            var patch = Stage();
            const string missing = "Defs/Missing.xml";
            await Files.Materialize(patch, [good, Make(missing)], Fetch, _=>{}, default,
                repairNames: new HashSet<string> { Make(missing).FileName });
            Check(!File.Exists(Path.Combine(patch, about)) &&
                File.ReadAllBytes(Path.Combine(patch, missing)).SequenceEqual(source));
            var staging = Path.Combine(root.FullName, ".archo-tmp-fixture");
            var prior = Path.Combine(root.FullName, "steamapps", "workshop", "content", "294100", "42");
            var priorFile = Path.Combine(prior, about);
            Directory.CreateDirectory(Path.GetDirectoryName(priorFile)!);
            Check(Files.Previous(staging, 42) == prior && Files.Previous(staging, 43) == null);
            Check(Files.Previous(Stage(), 42) == null);
            Check(Files.WorkshopFolder(root.FullName, 42) == prior);
            Check(Files.WorkshopFolder(root.FullName, 43) == null && Files.WorkshopFolder(".", 42) == null);
            async Task Update(byte[] before, int expectedNetwork)
            {
                File.WriteAllBytes(priorFile, before);
                int network = 0, local = 0;
                var target = Stage();
                await Files.Materialize(target, [good], (c, b) => {
                    Interlocked.Add(ref network, b.Length);
                    return Fetch(c, b);
                }, _=>{}, default, prior, n => Interlocked.Add(ref local, n));
                Check(network == expectedNetwork && local + network == source.Length);
                Check(File.ReadAllBytes(Path.Combine(target, about)).SequenceEqual(source));
                Check(File.ReadAllBytes(priorFile).SequenceEqual(before));
            }
            await Update(source, 0);
            Check(await Files.Inspect(Stage(), [good], prior, default) == (source.Length, source.Length, 0));
            await Reject(() => Files.Inspect(Stage(), [Make(about, true)], prior, default));
            Check(await Files.Inspect(Stage(), [good], null, default) == (source.Length, 0, 1));
            var damaged = source.ToArray();
            damaged[0] ^= 1;
            await Update(damaged, 4);
            Check(await Files.Inspect(Stage(), [good], prior, default) == (source.Length, source.Length - 4, 1));
            var differences = new List<string>();
            await Files.Inspect(Stage(), [good], prior, default, (file, kind, before) => {
                Check(file == good && before == Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(damaged)));
                differences.Add(kind);
            });
            Check(differences.SequenceEqual(new[] { "modified" }));
            await Files.Inspect(Stage(), [good], null, default, (_, kind, before) => Check(kind == "missing" && before == ""));
            await Update(source[..4], source.Length - 4);
            await Update(new byte[source.Length], source.Length);
            using (File.Open(priorFile, FileMode.Open, FileAccess.ReadWrite, FileShare.None))
                await Files.Materialize(Stage(), [good], Fetch, _=>{}, default, prior, _=>throw new InvalidOperationException());
            // Two interruptions, a corrupt saved block and an unrelated item.
            var pending = new Partial(staging, 42, true);
            Check(pending.Sources.Length == 0);
            Directory.CreateDirectory(Path.Combine(pending.Output, "About"));
            File.WriteAllBytes(Path.Combine(pending.Output, about), source[..4]);
            var interrupted = new Partial(staging, 42, true);
            Check(interrupted.Sources.Single() == pending.Output);
            Directory.CreateDirectory(Path.Combine(interrupted.Output, "About"));
            File.WriteAllBytes(Path.Combine(interrupted.Output, about), damaged);
            Check(new Partial(staging, 43, true).Sources.Length == 0);
            Check(new Partial(staging, 42, false).Sources.Length == 0);
            var retry = new Partial(staging, 42, true);
            Check(retry.Sources.Length == 2);
            int recovered = 0;
            await Files.Materialize(retry.Output, [good], (_,_)=>throw new IOException(), _=>{}, default,
                null, n=>Interlocked.Add(ref recovered,n), retry.Sources);
            Check(recovered == source.Length && !Directory.Exists(Path.Combine(staging, "42")));
            Directory.CreateDirectory(staging);
            retry.Publish();
            Check(File.ReadAllBytes(Path.Combine(staging,"42",about)).SequenceEqual(source));
            Check(!Directory.Exists(interrupted.Output) && !Directory.Exists(pending.Output));
            var gate = new TaskCompletionSource<string>(TaskCreationOptions.RunContinuationsAsynchronously);
            int calls = 0;
            var ahead = new Lookahead<string>(id => {
                calls++;
                return id == 42 ? gate.Task : throw new IOException();
            });
            ahead.Start(42);
            Check(calls == 1 && !gate.Task.IsCompleted);
            gate.SetResult("manifest");
            Check(await ahead.Take(42) == "manifest" && await ahead.Take(42) == null);
            ahead.Start(43);
            Check(await ahead.Take(43) == null);
            using var window = new TransferWindow(24);
            async Task Sample(int errors, int slow)
            {
                for (int i = 0; i < 64; i++)
                {
                    await window.Enter(default);
                    if (i < errors) window.Retry();
                    window.Leave(i < slow ? 100 : 1);
                }
            }
            await Sample(4, 0);
            Check(window.Limit == 12);
            await Sample(0, 8);
            Check(window.Limit == 6);
            await Sample(0, 0);
            Check(window.Limit == 8);
            int active = 0, fetched = 0;
            var many = Enumerable.Range(0, 8).Select(i => Make($"Defs/{i}.xml")).Append(good).ToArray();
            await Files.Materialize(Stage(), many, async (chunk, data) => {
                Interlocked.Increment(ref fetched);
                Check(Interlocked.Increment(ref active) <= Files.Parallelism);
                try { return await Fetch(chunk, data); }
                finally { Interlocked.Decrement(ref active); }
            }, _=>{}, default);
            Check(fetched == 2);
            var singles = Enumerable.Range(1, 64).Select(i => {
                byte[] payload = [(byte)i];
                var hash = SHA1.HashData(payload);
                var f = new DepotManifest.FileData($"Short/{i}", new byte[20], 0, 1, hash, "", false, 1);
                f.Chunks.Add(new DepotManifest.ChunkData(hash, (uint)i, 0, 0, 1));
                return f;
            }).Append(good).ToArray();
            await Files.Materialize(Stage(), singles, async (chunk, data) => {
                if (data.Length != 1) return await Fetch(chunk, data);
                Check(Interlocked.Increment(ref active) <= Files.Parallelism);
                try { await Task.Delay(2); data[0] = (byte)chunk.Checksum; return 1; }
                finally { Interlocked.Decrement(ref active); }
            }, _=>{}, default);
            // Both downloads contend for one budget, not two per-item limits.
            using var shared = new TransferWindow(12);
            shared.Clamp(6);
            int peak = 0;
            async Task ParallelItem()
            {
                await Files.Materialize(Stage(), singles, async (chunk, data) => {
                    int running = Interlocked.Increment(ref active);
                    lock (shared) peak = Math.Max(peak, running);
                    try {
                        if (data.Length != 1) return await Fetch(chunk, data);
                        await Task.Delay(3);
                        data[0] = (byte)chunk.Checksum;
                        return 1;
                    }
                    finally { Interlocked.Decrement(ref active); }
                }, _=>{}, default, sharedWindow: shared);
            }
            await Task.WhenAll(ParallelItem(), ParallelItem());
            Check(peak is > 1 and <= 6 && active == 0);
            DepotManifest.FileData Empty(byte[] hash) => new("read.lock", new byte[20], 0, 0, hash, "", false, 0);
            foreach (var hash in new[] { new byte[20], SHA1.HashData(Array.Empty<byte>()) })
            {
                var dest = Stage();
                await Files.Materialize(dest, [good, Empty(hash)], Fetch, _=>{}, default);
                Check(new FileInfo(Path.Combine(dest, "read.lock")).Length == 0);
            }
            await Reject(() => Files.Materialize(Stage(), [good, Empty(SHA1.HashData(source))], Fetch, _=>{}, default));
            await Reject(() => Files.Materialize(dir, [good], Fetch, _=>{}, default));
            await Reject(() => Files.Materialize(Stage(), [good, Make("about/ABOUT.xml")], Fetch, _=>{}, default));
            await Reject(() => Files.Materialize(Stage(), [Make(about,true)], Fetch, _=>{}, default));
            await Reject(() => Files.Materialize(Stage(), [Make(about,gap:true)], Fetch, _=>{}, default));
            await Reject(() => Files.Materialize(Stage(), [good], (_,data)=>Task.FromResult(data.Length), _=>{}, default));
            await Reject(() => Files.Materialize(Stage(), [Make("other.xml")], Fetch, _=>{}, default));
            Console.WriteLine("OK: Steam Connector offline checks");
            return 0;
        }
        finally { root.Delete(true); }
    }
}
