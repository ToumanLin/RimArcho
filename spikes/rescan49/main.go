//go:build windows

// rescan49 measures the window's rescans (#49, 18 §2 "Background rescans") on a copy of a
// synthetic home, opened sandboxed (no registry, no network, no Steam): the time, the
// process's CPU and the whole machine's busy cores, and how late a normal-priority probe
// process (sleep 1 ms, spin 1 ms) runs beside it.
//
//	rescan49 scan -home <copy of a home> -fixture <its fixture> [-cores N] [-prep] [-probe]
//	              [-check | -full | -full=false [-unchanged] [-modify]] [-bg] [-cpuprofile f]
//
// -cores N sets the process affinity and starts again (runtime.NumCPU follows it); -prep
// scans once untimed (records the folders' signatures); -check times ModFoldersChanged
// (the focus check); -modify makes Steam's update of Workshop item 3000000000 (a new Def and
// a new manifest time) and puts it back after; -unchanged keeps unchanged folders; -bg makes
// the process background work. The cases of 18 §2, each on a fresh copy of the home:
//
//	focus, nothing changed       -prep -check -full=false
//	focus after one Mod updated  -prep -modify -full=false [-unchanged -bg]
//	full scan by hand            -prep -full
//	automatic, every folder      -prep -full -unchanged -bg
//
// The home is the GUI memory harness's 6,574-copy home (D:\RimArcho-test\memprobe-big: home
// and fixture; generator in D:\RimArcho-test\memprobe\harness). The "before" numbers come
// from this folder copied into a v1.1.8 checkout and built with -tags v118 (v118.go).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
)

type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("offline")
}

func setCores(n int) {
	if n <= 0 {
		return
	}
	mask := uintptr(1<<n - 1)
	p := windows.CurrentProcess()
	k := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessAffinityMask")
	k.Call(uintptr(p), mask)
}

func cpuTime() time.Duration {
	var c, e, k, u windows.Filetime
	windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u)
	return time.Duration(k.Nanoseconds() + u.Nanoseconds())
}

var procGetSystemTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")

// sysBusy is the machine's busy CPU time so far (all processes: kernel+user-idle).
func sysBusy() time.Duration {
	var idle, kern, user windows.Filetime
	procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	return time.Duration(kern.Nanoseconds() + user.Nanoseconds() - idle.Nanoseconds())
}

func main() {
	switch os.Args[1] {
	case "probe":
		probe(os.Args[2:])
	case "scan":
		scanMain(os.Args[2:])
	}
}

// probe: a normal-priority "frame" loop: sleep 1 ms, spin 1 ms. Lateness is how much
// longer than 2 ms an iteration took: what a window's input thread would feel.
func probe(args []string) {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	cores := fs.Int("cores", 0, "")
	out := fs.String("out", "", "")
	load := fs.Int("load", 0, "")
	fs.Parse(args)
	setCores(*cores)
	runtime.GOMAXPROCS(1 + *load)
	var spins atomic.Int64
	for range *load {
		go func() {
			runtime.LockOSThread()
			x := 1.0
			for {
				for i := 0; i < 100000; i++ {
					x = x*1.0000001 + 1e-9
				}
				spins.Add(1)
			}
		}()
	}
	start := time.Now()
	var late []float64
	stop := make(chan struct{})
	go func() { io.Copy(io.Discard, os.Stdin); close(stop) }()
	for {
		select {
		case <-stop:
			slices.Sort(late)
			q := func(p float64) float64 {
				if len(late) == 0 {
					return 0
				}
				return late[min(len(late)-1, int(p*float64(len(late))))]
			}
			b, _ := json.Marshal(map[string]any{"loadRate": float64(spins.Load()) / time.Since(start).Seconds(), "n": len(late), "p50": q(.5), "p95": q(.95), "p99": q(.99), "max": q(1)})
			os.WriteFile(*out, b, 0o644)
			return
		default:
		}
		t0 := time.Now()
		time.Sleep(time.Millisecond)
		for time.Since(t0) < 2*time.Millisecond {
		}
		late = append(late, float64(time.Since(t0)-2*time.Millisecond)/1e6)
	}
}

