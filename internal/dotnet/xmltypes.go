package dotnet

// Types as the game's XML loader sees them (05 §5.2 "Broken references"): for each class its
// instance fields with their types and [LoadAlias] names, its base, and what its
// LoadDataFromXmlCustom does with the element's own name. The loader finds a field by name
// through the base types, public or not (XmlToObjectUtils.DoFieldSearch).

import (
	"bytes"
	"strings"
	"unicode"
)

// XMLType is one class, struct or enum of an assembly.
type XMLType struct {
	Name string // full name, '+' for nested types
	Base string // the base type as SigKey writes it, generic arguments in <>
	// Enum, Abstract: as declared (an interface is abstract)
	Enum     bool
	Abstract bool
	Fields   []XMLField
	// Ignored: the element names its [IgnoreSavedElement] attributes let pass
	Ignored []string
	// Custom: it declares LoadDataFromXmlCustom, and CustomRefs are the fields that method
	// fills with the Def named like the element (<Steel>5</Steel> in a costList)
	Custom     bool
	CustomRefs []string
	// Elements: it hands the element to XmlHelper.ParseElements with these field names: the
	// field of the element's own name, and the one of a lone text ("" none)
	Elements []string
}

// XMLField is one instance field.
type XMLField struct {
	Name  string
	Type  string // as SigKey writes it
	Alias []string
}

const customLoader = "LoadDataFromXmlCustom"

// XMLCode is what the check takes from one DLL. Encode keeps it small and DecodeXMLCode
// cheap: a check has tens of thousands of classes and looks at a few hundred.
type XMLCode struct {
	Name string // the assembly's name
	// Loads: it loads assemblies from bytes (Assembly.Load(byte[])), so classes can be there
	// that no DLL of the Mod shows
	Loads bool
	// Renames: it has to do with the game's BackCompatibility, where Mods give a class that
	// is gone its new name
	Renames bool
	// Parts are its strings that look like the fixed part of a Def's name ("Numbers_")
	Parts []string
	Types []XMLType
}

// XMLCode reads a's XMLCode.
func (a *Assembly) XMLCode() *XMLCode {
	c := &XMLCode{Name: a.AssemblyName(), Types: a.XMLTypes()}
	for _, s := range a.UserStrings() {
		if len(s) > 2 && len(s) <= 40 && (s[0] == '_' || s[len(s)-1] == '_') && !strings.ContainsFunc(s, notNameRune) {
			c.Parts = append(c.Parts, s)
		}
	}
	const compat = "Verse.BackCompatibility"
	c.Renames = bytes.Contains(a.blob, []byte(compat)) // a [HarmonyPatch(typeof(…))]
	for r := uint32(1); int(r) <= len(a.typeRefs) && !c.Renames; r++ {
		c.Renames = strings.HasPrefix(a.typeRefName(r), compat)
	}
	for i, m := range a.members {
		n := a.str(m.Name)
		if n != "Load" && n != "LoadFromStream" {
			continue
		}
		r, _ := a.Member(0x0A<<24 | uint32(i+1))
		if r.Owner == "System.Runtime.Loader.AssemblyLoadContext" && n == "LoadFromStream" ||
			n == "Load" && (r.Owner == "System.Reflection.Assembly" || r.Owner == "System.AppDomain") && strings.Contains(a.methodSigKey(a.blobAt(m.Signature)), "(System.Byte[]") {
			c.Loads = true
		}
	}
	return c
}

func notNameRune(c rune) bool {
	return !(c == '_' || c == '-' || unicode.IsLetter(c) || unicode.IsDigit(c))
}

// The separators of Encode: of a class's columns, of a list, of a field's parts.
const sepCol, sepItem, sepPart = "\x1f", "\x1e", "\x1d"

// Encode writes c as text: a line for the DLL, then one per class beginning with its name.
func (c *XMLCode) Encode() string {
	var b strings.Builder
	flag := func(on bool, s string) string {
		if on {
			return s
		}
		return ""
	}
	b.WriteString(c.Name + sepCol + flag(c.Loads, "l") + flag(c.Renames, "r") + sepCol + strings.Join(c.Parts, sepItem))
	for _, t := range c.Types {
		b.WriteString("\n" + t.Name + sepCol + t.Base + sepCol + flag(t.Enum, "e") + flag(t.Abstract, "a") + flag(t.Custom, "c") +
			sepCol + strings.Join(t.Ignored, sepItem) + sepCol + strings.Join(t.CustomRefs, sepItem) + sepCol + strings.Join(t.Elements, sepItem) + sepCol)
		for i, f := range t.Fields {
			if i > 0 {
				b.WriteString(sepItem)
			}
			b.WriteString(f.Name + sepPart + f.Type)
			for _, a := range f.Alias {
				b.WriteString(sepPart + a)
			}
		}
	}
	return b.String()
}

// DecodeXMLCode reads what Encode wrote, without the classes: each is a line for
// DecodeXMLType, its name before the first separator.
func DecodeXMLCode(s string) (c XMLCode, types []string) {
	lines := strings.Split(s, "\n")
	cols := strings.Split(lines[0], sepCol)
	if len(cols) != 3 {
		return c, nil
	}
	return XMLCode{Name: cols[0], Loads: strings.Contains(cols[1], "l"), Renames: strings.Contains(cols[1], "r"), Parts: items(cols[2])}, lines[1:]
}

// XMLTypeName is the class name of a line.
func XMLTypeName(line string) string {
	n, _, _ := strings.Cut(line, sepCol)
	return n
}

