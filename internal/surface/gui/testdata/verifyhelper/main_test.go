// Synthetic single-request Connector for the GUI integrity tests. Compile with -c.
package verifyhelper

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	basis := os.Getenv("RIMARCHO_TEST_VERIFY_BASIS")
	if basis == "" {
		os.Exit(m.Run())
	}
	var req struct {
		Op, Basis   string
		Items       []int
		Manifest    int
		InspectOnly bool
	}
	if json.NewDecoder(os.Stdin).Decode(&req) != nil || req.Op != "verify" || req.Basis != basis ||
		len(req.Items) != 1 || req.Items[0] != 1001 || req.Manifest != 17 {
		os.Exit(2)
	}
	const name = "integrity-test.txt"
	data, err := os.ReadFile(filepath.Join(basis, name))
	if err != nil && !os.IsNotExist(err) {
		os.Exit(3)
	}
	if string(data) == "stale" {
		fmt.Println(`{"stage":"details","id":1001,"manifest":18}`)
		return
	}
	fmt.Println(`{"stage":"details","id":1001,"manifest":17}`)
	damaged, reused := 0, 4
	if string(data) != "good" {
		damaged, reused = 1, 0
		kind, before := "modified", fmt.Sprintf("%x", sha256.Sum256(data))
		if os.IsNotExist(err) {
			kind, before = "missing", ""
		}
		fmt.Printf(`{"stage":"difference","id":1001,"kind":%q,"name":%q,"before":%q,"expected":"%x","bytes":4}`+"\n", kind, name, before, sha1.Sum([]byte("good")))
		if !req.InspectOnly {
			payload := "good"
			if string(data) == "reject" {
				payload = "junk"
			}
			if os.Mkdir("1001", 0700) != nil || os.WriteFile(filepath.Join("1001", name), []byte(payload), 0600) != nil {
				os.Exit(4)
			}
		}
	}
	fmt.Printf(`{"stage":"verified","id":1001,"manifest":17,"files":1,"bytes":4,"reused":%d,"damaged":%d}`+"\n", reused, damaged)
	fmt.Println(`{"stage":"complete","id":1001}`)
}