func scanMain(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	home := fs.String("home", "", "")
	fixture := fs.String("fixture", "", "")
	cores := fs.Int("cores", 0, "")
	bg := fs.Bool("bg", false, "")
	withProbe := fs.Bool("probe", false, "")
	label := fs.String("label", "", "")
	load := fs.Int("load", 0, "")
	idle := fs.Duration("idle", 0, "")
	full := fs.Bool("full", true, "")
	unchanged := fs.Bool("unchanged", false, "")
	check := fs.Bool("check", false, "")
	prep := fs.Bool("prep", false, "")
	modify := fs.Bool("modify", false, "")
	prof := fs.String("cpuprofile", "", "")
	fs.Parse(args)
	if *cores > 0 && os.Getenv("BG49_CHILD") == "" {
		// affinity first, then a fresh process: runtime.NumCPU follows the affinity at start
		setCores(*cores)
		exe, _ := os.Executable()
		c := exec.Command(exe, os.Args[1:]...)
		c.Env = append(os.Environ(), "BG49_CHILD=1")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		c.Run()
		return
	}
	a, err := app.Open(*home)
	if err != nil {
		panic(err)
	}
	defer a.Close()
	a.HTTP = &http.Client{Transport: offline{}}
	a.Detect = env.DetectOptions{SteamRoots: []string{filepath.Join(*fixture, "Steam")}, ManualRoots: []string{}, Home: *fixture, GOOS: "windows", SkipRegistry: true}
	a.SteamSignedIn = func() (string, bool) { return "", false }
	a.MonitorBundle = app.MonitorNone
	a.ArchoProbe = func() []int { return nil }
	a.ToddsNoPath = true
	a.GameProbe = func(string) *app.GameRun { return nil }
	if *prep {
		if _, err := a.ScanWith(app.ScanOptions{}); err != nil {
			panic(err)
		}
	}
	if *modify {
		restore := modifyOne(*fixture)
		defer restore()
	}
	if *bg {
		background(a)
	}
	var pcmd *exec.Cmd
	var pin io.WriteCloser
	pout := filepath.Join(os.TempDir(), "bg49-probe-"+strconv.Itoa(os.Getpid())+".json")
	if *withProbe {
		exe, _ := os.Executable()
		pcmd = exec.Command(exe, "probe", "-load", strconv.Itoa(*load), "-out", pout)
		pin, _ = pcmd.StdinPipe()
		pcmd.Start()
		time.Sleep(300 * time.Millisecond)
	}
	if *prof != "" {
		f, _ := os.Create(*prof)
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	s0, c0, t0 := sysBusy(), cpuTime(), time.Now()
	var rep *app.ScanReport
	if *idle > 0 {
		time.Sleep(*idle)
	} else {
		if *check {
			var changed bool
			changed, err = a.ModFoldersChanged()
			fmt.Printf("ModFoldersChanged=%v ", changed)
		} else {
			rep, err = a.ScanWith(opts(*full, *unchanged))
		}
	}
	wall, cpu, sys := time.Since(t0), cpuTime()-c0, sysBusy()-s0
	if err != nil {
		panic(err)
	}
	_ = rep
	fmt.Println("row:", lastRow(a))
	probeRes := ""
	if pcmd != nil {
		pin.Close()
		pcmd.Wait()
		b, _ := os.ReadFile(pout)
		os.Remove(pout)
		probeRes = strings.TrimSpace(string(b))
	}
	n := *cores
	if n == 0 {
		n = runtime.NumCPU()
	}
	fmt.Printf("%s cores=%d bg=%v gomaxprocs=%d wall=%.2fs cpu=%.2fs cpu%%ofmachine=%.0f%% avgcores=%.1f machinecores=%.1f probe=%s\n",
		*label, n, *bg, runtime.GOMAXPROCS(0), wall.Seconds(), cpu.Seconds(), 100*cpu.Seconds()/(wall.Seconds()*float64(n)), cpu.Seconds()/wall.Seconds(), sys.Seconds()/wall.Seconds(), probeRes)
}

// modifyOne makes Steam's update of one Workshop Mod: a new Def file and a new time in the
// manifest. The returned function puts the fixture back.
func modifyOne(fixture string) func() {
	acf := filepath.Join(fixture, "Steam", "steamapps", "workshop", "appworkshop_294100.acf")
	def := filepath.Join(fixture, "Steam", "steamapps", "workshop", "content", "294100", "3000000000", "Defs", "ThingDefs", "bg49.xml")
	old, err := os.ReadFile(acf)
	if err != nil {
		panic(err)
	}
	b := strings.Replace(string(old), `"1790000000"`, `"1790000999"`, 1)
	if b == string(old) {
		panic("acf item not found")
	}
	os.WriteFile(acf, []byte(b), 0o644)
	os.WriteFile(def, []byte("<Defs><ThingDef><defName>Bg49</defName></ThingDef></Defs>\n"), 0o644)
	return func() {
		os.WriteFile(acf, old, 0o644)
		os.Remove(def)
	}
}
