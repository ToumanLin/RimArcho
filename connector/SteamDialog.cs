#if WINDOWS
using System.Drawing.Drawing2D;

// Shared by approval and Steam Guard. Keep the native title bar, tab navigation
// and Escape handling. All measurements below are 96 dpi logical pixels.
internal sealed class SteamDialog : Form
{
    const int Wide = 504;
    static readonly Color Ink = Color.FromArgb(34, 34, 42);
    static readonly Color Muted = Color.FromArgb(94, 94, 109);
    static readonly Color Accent = Color.FromArgb(82, 68, 238);
    readonly Font heading = new("Segoe UI Semibold", 15);
    readonly Font body = new("Segoe UI", 10);
    readonly Font emphasis = new("Segoe UI Semibold", 10);
    readonly Font small = new("Segoe UI", 9);
    readonly Label request;
    internal readonly int Next;

    internal SteamDialog(string title, string purpose)
    {
        SuspendLayout();
        AutoScaleDimensions = new SizeF(96, 96);
        AutoScaleMode = AutoScaleMode.Dpi;
        Text = "RimArcho · Steam Connector";
        StartPosition = FormStartPosition.CenterScreen;
        FormBorderStyle = FormBorderStyle.FixedDialog;
        MaximizeBox = MinimizeBox = false;
        BackColor = Color.White;
        ForeColor = Ink;
        DoubleBuffered = true;
        Font = body;
        LabelAt(title, 22, 16, 460, 34, heading, Ink);
        int dpi = DeviceDpi;
        int height = TextRenderer.MeasureText(purpose, body, new Size(424 * dpi / 96, int.MaxValue),
            TextFormatFlags.WordBreak | TextFormatFlags.NoPrefix).Height;
        int lines = Math.Max(24, (height * 96 + dpi - 1) / dpi + 5);
        request = LabelAt(purpose, 38, 69, 428, lines, body, Ink);
        request.BackColor = Color.FromArgb(244, 243, 255);
        Next = request.Bottom + 26;
    }

    protected override void OnPaint(PaintEventArgs e)
    {
        base.OnPaint(e);
        if (request == null) return;
        int pad = LogicalToDeviceUnits(14);
        var r = Rectangle.Inflate(request.Bounds, pad, LogicalToDeviceUnits(10));
        e.Graphics.SmoothingMode = SmoothingMode.AntiAlias;
        using var brush = new SolidBrush(request.BackColor);
        e.Graphics.FillRoundedRectangle(brush, r, new Size(pad / 2, pad / 2));
    }

    Label LabelAt(string text, int x, int y, int w, int h, Font font, Color color)
    {
        var label = new Label { Text = text, Bounds = new Rectangle(x,y,w,h), Font = font,
            UseMnemonic = false, ForeColor = color, TextAlign = ContentAlignment.MiddleLeft };
        Controls.Add(label);
        return label;
    }

    internal void Hint(string text, int top, int height) =>
        LabelAt(text, 22, top, 460, height, small, Muted);

    internal void Account(string account) =>
        LabelAt("Steam account: " + account, 22, Next, 460, 52, emphasis, Ink);

    internal void Remember()
    {
        Controls.Add(new CheckBox { Text = "Remember my Steam login for this Windows user",
            Font = emphasis, Bounds = new Rectangle(24, Next, 456, 28) });
        Hint("Only on a trusted PC. Forget this login in Settings › Accounts and network.", Next + 30, 40);
    }

    internal void Finish(int top, string? action = null, bool forget = false)
    {
        ClientSize = new Size(Wide, top + 56);
        Button Add(string text, DialogResult result, int left, int width) {
            var button = new ActionButton(result == DialogResult.OK) {
                Text = text, Font = emphasis, DialogResult = result, Bounds = new Rectangle(left, top, width, 36)
            };
            Controls.Add(button);
            return button;
        }
        if (forget) Add("Forget login", DialogResult.Retry, 24, 126);
        var cancel = Add("Cancel", DialogResult.Cancel, action == null ? 386 : 232, 94);
        if (action != null) Add(action, DialogResult.OK, 336, 144);
        CancelButton = cancel;
        ActiveControl = cancel;
        ResumeLayout(true);
    }

    protected override void Dispose(bool disposing)
    {
        base.Dispose(disposing);
        if (disposing) { heading.Dispose(); body.Dispose(); emphasis.Dispose(); small.Dispose(); }
    }

    sealed class ActionButton(bool primary) : Button
    {
        protected override void OnPaint(PaintEventArgs e)
        {
            if (SystemInformation.HighContrast) { base.OnPaint(e); return; }
            var g = e.Graphics;
            g.Clear(Parent!.BackColor);
            g.SmoothingMode = SmoothingMode.AntiAlias;
            var rect = Rectangle.Inflate(ClientRectangle, -1, -1);
            int radius = LogicalToDeviceUnits(7);
            var corner = new Size(radius, radius);
            bool hot = ClientRectangle.Contains(PointToClient(Cursor.Position));
            using var fill = new SolidBrush(primary ? hot ? Color.FromArgb(67, 53, 211) : Accent :
                hot ? Color.FromArgb(244, 243, 255) : Color.White);
            using var pen = new Pen(primary || Focused ? Accent : Color.FromArgb(213, 213, 222));
            g.FillRoundedRectangle(fill, rect, corner);
            g.DrawRoundedRectangle(pen, rect, corner);
            TextRenderer.DrawText(g, Text, Font, rect, primary ? Color.White : Ink,
                TextFormatFlags.HorizontalCenter | TextFormatFlags.VerticalCenter | TextFormatFlags.NoPrefix);
            if (Focused && ShowFocusCues) ControlPaint.DrawFocusRectangle(g, Rectangle.Inflate(rect, -4, -4));
        }
    }
}
#endif