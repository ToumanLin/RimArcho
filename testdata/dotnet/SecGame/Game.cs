// A stand-in for the game's types the security scan looks for (05 §5.7). Nothing here runs.
using System;
namespace Verse {
  public class Window { public virtual void DoWindowContents() { } }
  public class Dialog_MessageBox : Window {
    public Dialog_MessageBox(string text, string buttonAText = null, Action buttonAAction = null) { }
  }
  public class WindowStack { public void Add(Window w) { } }
  public class LetterStack { public void ReceiveLetter(string label, string text, object def) { } }
  public static class Find {
    public static LetterStack LetterStack => null;
    public static WindowStack WindowStack => null;
  }
  public static class GenFilePaths { public static string SaveDataFolderPath => ""; }
  public class ModContentPack { }
  public abstract class Mod { protected Mod(ModContentPack content) { } }
  [AttributeUsage(AttributeTargets.Class)] public class StaticConstructorOnStartup : Attribute { }
}
namespace UnityEngine {
  public static class Application { public static void OpenURL(string url) { } }
}
namespace UnityEngine.Networking {
  public class UnityWebRequest { public static UnityWebRequest Get(string url) => null; }
}
namespace Microsoft.Win32 {
  // netstandard2.0 has no registry: a stand-in with the name the scan looks for
  public static class Registry { public static void SetValue(string keyName, string valueName, object value) { } }
}
