// Package macdisk reads macOS volumes: the mount table (getfsstat, statfs) and each disk's
// description from `diskutil info -plist`. The rules and parsers take synthetic input, so they
// are tested on any system; only macdisk_darwin.go reads the real machine.
package macdisk

import (
	"bytes"
	"encoding/xml"
	"path"
	"strings"
)

// Mount flags, as statfs's f_flags (sys/mount.h).
const (
	ReadOnly   = 0x1      // MNT_RDONLY
	Removable  = 0x200    // MNT_REMOVABLE
	Local      = 0x1000   // MNT_LOCAL
	RootFS     = 0x4000   // MNT_ROOTFS
	DontBrowse = 0x100000 // MNT_DONTBROWSE: hidden from Finder (the system's own volumes)
)

// Mount is one mounted file system: its device (/dev/disk3s5), mount point and file system
// type name ("apfs", "hfs", "exfat", "msdos", "smbfs").
type Mount struct {
	Device, Dir, FS string
	Flags           uint32
}

// Info is what diskutil says about the disk under a volume.
type Info struct {
	FSName       string // FilesystemName: "APFS", "Mac OS Extended (Journaled)", "ExFAT", "MS-DOS (FAT32)"
	RemovableMed bool   // RemovableMedia: a card or USB stick (Windows' DRIVE_REMOVABLE)
	Internal     bool   // Internal: inside the Mac
	SolidState   bool   // SolidState
	SolidKnown   bool   // diskutil reported SolidState
	DiskImage    bool   // BusProtocol "Disk Image": a mounted .dmg, sparse bundle or RAM disk
}

// ParseInfo reads `diskutil info -plist` output; ok is false when it is not a plist dict.
func ParseInfo(plist []byte) (Info, bool) {
	v, ok := topDict(plist)
	if !ok {
		return Info{}, false
	}
	in := Info{
		FSName:       v["FilesystemName"],
		RemovableMed: v["RemovableMedia"] == "true",
		Internal:     v["Internal"] == "true",
		SolidState:   v["SolidState"] == "true",
		SolidKnown:   v["SolidState"] != "",
		DiskImage:    v["BusProtocol"] == "Disk Image",
	}
	if in.FSName == "" {
		in.FSName = v["FilesystemUserVisibleName"]
	}
	return in, true
}

// topDict is the plist's top-level dict: each key's scalar value as text ("true", "false",
// a string or number); nested dicts and arrays are skipped.
func topDict(b []byte) (map[string]string, bool) {
	d := xml.NewDecoder(bytes.NewReader(b))
	depth, found := 0, false
	out := map[string]string{}
	key, inKey := "", false
	for {
		tok, err := d.Token()
		if err != nil {
			return out, found
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case t.Name.Local == "dict" && depth == 2:
				found = true
			case depth == 3 && t.Name.Local == "key":
				inKey = true
				key = ""
			case depth == 3 && (t.Name.Local == "true" || t.Name.Local == "false"):
				out[key] = t.Name.Local
			case depth == 3 && (t.Name.Local == "string" || t.Name.Local == "integer"):
				var s string
				if d.DecodeElement(&s, &t) == nil {
					out[key] = s
				}
				depth--
			}
		case xml.CharData:
			if inKey {
				key += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == "key" {
				inKey = false
			}
			depth--
		}
	}
}

// diskDevice: a local disk's device node, not devfs, autofs maps or a network share.
func diskDevice(m Mount) bool { return strings.HasPrefix(m.Device, "/dev/disk") }

// FixedMounts are the mount points that can hold a game library, each once: "/" (the home
// and /Applications) and the volumes under /Volumes on fixed disks, internal or external, as
// Windows lists fixed drives. Left out: the system's own volumes (hidden from Finder),
// read-only volumes (installers, the sealed system snapshot other than "/"), network shares,
// removable media (cards, USB sticks) and disk images. info is asked only about local disks.
func FixedMounts(list []Mount, info func(device string) (Info, bool)) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range list {
		dir := path.Clean(m.Dir)
		if seen[dir] {
			continue
		}
		if dir != "/" {
			if !strings.HasPrefix(dir, "/Volumes/") || m.Flags&(ReadOnly|DontBrowse) != 0 || !Fixed(m, info) {
				continue
			}
		}
		seen[dir] = true
		out = append(out, dir)
	}
	return out
}

// Fixed reports whether m is on a fixed disk: local, not removable media or a disk image (11
// §1). With no diskutil answer the statfs flag decides.
func Fixed(m Mount, info func(device string) (Info, bool)) bool {
	switch {
	case m.Flags&Local == 0:
		return false // a network share
	case !diskDevice(m):
		return true
	case m.Flags&Removable != 0:
		return false
	}
	if in, ok := info(m.Device); ok {
		return !in.RemovableMed && !in.DiskImage
	}
	return true
}

// FSName names m's file system in Windows' words where they matter (09 §3: FAT and exFAT
// hold no symbolic links): "FAT", "exFAT", "NTFS"; "APFS", "HFS+" for the Mac's own; the type
// name otherwise ("smbfs").
func FSName(m Mount) string {
	switch strings.ToLower(m.FS) {
	case "msdos", "fat", "vfat":
		return "FAT"
	case "exfat":
		return "exFAT"
	case "ntfs":
		return "NTFS"
	case "apfs":
		return "APFS"
	case "hfs":
		return "HFS+"
	}
	return m.FS
}

// Kind is the storage under a volume: 1 solid state, 2 rotational, 0 unknown (network
// shares, disk images, or no answer).
func Kind(m Mount, info func(device string) (Info, bool)) int {
	if !diskDevice(m) || m.Flags&Local == 0 {
		return 0
	}
	in, ok := info(m.Device)
	switch {
	case !ok || in.DiskImage || !in.SolidKnown:
		return 0
	case in.SolidState:
		return 1
	}
	return 2
}
