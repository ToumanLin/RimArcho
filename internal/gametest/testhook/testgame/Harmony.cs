// Stands in for Harmony: it changes no method and keeps the postfix, which the game then calls.
using System.Reflection;
namespace HarmonyLib
{
    public class HarmonyMethod { public readonly MethodInfo Method; public HarmonyMethod(MethodInfo m) { Method = m; } }
    public class Harmony
    {
        public static MethodInfo Postfix;
        public Harmony(string id) { }
        public MethodInfo Patch(MethodBase original, HarmonyMethod prefix, HarmonyMethod postfix, HarmonyMethod transpiler, HarmonyMethod finalizer)
        {
            if (postfix != null)
                Postfix = postfix.Method;
            return (MethodInfo)original;
        }
    }
}
