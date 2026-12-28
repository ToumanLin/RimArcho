package xdoc

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// quickCases are files whose reading is easy to get wrong; quick says whether parseQuick
// answers for them itself.
var quickCases = []struct {
	xml   string
	quick bool
}{
	{"", true},
	{"<Defs/>", true},
	{"<?xml version=\"1.0\" encoding=\"utf-8\"?>\r\n<Defs>\r\n\t<ThingDef ParentName=\"A\" Name='B'>\r\n<label>a  b</label></ThingDef>\r\n</Defs>\r\n", true},
	{"<?xml version=\"1.0\" encoding=\"utf-16\" standalone=\"yes\"?>\n<Defs><a/></Defs>", true},
	{"<?xml version='1.0'?><Defs/>", false},
	{"<?xml version=\"1.1\"?><Defs/>", false},
	{"<?xml?><Defs/>", false},
	{" <?xml version=\"1.0\"?><Defs/>", false},
	{"<Defs><a>x<!-- c\nc -->y\n</a><!----></Defs>", true},
	{"<Defs><a>\n<!-- c -->\n  y</a></Defs>", true},
	{"<Defs><a><!-- a -- b --></a></Defs>", false},
	{"<Defs><a><!-- a ---></a></Defs>", false},
	{"<Defs><!-- <a> & ]]> --></Defs>", true},
	{"<Defs><a>x<![CDATA[<b> & ]] \r\n]]]>z</a></Defs>", true},
	{"<Defs><a><![CDATA[]]></a></Defs>", false},
	{"<Defs><a>&lt;b&gt; &amp;&quot;&apos;&#65;&#x4e2D;&#xA;</a><b c=\"&lt;&#10;\"/></Defs>", true},
	{"<Defs><a>&#0;</a></Defs>", false},
	{"<Defs><a>&#xD800;</a></Defs>", false},
	{"<Defs><a>&#+5;</a></Defs>", false},
	{"<Defs><a>&#x;</a></Defs>", false},
	{"<Defs><a>&nbsp;</a></Defs>", false},
	{"<Defs><a>& b</a></Defs>", false},
	{"<Defs><a>x ]]> y</a></Defs>", false},
	{"<Defs><a b=\"]]\"/></Defs>", true},
	{"<Defs><a b=\"<\"/></Defs>", false},
	{"<Defs><a b=c/></Defs>", false},
	{"<Defs><a b/></Defs>", false},
	{"<Defs><a b=\"1\"c=\"2\" b = '3'\n/></Defs >", true},
	{"<Defs xmlns=\"x\"><a/></Defs>", false},
	{"<Defs xmlns:p=\"x\"><p:a p:b=\"1\"/></Defs>", false},
	{"<Defs><\u540d\u5b57>\u503c</\u540d\u5b57></Defs>", false},
	{"<Defs><a>\u4e2d\u6587 😀\u00a0</a><b>\u00a0\u3000</b></Defs>", true},
	{"<Defs><a>\xff</a></Defs>", false},
	{"<Defs><a>\x01</a></Defs>", false},
	{"<Defs><a>\uffff</a></Defs>", false},
	{"<Defs><a></b></Defs>", false},
	{"<Defs><a>", false},
	{"<Defs></Defs><Defs></Defs>", true},
	{"<Defs></Defs>junk", false},
	{"</Defs>", false},
	{"<Defs><1a/></Defs>", false},
	{"<Defs><a-b.c_1/>\r\n</Defs>", true},
	{"<Defs>\r\r\n<a>x\ry</a></Defs>", false},
	{"<!DOCTYPE x><Defs/>", false},
	{"<Defs><?pi x?></Defs>", false},
	{"\ufeff<Defs/>", true}, // the BOM goes before either parser
	{"<", false},
	{"<a", false},
	{"<a/", false},
	{"<a b='", false},
}

// samePlain compares the two parsers on one file; it reports whether parseQuick answered.
func samePlain(t *testing.T, src string) bool {
	t.Helper()
	b := []byte(strings.TrimPrefix(src, "\ufeff"))
	quick, ok := parseQuick(b)
	if !ok {
		return false
	}
	full, err := parseFull(b)
	if err != nil {
		t.Fatalf("%q: parseQuick accepts what encoding/xml refuses: %v", src, err)
	}
	if len(quick) != len(full) {
		t.Fatalf("%q: %d events, want %d\n%v\n%v", src, len(quick), len(full), quick, full)
	}
	for i := range full {
		q, f := quick[i], full[i]
		if len(q.Attrs) == 0 && len(f.Attrs) == 0 {
			q.Attrs, f.Attrs = nil, nil
		}
		if !reflect.DeepEqual(q, f) {
			t.Fatalf("%q: event %d is %+v, want %+v", src, i, q, f)
		}
	}
	return true
}

// 18 §2: a check reads the usual Def and patch files without encoding/xml, which took 44 %
// of a repeated check's processor time, and gets the same events (names, attributes, text,
// lines) from them; what is unusual or malformed is encoding/xml's to read and to refuse.
func TestRule18QuickParserReadsTheSameEvents(t *testing.T) {
	for _, c := range quickCases {
		if got := samePlain(t, c.xml); got != c.quick {
			t.Errorf("%q: read by parseQuick: %v, want %v", c.xml, got, c.quick)
		}
	}
	// a usual file does not fall back unnoticed
	if !samePlain(t, benchFile(40)) {
		t.Error("the benchmark's Def file went to encoding/xml")
	}
}

func FuzzParseQuick(f *testing.F) {
	for _, c := range quickCases {
		f.Add(c.xml)
	}
	f.Fuzz(func(t *testing.T, s string) { samePlain(t, s) })
}

func benchFile(n int) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\r\n<Defs>\r\n")
	for i := range n {
		fmt.Fprintf(&b, "\t<!-- %d -->\r\n\t<ThingDef ParentName=\"Base\">\r\n\t\t<defName>Thing_%d</defName>\r\n\t\t<label>thing &amp; %d</label>\r\n\t\t<statBases>\r\n\t\t\t<Mass>%d</Mass>\r\n\t\t\t<Beauty>1</Beauty>\r\n\t\t</statBases>\r\n\t\t<comps>\r\n\t\t\t<li Class=\"CompProperties_X\"/>\r\n\t\t</comps>\r\n\t</ThingDef>\r\n", i, i, i, i)
	}
	b.WriteString("</Defs>\r\n")
	return b.String()
}

func BenchmarkParse(b *testing.B) {
	src := []byte(benchFile(40))
	for name, parse := range map[string]func([]byte){
		"quick": func(s []byte) { parseQuick(s) },
		"full":  func(s []byte) { _, _ = parseFull(s) },
	} {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for b.Loop() {
				parse(src)
			}
		})
	}
}
