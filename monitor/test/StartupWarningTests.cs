using System;
using System.Collections.Generic;
using System.Collections.Immutable;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Reflection.Metadata;
using System.Reflection.PortableExecutable;

// 19 §2: Monitor writes no warning of its own at startup. In development mode the game warns of
// every class without [StaticConstructorOnStartup] that has a static field of a texture,
// material, shader, graphic, game object or property block, or an array of one
// (StaticConstructorOnStartupUtility.ReportProbablyMissingAttributes). The field types are read
// from the assembly's metadata, as the game's own types are not here to load.
static class StartupWarningTests
{
    static readonly HashSet<string> assets = new HashSet<string> { "Texture", "Texture2D", "Texture2DArray", "Texture3D", "Cubemap", "RenderTexture", "Material", "Shader", "GameObject", "MaterialPropertyBlock" };

    static bool Warned(string type)
    {
        string name = (type.EndsWith("[]") ? type.Substring(0, type.Length - 2) : type).Split('.').Last();
        return assets.Contains(name) || name.StartsWith("Graphic_") || name == "Graphic";
    }

    static List<string> Fields(string dll, out int seen)
    {
        var bad = new List<string>();
        seen = 0;
        using var pe = new PEReader(File.OpenRead(dll));
        var md = pe.GetMetadataReader();
        foreach (var h in md.TypeDefinitions)
        {
            var type = md.GetTypeDefinition(h);
            foreach (var fh in type.GetFields())
            {
                var f = md.GetFieldDefinition(fh);
                if ((f.Attributes & FieldAttributes.Static) == 0) continue;
                seen++;
                string of = f.DecodeSignature(new Names(), null);
                if (Warned(of)) bad.Add(md.GetString(type.Name) + "." + md.GetString(f.Name) + ": " + of);
            }
        }
        return bad;
    }

    internal static int Run()
    {
        int failed = 0;
        void Check(bool ok, string what) { if (ok) return; failed++; Console.WriteLine("FAIL startup warning: " + what); }
        Check(Warned("UnityEngine.Texture") && Warned("UnityEngine.Texture2D[]") && Warned("Verse.Graphic_Multi") && !Warned("object") && !Warned("UnityEngine.Rect"), "the types the game warns of");
        var bad = Fields(typeof(ArchoMonitor.SettingsWindow).Assembly.Location, out int seen);
        Check(seen > 50, "static fields read: " + seen);
        Check(bad.Count == 0, "the game would warn of " + string.Join(", ", bad));
        return failed;
    }

    // Names spells a field's type; only plain types and their arrays matter here.
    sealed class Names : ISignatureTypeProvider<string, object>
    {
        public string GetPrimitiveType(PrimitiveTypeCode code) => code.ToString().ToLowerInvariant();
        public string GetTypeFromReference(MetadataReader r, TypeReferenceHandle h, byte kind) { var t = r.GetTypeReference(h); return r.GetString(t.Namespace) + "." + r.GetString(t.Name); }
        public string GetTypeFromDefinition(MetadataReader r, TypeDefinitionHandle h, byte kind) { var t = r.GetTypeDefinition(h); return r.GetString(t.Namespace) + "." + r.GetString(t.Name); }
        public string GetTypeFromSpecification(MetadataReader r, object c, TypeSpecificationHandle h, byte kind) => "";
        public string GetSZArrayType(string of) => of + "[]";
        public string GetArrayType(string of, ArrayShape shape) => of + "[]";
        public string GetGenericInstantiation(string of, ImmutableArray<string> args) => of + "<>";
        public string GetByReferenceType(string of) => of;
        public string GetPointerType(string of) => of + "*";
        public string GetPinnedType(string of) => of;
        public string GetModifiedType(string modifier, string of, bool required) => of;
        public string GetFunctionPointerType(MethodSignature<string> s) => "";
        public string GetGenericMethodParameter(object c, int i) => "";
        public string GetGenericTypeParameter(object c, int i) => "";
    }
}
