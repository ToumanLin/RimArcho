package gametest

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// Waylith pads level names to five characters after one space: "12:00:00  INFO", "12:00:00 ERROR".
	consoleMessage = regexp.MustCompile(`^(\d\d:\d\d:\d\d) {1,2}(INFO|WARN|ERROR|DEBUG|TRACE|FATAL|CRIT) (.*)$`)
	consoleTime    = regexp.MustCompile(`^\d\d:\d\d:\d\d `)
	versionRev     = regexp.MustCompile(`^(\d+\.\d+\.\d+) rev(\d+)$`)
	consoleColour  = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

// ConsoleCategory is the category a converted console line carries, where the game's own log
// names the logger ("[Verse]", "[GraphicsDevice]").
const ConsoleCategory = "[Console]"

// consoleLog streams Waylith console output in the file format (20 §2).
type consoleLog struct {
	w       io.Writer
	date    string
	pending []byte
	// decode reads a line that is not UTF-8: the system ANSI code page by default.
	decode func([]byte) string
}

func newConsoleLog(w io.Writer, version string, now time.Time) (*consoleLog, error) {
	version = strings.TrimSpace(version)
	version = versionRev.ReplaceAllString(version, `${1}.${2}`)
	_, err := fmt.Fprintf(w, "=== Waylith log ===\nVersion:   %s\n\n", version)
	return &consoleLog{w: w, date: now.Format("2006-01-02"), decode: decodeANSI}, err
}

func (c *consoleLog) Write(p []byte) (int, error) {
	c.pending = append(c.pending, p...)
	for {
		i := bytes.IndexByte(c.pending, '\n')
		if i < 0 {
			return len(p), nil
		}
		if err := c.line(c.pending[:i]); err != nil {
			return 0, err
		}
		c.pending = c.pending[i+1:]
	}
}

func (c *consoleLog) flush() error {
	if len(c.pending) == 0 {
		return nil
	}
	err := c.line(c.pending)
	c.pending = nil
	return err
}

func (c *consoleLog) line(b []byte) error {
	b = bytes.TrimSuffix(b, []byte("\r"))
	line := string(b)
	if !utf8.Valid(b) {
		line = c.decode(b)
	}
	if strings.IndexByte(line, '\x1b') >= 0 {
		// On Linux the game colours its console (time grey, level yellow…): the log has none.
		line = consoleColour.ReplaceAllString(line, "")
	}
	if m := consoleMessage.FindStringSubmatch(line); m != nil {
		// The console has no category where the log file has one ("ERROR [Verse] [Integrated
		// Implants] Patch operation …"); the log reader takes the first "[…]" after the level
		// for it, so without one it took the Mod's name instead and the run's patch failures
		// named no Mod (1.1.11 V2 bug 3). ConsoleCategory stands in for it.
		_, err := fmt.Fprintf(c.w, "%s %s.000  %s %s %s\n", c.date, m[1], m[2], ConsoleCategory, m[3])
		return err
	}
	line = consoleTime.ReplaceAllString(line, "")
	_, err := fmt.Fprintln(c.w, line)
	return err
}
