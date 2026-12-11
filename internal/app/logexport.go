package app

import (
	"os"
	"strings"
)

// WriteLogExport writes the text of game log entries the player selected to the .txt file
// they picked in the window's save dialog (02 §1, 16 §2.10; issue #66), which asked before
// replacing a file. Lines end in CRLF, as Notepad and the game's own log expect.
func WriteLogExport(file, text string) error {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	return os.WriteFile(file, []byte(text), 0o644)
}
