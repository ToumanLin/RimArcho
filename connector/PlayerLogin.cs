using SteamKit2;
using SteamKit2.Authentication;
#if WINDOWS
using QRCoder;
#endif

// Each operation needs local approval, even when the player remembers a login.
internal static class PlayerLogin
{
    internal readonly record struct Result(Action? Save = null, string? Stop = null);

    internal static async Task<Result> Start(SteamClient client, string purpose, CancellationToken cancel,
        bool setup, bool embedded, Action<Func<EResult, bool>> onSaved
#if WINDOWS
        , bool onceOnly = false, Action<PlayerCredentials>? transient = null
#endif
        )
    {
#if WINDOWS
        using var deadline = CancellationTokenSource.CreateLinkedTokenSource(cancel);
        deadline.CancelAfter(TimeSpan.FromSeconds(100));
        var token = deadline.Token;
        var store = onceOnly ? null : PlayerStore.FromParent();
        if (setup && store == null) throw new OperationCanceledException();
        var saved = store?.Load();
        var choice = embedded
            ? await EmbeddedLogin.Ask(purpose, saved?.Account ?? "", setup, store != null, Console.In, Program.Emit, token)
            : store == null ? PlayerApproval.Choice.Once :
            await PlayerApproval.Ask(purpose, setup ? null : saved, token, setup);
        token.ThrowIfCancellationRequested();
        if (choice == PlayerApproval.Choice.Forget) return Forget(store!, saved!);
        if (choice == PlayerApproval.Choice.Saved) {
            // Another process may have forgotten or replaced it during approval.
            var current = store!.Load();
            if (current == null || current.Account != saved!.Account || current.Refresh != saved.Refresh)
                throw new OperationCanceledException();
            onSaved(result => RejectSaved(store, current, result));
            transient?.Invoke(current);
            LogOn(current, true);
            return default;
        }
        bool remember = choice == PlayerApproval.Choice.Remember;
        var session = await client.Authentication.BeginAuthSessionViaQRAsync(new AuthSessionDetails {
            DeviceFriendlyName = "RimArcho Steam Connector", IsPersistentSession = remember
        }).WaitAsync(token);
        AuthPollResult auth;
        if (embedded) {
            using var qr = new EmbeddedLogin.Qr(Program.Emit);
            try {
                qr.Refresh(session.ChallengeURL);
                session.ChallengeURLChanged = () => qr.Refresh(session.ChallengeURL);
                auth = await session.PollingWaitForResultAsync(token).WaitAsync(token);
            }
            finally { session.ChallengeURLChanged = null; }
            token.ThrowIfCancellationRequested();
        } else {
            auth = await PollWithDialog(session, purpose, deadline);
        }
        cancel.ThrowIfCancellationRequested();
        var credentials = new PlayerCredentials(auth.AccountName, auth.RefreshToken);
        transient?.Invoke(credentials);
        LogOn(credentials, remember);
        return new Result(store?.AfterLogin(credentials, remember, saved));

        void LogOn(PlayerCredentials value, bool persistent) => client.GetHandler<SteamUser>()!.LogOn(new SteamUser.LogOnDetails {
            Username = value.Account, AccessToken = value.Refresh,
            LoginID = (uint)System.Security.Cryptography.RandomNumberGenerator.GetInt32(1, int.MaxValue),
            ShouldRememberPassword = persistent
        });
#else
        await Task.CompletedTask;
        throw new PlatformNotSupportedException();
#endif
    }

#if WINDOWS
    // Forget ends this action without signing in. Report removal only when
    // the credential that the player approved was actually deleted.
    internal static Result Forget(PlayerStore store, PlayerCredentials approved)
    {
        try { return new Result(Stop: store.ForgetMatching(approved) ? "forgotten" : "changed"); }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) {
            return new Result(Stop: "forget");
        }
    }

    static async Task<AuthPollResult> PollWithDialog(QrAuthSession session, string purpose, CancellationTokenSource deadline)
    {
        var token = deadline.Token;
        string url = session.ChallengeURL;
        session.ChallengeURLChanged = () => Volatile.Write(ref url, session.ChallengeURL);
        var closed = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var ui = new Thread(() => {
            try { ShowLogin(purpose, () => Volatile.Read(ref url), deadline); }
            catch { deadline.Cancel(); }
            finally { closed.TrySetResult(); }
        }) { IsBackground = true };
        ui.SetApartmentState(ApartmentState.STA);
        ui.Start();
        AuthPollResult auth;
        try { auth = await session.PollingWaitForResultAsync(token).WaitAsync(token); }
        finally {
            session.ChallengeURLChanged = null;
            var canceled = token.IsCancellationRequested;
            deadline.Cancel();
            await closed.Task;
            if (canceled) throw new OperationCanceledException();
        }
        return auth;
    }

    // Only a definitive rejection of the approved token warrants removal.
    // End this operation; a fresh QR and a new approval belong to the next one.
    internal static bool RejectSaved(PlayerStore store, PlayerCredentials approved, EResult result) =>
        result is EResult.Expired or EResult.Revoked or EResult.InvalidPassword &&
        store.ForgetMatching(approved);

    static void ShowLogin(string purpose, Func<string> challenge, CancellationTokenSource deadline)
    {
        Application.SetHighDpiMode(HighDpiMode.PerMonitorV2);
        Application.EnableVisualStyles();
        using var form = new SteamDialog("Scan with Steam Guard", purpose);
        int available = Screen.FromPoint(Cursor.Position).WorkingArea.Height * 96 / form.DeviceDpi;
        int edge = Math.Clamp(available - form.Next - 160, 160, 296);
        var image = new PictureBox { Bounds = new Rectangle((504 - edge) / 2, form.Next, edge, edge),
            SizeMode = PictureBoxSizeMode.CenterImage, AccessibleName = "Steam Guard QR code" };
        form.Controls.Add(image);
        form.Hint("Open Steam on your phone and scan the code to approve.", image.Bottom + 2, 36);
        form.Finish(image.Bottom + 48);
        // Application.Run uses a modeless form, so DialogResult alone does not close it.
        ((Button)form.CancelButton!).Click += (_, _) => form.Close();
        string last = "";
        void RefreshQR()
        {
            var current = challenge();
            if (current == last) return;
            using var data = QRCodeGenerator.GenerateQrCode(current, QRCodeGenerator.ECCLevel.M);
            using var code = new QRCode(data);
            var old = image.Image;
            image.Image = code.GetGraphic(Math.Max(1, Math.Min(image.Width, image.Height) / data.ModuleMatrix.Count));
            old?.Dispose();
            last = current;
        }
        image.SizeChanged += (_, _) => last = "";
        using var timer = new System.Windows.Forms.Timer { Interval = 200 };
        timer.Tick += (_, _) => {
            if (deadline.IsCancellationRequested) { form.Close(); return; }
            try { RefreshQR(); } catch { deadline.Cancel(); form.Close(); }
        };
        form.FormClosing += (_, _) => deadline.Cancel();
        timer.Start();
        try { Application.Run(form); }
        finally { image.Image?.Dispose(); }
    }
#endif
}
