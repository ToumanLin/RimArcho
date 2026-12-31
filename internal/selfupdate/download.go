package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const maxDownload = 200 << 20

var ErrChecksum = errors.New("the download does not match its checksum")

// ParseSum finds a sha256sum entry by basename, or accepts one bare hash.
func ParseSum(b []byte, name string) (string, error) {
	var lines []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	for _, line := range lines {
		if len(line) < 64 {
			continue
		}
		hash := line[:64]
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		if len(lines) == 1 && len(line) == 64 {
			return strings.ToLower(hash), nil
		}
		if len(line) < 67 || (line[64:66] != "  " && line[64:66] != " *") {
			continue
		}
		entry := path.Base(strings.ReplaceAll(line[66:], `\`, "/"))
		if strings.EqualFold(entry, name) {
			return strings.ToLower(hash), nil
		}
	}
	return "", fmt.Errorf("checksum file has no valid sha256 for %q", name)
}

// Download verifies a cached zip or streams a new one into an atomic .part file.
func (c *Client) Download(ctx context.Context, r *Release, dir string, progress func(done, total int64)) (result string, err error) {
	return c.download(ctx, r, dir, nil, progress)
}

// DownloadWithChecksum reuses an already fetched GitHub sidecar, so a failed ZIP
// transfer cannot lose that checksum before a mirror fallback (17 §5.1).
func (c *Client) DownloadWithChecksum(ctx context.Context, r *Release, dir string, checksum []byte, progress func(done, total int64)) (string, error) {
	return c.download(ctx, r, dir, checksum, progress)
}

func (c *Client) download(ctx context.Context, r *Release, dir string, checksum []byte, progress func(done, total int64)) (result string, err error) {
	if r == nil || !safeAssetName(r.Zip.Name) {
		return "", errors.New("release has an invalid archive name")
	}
	zipPath := filepath.Join(dir, r.Zip.Name)
	part := zipPath + ".part"
	defer func() {
		if err != nil {
			for _, name := range []string{part, zipPath} {
				if e := os.Remove(name); e != nil && !errors.Is(e, os.ErrNotExist) {
					err = errors.Join(err, e)
				}
			}
		}
	}()
	if err := r.Installable(); err != nil {
		return "", err
	}
	if r.Zip.Size > maxDownload {
		return "", errors.New("release archive exceeds 200 MB")
	}
	b := checksum
	if b == nil {
		b, err = c.Checksum(ctx, r)
		if err != nil {
			return "", err
		}
	}
	want, err := ParseSum(b, r.Zip.Name)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if info, err := os.Lstat(zipPath); err == nil && info.Mode().IsRegular() && info.Size() <= maxDownload {
		if err := VerifyLocal(ctx, zipPath, r.Zip.Name, b, r.Zip.Size); err == nil {
			if err := removeIfExists(part); err != nil {
				return "", err
			}
			if progress != nil {
				progress(info.Size(), max(r.Zip.Size, 0))
			}
			return zipPath, nil
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := removeIfExists(zipPath); err != nil {
		return "", err
	}
	if err := removeIfExists(part); err != nil {
		return "", err
	}
	// Preserve the caller's transport, cookies and redirects, but not its metadata timeout:
	// the archive may take as long as it keeps moving (17 §2.2).
	client := http.Client{}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	client.Timeout = 0
	if c.Observe != nil {
		end := c.Observe(r.Zip.URL, "release-asset")
		defer func() { end(err) }()
	}
	// Only stop this attempt. The caller still needs its context and the same
	// trusted checksum for any permitted fallback (17 §5.1).
	attempt, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := c.request(attempt, r.Zip.URL)
	if err != nil {
		return "", err
	}
	do := (*http.Client).Do
	if c.Steady != nil {
		do = c.Steady
	}
	// not scheduled: deadline for this archive request only.
	timer := time.AfterFunc(archiveHeaderWait, cancel)
	resp, err := do(&client, req)
	if !timer.Stop() {
		if err == nil {
			resp.Body.Close()
		}
		return "", stallError(ctx)
	}
	if err != nil {
		return "", fmt.Errorf("archive download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("archive download: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxDownload {
		return "", errors.New("release archive exceeds 200 MB")
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	body := &archiveReader{parent: ctx, timer: timer, src: resp.Body, remaining: r.Zip.Size}
	done, copyErr := copyDownload(ctx, io.MultiWriter(f, h), body, max(r.Zip.Size, 0), progress)
	closeErr := f.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", err
	}
	if c.Verifying != nil {
		c.Verifying()
	}
	if err := verifyDigest(want, hex.EncodeToString(h.Sum(nil)), done, r.Zip.Size); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.Rename(part, zipPath); err != nil {
		return "", err
	}
	return zipPath, nil
}

// Checksum fetches only the exact release's sidecar, even if its ZIP cannot be
// downloaded. Callers must verify obtained bytes with VerifyLocal (17 §5.1).
func (c *Client) Checksum(ctx context.Context, r *Release) ([]byte, error) {
	if r == nil || r.Sum.URL == "" {
		return nil, errors.New("release has no checksum file")
	}
	resp, err := c.get(ctx, c.metadataClient(), r.Sum.URL)
	if err != nil {
		return nil, fmt.Errorf("checksum download: %w", err)
	}
	b, readErr := readLimited(resp.Body, 64<<10)
	err = errors.Join(readErr, resp.Body.Close())
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checksum download: HTTP %d", resp.StatusCode)
	}
	if err != nil {
		return nil, fmt.Errorf("checksum download: %w", err)
	}
	return b, nil
}

// VerifyLocal checks an archive against its sidecar. A positive size is the GitHub
// asset size; zero checks the checksum without a declared byte count.
func VerifyLocal(ctx context.Context, zipPath, name string, checksum []byte, size int64) error {
	want, err := ParseSum(checksum, name)
	if err != nil {
		return err
	}
	info, err := os.Lstat(zipPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxDownload {
		return errors.New("release archive must be a regular file of at most 200 MB")
	}
	hash, got, err := hashFile(ctx, zipPath)
	if err != nil {
		return err
	}
	return verifyDigest(want, hash, got, size)
}

// verifyDigest checks the downloaded archive (a zip, or a tarball on Linux) against the
// release's size and checksum. The sizes are said in MB, as the player reads them (Linux
// VM round 2026-12-14: "zip size mismatch: got 17593622, want 56564365" for a .tar.gz).
func verifyDigest(want, hash string, got, size int64) error {
	if size > 0 && got != size {
		g, w := sizeMB(got), sizeMB(size)
		if g == w { // a few bytes apart
			g, w = fmt.Sprintf("%d bytes", got), fmt.Sprintf("%d bytes", size)
		}
		return fmt.Errorf("The downloaded release archive is %s, but the release says %s", g, w)
	}
	if hash != want {
		return fmt.Errorf("archive verification: %w", ErrChecksum)
	}
	return nil
}

// sizeMB is a byte count in MB with one decimal, in bytes when under 0.1 MB.
func sizeMB(n int64) string {
	if n < 100<<10 {
		return fmt.Sprintf("%d bytes", n)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

func safeAssetName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\:`) &&
		!strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ")
}

func removeIfExists(name string) error {
	err := os.Remove(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func hashFile(ctx context.Context, name string) (string, int64, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := copyDownload(ctx, h, f, 0, nil)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func copyDownload(ctx context.Context, w io.Writer, r io.Reader, total int64, progress func(int64, int64)) (int64, error) {
	buf := make([]byte, 64<<10)
	var done, reported int64
	lastReport := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return done, err
		}
		n, readErr := r.Read(buf)
		if done+int64(n) > maxDownload {
			return done, errors.New("release archive exceeds 200 MB")
		}
		if n > 0 {
			written, err := w.Write(buf[:n])
			done += int64(written)
			if err != nil {
				return done, err
			}
			if written != n {
				return done, io.ErrShortWrite
			}
			// A trickle may never reach the byte threshold before fallback.
			if progress != nil && (done-reported >= 64<<10 || time.Since(lastReport) >= time.Second) {
				progress(done, total)
				reported = done
				lastReport = time.Now()
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				return done, readErr
			}
			if err := ctx.Err(); err != nil {
				return done, err
			}
			if progress != nil {
				progress(done, total)
			}
			return done, nil
		}
	}
}
