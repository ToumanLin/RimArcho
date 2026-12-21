package machine

import "testing"

// GitHub #96: the PagingFiles setting's forms.
func TestParsePagingFiles(t *testing.T) {
	if p := parsePagingFiles([]string{`?:\pagefile.sys`}); !p.auto {
		t.Fatalf("automatic: %+v", p)
	}
	p := parsePagingFiles([]string{`c:\pagefile.sys 0 0`, `D:\pagefile.sys 1024 4096`, `E:\pagefile.sys`, ``})
	if m, ok := p.max("C"); !ok || m != 0 {
		t.Fatalf("C system managed: %d %v", m, ok)
	}
	if m, ok := p.max("D"); !ok || m != 4096<<20 {
		t.Fatalf("D maximum: %d %v", m, ok)
	}
	if m, ok := p.max("E"); !ok || m != 0 {
		t.Fatalf("E without sizes is system managed: %d %v", m, ok)
	}
	if _, ok := p.max("F"); ok {
		t.Fatal("F has no page file")
	}
	if d := pagefileDrive(`\??\C:\pagefile.sys`); d != "C" {
		t.Fatalf("drive %q", d)
	}
}
