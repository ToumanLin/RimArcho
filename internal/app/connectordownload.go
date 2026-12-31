package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/lanzou"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/steamboot"
)

// RSC's program is a release asset of its own (52 MB), fetched on first use. The digest built
// into RimArcho decides what may run, so where the bytes come from does not matter: GitHub,
// the mirrors of the fallback network, or the ZIP in the Lanzou folder (17 §5).

// workshopRelease is the tag of the release that carries the component: a RimArcho release
// whose connector/ did not change goes on using the earlier file (connector/pin.json). Set
// by the release build beside workshopDigest.
var workshopRelease string

const connectorIdleTries = 3 // tries in a row that bring next to nothing

var (
	connectorPause  = 2 * time.Second // between tries, times the idle ones
	connectorWindow = netcfg.StallWindow
	connectorLeast  = int64(netcfg.StallBytes)
)

// ConnectorDownloadError says how far RSC's download came; what arrived is kept for the next try.
type ConnectorDownloadError struct {
	Done, Total int64
	ManualURL   string
	Refused     string // the file beside RimArcho.exe that is not this version's RSC
	Err         error
}

func (e *ConnectorDownloadError) Error() string {
	if e.Refused != "" {
		return fmt.Sprintf("%s beside RimArcho.exe is not the RSC of this version and was not used; the download failed too: %v", e.Refused, e.Err)
	}
	return fmt.Sprintf("RSC could not be downloaded (%d of %d bytes arrived and are kept; try again to go on): %v", e.Done, e.Total, e.Err)
}
func (e *ConnectorDownloadError) Unwrap() error { return e.Err }

// ConnectorLanzouName is the component's ZIP in the Lanzou folder, named by its digest.
func ConnectorLanzouName(digest string) string {
	return "RimArcho-RSC-" + digest[:min(12, len(digest))] + ".zip"
}

type connectorFetch struct {
	done chan struct{}
	err  error
}

var connectorFetches = struct {
	sync.Mutex
	m map[string]*connectorFetch
}{m: map[string]*connectorFetch{}}

// provisionConnector waits for the one download of the component. A caller that stops waiting
// (a page's time limit) does not end it: it ends by itself, with the window, or by its task.
func (a *App) provisionConnector(ctx context.Context, name string) error {
	connectorFetches.Lock()
	f := connectorFetches.m[name]
	if f == nil {
		f = &connectorFetch{done: make(chan struct{})}
		connectorFetches.m[name] = f
		// Everything the download needs is taken here: a may be a page's reader, closed
		// while the download goes on.
		j := a.connectorJob(name)
		go func() {
			f.err = j.run()
			connectorFetches.Lock()
			delete(connectorFetches.m, name)
			connectorFetches.Unlock()
			close(f.done)
		}()
	}
	connectorFetches.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.done:
		return f.err
	}
}

type connectorJob struct {
	preview                   bool
	steam                     packageSource
	ctx                       context.Context
	cancel                    context.CancelFunc
	name, digest, url, beside string
	refused                   string // a file in beside that failed the digest check
	client                    http.Client
	lanzou                    func(progress func(done, total int64)) *lanzou.Client // nil: not used
	measure                   func(string, string, string) func(string, int64)
	begin                     func(stop func()) (func(done, total int64), func(error))
	step                      func(done, total int64)
	kept                      connectorPrefix
}

func (a *App) connectorJob(name string) *connectorJob {
	j := &connectorJob{name: name, digest: workshopDigest, begin: a.ConnectorDownload, step: func(int64, int64) {}}
	j.beside, _ = a.SelfProgramDir()
	j.steam = a.steamPackages()
	j.preview = a.signedEnabled() && a.NetworkBetaChosen() && selfupdate.NetworkBuild(a.SelfVersionNow())
	j.ctx, j.cancel = a.workshopSession().request(context.Background())
	work, steps := watchSteps(j.ctx)
	j.ctx = work
	j.measure = func(source, role, action string) func(string, int64) {
		return a.fileObserver(source, role, action, steps)
	}
	tag := workshopRelease
	if tag == "" {
		tag = "v" + a.SelfVersionNow()
	} else if a.Store.Meta("cfg:updates.source") != "github" {
		j.lanzou = func(progress func(done, total int64)) *lanzou.Client {
			return &lanzou.Client{ShareURL: lanzou.DefaultShareURL, Password: lanzou.DefaultPassword, Progress: progress}
		}
	}
	j.url = "https://github.com/ToumanLin/RimArcho/releases/download/" + tag + "/" + workshopAsset
	j.client = *a.httpClient()
	j.client.Timeout = 0
	j.client.Jar = nil
	j.client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || netcfg.SourceClass(r.URL.String()) != "github" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return j
}

