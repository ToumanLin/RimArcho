package testkit

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// SaveSpec describes a synthetic save (12 §1.3): only <meta> and a token game block.
type SaveSpec struct {
	Game     string   // gameVersion; "" is the fixture's 1.6.4633 rev1261
	Mods     []string // packageIds in load order
	Names    []string // one per Mod; "" uses the packageId
	SteamIDs []string // one per Mod; "" writes 0
	CutOff   bool     // the file stops inside <game>, as after a crash
	// Compress stores the file as the Save File Compression Mod does (12 §1.3): "zstd",
	// "gzip" or "deflate" (raw); "" is plain XML. With CutOff, the compressed bytes are
	// what is cut: the whole save compressed, its last third missing.
	Compress string
	Damaged  bool // with Compress: bytes in the middle of the compressed data are overwritten
	ModTime  time.Time

	// The full read (12 §1.7 L1). Unset fields keep the token game block as it is.
	Ticks   int64  // ticksGame; 0 writes 60000 (day 1)
	World   string // world name; "" writes Synthetic
	Seed    string // world seed; with it, persistentRandomValue PRV is written too
	PRV     int
	Faction string // the player faction's name (a PlayerColony faction)
	Body    string // raw XML added at the end of <game>: pawns, things, Class="…" values
}

// SaveXML is the save's text.
func SaveXML(s SaveSpec) string {
	game := s.Game
	if game == "" {
		game = "1.6.4633 rev1261"
	}
	var ids, steam, names strings.Builder
	for i, m := range s.Mods {
		fmt.Fprintf(&ids, "<li>%s</li>", m)
		sid, name := "0", m
		if i < len(s.SteamIDs) && s.SteamIDs[i] != "" {
			sid = s.SteamIDs[i]
		}
		if i < len(s.Names) && s.Names[i] != "" {
			name = s.Names[i]
		}
		fmt.Fprintf(&steam, "<li>%s</li>", sid)
		fmt.Fprintf(&names, "<li>%s</li>", name)
	}
	ticks, world := s.Ticks, s.World
	if ticks == 0 {
		ticks = 60000
	}
	if world == "" {
		world = "Synthetic"
	}
	info := "<name>" + world + "</name>"
	if s.Seed != "" {
		info += fmt.Sprintf("<seedString>%s</seedString><persistentRandomValue>%d</persistentRandomValue>", s.Seed, s.PRV)
	}
	factions := ""
	if s.Faction != "" {
		factions = "<factionManager><allFactions><li><def>PlayerColony</def><name>" + s.Faction + "</name><loadID>1</loadID></li></allFactions></factionManager>"
	}
	x := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<savegame>
	<meta>
		<gameVersion>%s</gameVersion>
		<modIds>%s</modIds>
		<modSteamIds>%s</modSteamIds>
		<modNames>%s</modNames>
	</meta>
	<game>
		<tickManager><ticksGame>%d</ticksGame></tickManager>
		<world><info>%s</info>%s</world>%s
	</game>
</savegame>
`, game, ids.String(), steam.String(), names.String(), ticks, info, factions, s.Body)
	if s.CutOff {
		x = x[:strings.Index(x, "<world>")+len("<world><in")]
	}
	return x
}

// SaveBytes is the save's file: SaveXML, compressed as s.Compress says.
func SaveBytes(s SaveSpec) []byte {
	if s.Compress == "" {
		return []byte(SaveXML(s))
	}
	cut := s.CutOff
	s.CutOff = false
	b := Compress(s.Compress, []byte(SaveXML(s)))
	if s.Damaged {
		for i := len(b) / 2; i < len(b)/2+16 && i < len(b); i++ {
			b[i] ^= 0x5a
		}
	}
	if cut {
		b = b[:len(b)*2/3]
	}
	return b
}

// Compress compresses b as format ("zstd", "gzip" or raw "deflate") in one stream, as
// the Save File Compression Mod writes a save.
func Compress(format string, b []byte) []byte {
	var out bytes.Buffer
	var w io.WriteCloser
	var err error
	switch format {
	case "zstd":
		w, err = zstd.NewWriter(&out, zstd.WithEncoderConcurrency(1))
	case "gzip":
		w = gzip.NewWriter(&out)
	case "deflate":
		w, err = flate.NewWriter(&out, flate.DefaultCompression)
	default:
		panic("testkit: no compression " + format)
	}
	if err != nil {
		panic(err)
	}
	if _, err := w.Write(b); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// SavesDir is the fixture's game Saves folder.
func (e *Env) SavesDir() string { return filepath.Join(e.UserData, "Saves") }

// WriteSave writes a save into the fixture's Saves folder and returns its path. Its
// modification time is s.ModTime, else the fake clock minus a minute (so it is not being
// written).
func (e *Env) WriteSave(file string, s SaveSpec) string {
	e.T.Helper()
	p := filepath.Join(e.SavesDir(), file)
	e.WriteFile(p, string(SaveBytes(s)))
	at := s.ModTime
	if at.IsZero() {
		at = e.Now().Add(-time.Minute)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		e.T.Fatal(err)
	}
	return p
}
