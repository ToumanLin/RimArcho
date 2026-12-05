package dotnet

// API references (05 §5.3 "Missing game API"): the types and members an assembly takes from
// other assemblies, with signatures exact enough to compare with their definitions the way
// Mono binds them, and the definitions an assembly offers in return. A Mod compiled against
// one game version and run on another throws TypeLoadException or MissingMethodException
// (MissingFieldException) when a reference no longer binds.

import (
	"sort"
	"strconv"
	"strings"
)

// APIRef is one type or member reference into another assembly.
type APIRef struct {
	Kind  byte   // 'T' type, 'M' method, 'F' field
	Scope string // the assembly the reference names (AssemblyRef name)
	Owner string // full type name, '+' for nested types: the type itself for 'T'
	Name  string // member name ("" for 'T')
	Sig   string // member signature key (SigKey form); "" for 'T'
	Text  string // Owner::Name(Types) for display
	Row   uint32 `json:"-"` // TypeRef or MemberRef row
}

// APIRefs lists the type references and member references of this assembly that leave it:
// TypeRefs whose scope is an AssemblyRef (nested ones through their enclosing type), and
// MemberRefs on such a TypeRef or on a generic instance of one. Array methods, global
// functions and vararg call sites are left out (the runtime makes or binds them otherwise).
func (a *Assembly) APIRefs() []APIRef {
	var out []APIRef
	for r := uint32(1); int(r) <= len(a.typeRefs); r++ {
		if sc := a.typeRefScope(r); sc != "" {
			out = append(out, APIRef{Kind: 'T', Scope: sc, Owner: a.typeRefName(r), Text: a.typeRefName(r), Row: r})
		}
	}
	for r := uint32(1); int(r) <= len(a.members); r++ {
		mr := a.members[r-1]
		var owner, scope string
		switch mr.Class & 7 {
		case 1: // TypeRef
			owner, scope = a.typeRefName(mr.Class>>3), a.typeRefScope(mr.Class>>3)
		case 4: // TypeSpec: a generic instance binds in its generic definition
			owner, scope = a.genericDef(mr.Class >> 3)
		}
		if scope == "" || owner == "" {
			continue
		}
		name := a.str(mr.Name)
		sig := a.blobAt(mr.Signature)
		d := APIRef{Kind: 'M', Scope: scope, Owner: owner, Name: name, Row: r}
		if len(sig) > 0 && sig[0] == 0x06 {
			d.Kind = 'F'
			d.Sig = a.fieldSigKey(sig)
			d.Text = owner + "::" + name
		} else {
			d.Sig = a.methodSigKey(sig)
			m, _ := a.Member(0x0A<<24 | r)
			d.Text = owner + "::" + name + "(" + strings.Join(m.Types, ", ") + ")"
		}
		out = append(out, d)
	}
	return out
}

// genericDef is the generic type definition of a TypeSpec holding a generic instance of a
// TypeRef, with that TypeRef's scope; "" otherwise.
func (a *Assembly) genericDef(row uint32) (string, string) {
	if row == 0 || int(row) > len(a.typeSpecs) {
		return "", ""
	}
	r := &reader{b: a.blobAt(a.typeSpecs[row-1].Signature)}
	if r.u8() != 0x15 {
		return "", ""
	}
	r.u8() // CLASS / VALUETYPE
	c := r.compressed()
	if r.err != nil || c&3 != 1 {
		return "", ""
	}
	return a.typeRefName(c >> 2), a.typeRefScope(c >> 2)
}

// methodSigKey is the comparable form of a MethodDefSig or MethodRefSig: instance or static,
// generic parameter count, return type and parameter types. Custom modifiers are left out.
func (a *Assembly) methodSigKey(sig []byte) string {
	r := &reader{b: sig}
	cc := r.u8()
	var sb strings.Builder
	if cc&0x20 != 0 {
		sb.WriteString("i")
	} else {
		sb.WriteString("s")
	}
	if cc&0x10 != 0 {
		sb.WriteString("`" + strconv.Itoa(int(r.compressed())))
	}
	n := int(r.compressed())
	ret := a.sigKey(r, 0)
	sb.WriteByte('(')
	for i := 0; i < n && r.err == nil; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		if r.left() > 0 && r.b[r.p] == 0x41 { // SENTINEL: vararg part
			break
		}
		sb.WriteString(a.sigKey(r, 0))
	}
	sb.WriteString(")" + ret)
	if r.err != nil {
		return "?"
	}
	return sb.String()
}

func (a *Assembly) fieldSigKey(sig []byte) string {
	r := &reader{b: sig}
	r.u8() // FIELD
	k := a.sigKey(r, 0)
	if r.err != nil {
		return "?"
	}
	return k
}

