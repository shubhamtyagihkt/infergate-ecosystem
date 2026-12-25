package fetch

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFileVerifiesChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/SHA256SUMS" {
			sum := sha256.Sum256([]byte("binary"))
			io.WriteString(w, hex.EncodeToString(sum[:])+"  app\n")
			return
		}
		io.WriteString(w, "binary")
	}))
	defer srv.Close()
	ctx, dest := context.Background(), filepath.Join(t.TempDir(), "app")

	if err := File(ctx, srv.URL+"/app", "bad", dest); err == nil {
		t.Fatal("accepted a wrong checksum")
	}
	if _, err := os.Stat(dest); err == nil {
		t.Fatal("kept a file that failed verification")
	}
	sum, err := Sum(ctx, srv.URL+"/SHA256SUMS", "app")
	if err != nil {
		t.Fatal(err)
	}
	if err := File(ctx, srv.URL+"/app", sum, dest); err != nil {
		t.Fatal(err)
	}
	// Already present and correct: no download needed.
	if err := File(ctx, "http://127.0.0.1:0/gone", sum, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := Sum(ctx, srv.URL+"/SHA256SUMS", "other"); err == nil {
		t.Fatal("found a checksum that is not listed")
	}
}

func tarGz(t *testing.T, name string) string {
	path := filepath.Join(t.TempDir(), "a.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: 2, Typeflag: tar.TypeReg})
	tw.Write([]byte("hi"))
	tw.Close()
	gz.Close()
	return path
}

func zipFile(t *testing.T, name string) string {
	path := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, _ := zw.Create(name)
	w.Write([]byte("hi"))
	zw.Close()
	return path
}

func TestExtract(t *testing.T) {
	for _, archive := range []func(*testing.T, string) string{tarGz, zipFile} {
		dir := t.TempDir()
		if err := Extract(archive(t, "sub/file"), dir); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "sub", "file")); err != nil || string(b) != "hi" {
			t.Fatalf("%q %v", b, err)
		}
		if err := Extract(archive(t, "../escape"), dir); err == nil {
			t.Fatal("extracted outside the target")
		}
	}
}
