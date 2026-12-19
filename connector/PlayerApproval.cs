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
        var form = new Form {
            Text = "RimArcho · Steam", StartPosition = FormStartPosition.CenterScreen,
            ClientSize = new Size(540, 250), FormBorderStyle = FormBorderStyle.FixedDialog,
            MaximizeBox = false, MinimizeBox = false, BackColor = Color.White,
            AutoScaleMode = AutoScaleMode.Dpi
        };
        form.Controls.Add(new Label { Text = purpose, UseMnemonic = false,
            Bounds = new Rectangle(20, 14, 500, 64), TextAlign = ContentAlignment.MiddleLeft });
        if (setup) {
            form.Controls.Add(new Label { Text = "Scan with Steam Guard to save a login for this Windows user.\nThis replaces any previous Connector login only after sign-in succeeds.\nEach Workshop action still needs your approval.",
                Bounds = new Rectangle(20, 80, 500, 110) });
        } else if (saved == null) {
            form.Controls.Add(new CheckBox { Text = "Remember this Steam login for this Windows user",
                Bounds = new Rectangle(20, 84, 500, 30) });
            form.Controls.Add(new Label { Text = "Use only on a trusted PC.\nRemove it in Settings > Accounts and network.",
                Bounds = new Rectangle(23, 118, 500, 60) });
        } else {
            form.Controls.Add(new Label { Text = "Steam account: " + saved.Account, UseMnemonic = false,
                Bounds = new Rectangle(20, 90, 500, 54) });
            form.Controls.Add(new Button { Text = "Forget login", DialogResult = DialogResult.Retry,
                Bounds = new Rectangle(20, 196, 140, 34) });
        }
        var cancel = new Button { Text = "Cancel", DialogResult = DialogResult.Cancel,
            Bounds = new Rectangle(274, 196, 96, 34) };
        form.CancelButton = cancel;
        form.Controls.Add(cancel);
        form.Controls.Add(new Button { Text = setup ? "Scan and save" : saved == null ? "Show QR code" : "Approve",
            DialogResult = DialogResult.OK, Bounds = new Rectangle(380, 196, 140, 34) });
        form.ActiveControl = cancel;
        return form;
    }
}
#endif
