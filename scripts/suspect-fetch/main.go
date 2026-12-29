// Maintainer-only. Fetch ciphertext online; open it separately on an isolated machine.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
)

func main() {
	n := flag.Int("report", 0, "report number")
	out := flag.String("out", "", "new ciphertext file, or new directory for offline inspection")
	input := flag.String("in", "", "encrypted sample (offline mode)")
	key := flag.String("identity", "", "offline age-keygen file")
	flag.Parse()
	if *n <= 0 || *out == "" || (*input == "") != (*key == "") || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if *input != "" {
		err = inspect(*n, *input, *key, *out)
	} else {
		err = fetch(*n, *out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func fetch(n int, out string) error {
	token := os.Getenv("SUSPECT_SAMPLE_READER")
	if token == "" {
		return errors.New("set SUSPECT_SAMPLE_READER for the maintainer download")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("https://feedback.zixianz.com/suspect/upload/%d/sample", n), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		return errors.New("sample download failed")
	}
	defer res.Body.Close()
	return saveResponse(res, out)
}

func saveResponse(res *http.Response, out string) error {
	if res.StatusCode != 200 {
		return fmt.Errorf("sample unavailable: HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, samplebox.MaxWire+1))
	if err != nil || len(b) > samplebox.MaxWire || !bytes.HasPrefix(b, []byte("age-encryption.org/v1\n")) {
		return errors.New("invalid ciphertext")
	}
	size, digest := res.Header.Values("X-Upload-Size"), res.Header.Values("X-Upload-SHA256")
	if len(size) != 1 || size[0] != strconv.Itoa(len(b)) || len(digest) != 1 || digest[0] != fmt.Sprintf("%x", sha256.Sum256(b)) {
		return errors.New("missing or mismatched ciphertext size or SHA-256")
	}
	return save(out, b)
}

func inspect(n int, in, keyfile, out string) error {
	key, err := os.ReadFile(keyfile)
	if err != nil {
		return err
	}
	var id *age.X25519Identity
	for line := range strings.Lines(string(key)) {
		if strings.HasPrefix(line, "AGE-SECRET-KEY-") {
			id, err = age.ParseX25519Identity(strings.TrimSpace(line))
			break
		}
	}
	if id == nil || err != nil {
		return errors.New("expected a dedicated age X25519 identity")
	}
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, samplebox.MaxWire+1))
	if err != nil {
		return err
	}
	files, data, err := samplebox.Open(id, n, b)
	if err != nil {
		return err
	}
	if err = os.Mkdir(out, 0700); err != nil {
		return err
	}
	for i, item := range files {
		if err = save(filepath.Join(out, fmt.Sprintf("%02d.sample", i+1)), data[:item.Size]); err != nil {
			return err
		}
		data = data[item.Size:]
	}
	m, err := json.MarshalIndent(files, "", "  ")
	if err != nil {
		return err
	}
	return save(filepath.Join(out, "evidence.json"), m)
}

func save(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != int64(len(data)) {
		return errors.New("file missing after write; check antivirus quarantine")
	}
	return nil
}
