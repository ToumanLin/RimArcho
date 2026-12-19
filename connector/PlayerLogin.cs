using SteamKit2;
using SteamKit2.Authentication;
#if WINDOWS
using QRCoder;
#endif

// Each operation needs local approval, even when the player remembers a login.
internal static class PlayerLogin
{
    internal static async Task<Action?> Start(SteamClient client, string purpose, CancellationToken cancel,
        bool setup, Action<Func<EResult, bool>> onSaved)
    {
#if WINDOWS
        using var deadline = CancellationTokenSource.CreateLinkedTokenSource(cancel);
        deadline.CancelAfter(TimeSpan.FromSeconds(100));
        var token = deadline.Token;
        var store = PlayerStore.FromParent();
        if (setup && store == null) throw new OperationCanceledException();
        var saved = setup ? null : store?.Load();
        var choice = store == null ? PlayerApproval.Choice.Once :
            await PlayerApproval.Ask(purpose, saved, token, setup);
        token.ThrowIfCancellationRequested();
        if (choice == PlayerApproval.Choice.Forget) {
            store!.ForgetMatching(saved!);
            throw new OperationCanceledException();
        }
        if (choice == PlayerApproval.Choice.Saved) {
            // Another process may have forgotten or replaced it during approval.
            var current = store!.Load();
            if (current == null || current.Account != saved!.Account || current.Refresh != saved.Refresh)
                throw new OperationCanceledException();
            onSaved(result => RejectSaved(store, current, result));
            LogOn(current, true);
            return null;
        }
        bool remember = choice == PlayerApproval.Choice.Remember;
        var session = await client.Authentication.BeginAuthSessionViaQRAsync(new AuthSessionDetails {
            DeviceFriendlyName = "RimArcho Steam Connector", IsPersistentSession = remember
        }).WaitAsync(token);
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
        cancel.ThrowIfCancellationRequested();
        var credentials = new PlayerCredentials(auth.AccountName, auth.RefreshToken);
        LogOn(credentials, remember);
        return store?.AfterLogin(credentials, remember);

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
    // Only a definitive rejection of the approved token warrants removal.
    // End this operation; a fresh QR and a new approval belong to the next one.
    internal static bool RejectSaved(PlayerStore store, PlayerCredentials approved, EResult result) =>
        result is EResult.Expired or EResult.Revoked or EResult.InvalidPassword &&
        store.ForgetMatching(approved);

    static void ShowLogin(string purpose, Func<string> challenge, CancellationTokenSource deadline)
    {
        Application.SetHighDpiMode(HighDpiMode.PerMonitorV2);
        using var form = new Form {
            Text = "RimArcho · Steam", StartPosition = FormStartPosition.CenterScreen,
            ClientSize = new Size(460, 520), FormBorderStyle = FormBorderStyle.FixedDialog,
            MaximizeBox = false, MinimizeBox = false, BackColor = Color.White,
            AutoScaleMode = AutoScaleMode.Dpi
        };
        var title = new Label { Text = purpose, TextAlign = ContentAlignment.MiddleCenter,
            Dock = DockStyle.Top, Height = 70, UseMnemonic = false };
        var note = new Label { Text = "Scan with Steam Guard to approve.\nClose this window to cancel.",
            Dock = DockStyle.Bottom, TextAlign = ContentAlignment.MiddleCenter, Height = 64 };
        var image = new PictureBox { Dock = DockStyle.Fill, SizeMode = PictureBoxSizeMode.CenterImage };
        form.Controls.AddRange([image, title, note]);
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
