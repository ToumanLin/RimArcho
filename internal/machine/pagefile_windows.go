package machine

import (
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// pagefileInfo is SYSTEM_PAGEFILE_INFORMATION: sizes in pages, the name an NT path
// ("\??\C:\pagefile.sys").
type pagefileInfo struct {
	NextEntryOffset, TotalSize, TotalInUse, PeakUsage uint32
	Name                                              windows.NTUnicodeString
}

// readPagefiles reads the page files in use (NtQuerySystemInformation) with how each is
// configured (Session Manager\Memory Management\PagingFiles) and its volume's size and free
// space (GitHub #96). No WMI. nil when none can be read.
func readPagefiles() []Pagefile {
	conf := pagefileConfig()
	buf := make([]byte, 4096)
	var n uint32
	for {
		err := windows.NtQuerySystemInformation(windows.SystemPageFileInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &n)
		if err == windows.STATUS_INFO_LENGTH_MISMATCH && len(buf) < 1<<20 {
			buf = make([]byte, len(buf)*4)
			continue
		}
		if err != nil || n == 0 {
			return nil
		}
		break
	}
	page := int64(windows.Getpagesize())
	var out []Pagefile
	for off := uint32(0); int(off)+int(unsafe.Sizeof(pagefileInfo{})) <= len(buf); {
		info := (*pagefileInfo)(unsafe.Pointer(&buf[off]))
		drive := pagefileDrive(info.Name.String())
		if max, ok := conf.max(drive); ok && drive != "" {
			f := Pagefile{Current: int64(info.TotalSize) * page, Max: max}
			var free, total, totalFree uint64
			if root, err := windows.UTF16PtrFromString(drive + `:\`); err == nil && windows.GetDiskFreeSpaceEx(root, &free, &total, &totalFree) == nil {
				f.VolumeSize, f.VolumeFree = int64(total), int64(free)
				out = append(out, f)
			}
		}
		if info.NextEntryOffset == 0 {
			break
		}
		off += info.NextEntryOffset
	}
	return out
}

// pagefileDrive: "C" from "\??\C:\pagefile.sys" or "C:\pagefile.sys"; "" otherwise.
func pagefileDrive(name string) string {
	name = strings.TrimPrefix(name, `\??\`)
	if len(name) >= 2 && name[1] == ':' && name[0] != '?' {
		return strings.ToUpper(name[:1])
	}
	return ""
}

// pagefiles is the PagingFiles setting: auto when Windows manages every page file
// ("?:\pagefile.sys"), else each drive's maximum in bytes (0: system managed).
type pagefiles struct {
	auto   bool
	drives map[string]int64
}

func (p pagefiles) max(drive string) (int64, bool) {
	if p.auto {
		return 0, true
	}
	m, ok := p.drives[drive]
	return m, ok
}

func pagefileConfig() pagefiles {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`, registry.QUERY_VALUE)
	if err != nil {
		return pagefiles{}
	}
	defer k.Close()
	lines, _, err := k.GetStringsValue("PagingFiles")
	if err != nil {
		return pagefiles{}
	}
	return parsePagingFiles(lines)
}

// parsePagingFiles reads PagingFiles' lines: "?:\pagefile.sys" (Windows manages them all),
// "C:\pagefile.sys" or "C:\pagefile.sys 0 0" (system managed on C:), "C:\pagefile.sys 1024
// 4096" (initial and maximum size in MB).
func parsePagingFiles(lines []string) pagefiles {
	p := pagefiles{drives: map[string]int64{}}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if strings.HasPrefix(f[0], "?:") {
			p.auto = true
			continue
		}
		drive := pagefileDrive(f[0])
		if drive == "" {
			continue
		}
		var max int64
		if len(f) >= 3 {
			if mb, err := strconv.ParseInt(f[2], 10, 64); err == nil {
				max = mb << 20
			}
		}
		p.drives[drive] = max
	}
	return p
}
