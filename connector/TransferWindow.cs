// Per batch, never above the memory-derived cap. Reduce the window by
// withholding permits as workers return, never by blocking a finishing worker.
internal sealed class TransferWindow(int cap) : IDisposable
{
    readonly SemaphoreSlim slots = new(cap, cap);
    readonly int capacity = cap;
    int ceiling = cap;
    internal void Clamp(int width)
    {
        lock (slots)
        {
            ceiling = Math.Min(ceiling, width);
            Limit = Math.Min(Limit, ceiling);
            while (held < capacity - Limit && slots.Wait(0)) held++;
        }
    }
    int held, completed, slow, retries;
    internal int Limit { get; private set; } = cap;

    internal void Retry() => Interlocked.Increment(ref retries);
    internal Task Enter(CancellationToken token) => slots.WaitAsync(token);

    internal void Leave(long writeMs)
    {
        lock (slots)
        {
            if (writeMs >= 80) slow++;
            if (++completed >= 64)
            {
                int errors = Interlocked.Exchange(ref retries, 0);
                if (errors >= 4 || slow >= 8) Limit = Math.Max(4, Limit / 2);
                else if (errors == 0 && slow < 2) Limit = Math.Min(ceiling, Limit + 2);
                completed = slow = 0;
            }
            int target = capacity - Limit;
            if (held < target) { held++; return; }
            slots.Release(1 + held - target);
            held = target;
        }
    }
    public void Dispose() => slots.Dispose();
}
