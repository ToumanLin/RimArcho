package netcfg

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const uploadChunkSize = 1 << 20

func uploadEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || raw != u.Scheme+"://"+u.Host+u.Path {
		return false
	}
	if u.Scheme != "https" || u.Host != "feedback.zixianz.com" {
		if !testing.Testing() || !Loopback(u.Hostname()) || (u.Scheme != "http" && u.Scheme != "https") {
			return false
		}
	}
	number, ok := strings.CutPrefix(u.Path, "/suspect/upload/")
	n, err := strconv.ParseUint(number, 10, 64)
	return ok && err == nil && n > 0 && number[0] != '0'
}

type chunkUpload struct {
	transport *http.Transport
	endpoint  string
	headers   http.Header
}

// UploadChunks resumes the same ciphertext with its dedicated upload token.
// Progress counts acknowledged bytes, including those already at the relay.
// Only a nil return confirms completion.
func UploadChunks(ctx context.Context, endpoint, token string, ciphertext []byte, progress func(done, total int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !uploadEndpoint(endpoint) || strings.TrimSpace(token) == "" || len(ciphertext) == 0 || len(ciphertext) > 21<<20 {
		return errors.New("invalid upload parameters")
	}
	ctx = WithPriority(ctx, PriorityBackground)
	u := chunkUpload{FeedbackTCP(nil, ""), endpoint, make(http.Header)}
	defer u.transport.CloseIdleConnections()
	u.headers.Set("Authorization", "Bearer "+token)
	u.headers.Set("X-Upload-SHA256", fmt.Sprintf("%x", sha256.Sum256(ciphertext)))
	u.headers.Set("X-Upload-Size", strconv.Itoa(len(ciphertext)))
	data, err := u.exchange(ctx, http.MethodGet, "", nil)
	if err != nil {
		return err
	}
	var status struct {
		Received []*int
		Complete *bool
	}
	invalid := errors.New("invalid upload status")
	if json.Unmarshal(data, &status) != nil || status.Complete == nil || status.Received == nil {
		return invalid
	}
	received := make([]bool, (len(ciphertext)+uploadChunkSize-1)/uploadChunkSize)
	done := 0
	for _, index := range status.Received {
		if index == nil {
			return invalid
		}
		i := *index
		if i < 0 || i >= len(received) || received[i] {
			return invalid
		}
		received[i] = true
		done += min(uploadChunkSize, len(ciphertext)-i*uploadChunkSize)
	}
	report := func() {
		if progress != nil {
			progress(int64(done), int64(len(ciphertext)))
		}
	}
	if *status.Complete {
		done = len(ciphertext)
		report()
		return nil
	}
	report()
	for i, present := range received {
		if present {
			continue
		}
		start := i * uploadChunkSize
		part := ciphertext[start:min(start+uploadChunkSize, len(ciphertext))]
		if _, err := u.exchange(ctx, http.MethodPut, "/"+strconv.Itoa(i), part); err != nil {
			return err
		}
		done += len(part)
		report()
	}
	data, err = u.exchange(ctx, http.MethodPost, "/complete", nil)
	if err != nil {
		return err
	}
	var ack struct{ OK, Complete bool }
	if json.Unmarshal(data, &ack) != nil || !ack.OK || !ack.Complete {
		return invalid
	}
	return nil
}

// All three operations are idempotent. Yield the file slot between attempts
// and chunks so a queued download can run first.
func (u *chunkUpload) exchange(ctx context.Context, method, suffix string, body []byte) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		data, retry, err := u.attempt(ctx, method, suffix, body)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !retry || attempt == 2 {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond << attempt):
		}
	}
}

func (u *chunkUpload) attempt(ctx context.Context, method, suffix string, body []byte) ([]byte, bool, error) {
	ctx, release, err := BeginTransfer(ctx, true)
	if err != nil {
		return nil, false, err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, u.endpoint+suffix, bytes.NewReader(body))
	if err != nil {
		return nil, false, errors.New("invalid upload request")
	}
	req.Header = u.headers.Clone()
	if method == http.MethodPut {
		req.Header.Set("X-Chunk-SHA256", fmt.Sprintf("%x", sha256.Sum256(body)))
	}
	// One hop only: no redirects, mirror recovery or transfer observations.
	res, err := u.transport.RoundTrip(req)
	if err != nil {
		return nil, true, errors.New("upload connection failed")
	}
	defer res.Body.Close()
	code := res.StatusCode
	if code < 200 || code >= 300 {
		retry := code == 408 || code == 429 || code >= 500 && code < 600
		return nil, retry && res.Header.Get("Retry-After") == "", fmt.Errorf("upload HTTP %d", code)
	}
	const limit = 4096
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, true, errors.New("upload response interrupted")
	}
	if len(data) > limit {
		return nil, false, errors.New("upload response too large")
	}
	return data, false, nil
}
