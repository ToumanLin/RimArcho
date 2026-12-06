// translationmap writes the public translation map (05 §5.8) for the repository
// ToumanLin/rimarcho-translationmap: the same map RimArcho builds from steamDB
// (app.BuildPackMap), with where it came from and how many entries each language has.
//
//	go run ./scripts/translationmap -out translationmap.json [-steamdb steamDB.json]
//
// An -out ending in .gz is gzip: the copy Archo Monitor carries (Corpus/translationmap.json.gz,
// monitor/build.ps1).
//
// Without -steamdb it downloads RimSort's steamDB (CC0, 08 §2.3).
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

const steamDBURL = "https://raw.githubusercontent.com/RimSort/Steam-Workshop-Database/main/steamDB.json"

// file is the published file: version 1.
type file struct {
	Version   int                            `json:"version"`
	Generated string                         `json:"generated"`
	SteamDB   int64                          `json:"steamdb"` // the steamDB version it was built from: which copy is newest
	Source    string                         `json:"source"`
	Counts    map[string]int                 `json:"counts"`
	Langs     map[string]map[string][]string `json:"langs"`
	Titles    map[string]string              `json:"titles"`
}

func main() {
	out := flag.String("out", "translationmap.json", "file to write")
	src := flag.String("steamdb", "", "a steamDB.json on disk (default: download it)")
	flag.Parse()
	if err := run(*out, *src); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(out, src string) error {
	b, err := readSteamDB(src)
	if err != nil {
		return err
	}
	pm, err := app.BuildPackMap(b)
	if err != nil {
		return fmt.Errorf("steamDB: %w", err)
	}
	f := file{Version: 1, Generated: time.Now().UTC().Format(time.RFC3339), Source: steamDBURL, SteamDB: pm.SteamDB,
		Counts: map[string]int{}, Langs: pm.Langs, Titles: pm.Titles}
	for l, m := range pm.Langs {
		f.Counts[l] = len(m)
	}
	if src != "" {
		f.Source = "steamDB file " + src
	}
	j, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	j = append(j, '\n')
	if strings.HasSuffix(out, ".gz") {
		var z bytes.Buffer
		w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		w.Write(j)
		if err := w.Close(); err != nil {
			return err
		}
		j = z.Bytes()
	}
	tmp := out + ".tmp"
	if err := os.WriteFile(tmp, j, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, out)
}

func readSteamDB(src string) ([]byte, error) {
	var b []byte
	var err error
	if src != "" {
		b, err = os.ReadFile(src)
	} else {
		c := &http.Client{Timeout: 10 * time.Minute}
		var r *http.Response
		if r, err = c.Get(steamDBURL); err != nil {
			return nil, err
		}
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", steamDBURL, r.Status)
		}
		b, err = io.ReadAll(io.LimitReader(r.Body, 512<<20))
	}
	if err != nil {
		return nil, err
	}
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		if b, err = io.ReadAll(z); err != nil {
			return nil, err
		}
	}
	return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), nil
}
