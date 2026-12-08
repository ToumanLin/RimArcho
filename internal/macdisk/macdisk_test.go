package macdisk

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// plist is a synthetic `diskutil info -plist` with the given top-level keys (values are
// plist elements such as <true/> or <string>…</string>).
func plist(kv ...string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n<plist version=\"1.0\">\n<dict>\n")
	for i := 0; i+1 < len(kv); i += 2 {
		b.WriteString("\t<key>" + kv[i] + "</key>\n\t" + kv[i+1] + "\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String())
}

const (
	yes = "<true/>"
	no  = "<false/>"
)

func str(s string) string { return "<string>" + s + "</string>" }

var (
	usbStick = plist("BusProtocol", str("USB"), "FilesystemName", str("ExFAT"), "Internal", no, "RemovableMedia", yes, "SolidState", no)
	extSSD   = plist("BusProtocol", str("USB"), "FilesystemName", str("APFS"), "Internal", no, "RemovableMedia", no, "SolidState", yes)
	extHDD   = plist("BusProtocol", str("USB"), "FilesystemName", str("Mac OS Extended (Journaled)"), "Internal", no, "RemovableMedia", no, "SolidState", no)
	dmg      = plist("BusProtocol", str("Disk Image"), "FilesystemName", str("APFS"), "Internal", no, "RemovableMedia", no)
	thumbHFS = plist("BusProtocol", str("USB"), "FilesystemName", str("Mac OS Extended"), "RemovableMedia", no) // no SolidState key
)

// ParseInfo reads diskutil's top-level keys; nested dicts (the SMART keys, which hold a
// SolidState of their own in the captured file) and arrays do not override them.
func TestParseInfo(t *testing.T) {
	b, err := os.ReadFile("testdata/apfs-internal.plist") // captured on an M4 Mac, macOS 26, UUIDs zeroed
	if err != nil {
		t.Fatal(err)
	}
	in, ok := ParseInfo(b)
	want := Info{FSName: "APFS", Internal: true, SolidState: true, SolidKnown: true}
	if !ok || in != want {
		t.Fatalf("captured: %+v %v, want %+v", in, ok, want)
	}
	if in, ok := ParseInfo(usbStick); !ok || !in.RemovableMed || in.FSName != "ExFAT" || in.Internal {
		t.Errorf("USB stick: %+v", in)
	}
	if in, ok := ParseInfo(dmg); !ok || !in.DiskImage {
		t.Errorf("disk image: %+v", in)
	}
	for _, bad := range []string{"", "Could not find disk: /dev/disk99", "<plist><array></array></plist>"} {
		if _, ok := ParseInfo([]byte(bad)); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func fakeInfo(m map[string][]byte) func(string) (Info, bool) {
	return func(dev string) (Info, bool) { return ParseInfo(m[dev]) }
}

// TestRule03MacFixedVolumes: on macOS the fixed disks a game library can be on are "/" and
// the volumes under /Volumes on fixed disks, internal or external, as Windows lists fixed
// drives (03 §3.2); the system's hidden volumes, read-only volumes (installers), network
// shares, removable media (diskutil's RemovableMedia or statfs's MNT_REMOVABLE) and disk
// images are not. FixedVolume follows the same rule (11 §1), and VolumeFS names FAT, exFAT,
// NTFS, APFS and HFS+ (09 §3).
func TestRule03MacFixedVolumes(t *testing.T) {
	sys := uint32(Local | DontBrowse)
	list := []Mount{
		{"/dev/disk3s1s1", "/", "apfs", Local | ReadOnly | RootFS},
		{"devfs", "/dev", "devfs", Local | DontBrowse},
		{"/dev/disk3s6", "/System/Volumes/VM", "apfs", sys},
		{"/dev/disk3s5", "/System/Volumes/Data", "apfs", sys},
		{"map auto_home", "/System/Volumes/Data/home", "autofs", DontBrowse},
		{"/dev/disk4s1", "/Volumes/Games SSD", "apfs", Local},
		{"/dev/disk5s2", "/Volumes/Archive", "hfs", Local},
		{"/dev/disk6s1", "/Volumes/STICK", "exfat", Local},
		{"/dev/disk7s1", "/Volumes/CARD", "msdos", Local | Removable},
		{"/dev/disk8s1", "/Volumes/Steam", "apfs", Local | ReadOnly},
		{"/dev/disk9s1", "/Volumes/Scratch", "apfs", Local},
		{"//guest@nas/games", "/Volumes/games", "smbfs", 0},
		{"/dev/disk4s1", "/Volumes/Games SSD", "apfs", Local},
	}
	info := fakeInfo(map[string][]byte{"/dev/disk4s1": extSSD, "/dev/disk5s2": extHDD, "/dev/disk6s1": usbStick, "/dev/disk9s1": dmg})
	want := []string{"/", "/Volumes/Games SSD", "/Volumes/Archive"}
	if got := FixedMounts(list, info); !reflect.DeepEqual(got, want) {
		t.Fatalf("fixed mounts %q, want %q", got, want)
	}

	for _, c := range []struct {
		m           Mount
		fixed       bool
		fs          string
		kind        int
		description string
	}{
		{list[3], true, "APFS", 0, "internal Data volume, no answer"},
		{list[5], true, "APFS", 1, "external SSD"},
		{list[6], true, "HFS+", 2, "external hard disk"},
		{list[7], false, "exFAT", 2, "USB stick"},
		{list[8], false, "FAT", 0, "SD card (statfs flag)"},
		{list[10], false, "APFS", 0, "disk image"},
		{list[11], false, "smbfs", 0, "network share"},
		{Mount{"/dev/disk10s1", "/Volumes/X", "ntfs", Local}, true, "NTFS", 0, "NTFS disk, diskutil silent"},
	} {
		if got := Fixed(c.m, info); got != c.fixed {
			t.Errorf("%s: Fixed %v", c.description, got)
		}
		if got := FSName(c.m); got != c.fs {
			t.Errorf("%s: FSName %q, want %q", c.description, got, c.fs)
		}
		if got := Kind(c.m, info); got != c.kind {
			t.Errorf("%s: Kind %d, want %d", c.description, got, c.kind)
		}
	}
	if Kind(Mount{"/dev/disk11s1", "/Volumes/T", "hfs", Local}, fakeInfo(map[string][]byte{"/dev/disk11s1": thumbHFS})) != 0 {
		t.Error("no SolidState key should be unknown")
	}
}
