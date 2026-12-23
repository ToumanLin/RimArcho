// readmelinks points the READMEs in a release's folder at this version on GitHub where they
// link to files the release does not carry (docs/, UserGuide/, pictures), so that the links
// work beside the program as they do in the repository. Links to files it carries stay.
package main

import (
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const repository = "https://github.com/ToumanLin/RimArcho"

func main() {
	dir := flag.String("dir", "", "folder with README*.md, as it ships")
	version := flag.String("version", "", "release version, without v")
	flag.Parse()
	if *dir == "" || *version == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := rewrite(*dir, *version); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rewrite(dir, version string) error {
	files, err := filepath.Glob(filepath.Join(dir, "README*.md"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no README*.md in %s", dir)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		out := links(string(b), version, func(name string) bool {
			_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
			return err == nil
		})
		if err := os.WriteFile(f, []byte(out), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// linkRe finds a Markdown link's or image's target, and an HTML src, srcset or href.
var linkRe = regexp.MustCompile(`(\]\(|\b(?:src|srcset|href)=")([^)"\s]+)`)

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// links rewrites text's relative links to files the release does not have.
func links(text, version string, has func(name string) bool) string {
	return linkRe.ReplaceAllStringFunc(text, func(m string) string {
		p := linkRe.FindStringSubmatch(m)
		target := p[2]
		name, anchor, _ := strings.Cut(target, "#")
		if name == "" || strings.HasPrefix(name, "/") || schemeRe.MatchString(name) || has(name) {
			return m
		}
		kind := "/blob/v"
		switch strings.ToLower(path.Ext(name)) {
		case ".webp", ".png", ".gif", ".jpg", ".svg":
			kind = "/raw/v"
		}
		u := repository + kind + version + "/" + path.Clean(name)
		if anchor != "" {
			u += "#" + anchor
		}
		return p[1] + u
	})
}
