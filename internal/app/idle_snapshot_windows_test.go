package app

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 09 §4: only a complete negative table can skip the full game lookup.
func TestIdleSnapshotFallback(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("64-bit fast path")
	}
	var table [48]uint64
	data := unsafe.Slice((*byte)(unsafe.Pointer(&table[0])), int(unsafe.Sizeof(table)))
	set := func(offset int, exe string) *basicProcess {
		r := (*basicProcess)(unsafe.Pointer(&data[offset]))
		r.pid = uintptr(offset) + 1
		chars, _ := windows.UTF16FromString(exe)
		r.image.Buffer = (*uint16)(unsafe.Pointer(&data[offset+64]))
		r.image.Length = uint16(2 * (len(chars) - 1))
		r.image.MaximumLength = r.image.Length + 2
		copy(unsafe.Slice(r.image.Buffer, len(chars)), chars)
		return r
	}
	a := set(0, "Example.exe")
	a.next = 128
	b := set(128, "Helper.exe")
	b.next = 128
	c := set(256, "Other.exe")
	if !noGameInTable(data) {
		t.Fatal("complete negative table rejected")
	}
	set(256, "RimWorldWin64.exe")
	if noGameInTable(data) {
		t.Fatal("missed last game")
	}
	set(256, "Other.exe")
	set(128, "RIMWORLD.exe")
	if noGameInTable(data) {
		t.Fatal("missed middle game")
	}
	set(128, "Helper.exe")
	if noGameInTable(data[:255]) || noGameInTable(nil) {
		t.Fatal("accepted truncated table")
	}
	for _, n := range []uint32{1, 16, 127, 380, 0xffffffff} {
		a.next = n
		if noGameInTable(data) {
			t.Fatalf("accepted invalid offset %d", n)
		}
	}
	a.next = 128
	c.image.Length = 0
	if noGameInTable(data) {
		t.Fatal("accepted unnamed process")
	}
	c.image.Length = 3
	if noGameInTable(data) {
		t.Fatal("accepted odd length")
	}
	c.image.Length = 6
	c.image.Buffer = a.image.Buffer
	if noGameInTable(data) {
		t.Fatal("accepted out-of-row name")
	}
}
