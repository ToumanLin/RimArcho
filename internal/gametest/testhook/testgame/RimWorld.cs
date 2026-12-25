// A game with the parts of 1.7 the test hook relies on: it loads the Mod named by its argument
// as the game does, calls it, and runs one frame.
using System;
using System.Reflection;
using System.Threading;
namespace RimWorldWaylith
{
    public static class Program
    {
        public static void Main(string[] args)
        {
            Type mod = Assembly.LoadFrom(args[0]).GetType("TestMod");
            foreach (string call in new[] { "AskGame", "AskGame", "AskOwn", "AskOther" })
            {
                try { mod.GetMethod(call).Invoke(null, null); Console.WriteLine(call + ": ok"); }
                catch (TargetInvocationException e) { Console.WriteLine(call + ": " + e.InnerException.GetType().Name + ": " + e.InnerException.Message); }
            }
            Thread.Sleep(600); // the hook looks at least every half second
            Assembly harmony = Assembly.LoadFrom(args[1]);
            ((MethodInfo)harmony.GetType("HarmonyLib.Harmony").GetField("Postfix").GetValue(null)).Invoke(null, null);
        }
    }
}
