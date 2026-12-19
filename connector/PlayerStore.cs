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
            using var stream = File.Open(path, FileMode.Open, FileAccess.Read, FileShare.Read | FileShare.Delete);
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

    // Shared with Go's offline forget. Website sign-out clears the accounts
    // directory, so the stable lock file must be a sibling, not a child.
    FileStream Lock() => File.Open(Path.GetDirectoryName(path) + ".rsc-login.lock",
        FileMode.OpenOrCreate, FileAccess.ReadWrite, FileShare.None);

    static bool Same(PlayerCredentials? a, PlayerCredentials? b) =>
        a?.Account == b?.Account && a?.Refresh == b?.Refresh;

    internal Action? AfterLogin(PlayerCredentials value, bool remember, PlayerCredentials? previous)
    {
        if (!remember) return null;
        return () => {
            var bytes = JsonSerializer.SerializeToUtf8Bytes(value);
            byte[] blob;
            try { blob = ProtectedData.Protect(bytes, null, DataProtectionScope.CurrentUser); }
            finally { CryptographicOperations.ZeroMemory(bytes); }
            Directory.CreateDirectory(Path.GetDirectoryName(path)!);
            using var held = Lock();
            // Approval and scanning can take minutes. Never overwrite a newer
            // choice (including an explicit forget) made while they were open.
            if (!Same(Load(), previous)) throw new IOException();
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
        using var held = Lock();
        if (!Same(Load(), approved)) return false;
        File.Delete(path);
        return true;
    }
}
#endif
