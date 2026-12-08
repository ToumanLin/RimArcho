package machine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// fakeCard writes /sys/class/drm/<card>/device with the given attributes.
func fakeCard(t *testing.T, sys, card string, attrs map[string]string) {
	t.Helper()
	dev := filepath.Join(sys, "class", "drm", card, "device")
	if err := os.MkdirAll(dev, 0o755); err != nil {
		t.Fatal(err)
	}
	for k, v := range attrs {
		if err := os.WriteFile(filepath.Join(dev, k), []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRule16LinuxAdapters: Linux reads graphics adapters as Windows does (16 §2.4): an AMD
// card's memory from sysfs mem_info_vram_total, an NVIDIA card's from nvidia-smi matched by
// PCI address, integrated and virtual adapters as shared memory (0, so VRAM stays unknown),
// platform framebuffers and connector entries left out, the largest dedicated memory first.
func TestRule16LinuxAdapters(t *testing.T) {
	sys := t.TempDir()
	fakeCard(t, sys, "card0", map[string]string{"vendor": "0x8086", "device": "0x46a6", "uevent": "DRIVER=i915\nPCI_SLOT_NAME=0000:00:02.0"})
	fakeCard(t, sys, "card1", map[string]string{"vendor": "0x10de", "device": "0x2684", "uevent": "DRIVER=nvidia\nPCI_SLOT_NAME=0000:01:00.0"})
	fakeCard(t, sys, "card2", map[string]string{"vendor": "0x1002", "device": "0x73bf", "uevent": "PCI_SLOT_NAME=0000:03:00.0", "mem_info_vram_total": "17163091968", "mem_info_vram_used": "1048576"})
	fakeCard(t, sys, "card3", map[string]string{"uevent": "DRIVER=simple-framebuffer"})
	fakeCard(t, sys, "card1-DP-1", map[string]string{"vendor": "0x10de"})
	ids := filepath.Join(t.TempDir(), "pci.ids")
	os.WriteFile(ids, []byte("# pci.ids\n1002  Advanced Micro Devices, Inc. [AMD/ATI]\n\t73bf  Navi 21 [Radeon RX 6800/6800 XT / 6900 XT]\n8086  Intel Corporation\n\t46a6  Alder Lake-P GT2 [Iris Xe Graphics]\n\t\t1028 0b19  sub\n"), 0o644)
	smi := func() ([]byte, error) {
		return []byte("00000000:01:00.0, NVIDIA GeForce RTX 4090, 24564\n"), nil
	}
	got := readAdapters(gpuSources{sysRoot: sys, smi: smi, pciIDs: ids})
	want := []Adapter{
		{ID: "0000:01:00.0", Name: "NVIDIA GeForce RTX 4090", Dedicated: 24564 << 20},
		{ID: "0000:03:00.0", Name: "Advanced Micro Devices, Inc. [AMD/ATI] Navi 21 [Radeon RX 6800/6800 XT / 6900 XT]", Dedicated: 17163091968},
		{ID: "0000:00:02.0", Name: "Intel Corporation Alder Lake-P GT2 [Iris Xe Graphics]"},
	}
	if len(got) != len(want) {
		t.Fatalf("adapters %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("adapter %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if m := (Memory{Adapters: got}); m.VRAM() != 24564<<20 {
		t.Errorf("VRAM %d", m.VRAM())
	}

	// No nvidia-smi: the NVIDIA card is listed without memory, after the AMD card but before
	// the integrated one.
	got = readAdapters(gpuSources{sysRoot: sys, smi: func() ([]byte, error) { return nil, errors.New("not found") }})
	if len(got) != 3 || got[0].ID != "0000:03:00.0" || got[1].Dedicated != 0 || got[1].Name != "NVIDIA 2684" || got[2].Name != "Intel 46a6" {
		t.Fatalf("without nvidia-smi: %+v", got)
	}
}

// TestRule16LinuxIntegratedOnly: a machine with only integrated or virtual graphics (VMware's
// SVGA, an Intel iGPU, an AMD APU's small carve-out) has an adapter to name but no VRAM, as
// on Windows; nvidia-smi's cards without a DRM device are still listed.
func TestRule16LinuxIntegratedOnly(t *testing.T) {
	sys := t.TempDir()
	fakeCard(t, sys, "card0", map[string]string{"vendor": "0x15ad", "device": "0x0405", "uevent": "DRIVER=vmwgfx\nPCI_SLOT_NAME=0000:00:0f.0"})
	m := Memory{Adapters: readAdapters(gpuSources{sysRoot: sys})}
	if len(m.Adapters) != 1 || m.Adapters[0].Name != "VMware 0405" || m.VRAM() != 0 {
		t.Fatalf("VMware: %+v VRAM %d", m.Adapters, m.VRAM())
	}
	apu := t.TempDir()
	fakeCard(t, apu, "card0", map[string]string{"vendor": "0x1002", "device": "0x15bf", "product_name": "AMD Radeon 780M", "mem_info_vram_total": "536870912"})
	m = Memory{Adapters: readAdapters(gpuSources{sysRoot: apu, smi: func() ([]byte, error) {
		return []byte("00000000:02:00.0, NVIDIA RTX A2000, 6138\nbad line\n00000000:09:00.0, X, notanumber\n"), nil
	}})}
	if len(m.Adapters) != 2 || m.Adapters[0].Name != "NVIDIA RTX A2000" || m.Adapters[1].Name != "AMD Radeon 780M" || m.Adapters[1].Dedicated != 512<<20 {
		t.Fatalf("APU + headless NVIDIA: %+v", m.Adapters)
	}
	if none := readAdapters(gpuSources{sysRoot: t.TempDir()}); len(none) != 0 {
		t.Fatalf("no DRM: %+v", none)
	}
}
