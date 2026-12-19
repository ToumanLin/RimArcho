using SteamKit2;
using SteamKit2.Authentication;
#if WINDOWS
using QRCoder;
#endif

// A new, non-persistent session per explicit player operation. The challenge,
// account name and tokens never cross the worker boundary or go to disk.
internal static class PlayerLogin
{
    internal static async Task Start(SteamClient client, string purpose, CancellationToken cancel)
    {
#if WINDOWS
        using var deadline = CancellationTokenSource.CreateLinkedTokenSource(cancel);
        deadline.CancelAfter(TimeSpan.FromSeconds(100));
        var token = deadline.Token;
        var session = await client.Authentication.BeginAuthSessionViaQRAsync(new AuthSessionDetails {
            DeviceFriendlyName = "RimArcho Steam Connector", IsPersistentSession = false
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
        client.GetHandler<SteamUser>()!.LogOn(new SteamUser.LogOnDetails {
            Username = auth.AccountName, AccessToken = auth.RefreshToken,
            LoginID = (uint)System.Security.Cryptography.RandomNumberGenerator.GetInt32(1, int.MaxValue),
            ShouldRememberPassword = false
        });
#else
        await Task.CompletedTask;
        throw new PlatformNotSupportedException();
#endif
    }

#if WINDOWS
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
        var note = new Label { Text = "Scan with Steam Guard for this action only.\nClose this window to cancel.",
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