func (j *connectorJob) run() (err error) {
	defer j.cancel()
	if err := os.MkdirAll(filepath.Dir(j.name), 0700); err != nil {
		return err
	}
	unlock, err := j.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if checkedConnector(j.name, j.digest) {
		j.discardPart()
		return nil
	}
	if checkedConnector(j.part(), j.digest) {
		return j.install(j.part())
	}
	if j.beside != "" && j.useLocal() {
		return nil
	}
	if j.measure != nil {
		finish := j.measure("steam", "bootstrap", "download")
		defer func() { finish(releaseDelivery(err), deliveredBytes(j.name)) }()
	}
	if j.begin != nil {
		step, end := j.begin(j.cancel)
		j.step = step
		defer func() { end(err) }()
	}
	if j.preview {
		if e := j.previewComponent(); e == nil || j.ctx.Err() != nil || errors.Is(e, ErrConnectorIntegrity) {
			return e
		}
	}
	gh := deliveryStep(j.ctx, "github")
	err = j.github()
	gh(err)
	if err == nil || j.ctx.Err() != nil {
		return err
	}
	if (j.steam.native != nil || j.steam.launcher != "") && !errors.Is(err, ErrConnectorIntegrity) {
		if e := j.steamComponent(); e == nil {
			return nil
		} else {
			err = errors.Join(err, e)
		}
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
	}
	if j.lanzou != nil {
		end := deliveryStep(j.ctx, "lanzou")
		e := j.fromLanzou()
		end(e)
		if e == nil {
			return nil
		}
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		err = errors.Join(err, fmt.Errorf("Lanzou: %w", e))
	}
	return &ConnectorDownloadError{ManualURL: j.url, Refused: j.refused, Done: j.kept.Size, Total: j.kept.Total, Err: err}
}

