//go:build windows || cgo

package gui

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// libPage is a Mod library reply the size of the synthetic home: 1,354 rows of 5 copies,
// their omitempty lists nil (as most are), the lists the page always reads set.
func libPage() *view.LibPage {
	p := &view.LibPage{Lead: "x", Groups: []view.LibGroup{{Key: "source", Values: []view.LibChoice{{Filter: "source:local"}}}}}
	for i := range 1354 {
		r := view.LibRow{ID: fmt.Sprint(i), Ref: "pkg:a", Name: "Mod", Copies: 5}
		for j := range 5 {
			r.Insts = append(r.Insts, view.LibInstRow{ID: fmt.Sprint(i, j), Ref: "r", Label: "workshop"})
		}
		p.Rows = append(p.Rows, r)
	}
	return p
}

func BenchmarkReplyLibrary(b *testing.B) {
	p := libPage()
	b.Run("marshal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = json.Marshal(p)
		}
	})
	b.Run("reply", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = Reply(p)
		}
	})
	b.Run("replyJSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = ReplyJSON(p)
		}
	})
}
