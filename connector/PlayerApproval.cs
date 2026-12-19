#if WINDOWS
internal static class PlayerApproval
{
    internal enum Choice { Once, Remember, Saved, Forget }

    internal static Task<Choice> Ask(string purpose, PlayerCredentials? saved, CancellationToken token, bool setup = false)
    {
        var result = new TaskCompletionSource<Choice>(TaskCreationOptions.RunContinuationsAsynchronously);
        var ui = new Thread(() => {
            try {
                Application.SetHighDpiMode(HighDpiMode.PerMonitorV2);
                Application.EnableVisualStyles();
                using var form = Dialog(purpose, saved, setup);
                using var timer = new System.Windows.Forms.Timer { Interval = 200 };
                timer.Tick += (_, _) => { if (token.IsCancellationRequested) form.Close(); };
                timer.Start();
                var answer = form.ShowDialog();
                if (answer == DialogResult.Retry) result.TrySetResult(Choice.Forget);
                else if (answer != DialogResult.OK) result.TrySetCanceled();
                else result.TrySetResult(saved != null ? Choice.Saved :
                    setup || form.Controls.OfType<CheckBox>().Single().Checked ? Choice.Remember : Choice.Once);
            }
            catch { result.TrySetCanceled(); }
        }) { IsBackground = true };
        ui.SetApartmentState(ApartmentState.STA);
        ui.Start();
        return result.Task;
    }

    internal static Form Dialog(string purpose, PlayerCredentials? saved, bool setup = false)
    {
        var form = new SteamDialog(setup ? "Save Steam login" : saved == null ? "Sign in with Steam" : "Confirm Steam action", purpose);
        if (setup) {
            form.Hint("Scan with Steam Guard to save your login for this Windows user. A successful sign-in replaces your previous login. Each Workshop action still needs approval.", form.Next, 78);
        } else if (saved == null) {
            form.Remember();
        } else {
            form.Account(saved.Account);
        }
        form.Finish(form.Next + (setup ? 96 : saved == null ? 88 : 70),
            setup ? "Scan and save" : saved == null ? "Show QR code" : "Approve", saved != null);
        return form;
    }
}
#endif
