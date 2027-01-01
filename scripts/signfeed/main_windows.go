// Command signfeed signs one reviewed Windows archive. Run manually
// on the publisher's Windows account, never in the client or Worker.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func protect(b []byte, open bool) []byte {
	if len(b) == 0 {
		panic("empty key")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if open {
		check(windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out))
	} else {
		check(windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out))
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}
func main() {
	if studyPlan(os.Args) {
		return
	}
	if delivery(os.Args) {
		return
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "RimArchoPublisher")
	key := filepath.Join(dir, "stable-v1.dpapi")
	if len(os.Args) == 2 && os.Args[1] == "init" {
		check(os.MkdirAll(dir, 0700))
		pub, k, e := ed25519.GenerateKey(nil)
		check(e)
		sealed := protect(k.Seed(), false)
		f, e := os.OpenFile(key, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(e)
		_, e = f.Write(sealed)
		check(e)
		check(f.Close())
		fmt.Printf("%x\n", pub)
		return
	}
	if len(os.Args) != 4 && len(os.Args) != 5 {
		panic("signfeed VERSION ZIP EXPECTED_SHA256")
	}
	version, path := os.Args[1], os.Args[2]
	if filepath.Base(path) != "archo-"+version+"-windows-amd64.zip" {
		panic("unexpected name")
	}
	f, e := os.Open(path)
	check(e)
	defer f.Close()
	h := sha256.New()
	size, e := io.Copy(h, f)
	check(e)
	digest := hex.EncodeToString(h.Sum(nil))
	if digest != os.Args[3] {
		panic("unexpected digest")
	}
	product := releasefeed.Product
	if strings.Contains(version, "-network.") {
		product = releasefeed.Preview
	}
	now := time.Now()
	r := releasefeed.Release{Product: product, Version: version, Digest: digest, Size: size, Issued: now.Unix(), Expires: now.Add(60 * 24 * time.Hour).Unix()}
	payload, e := json.Marshal(r)
	check(e)
	sealed, e := os.ReadFile(key)
	check(e)
	k := ed25519.NewKeyFromSeed(protect(sealed, true))
	body, e := json.Marshal(releasefeed.Envelope{Payload: payload, Signature: ed25519.Sign(k, payload)})
	check(e)
	pub, e := hex.DecodeString(releasefeed.PublicKey)
	check(e)
	_, e = releasefeed.VerifyFor(body, pub, now, product)
	check(e)
	if len(os.Args) == 5 {
		check(os.WriteFile(os.Args[4], body, 0600))
		return
	}
	if product != releasefeed.Product {
		panic("preview requires output path")
	}
	check(os.WriteFile("feedback-relay/stable-release.mjs", append([]byte("export default "), append(body, ';', '\n')...), 0644))
}
