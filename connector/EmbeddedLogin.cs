#if WINDOWS
using QRCoder;

internal static class EmbeddedLogin
{
    internal static async Task<PlayerApproval.Choice> Ask(string purpose, string account, bool setup,
        bool hasStore, TextReader input, Action<object> emit, CancellationToken token)
    {
        bool fresh = account.Length == 0 && !setup;
        bool canRemember = hasStore && (fresh || setup);
        emit(new { stage = "approval", purpose, account, setup, canRemember });
        // Console.In may read synchronously even with ReadLineAsync. On timeout
        // the account operation exits the process; no later request shares stdin.
        var reply = await Task.Run(input.ReadLine, token).WaitAsync(token);
        return reply switch {
            "once" when fresh => PlayerApproval.Choice.Once,
            "remember" when canRemember => PlayerApproval.Choice.Remember,
            "saved" when !setup && !fresh && hasStore => PlayerApproval.Choice.Saved,
            "forget" when !setup && !fresh && hasStore => PlayerApproval.Choice.Forget,
            "cancel" => throw new OperationCanceledException(),
            _ => throw new OperationCanceledException()
        };
    }

    internal sealed class Qr(Action<object> emit) : IDisposable
    {
        // A pending Steam poll can finish after WaitAsync times out.
        readonly Lock gate = new();
        string? last;
        bool ended;

        internal void Refresh(string challenge)
        {
            lock (gate) {
                if (ended || challenge == last) return;
                using var data = QRCodeGenerator.GenerateQrCode(challenge, QRCodeGenerator.ECCLevel.M);
                using var code = new PngByteQRCode(data);
                emit(new { stage = "qr", image = Convert.ToBase64String(code.GetGraphic(6)) });
                last = challenge;
            }
        }

        public void Dispose()
        {
            lock (gate) {
                if (ended) return;
                ended = true;
                emit(new { stage = "qr-end" });
            }
        }
    }
}
#endif