// lock keeps a second RimArcho process from writing the same partial file: it waits, and
// then finds the first one's file.
func (j *connectorJob) lock() (func(), error) {
	path := filepath.Join(filepath.Dir(j.name), ".download.lock")
	for {
		if unlock, ok := lockUpdate(path); ok {
			return func() { unlock(); os.Remove(path) }, nil
		}
		select {
		case <-j.ctx.Done():
			return nil, j.ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (j *connectorJob) part() string { return j.name + ".part" }

// install puts a complete, checked file in place; any other is removed.
func (j *connectorJob) install(path string) error {
	end := deliveryStep(j.ctx, "install")
	ok := checkedConnector(path, j.digest)
	if !ok {
		end(ErrConnectorIntegrity)
		if path == j.part() {
			j.discardPart()
		} else {
			os.Remove(path)
		}
		return ErrConnectorIntegrity
	}
	if os.Rename(path, j.name) != nil && !checkedConnector(j.name, j.digest) {
		err := errors.New("connector install failed")
		end(err)
		return err
	}
	end(nil)
	j.discardPart()
	return nil
}

// github asks until the file is whole, each time for the rest only. It gives up after
// connectorIdleTries tries in a row that brought next to nothing.
func (j *connectorJob) github() error {
	ok, err := j.restorePrefix()
	if err != nil {
		return err
	}
	if !ok {
		j.discardPart()
	} else {
		j.step(j.kept.Size, j.kept.Total)
	}
	fresh := false
	for idle := 0; ; {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		before := j.kept.Size
		have := before
		if fresh {
			have = 0
		}
		again, err := j.request(have)
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		if err == nil {
			return j.install(j.part())
		}
		if !again {
			return err
		}
		fresh = errors.Is(err, errConnectorRange) && before > 0
		if j.kept.Size-before >= connectorLeast {
			idle = 0
		} else if idle++; idle >= connectorIdleTries {
			return err
		}
		select {
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-time.After(time.Duration(idle) * connectorPause):
		}
	}
}

var errConnectorRange = errors.New("the kept part does not fit the file")

// request fetches the file from byte have on; again: a later try may do better.
func (j *connectorJob) request(have int64) (again bool, err error) {
	s := netcfg.NewSteady(j.ctx, connectorWindow, connectorLeast)
	defer s.Stop()
	req, err := http.NewRequestWithContext(s.Ctx, "GET", j.url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		if j.kept.Tag != "" {
			req.Header.Set("If-Range", j.kept.Tag)
		}
	}
	res, err := j.client.Do(req)
	if err != nil {
		return true, s.Err(err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		have = 0
		if len(res.Header.Values("Content-Range")) != 0 {
			return true, errConnectorRange
		}
		if res.ContentLength > maxConnector {
			return false, errors.New("the file is larger than RSC can be")
		}
	case http.StatusPartialContent:
		if have == 0 || !j.kept.matches(res) {
			return true, errConnectorRange
		}
	case http.StatusRequestedRangeNotSatisfiable:
		return true, errConnectorRange
	default:
		return res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if enc := res.Header.Get("Content-Encoding"); res.Uncompressed || (enc != "" && !strings.EqualFold(enc, "identity")) || len(res.Header.Values("Content-Encoding")) > 1 {
		return true, errConnectorRange
	}
	again, err = j.receive(s.Read(res.Body), res, have)
	return again, s.Err(err)
}

// stepReader reports progress four times a second at most.
type stepReader struct {
	r           io.Reader
	done, total int64
	step        func(done, total int64)
	at          time.Time
}

func (s *stepReader) Read(b []byte) (int, error) {
	n, err := s.r.Read(b)
	s.done += int64(n)
	if now := time.Now(); now.Sub(s.at) >= 250*time.Millisecond {
		s.at = now
		s.step(s.done, s.total)
	}
	return n, err
}

func (j *connectorJob) fromLanzou() error {
	want := ConnectorLanzouName(j.digest)
	p, _, err := j.lanzou(j.step).DownloadNewest(j.ctx, func(n string) bool { return n == want }, filepath.Dir(j.name), maxConnector)
	if err != nil {
		return err
	}
	defer p.Close()
	return j.unpack(p.ZipPath)
}

// unpack takes the component out of its ZIP.
func (j *connectorJob) unpack(path string) (err error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != workshopAsset {
		return errors.New("not RSC's archive")
	}
	r, err := z.File[0].Open()
	if err != nil {
		return err
	}
	defer r.Close()
	return j.stageReader(r)
}
func (j *connectorJob) stageReader(r io.Reader) (err error) {
	f, err := os.CreateTemp(filepath.Dir(j.name), ".incoming-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, io.LimitReader(r, maxConnector+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return j.install(f.Name())
}

var ErrConnectorIntegrity = errors.New("connector validation failed")

// useLocal stages bytes, never a program path: the same digest gate as GitHub
// applies before installation, and the player's original is never moved.
func (j *connectorJob) useLocal() bool {
	for _, name := range []string{workshopAsset, ConnectorLanzouName(j.digest)} {
		path := filepath.Join(j.beside, name)
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		j.refused = name // until it proves right
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxConnector {
			continue
		}
		if name != workshopAsset {
			if j.unpack(path) == nil {
				return true
			}
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		err = j.stageReader(f)
		f.Close()
		if err == nil {
			return true
		}
	}
	return false
}

func (j *connectorJob) previewComponent() error {
	dir, e := os.MkdirTemp(filepath.Dir(j.name), ".preview-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, workshopAsset)
	if e = betaPackage(j.ctx, steamboot.BetaRSC, path, j.digest, 0, signedPool, steamboot.Fetch); e != nil {
		return e
	}
	return j.install(path)
}