// sigKey reads one type in a signature: full names without assemblies, generic arguments
// in <>, !n and !!n for type and method parameters, modifiers dropped.
func (a *Assembly) sigKey(r *reader, depth int) string {
	if depth > 32 {
		r.err = errDeep
		return "?"
	}
	e := r.u8()
	if n, ok := primNames[e]; ok {
		return n
	}
	switch e {
	case 0x01:
		return "System.Void"
	case 0x16:
		return "System.TypedReference"
	case 0x1f, 0x20: // custom modifiers
		r.compressed()
		return a.sigKey(r, depth+1)
	case 0x45: // pinned
		return a.sigKey(r, depth+1)
	case 0x13:
		return "!" + strconv.Itoa(int(r.compressed()))
	case 0x1e:
		return "!!" + strconv.Itoa(int(r.compressed()))
	case 0x11, 0x12:
		return a.sigTypeRef(r.compressed(), depth)
	case 0x1d:
		return a.sigKey(r, depth+1) + "[]"
	case 0x0f:
		return a.sigKey(r, depth+1) + "*"
	case 0x10:
		return a.sigKey(r, depth+1) + "&"
	case 0x14:
		el := a.sigKey(r, depth+1)
		rank := r.compressed()
		for i, n := 0, int(r.compressed()); i < n && r.err == nil; i++ {
			r.compressed()
		}
		for i, n := 0, int(r.compressed()); i < n && r.err == nil; i++ {
			r.compressed()
		}
		return el + "[" + strings.Repeat(",", int(rank)-1) + "]"
	case 0x15:
		r.u8()
		name := a.sigTypeRef(r.compressed(), depth)
		n := int(r.compressed())
		args := make([]string, 0, n)
		for i := 0; i < n && r.err == nil; i++ {
			args = append(args, a.sigKey(r, depth+1))
		}
		return name + "<" + strings.Join(args, ",") + ">"
	case 0x1b: // function pointer: a method signature
		cc := r.u8()
		if cc&0x10 != 0 {
			r.compressed()
		}
		n := int(r.compressed())
		var ps []string
		for i := 0; i <= n && r.err == nil; i++ {
			ps = append(ps, a.sigKey(r, depth+1))
		}
		return "fnptr(" + strings.Join(ps, ",") + ")"
	}
	if r.err == nil {
		r.err = errDeep
	}
	return "?"
}

// sigTypeRef names a TypeDefOrRef coded index in a signature (a TypeSpec by its contents).
func (a *Assembly) sigTypeRef(c uint32, depth int) string {
	if c&3 == 2 {
		row := c >> 2
		if row == 0 || int(row) > len(a.typeSpecs) {
			return "?"
		}
		return a.sigKey(&reader{b: a.blobAt(a.typeSpecs[row-1].Signature)}, depth+1)
	}
	return a.typeDefOrRef(c)
}

type sigErr string

func (e sigErr) Error() string { return string(e) }

const errDeep = sigErr("signature not decoded")

// APIType is what an assembly defines under one type name, for binding references to it.
type APIType struct {
	Row uint32
	// Members holds "M:name|sig" and "F:name|sig" keys of the type's own methods and fields;
	// Names the member names alone.
	Members map[string]bool
	Names   map[string]bool
	// Lax holds APILaxKey of each member: what a runtime that binds by name and arity
	// (WaylithClr.LaxMemberSignatures) accepts
	Lax map[string]bool
	// Base is the base type's full name and the assembly it is in ("" for this one);
	// BaseGeneric: the base is a generic instance, so inherited signatures are written in
	// its parameters and only names compare.
	Base, BaseScope string
	BaseGeneric     bool
	Interface       bool
}

// APIKey is the key of a member in APIType.Members.
func APIKey(kind byte, name, sig string) string { return string(kind) + ":" + name + "|" + sig }

// APILaxKey is a member's key without its types: a field by name, a method by name,
// instance or static, generic arity and parameter count.
func APILaxKey(kind byte, name, sig string) string {
	if kind != 'M' {
		return string(kind) + ":" + name
	}
	open := strings.IndexByte(sig, '(')
	if open < 0 {
		return "M:" + name + "|" + sig
	}
	n, depth := 0, 0
	for i := open + 1; i < len(sig); i++ {
		switch sig[i] {
		case '<', '(', '[':
			depth++
		case '>', ']':
			depth--
		case ')':
			if depth == 0 {
				if i > open+1 {
					n++
				}
				return "M:" + name + "|" + sig[:open] + "/" + strconv.Itoa(n)
			}
			depth--
		case ',':
			if depth == 0 {
				n++
			}
		}
	}
	return "M:" + name + "|" + sig
}

