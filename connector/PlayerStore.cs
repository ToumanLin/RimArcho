#if WINDOWS
using System.Security.Cryptography;
using System.Text.Json;

// Only the helper sees plaintext. Never use a record's generated ToString
// for credentials, or pass Steam/DPAPI exception text to the parent.
internal sealed class PlayerCredentials(string account, string refresh)
{
    public string Account { get; } = account;
    public string Refresh { get; } = refresh;
}

internal sealed class PlayerStore(string path)
{
    internal static PlayerStore? FromParent()
    {
        var file = Environment.GetEnvironmentVariable("RSC_LOGIN_FILE");
        return file != null && Path.IsPathFullyQualified(file) ? new(file) : null;
    }

    internal PlayerCredentials? Load()
    {
        try {
            using var stream = File.OpenRead(path);
            if (stream.Length is <= 0 or > 65536) return null;
            var blob = new byte[stream.Length];
            stream.ReadExactly(blob);
            var bytes = ProtectedData.Unprotect(blob, null, DataProtectionScope.CurrentUser);
            try {
                var value = JsonSerializer.Deserialize<PlayerCredentials>(bytes);
                return value is { Account.Length: > 0, Refresh.Length: > 0 } ? value : null;
            }
            finally { CryptographicOperations.ZeroMemory(bytes); }
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException or CryptographicException or JsonException) {
            return null;
        }
    }

    internal Action? AfterLogin(PlayerCredentials value, bool remember)
    {
        if (!remember) return null;
        return () => {
            var bytes = JsonSerializer.SerializeToUtf8Bytes(value);
            byte[] blob;
            try { blob = ProtectedData.Protect(bytes, null, DataProtectionScope.CurrentUser); }
            finally { CryptographicOperations.ZeroMemory(bytes); }
            Directory.CreateDirectory(Path.GetDirectoryName(path)!);
            var temp = path + "." + Guid.NewGuid().ToString("N");
            try {
                File.WriteAllBytes(temp, blob);
                File.Move(temp, path, true);
            }
            finally { File.Delete(temp); }
        };
    }

    internal bool ForgetMatching(PlayerCredentials approved)
    {
        var current = Load();
        if (current == null || current.Account != approved.Account || current.Refresh != approved.Refresh)
            return false;
        Forget();
        return true;
    }

    internal void Forget() => File.Delete(path);
}
#endif
