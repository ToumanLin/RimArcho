#if WINDOWS
using System.Runtime.InteropServices;
using Microsoft.Win32.SafeHandles;

// Hold each ancestor without delete sharing before descending into it. This
// prevents a rename/junction swap between planning and the last File.Move.
sealed class GameDirectories : IDisposable
{
    const uint TraverseAndReadAttributes = 0x20 | 0x80;
    const uint BackupSemantics = 0x02000000, OpenReparsePoint = 0x00200000;
    readonly Dictionary<string, SafeFileHandle> held = new(StringComparer.OrdinalIgnoreCase);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, ExactSpelling = true, SetLastError = true)]
    static extern SafeFileHandle CreateFileW(string path, uint access, FileShare share,
        IntPtr security, FileMode mode, uint flags, IntPtr template);

    internal void Pin(string path)
    {
        if (held.ContainsKey(path) || Path.GetDirectoryName(path) is not { } parent) return;
        Pin(parent);
        Directory.CreateDirectory(path);
        var handle = CreateFileW(@"\\?\" + path, TraverseAndReadAttributes, FileShare.ReadWrite,
            IntPtr.Zero, FileMode.Open, BackupSemantics | OpenReparsePoint, IntPtr.Zero);
        if (handle.IsInvalid) throw new IOException("Cannot hold game directory", Marshal.GetHRForLastWin32Error());
        held.Add(path, handle);
        const FileAttributes mask = FileAttributes.Directory | FileAttributes.ReparsePoint;
        if ((File.GetAttributes(handle) & mask) != FileAttributes.Directory) throw new InvalidDataException();
    }

    public void Dispose()
    {
        foreach (var handle in held.Values) handle.Dispose();
    }
}
#endif
