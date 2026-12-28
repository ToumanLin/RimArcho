package xdoc

import (
	"testing"
	"unsafe"
)

// TestRule18DocumentNodeIs32Bytes: a node of the merged document is 32 bytes, as the document of
// a big list (six million nodes) is the most of what a check keeps in memory (18 §2). A text
// node keeps its text's place where an element keeps its name and attributes; neither shows
// through the other's accessors, also in a clone and after a merge of texts.
func TestRule18DocumentNodeIs32Bytes(t *testing.T) {
	if n := unsafe.Sizeof(node{}); n != 32 {
		t.Errorf("a node is %d bytes", n)
	}
	d := New(nil)
	el := d.NewElement("a")
	d.AppendChild(d.Root(), el)
	d.SetAttr(el, "k", "v")
	one, two := d.NewText("xx"), d.NewText("yyy")
	d.AppendChild(el, one)
	d.AppendChild(el, two)
	big := d.NewText(string(make([]byte, pageSize))) // kept outside the pages: its code has the top bit
	check := func(what string, d *Doc, el, text int32, want string) {
		t.Helper()
		if d.Name(el) != "a" || d.Text(el) != "" || len(d.Attrs(el)) != 1 {
			t.Errorf("%s: the element reads name %q, text %q, attributes %v", what, d.Name(el), d.Text(el), d.Attrs(el))
		}
		if v, _ := d.Attr(el, "k"); v != "v" {
			t.Errorf("%s: attribute %q", what, v)
		}
		if _, has := d.Attr(text, "k"); has || d.Attrs(text) != nil || d.Name(text) != "" || d.RemoveAttr(text, "k") {
			t.Errorf("%s: the text node has a name or attributes", what)
		}
		if d.Text(text) != want {
			t.Errorf("%s: text %q, want %q", what, d.Text(text), want)
		}
	}
	d.SetAttr(one, "k", "v") // a text node takes none
	check("built", d, el, one, "xx")
	if len(d.Text(big)) != pageSize {
		t.Error("the text of a page's size is lost")
	}
	d.Normalize(el)
	check("texts merged", d, el, one, "xxyyy")
	o := New(nil)
	c := o.Clone(d, el)
	check("cloned", o, c, o.FirstChild(c), "xxyyy")
}
