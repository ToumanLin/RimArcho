package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// The checkpoint detects a changed prefix, not a trusted program. Only the
// release pin, checked again on the whole file by install, can authorize that.
type connectorPrefix struct {
	Digest, Checksum, Tag string
	Size, Total           int64
	sum                   hash.Hash
}

func (j *connectorJob) checkpoint() string { return j.part() + ".json" }

func (j *connectorJob) discardPart() {
	j.kept = connectorPrefix{}
	for _, path := range []string{j.part(), j.checkpoint()} {
		if st, err := os.Lstat(path); err == nil && !st.IsDir() {
			os.Remove(path)
		}
	}
}

// Use a strong validator when the carrier supplies one. A mirror without
// validators still serves the same digest-pinned asset.
func connectorTag(tag string) string {
	if len(tag) < 2 || len(tag) > 256 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		return ""
	}
	for _, c := range tag[1 : len(tag)-1] {
		if c < 33 || c > 126 || c == '"' {
			return ""
		}
	}
	return tag
}

func (p connectorPrefix) matches(res *http.Response) bool {
	return len(res.Header.Values("Content-Range")) == 1 &&
		res.Header.Get("Content-Range") == fmt.Sprintf("bytes %d-%d/%d", p.Size, p.Total-1, p.Total) &&
		(res.ContentLength < 0 || res.ContentLength == p.Total-p.Size) &&
		(p.Tag == "" || (len(res.Header.Values("ETag")) == 1 && res.Header.Get("ETag") == p.Tag))
}

// Missing or inconsistent checkpoints are disposable. A local I/O error
// (e.g. no room for the private copy) must not destroy a valid download.
func (j *connectorJob) restorePrefix() (bool, error) {
	st, err := os.Lstat(j.checkpoint())
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 2048 {
		return false, nil
	}
	data, err := os.ReadFile(j.checkpoint())
	if err != nil {
		return false, err
	}
	var p connectorPrefix
	if json.Unmarshal(data, &p) != nil || p.Digest != j.digest || p.Tag != connectorTag(p.Tag) ||
		p.Size <= 0 || p.Size >= p.Total || p.Total > maxConnector {
		return false, nil
	}
	st, err = os.Lstat(j.part())
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() < p.Size || st.Size() > maxConnector {
		return false, nil
	}

	// Copy only the checkpointed bytes to a private file before appending.
	// This drops a crash tail and avoids writing through a pre-existing hard link.
	f, err := os.CreateTemp(filepath.Dir(j.name), ".prefix-")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	src, err := os.Open(j.part())
	if err != nil {
		f.Close()
		return false, err
	}
	p.sum = sha256.New()
	_, err = io.CopyN(io.MultiWriter(f, p.sum), src, p.Size)
	src.Close()
	if err = errors.Join(err, f.Close()); err != nil {
		return false, err
	}
	if fmt.Sprintf("%x", p.sum.Sum(nil)) != p.Checksum {
		return false, nil
	}
	if err = os.Rename(f.Name(), j.part()); err != nil {
		return false, err
	}
	j.kept = p
	return true, nil
}

func (j *connectorJob) savePrefix(p connectorPrefix) error {
	p.Checksum = fmt.Sprintf("%x", p.sum.Sum(nil))
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err = writeFileAtomic(j.checkpoint(), b); err != nil {
		return err
	}
	j.kept = p
	return nil
}

// Checkpoint during a long response too: a killed process never gets a
// read error. On restart only the last recorded boundary is recoverable.
func (j *connectorJob) stream(f *os.File, body io.Reader, p *connectorPrefix, replacement bool) error {
	limit := p.Total
	if limit == 0 {
		limit = maxConnector
	}
	r := &stepReader{r: io.LimitReader(body, limit-p.Size+1), done: p.Size, total: p.Total, step: j.step}
	out := io.MultiWriter(f, p.sum)
	const block = 4 << 20
	for {
		n, err := io.Copy(out, io.LimitReader(r, block))
		p.Size += n
		if err != nil || n < block || p.Size > limit {
			return err
		}
		if !replacement && p.Size < p.Total {
			if err := j.savePrefix(*p); err != nil {
				return err
			}
		}
	}
}

// receive writes a range only after matches. A server ignoring Range must
// beat the saved prefix before its interrupted replacement is worth keeping.
func (j *connectorJob) receive(body io.Reader, res *http.Response, have int64) (bool, error) {
	p := j.kept
	replacement := have == 0 && p.Size > 0
	var f *os.File
	var err error
	switch {
	case replacement:
		f, err = os.CreateTemp(filepath.Dir(j.name), ".restart-")
	case have == 0:
		f, err = os.OpenFile(j.part(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	default:
		f, err = os.OpenFile(j.part(), os.O_APPEND|os.O_WRONLY, 0600)
	}
	if err != nil {
		return false, err
	}
	if replacement {
		defer os.Remove(f.Name())
	}
	if have == 0 {
		p = connectorPrefix{Digest: j.digest, Total: max(0, res.ContentLength), Tag: connectorTag(res.Header.Get("ETag")), sum: sha256.New()}
	}
	err = j.stream(f, body, &p, replacement)
	if closeErr := f.Close(); closeErr != nil {
		return false, closeErr
	}
	if p.Size > maxConnector || (p.Total > 0 && p.Size > p.Total) {
		if !replacement {
			j.discardPart()
		}
		return false, errors.New("RSC exceeded the expected length")
	}
	if p.Total > 0 && p.Size < p.Total && err == nil {
		err = io.ErrUnexpectedEOF
	}
	if err != nil && (p.Size == 0 || p.Total == 0 || (replacement && p.Size <= j.kept.Size)) {
		if !replacement {
			j.discardPart()
		}
		return true, err
	}
	if p.Size == p.Total && p.Total > 0 {
		// Even a read error on the final byte can leave a complete file.
		// The pin, not EOF, decides whether it can be installed.
		err = nil
	}
	if replacement {
		if err == nil && !checkedConnector(f.Name(), j.digest) {
			return false, ErrConnectorIntegrity
		}
		if e := os.Rename(f.Name(), j.part()); e != nil {
			return false, e
		}
	}
	if err != nil {
		if e := j.savePrefix(p); e != nil {
			return false, e
		}
		return true, err
	}
	return false, nil
}
