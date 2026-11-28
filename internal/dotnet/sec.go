package dotnet

// Tables the Mod security scan reads (05 §5.7): platform invokes (ImplMap, ModuleRef), managed
// resources (ManifestResource and the CLR header's resource directory) and base types.

import (
	"encoding/binary"

	"github.com/saferwall/pe"
)

type secTables struct {
	implMap    []pe.ImplMapTableRow
	moduleRefs []pe.ModuleRefTableRow
	resources  []pe.ManifestResourceTableRow
	resRVA     uint32 // the CLR header's managed resource directory
	resSize    uint32
}

func (a *Assembly) readSec(f *pe.File) {
	a.sec.implMap = table[pe.ImplMapTableRow](f, pe.ImplMap)
	a.sec.moduleRefs = table[pe.ModuleRefTableRow](f, pe.ModuleRef)
	a.sec.resources = table[pe.ManifestResourceTableRow](f, pe.ManifestResource)
	a.sec.resRVA = f.CLR.CLRHeader.Resources.VirtualAddress
	a.sec.resSize = f.CLR.CLRHeader.Resources.Size
}

// PInvoke is one method imported from a native library ([DllImport]).
type PInvoke struct {
	Method uint32 // MethodDef row
	Module string // the library as written ("kernel32", "user32.dll")
	Name   string // the entry point
}

// PInvokes lists the assembly's platform invokes.
func (a *Assembly) PInvokes() []PInvoke {
	var out []PInvoke
	for _, r := range a.sec.implMap {
		// MemberForwarded: 1 tag bit, 0 = Field, 1 = MethodDef.
		if r.MemberForwarded&1 != 1 {
			continue
		}
		p := PInvoke{Method: r.MemberForwarded >> 1, Name: a.str(r.ImportName)}
		if i := int(r.ImportScope); i >= 1 && i <= len(a.sec.moduleRefs) {
			p.Module = a.str(a.sec.moduleRefs[i-1].Name)
		}
		if p.Name == "" {
			p.Name = a.MethodName(p.Method)
		}
		out = append(out, p)
	}
	return out
}

// Resource is one managed resource embedded in the assembly.
type Resource struct {
	Name string
	Data []byte // nil when it lives in another file or cannot be read
}

// Resources lists the embedded managed resources with their bytes (a view of the file read
// for IL, not a copy).
func (a *Assembly) Resources() []Resource {
	var out []Resource
	if len(a.sec.resources) == 0 {
		return nil
	}
	raw := a.ilData().raw
	base, ok := a.rvaOffset(a.sec.resRVA)
	for _, r := range a.sec.resources {
		res := Resource{Name: a.str(r.Name)}
		// Implementation 0: in this file, at Offset in the resource directory.
		if ok && r.Implementation == 0 && r.Offset+4 <= a.sec.resSize {
			p := base + int(r.Offset)
			if p >= 0 && p+4 <= len(raw) {
				n := int(binary.LittleEndian.Uint32(raw[p:]))
				if n >= 0 && p+4+n <= len(raw) && uint32(n) <= a.sec.resSize {
					res.Data = raw[p+4 : p+4+n]
				}
			}
		}
		out = append(out, res)
	}
	return out
}

// BaseType is the full name of TypeDef row's base type ("" for none or a generic instance).
func (a *Assembly) BaseType(row uint32) string {
	if row == 0 || int(row) > len(a.typeDefs) {
		return ""
	}
	ext := a.typeDefs[row-1].Extends
	if ext == 0 {
		return ""
	}
	if ext&3 == 2 { // TypeSpec: a generic base such as Window<T>
		return a.typeSpecName(ext >> 2)
	}
	return a.typeDefOrRef(ext)
}

// TypeDefRow is the TypeDef row of a full name when the type is defined here (0 if not).
func (a *Assembly) TypeDefRow(name string) uint32 { return a.TypeRow(name) }

// RawSize is the size of the file the assembly was read from (0 before IL is read).
func (a *Assembly) RawSize() int { return len(a.ilData().raw) }
