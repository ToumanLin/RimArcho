package app

import (
	"encoding/json"

	"github.com/ToumanLin/RimArcho/internal/textenc"
)

// unmarshalHand decodes JSON a player may have edited by hand (a pack's pack.json and
// state.json, an imported pack or list file, 10 §1): an editor's byte order mark, or
// UTF-16 from Windows PowerShell 5 (Set-Content -Encoding UTF8 writes a BOM, Out-File
// UTF-16), is read like plain UTF-8.
func unmarshalHand(b []byte, v any) error { return json.Unmarshal(textenc.UTF8(b), v) }