// APIType returns what this assembly defines as type name, nil when it does not.
func (a *Assembly) APIType(name string) *APIType {
	row := a.TypeRow(name)
	if row == 0 {
		return nil
	}
	t := &APIType{Row: row, Members: map[string]bool{}, Names: map[string]bool{}, Lax: map[string]bool{}}
	td := a.typeDefs[row-1]
	t.Interface = td.Flags&0x20 != 0
	if ext := td.Extends; ext != 0 {
		switch ext & 3 {
		case 0:
			t.Base = a.typeDefName(ext >> 2)
		case 1:
			t.Base, t.BaseScope = a.typeRefName(ext>>2), a.typeRefScope(ext>>2)
		case 2:
			t.Base, t.BaseScope = a.specBase(ext >> 2)
			t.BaseGeneric = true
		}
	}
	for _, m := range a.Methods(row) {
		n := a.str(a.methods[m.Row-1].Name)
		sig := a.methodSigKey(a.blobAt(a.methods[m.Row-1].Signature))
		t.Members[APIKey('M', n, sig)] = true
		t.Lax[APILaxKey('M', n, sig)] = true
		t.Names[n] = true
	}
	s := a.ilData()
	for i, f := range a.fields {
		if s.fieldOwner[i] == row {
			n := a.str(f.Name)
			t.Members[APIKey('F', n, a.fieldSigKey(a.blobAt(f.Signature)))] = true
			t.Lax[APILaxKey('F', n, "")] = true
			t.Names[n] = true
		}
	}
	return t
}

// specBase is the generic definition of a base type given as a TypeSpec, defined here or
// referenced ("" scope for this assembly).
func (a *Assembly) specBase(row uint32) (string, string) {
	if row == 0 || int(row) > len(a.typeSpecs) {
		return "", ""
	}
	r := &reader{b: a.blobAt(a.typeSpecs[row-1].Signature)}
	if r.u8() != 0x15 {
		return "", ""
	}
	r.u8()
	c := r.compressed()
	switch c & 3 {
	case 0:
		return a.typeDefName(c >> 2), ""
	case 1:
		return a.typeRefName(c >> 2), a.typeRefScope(c >> 2)
	}
	return "", ""
}

// Forwards maps the type names this assembly forwards to the assembly that defines them
// (ExportedType rows whose implementation is an AssemblyRef; nested ones through their
// enclosing type).
func (a *Assembly) Forwards() map[string]string {
	if a.ext.forwards != nil {
		return a.ext.forwards
	}
	out := map[string]string{}
	rows := a.ext.exported
	var name func(i uint32, d int) (string, string)
	name = func(i uint32, d int) (string, string) {
		if i == 0 || int(i) > len(rows) || d > 8 {
			return "", ""
		}
		e := rows[i-1]
		n := a.str(e.TypeName)
		switch e.Implementation & 3 {
		case 1:
			if ns := a.str(e.TypeNamespace); ns != "" {
				n = ns + "." + n
			}
			ar := e.Implementation >> 2
			if ar == 0 || int(ar) > len(a.ext.asmRefs) {
				return "", ""
			}
			return n, a.str(a.ext.asmRefs[ar-1].Name)
		case 2:
			p, to := name(e.Implementation>>2, d+1)
			if p == "" {
				return "", ""
			}
			return p + "+" + n, to
		}
		return "", ""
	}
	for i := range rows {
		if n, to := name(uint32(i+1), 0); n != "" && to != "" {
			out[n] = to
		}
	}
	a.ext.forwards = out
	return out
}

// AssemblyName is the assembly's own name ("" for a module without an Assembly row).
func (a *Assembly) AssemblyName() string { return a.Identity().Name }

// RefUsers names up to max methods (Type.Method) whose bodies use each MemberRef or TypeRef
// row asked for, by row; tokens kinds: 0x0A MemberRef, 0x01 TypeRef.
func (a *Assembly) RefUsers(kind byte, rows map[uint32]bool, max int) map[uint32][]string {
	out := map[uint32][]string{}
	if len(rows) == 0 {
		return out
	}
	seen := map[uint32]map[string]bool{}
	for row := uint32(1); int(row) <= len(a.methods); row++ {
		for _, in := range a.MethodIL(row) {
			if !tokenOperand(in.Op) || byte(uint32(in.Arg)>>24) != kind {
				continue
			}
			r := uint32(in.Arg) & 0xFFFFFF
			if !rows[r] {
				continue
			}
			label := a.typeDefName(a.ilData().methOwner[row-1]) + "." + a.str(a.methods[row-1].Name)
			if seen[r] == nil {
				seen[r] = map[string]bool{}
			}
			if !seen[r][label] && len(out[r]) < max {
				seen[r][label] = true
				out[r] = append(out[r], label)
			}
		}
	}
	for _, v := range out {
		sort.Strings(v)
	}
	return out
}
