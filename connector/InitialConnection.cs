// Only an unexpected disconnect BEFORE connecting is eligible. Never replay
// an authentication, entitlement request, user action or partial transfer.
// The SDK retains its list of working CMs and picks the next candidate.
internal sealed class InitialConnection(bool anonymousRead, CancellationTokenSource lifetime)
{
    readonly TaskCompletionSource<bool> first = new(TaskCreationOptions.RunContinuationsAsynchronously);
    readonly TaskCompletionSource ready = new(TaskCreationOptions.RunContinuationsAsynchronously);

    public void Connected()
    {
        first.TrySetResult(true);
        ready.TrySetResult();
    }

    public void Dropped(bool intentional)
    {
        if (anonymousRead && !intentional && !lifetime.IsCancellationRequested && first.TrySetResult(false))
            return;
        lifetime.Cancel();
    }

    public async Task Start(Action connect)
    {
        using var budget = CancellationTokenSource.CreateLinkedTokenSource(lifetime.Token);
        budget.CancelAfter(TimeSpan.FromSeconds(15));
        var ct = budget.Token;
        ct.ThrowIfCancellationRequested();
        connect();
        if (!await first.Task.WaitAsync(ct))
        {
            await Task.Delay(250, ct);
            ct.ThrowIfCancellationRequested();
            if (!ready.Task.IsCompleted)
                connect();
        }
        await ready.Task.WaitAsync(ct);
        ct.ThrowIfCancellationRequested();
    }

    internal static async Task Test()
    {
        foreach (var mode in new[] { "retry", "twice", "account", "closed", "cancel", "online" })
        {
            using var stop = new CancellationTokenSource();
            var cm = new InitialConnection(mode != "account", stop);
            int calls = 0;
            try
            {
                await cm.Start(() => {
                    if (++calls == 2 && mode == "retry" || mode == "online") cm.Connected();
                    else cm.Dropped(mode == "closed");
                    if (mode == "cancel") stop.Cancel();
                });
                if (mode is not ("retry" or "online")) throw new InvalidOperationException();
                cm.Dropped(false);
            }
            catch (OperationCanceledException) when (mode is not ("retry" or "online")) { }
            if (!stop.IsCancellationRequested || calls != (mode is "retry" or "twice" ? 2 : 1))
                throw new InvalidOperationException("initial connection retry boundary");
        }
    }
}