// DecodeXMLType reads one class.
func DecodeXMLType(line string) XMLType {
	cols := strings.Split(line, sepCol)
	t := XMLType{Name: cols[0]}
	if len(cols) != 7 {
		return t
	}
	t.Base = cols[1]
	t.Enum, t.Abstract, t.Custom = strings.Contains(cols[2], "e"), strings.Contains(cols[2], "a"), strings.Contains(cols[2], "c")
	t.Ignored, t.CustomRefs, t.Elements = items(cols[3]), items(cols[4]), items(cols[5])
	for _, f := range items(cols[6]) {
		ps := strings.Split(f, sepPart)
		if len(ps) < 2 {
			continue
		}
		t.Fields = append(t.Fields, XMLField{Name: ps[0], Type: ps[1], Alias: ps[2:]})
	}
	return t
}

func items(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, sepItem)
}

// XMLTypes lists the assembly's types for the XML check; compiler-made ones are left out.
func (a *Assembly) XMLTypes() []XMLType {
	s := a.ilData()
	custom := map[uint32]uint32{} // TypeDef row → its LoadDataFromXmlCustom
	for i, m := range a.methods {
		if int(m.Name) < len(a.strs) && bytes.HasPrefix(a.strs[m.Name:], []byte(customLoader+"\x00")) {
			custom[s.methOwner[i]] = uint32(i + 1)
		}
	}
	out := make([]XMLType, 0, len(a.typeDefs))
	at := make([]int, len(a.typeDefs)+1) // TypeDef row → its place in out, plus one
	for i, td := range a.typeDefs {
		row := uint32(i + 1)
		n := a.typeDefName(row)
		if n == "<Module>" || strings.ContainsRune(n, '<') {
			continue
		}
		t := XMLType{Name: n, Abstract: td.Flags&0x80 != 0}
		if td.Extends != 0 {
			t.Base = a.sigTypeRef(td.Extends, 0)
		}
		t.Enum = t.Base == "System.Enum"
		if t.Enum || t.Base == "System.MulticastDelegate" {
			out = append(out, t)
			continue
		}
		if m := custom[row]; m != 0 {
			t.Custom = true
			t.CustomRefs, t.Elements = a.customRefs(m)
		}
		out = append(out, t)
		at[row] = len(out)
	}
	aliases := a.fieldAliases()
	for i, f := range a.fields {
		k := at[s.fieldOwner[i]]
		if k == 0 || f.Flags&0x10 != 0 { // static
			continue
		}
		n := a.str(f.Name)
		if strings.HasPrefix(n, "<") {
			continue // an automatic property's field
		}
		out[k-1].Fields = append(out[k-1].Fields, XMLField{Name: n, Type: a.fieldSigKey(a.blobAt(f.Signature)), Alias: aliases[uint32(i+1)]})
	}
	for _, x := range a.AttributesOf(func(n string) bool { return n == "Verse.IgnoreSavedElementAttribute" }) {
		if x.ParentKind == ParentType && int(x.ParentRow) < len(at) && at[x.ParentRow] > 0 && len(x.Fixed) > 0 {
			t := &out[at[x.ParentRow]-1]
			t.Ignored = append(t.Ignored, x.Fixed[0].S)
		}
	}
	return out
}

// fieldAliases maps Field rows to their [LoadAlias] names.
func (a *Assembly) fieldAliases() map[uint32][]string {
	out := map[uint32][]string{}
	for _, ca := range a.attrs {
		if ca.Parent&31 != 1 { // HasCustomAttribute tag 1: Field
			continue
		}
		if typ, _ := a.ctorInfo(ca.Type); typ != "Verse.LoadAliasAttribute" {
			continue
		}
		r := &reader{b: a.blobAt(ca.Value)}
		if r.u16() != 1 {
			continue
		}
		if v := r.serString(); r.err == nil && v.S != "" {
			out[ca.Parent>>5] = append(out[ca.Parent>>5], v.S)
		}
	}
	return out
}

// customRefs are the fields a LoadDataFromXmlCustom method registers for the Def named like
// the element: RegisterObjectWantsCrossRef(this, "field", node or node.Name, …) that no
// branch comes before (a method that looks at the element first may take it another way).
// elements are the field names it gives XmlHelper.ParseElements, when it calls that first.
func (a *Assembly) customRefs(row uint32) (refs, elements []string) {
	branched := false
	names := map[int]bool{} // the calls of get_Name on the method's own node
	node := func(s Shape) bool {
		return s.Kind == ShParam && s.N == 0 || s.Kind == ShCall && names[s.Off]
	}
	a.eval(row, func(in Instr, st []Shape) {
		if in.Op == 0x6f && len(st) > 0 {
			m, _ := a.Member(uint32(in.Arg))
			if top := st[len(st)-1]; top.Kind == ShParam && top.N == 0 && m.Owner == "System.Xml.XmlNode" && m.Name == "get_Name" {
				names[in.Off] = true
			}
		}
		if in.Op != 0x28 {
			branched = branched || IsBranch(in.Op) || in.Op == 0x45
			return
		}
		m, _ := a.Member(uint32(in.Arg))
		if branched || len(st) < m.Params || m.Params < 3 {
			return
		}
		args := st[len(st)-m.Params:]
		switch {
		case args[0].Kind != ShThis:
		case m.Owner == "Verse.DirectXmlCrossRefLoader" && m.Name == "RegisterObjectWantsCrossRef" && args[1].Kind == ShString && node(args[2]):
			refs = append(refs, args[1].Text)
		case m.Owner == "Verse.XmlHelper" && m.Name == "ParseElements" && m.Params == 4 && args[1].Kind == ShParam && args[1].N == 0 && args[2].Kind == ShString:
			elements = []string{args[2].Text, args[3].Text}
		}
	})
	return refs, elements
}
