package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A fake GitHub serving release 9.9.9 with this system's file, whose SHA256SUMS line is sum.
func fakeGitHub(t *testing.T, archive []byte, sum string) *httptest.Server {
	t.Helper()
	name := AssetName("9.9.9")
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name":"v9.9.9","html_url":"https://x/r","body":"notes","assets":[
			{"name":%q,"browser_download_url":%q},{"name":"SHA256SUMS","browser_download_url":%q}]}`,
			name, srv.URL+"/dl/"+name, srv.URL+"/dl/SHA256SUMS")
	})
	mux.HandleFunc("/dl/"+name, func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })
	mux.HandleFunc("/dl/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, "%s  %s\n", sum, name) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func zipOf(t *testing.T, name string, body []byte) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("dir/" + name)
	w.Write(body)
	zw.Close()
	return b.Bytes()
}

func tgzOf(t *testing.T, name string, body []byte) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "WoWSims-9.9.9-linux-x64/" + name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write(body)
	tw.Close()
	gz.Close()
	return b.Bytes()
}

func sha(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestDownloadChecksAndExtracts(t *testing.T) {
	body := []byte("the new app")
	for _, c := range []struct {
		name    string
		archive []byte
		inner   string
	}{
		{"zip", zipOf(t, "WoWSims.exe", body), "WoWSims.exe"},
		{"tar.gz", tgzOf(t, "WoWSims", body), "WoWSims"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := fakeGitHub(t, c.archive, sha(c.archive))
			rel, err := Latest(srv.URL, "o/r")
			if err != nil || rel.Version != "9.9.9" || rel.Notes != "notes" {
				t.Fatalf("latest: %+v %v", rel, err)
			}
			dir := t.TempDir()
			path, err := Download(rel, dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			// The download is named for this system, but extractFile reads by its own extension.
			typed := filepath.Join(dir, "archive."+c.name)
			os.Rename(path, typed)
			out := filepath.Join(dir, "out")
			if err := extractFile(typed, c.inner, out); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(out); !bytes.Equal(got, body) {
				t.Fatalf("extracted %q", got)
			}
		})
	}
}

func TestDownloadRefusesABadChecksum(t *testing.T) {
	archive := zipOf(t, "WoWSims.exe", []byte("tampered"))
	srv := fakeGitHub(t, archive, sha([]byte("something else")))
	rel, _ := Latest(srv.URL, "o/r")
	dir := t.TempDir()
	if _, err := Download(rel, dir, nil); err == nil {
		t.Fatal("a file that does not match its checksum was accepted")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestUnzipRefusesPathsOutsideItsFolder(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("../escape.txt")
	w.Write([]byte("x"))
	zw.Close()
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.zip")
	os.WriteFile(archive, b.Bytes(), 0o644)
	if err := unzip(archive, filepath.Join(dir, "out")); err == nil {
		t.Fatal("a path leaving the folder was unpacked")
	}
}
