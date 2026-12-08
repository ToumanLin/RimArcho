package machine

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Linux graphics adapters from the kernel's DRM devices (16 §2.4), read the way Windows
// reads them: a card's own memory as Dedicated, and integrated graphics, which keep textures
// in system memory, as 0 (shared), so Memory.VRAM stays unknown for them as it does for
// Intel's ~128 MB on Windows. The parsing here takes a sysfs root and nvidia-smi's output,
// so tests run on synthetic files on any system; gpu_linux.go reads the real ones.

const (
	vendorNVIDIA = "10de"
	vendorAMD    = "1002"
	vendorIntel  = "8086"
)

var drmCard = regexp.MustCompile(`^card[0-9]+$`)

// gpuSources is where the adapters are read: sysRoot is /sys, smi is nvidia-smi's CSV
// (nil or failing: no NVIDIA memory figure), pciIDs is the pci.ids database for names ("" or
// missing: names from the vendor and device numbers).
type gpuSources struct {
	sysRoot string
	smi     func() ([]byte, error)
	pciIDs  string
}

// smiGPU is one line of `nvidia-smi --query-gpu=pci.bus_id,name,memory.total
// --format=csv,noheader,nounits` (memory in MiB).
type smiGPU struct {
	bus, name string
	total     int64
}

func parseNvidiaSMI(b []byte) []smiGPU {
	r := csv.NewReader(strings.NewReader(string(b)))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	var out []smiGPU
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return out
		}
		if len(rec) < 3 {
			continue
		}
		mib, err := strconv.ParseInt(strings.TrimSpace(rec[2]), 10, 64)
		if err != nil || mib <= 0 {
			continue
		}
		out = append(out, smiGPU{bus: busKey(rec[0]), name: strings.TrimSpace(rec[1]), total: mib << 20})
	}
	return out
}

// busKey is a PCI address without its domain's width: nvidia-smi writes 00000000:01:00.0,
// the kernel 0000:01:00.0.
func busKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.Index(s, ":"); i >= 0 && strings.Count(s, ":") == 2 {
		if dom, err := strconv.ParseUint(s[:i], 16, 32); err == nil {
			return fmt.Sprintf("%04x", dom) + s[i:]
		}
	}
	return s
}

// readAdapters lists the PCI display devices behind /sys/class/drm/card*, ordered as
// Windows orders them without its high-performance list: the largest dedicated memory
// first. On a hybrid laptop that is the discrete card, a candidate as on Windows: the game
// runs on it only with PRIME offload (DRI_PRIME, prime-run or the desktop's "dedicated
// graphics" launch), which RimArcho does not see.
func readAdapters(src gpuSources) []Adapter {
	var smi []smiGPU
	if src.smi != nil {
		if b, err := src.smi(); err == nil {
			smi = parseNvidiaSMI(b)
		}
	}
	usedSMI := map[string]bool{}
	var out []Adapter
	discrete := map[string]bool{} // NVIDIA cards: discrete even when their memory is unread
	seen := map[string]bool{}
	drm := filepath.Join(src.sysRoot, "class", "drm")
	ents, _ := os.ReadDir(drm)
	for _, e := range ents {
		if !drmCard.MatchString(e.Name()) {
			continue
		}
		dev := filepath.Join(drm, e.Name(), "device")
		vendor := hexID(readSmall(filepath.Join(dev, "vendor")))
		if vendor == "" {
			continue // a platform framebuffer (simpledrm), no PCI device
		}
		device := hexID(readSmall(filepath.Join(dev, "device")))
		bus := busKey(ueventValue(filepath.Join(dev, "uevent"), "PCI_SLOT_NAME"))
		key := bus
		if key == "" {
			key = e.Name()
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		a := Adapter{ID: bus}
		switch vendor {
		case vendorAMD:
			a.Dedicated = sizeFile(filepath.Join(dev, "mem_info_vram_total"))
			a.Name = readSmall(filepath.Join(dev, "product_name"))
		case vendorNVIDIA:
			discrete[bus] = true
			for _, g := range smi {
				if g.bus == bus && bus != "" {
					a.Name, a.Dedicated = g.name, g.total
					usedSMI[g.bus] = true
				}
			}
		}
		// Intel and other integrated or virtual adapters keep textures in system memory.
		if a.Name == "" {
			a.Name = pciName(src.pciIDs, vendor, device)
		}
		out = append(out, a)
	}
	// NVIDIA cards without a DRM device (nvidia-drm not loaded) are still nvidia-smi's.
	for _, g := range smi {
		if !usedSMI[g.bus] {
			usedSMI[g.bus] = true
			out = append(out, Adapter{ID: g.bus, Name: g.name, Dedicated: g.total})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dedicated != out[j].Dedicated {
			return out[i].Dedicated > out[j].Dedicated
		}
		return discrete[out[i].ID] && !discrete[out[j].ID]
	})
	return out
}

// readSmall is a short sysfs attribute, trimmed; "" when missing or over 4 KB.
func readSmall(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// hexID turns sysfs's "0x10de" into "10de"; "" for anything else.
func hexID(s string) string {
	s = strings.ToLower(strings.TrimPrefix(strings.ToLower(s), "0x"))
	if len(s) != 4 {
		return ""
	}
	if _, err := strconv.ParseUint(s, 16, 16); err != nil {
		return ""
	}
	return s
}

func sizeFile(path string) int64 {
	n, err := strconv.ParseInt(readSmall(path), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func ueventValue(path, key string) string {
	for _, line := range strings.Split(readSmall(path), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k == key {
			return v
		}
	}
	return ""
}

var vendorNames = map[string]string{vendorNVIDIA: "NVIDIA", vendorAMD: "AMD", vendorIntel: "Intel", "15ad": "VMware", "1af4": "Virtio", "1234": "QEMU"}

// pciName looks the device up in pci.ids ("NVIDIA Corporation GA102 [GeForce RTX 3090]");
// without the database or the entry, the vendor's short name and the device number.
func pciName(db, vendor, device string) string {
	if db != "" {
		if f, err := os.Open(db); err == nil {
			defer f.Close()
			if v, d := lookupPCI(f, vendor, device); d != "" {
				return strings.TrimSpace(v + " " + d)
			}
		}
	}
	v := vendorNames[vendor]
	if v == "" {
		v = "PCI " + vendor
	}
	return fmt.Sprintf("%s %s", v, device)
}

// lookupPCI scans pci.ids: a vendor line "10de  NVIDIA Corporation", its devices indented
// by one tab. It stops at the vendor's last device.
func lookupPCI(r io.Reader, vendor, device string) (vendorName, deviceName string) {
	s := bufio.NewScanner(r)
	in := false
	for s.Scan() {
		line := s.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] != '\t' {
			if in {
				return vendorName, ""
			}
			if id, name, ok := strings.Cut(line, "  "); ok && strings.EqualFold(id, vendor) {
				in, vendorName = true, strings.TrimSpace(name)
			}
			continue
		}
		if in && !strings.HasPrefix(line, "\t\t") {
			if id, name, ok := strings.Cut(line[1:], "  "); ok && strings.EqualFold(id, device) {
				return vendorName, strings.TrimSpace(name)
			}
		}
	}
	return vendorName, ""
}
