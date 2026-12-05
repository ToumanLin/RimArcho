package lanzou

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// The known-bad bundle (05 §5.7): the newest matching name is fetched, nothing else.
func TestDownloadNewest(t *testing.T) {
	data := []byte("synthetic bundle")
	var origin string
	fetched := ""
	c, server := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/share":
			io.WriteString(w, folderHTML)
		case "/filemoreajax.php":
			json.NewEncoder(w).Encode(map[string]any{"zt": 1, "text": []map[string]string{
				{"name_all": "known-bad-20261206-1000.zip", "id": "entry?f=old"},
				{"name_all": "known-bad-20261207-0900.zip", "id": "entry?f=new"},
				{"name_all": testName, "id": "entry?f=zip"},
			}})
		case "/entry":
			fetched += r.URL.Query().Get("f")
			fmt.Fprintf(w, `<iframe src="/fn?f=%s"></iframe>`, r.URL.Query().Get("f"))
		case "/fn":
			fmt.Fprintf(w, "var domain1='%s/ajaxfile.php';var ajaxdata='s';var wp_sign='s';", origin)
		case "/ajaxfile.php":
			fmt.Fprintf(w, `{"zt":1,"dom":%q,"url":"ticket"}`, origin)
		case "/file/ticket":
			w.Header().Set("Content-Type", "application/zip")
			w.Write(data)
		default:
			http.Error(w, "unexpected", 500)
		}
	})
	origin = server.URL
	dir := t.TempDir()
	p, name, err := c.DownloadNewest(context.Background(), func(n string) bool { return strings.HasPrefix(n, "known-bad-") }, dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p.ZipPath)
	if name != "known-bad-20261207-0900.zip" || fetched != "new" || !bytes.Equal(got, data) {
		t.Fatalf("name %s fetched %q bytes %q", name, fetched, got)
	}
	p.Close()
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("staging left behind")
	}
	if _, _, err := c.DownloadNewest(context.Background(), func(n string) bool { return n == "none" }, dir, 1<<20); err == nil {
		t.Fatal("no match was not an error")
	}
	if _, _, err := c.DownloadNewest(context.Background(), func(n string) bool { return strings.HasPrefix(n, "known-bad-") }, dir, 4); err == nil {
		t.Fatal("a file over the limit was accepted")
	}
}
