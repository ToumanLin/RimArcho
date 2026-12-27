// translationmap writes the public translation map (05 §5.8) for the repository
// ToumanLin/rimarcho-translationmap: the same map RimArcho builds from steamDB
// (app.BuildPackMap), with where it came from and how many entries each language has.
//
//	go run ./scripts/translationmap -out translationmap.json [-steamdb steamDB.json]
//
// An -out ending in .gz is gzip: the copy Archo Monitor carries (Corpus/translationmap.json.gz,
// monitor/build.ps1).
//
// Without -steamdb it downloads RimSort's steamDB (CC0, 08 §2.3). It then adds the translation
// bundles (app.Bundles: which Mods each translates, by Workshop ID, from its published
// LoadFolders.xml); one it cannot read fails the run, so the published map keeps them.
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
	var bundles []string
	for _, bd := range app.Bundles {
		lf, err := get(bd.LoadFolders, 64<<20)
		if err != nil {
			return fmt.Errorf("bundle %s: %w", bd.Title, err)
		}
		n, err := pm.AddBundle(bd, lf)
		if err != nil || n == 0 {
			return fmt.Errorf("bundle %s: %d Mods, %v", bd.Title, n, err)
		}
		bundles = append(bundles, bd.LoadFolders)
	}
	f := file{Version: 1, Generated: time.Now().UTC().Format(time.RFC3339), Source: steamDBURL, SteamDB: pm.SteamDB,
		Counts: map[string]int{}, Langs: pm.Langs, Titles: pm.Titles}
	for l, m := range pm.Langs {
		f.Counts[l] = len(m)
	}
	if src != "" {
		f.Source = "steamDB file " + src
	}
	if len(bundles) > 0 {
		f.Source += "; bundles: " + strings.Join(bundles, ", ")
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
		b, err = get(steamDBURL, 512<<20)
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

// get downloads url, at most limit bytes.
func get(url string, limit int64) ([]byte, error) {
	c := &http.Client{Timeout: 10 * time.Minute}
	return fetchMap(c, url, limit, time.Sleep)
}
func fetchMap(c *http.Client, url string, limit int64, pause func(time.Duration)) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		r, err := c.Get(url)
		if err == nil && attempt < 2 && (r.StatusCode == 502 || r.StatusCode == 503 || r.StatusCode == 504) {
			r.Body.Close()
			pause(time.Second << attempt)
			continue
		}
		if err != nil {
			return nil, err
		}
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", url, r.Status)
		}
		return io.ReadAll(io.LimitReader(r.Body, limit))
	}
}
