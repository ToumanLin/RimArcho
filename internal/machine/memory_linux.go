package machine

import (
	"context"
	"os"
	"os/exec"
	"time"
)

// Read is RAM from /proc/meminfo and the graphics adapters from sysfs and nvidia-smi.
func Read() Memory {
	m := readMemoryAt("/proc")
	m.Adapters = readAdapters(gpuSources{sysRoot: "/sys", smi: nvidiaSMI, pciIDs: pciIDsPath()})
	return m
}

// TotalRAM is the computer's physical memory in bytes (0: unknown), without the graphics
// probe Read makes.
func TotalRAM() int64 { return readMemoryAt("/proc").TotalRAM }

// nvidiaSMI asks the NVIDIA driver's own tool for each card's memory: the kernel exposes no
// VRAM size for NVIDIA's driver, and NVML would need cgo. Missing tool or driver: an error.
func nvidiaSMI() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=pci.bus_id,name,memory.total", "--format=csv,noheader,nounits").Output()
}

func pciIDsPath() string {
	for _, p := range []string{"/usr/share/hwdata/pci.ids", "/usr/share/misc/pci.ids"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
