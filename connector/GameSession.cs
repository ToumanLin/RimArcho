#if WINDOWS
using System.Diagnostics;
using System.Security.Cryptography;
using SteamKit2;
using SteamKit2.CDN;

internal static partial class GameProbe
{
    // No account material in command arguments, logs, checkpoint or installation receipt.
    internal static async Task<int> Install(string folder, string op, string branch = "public", string? reuse = null, bool embedded = false)
    {
        using var gate = new Semaphore(1, 1, @"Local\RimArcho-RSC-Game-294100");
        if (!gate.WaitOne(0)) return 7;
        using var life = new CancellationTokenSource();
        void Cancel(object? sender, ConsoleCancelEventArgs e) { e.Cancel = true; life.Cancel(); }
        Console.CancelKeyPress += Cancel;
        SteamMetrics.Begin();
        try
        {
            var job = new Job(folder, op, branch, reuse) { Embedded = embedded };
            for (int attempt = 0; ; attempt++)
            {
                job.Disconnected = false;
                var result = await Session(job, life.Token);
                if (result != 6 || attempt >= 4 || life.IsCancellationRequested) return result;
                Program.Emit(new { stage = "reconnect", attempt = attempt + 1 });
                await Task.Delay(TimeSpan.FromSeconds(1 << attempt), life.Token);
            }
        }
        catch (Exception e) { Program.Emit(new { stage = "game-error", reason = e.GetType().Name }); return 3; }
        finally { Console.CancelKeyPress -= Cancel; gate.Release(); SteamMetrics.End(); }
    }

    // Reconnecting starts a new plan. Previously downloaded files will now
    // count as reuse; only network telemetry spans attempts.
    sealed class TransferBytes
    {
        internal long Received, Reused, ReceivedTotal;
        internal void BeginPlan() => Received = Reused = 0;
        internal void Add(long network, long local)
        {
            Received += network;
            ReceivedTotal += network;
            Reused += local;
        }
    }

    sealed class Job(string folder, string op, string branch, string? reuse)
    {
        internal readonly GameTree Tree = new(folder, op == "--game-repair", reuse);
        internal string Branch => branch;
        internal bool Embedded;
        internal bool Repair => op == "--game-repair";
        internal PlayerCredentials? SessionLogin;
        internal volatile bool Disconnected;
        readonly Stopwatch elapsed = new();
        readonly TransferBytes bytes = new();
#if RSC_GAME_PROBE
        bool drop=op=="--game-test-drop";
#endif
        public void Login()
        {
            SteamMetrics.Mark("login");
            if (!elapsed.IsRunning) elapsed.Start();
            Program.Emit(new { stage = "logged-in", ms = elapsed.ElapsedMilliseconds });
        }

        public async Task<int> Transfer(SteamClient client, SteamApps apps, SteamContent content, Client cdn,
            Pool pool, List<Depot> rows, CancellationTokenSource idle, CdnTiming timing)
        {
            var ct = idle.Token;
            List<GameTree.Part> parts = [];
            List<byte[]> secrets = [];
            long last = -1000;
            timing.Activity = () =>
            {
                var ms = elapsed.ElapsedMilliseconds;
                if (ms - last < 1000) return;
                last = ms;
                idle.CancelAfter(TimeSpan.FromMinutes(2));
                Program.Emit(new { stage = "activity", ms });
            };
            try
            {
                if (!rows.Any(r => r.Status == "eligible" && r.Dlc == 0)) throw new InvalidDataException();
                foreach (var row in rows.Where(r => r.Status == "eligible"))
                {
                    ct.ThrowIfCancellationRequested();
                    uint id = row.Id;
                    var key = await apps.GetDepotDecryptionKey(id, Game).ToTask().WaitAsync(TimeSpan.FromSeconds(30), ct);
                    if (key.Result != EResult.OK || key.DepotKey.Length != 32) throw new UnauthorizedAccessException();
                    secrets.Add(key.DepotKey);
                    var code = await content.GetManifestRequestCode(id, Game, row.Manifest, Branch).WaitAsync(TimeSpan.FromSeconds(30), ct);
                    if (code == 0) throw new UnauthorizedAccessException();
                    var access = new ServerAccess(h => content.GetCDNAuthToken(Game, id, h), ct);
                    var m = await pool.Fetch(s => access.Request(s.Host!, t => cdn.DownloadManifestAsync(id, row.Manifest, code, s, key.DepotKey, cdnAuthToken: t)), ct);
                    PublicCache.CheckIdentity(id, row.Manifest, m);
                    if (m.Files!.Count == 0) throw new InvalidDataException();
                    Program.Emit(new { stage = "authorized", id, dlc = row.Dlc, bytes = m.TotalUncompressedSize, ms = elapsed.ElapsedMilliseconds });
                    parts.Add(new(id, row.Manifest, m.Files, (chunk, data) => pool.Fetch(
                        s => access.Request(s.Host!, t => cdn.DownloadDepotChunkAsync(id, chunk, s, data, key.DepotKey, cdnAuthToken: t)), ct, chunk.CompressedLength)));
                }

                SteamMetrics.Mark("manifest");
                bytes.BeginPlan();
                last = -1000;
                idle.CancelAfter(TimeSpan.FromMinutes(2));
                void Progress(long n, long old)
                {
                    lock (elapsed)
                    {
                        ct.ThrowIfCancellationRequested();
                        if (n > 0) SteamMetrics.Mark("first");
                        bytes.Add(n, old);
                        var ms = elapsed.ElapsedMilliseconds;
                        if (ms - last >= 1000)
                        {
                            last = ms;
                            idle.CancelAfter(TimeSpan.FromMinutes(2));
                            Program.Emit(new { stage = "progress", ms, received = bytes.Received,
                                reused = bytes.Reused, receivedTotal = bytes.ReceivedTotal });
                        }
#if RSC_GAME_PROBE
                        if(drop && bytes.Received>=64L<<20)
                        {
                            drop=false;
                            Program.Emit(new {stage="test-disconnect",ms,received=bytes.Received});
                            Disconnected=true;
                            client.Disconnect();
                            idle.Cancel();
                        }
#endif
                    }
                }
                timing.Activity = () => Progress(0, 0);
                await Tree.Apply(parts, Progress, ct);
                Program.Emit(new { stage = "game-complete", ms = elapsed.ElapsedMilliseconds, received = bytes.Received,
                    reused = bytes.Reused, receivedTotal = bytes.ReceivedTotal, retries = pool.Retries });
                return 0;
            }
            finally
            {
                timing.Activity = null;
                foreach (var key in secrets) CryptographicOperations.ZeroMemory(key);
            }
        }
    }
}
#endif
