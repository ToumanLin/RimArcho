package app

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"filippo.io/age"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
	"github.com/ToumanLin/RimArcho/internal/store"
)

//go:embed samples.pub
var sampleRecipient string

const sampleEndpoint = "https://feedback.zixianz.com/suspect"

func SuspectUploadAvailable() bool {
	_, err := age.ParseX25519Recipient(strings.TrimSpace(sampleRecipient))
	return err == nil && feedback.SuspectURL() == sampleEndpoint
}

var errSampleChanged = errors.New("Source data changed. Preview it again.")

// SuspectUploadError means the report succeeded; only retry the attachment.
type SuspectUploadError struct{ Number int }

func (e *SuspectUploadError) Error() string {
	if e.Number == 0 {
		return "Report sent. The relay did not accept attachments."
	}
	return "Report sent. File upload interrupted. Retry the attachment within 30 minutes."
}

func readSamples(ctx context.Context, dir string, s feedback.Suspect) ([]byte, error) {
	if s.Truncated || len(s.Files) == 0 || len(s.Files) > 12 {
		return nil, errSampleChanged
	}
	var data []byte
	for _, item := range s.Files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if item.Size < 0 || item.Size > samplebox.MaxBytes-int64(len(data)) {
			return nil, errSampleChanged
		}
		f, err := modsec.OpenEvidence(dir, item.Path)
		if err != nil {
			return nil, errSampleChanged
		}
		b, err := io.ReadAll(io.LimitReader(f, item.Size+1))
		f.Close()
		digest := sha256.Sum256(b)
		if err != nil || int64(len(b)) != item.Size || hex.EncodeToString(digest[:]) != item.SHA256 {
			return nil, errSampleChanged
		}
		data = append(data, b...)
	}
	return data, nil
}

// UploadSuspect is separate from SendSuspect so ordinary reports never attach a file.
func (a *App) UploadSuspect(ctx context.Context, m *store.Mod, s feedback.Suspect, progress func(done, total int64)) error {
	if !SuspectUploadAvailable() {
		return errSampleChanged
	}
	current, err := a.SuspectFor(m, s.Note)
	if err != nil || current.Body() != s.Body() {
		return errSampleChanged
	}
	return a.submitSamples(ctx, m.RealPath, m.DisplayName(), s, sampleEndpoint, strings.TrimSpace(sampleRecipient), progress)
}

func (a *App) submitSamples(ctx context.Context, dir, name string, s feedback.Suspect, endpoint, key string, progress func(int64, int64)) error {
	b, err := readSamples(ctx, dir, s)
	if err != nil {
		return err
	}
	receipt, err := a.sendSuspectReceipt(ctx, s, name, endpoint, true)
	if err != nil && !errors.Is(err, ErrSuspectReceipt) {
		return err
	}
	return errors.Join(err, a.uploadSamples(ctx, receipt, s, b, endpoint, key, progress))
}

func (a *App) uploadSamples(ctx context.Context, receipt feedback.SuspectReceipt, s feedback.Suspect, b []byte, endpoint, key string, progress func(int64, int64)) error {
	n := receipt.Number
	if n <= 0 || receipt.UploadToken == "" {
		return &SuspectUploadError{}
	}
	sealed, err := samplebox.Seal(key, n, s.Files, b)
	if err != nil {
		return &SuspectUploadError{}
	}
	job := &sampleJob{endpoint: endpoint + "/upload/" + strconv.Itoa(n), token: receipt.UploadToken, body: sealed}
	id := sampleID{a.Home, n}
	return job.send(ctx, id, progress)
}

// Keep only failed ciphertext in memory; retries must send identical bytes, never
// re-open a player's files, repeat the report or write a bearer secret to disk.
type sampleID struct {
	home   string
	number int
}
type sampleJob struct {
	endpoint, token string
	body            []byte
	expires         time.Time
	timer           *time.Timer
}

var sampleQueue = struct {
	sync.Mutex
	jobs map[sampleID]*sampleJob
}{jobs: make(map[sampleID]*sampleJob)}

func (j *sampleJob) send(ctx context.Context, id sampleID, progress func(int64, int64)) error {
	if netcfg.UploadChunks(ctx, j.endpoint, j.token, j.body, progress) == nil {
		return nil
	}
	sampleQueue.Lock()
	defer sampleQueue.Unlock()
	if j.expires.IsZero() {
		j.expires = time.Now().Add(30 * time.Minute)
	}
	if len(sampleQueue.jobs) >= 3 || !time.Now().Before(j.expires) {
		return &SuspectUploadError{}
	}
	sampleQueue.jobs[id] = j
	// not scheduled: drop this interrupted transfer from memory, never start network work.
	j.timer = time.AfterFunc(time.Until(j.expires), func() {
		sampleQueue.Lock()
		defer sampleQueue.Unlock()
		if sampleQueue.jobs[id] == j {
			delete(sampleQueue.jobs, id)
		}
	})
	return &SuspectUploadError{Number: id.number}
}

func (a *App) RetrySuspectUpload(ctx context.Context, number int, progress func(done, total int64)) error {
	id := sampleID{a.Home, number}
	sampleQueue.Lock()
	j := sampleQueue.jobs[id]
	if j != nil {
		j.timer.Stop()
	}
	delete(sampleQueue.jobs, id)
	sampleQueue.Unlock()
	if j == nil || !time.Now().Before(j.expires) {
		return errors.New("This attachment is no longer available for retry.")
	}
	return j.send(ctx, id, progress)
}
