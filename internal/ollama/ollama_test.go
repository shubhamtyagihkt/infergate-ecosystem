package ollama

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAsset(t *testing.T) {
	for _, tt := range []struct{ os, arch, want string }{
		{"darwin", "arm64", "ollama-darwin.tgz"},
		{"linux", "amd64", "ollama-linux-amd64.tar.zst"},
		{"windows", "arm64", "ollama-windows-arm64.zip"},
		{"plan9", "amd64", ""},
		{"linux", "386", ""},
	} {
		if got, err := Asset(tt.os, tt.arch); got != tt.want || (err != nil) != (tt.want == "") {
			t.Errorf("%s/%s: %q %v", tt.os, tt.arch, got, err)
		}
	}
}

func TestModelsAndPull(t *testing.T) {
	reply := `{"status":"pulling","total":10,"completed":5}` + "\n" + `{"status":"success"}` + "\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			io.WriteString(w, `{"models":[{"name":"a:latest"},{"name":"b:4b"}]}`)
			return
		}
		io.WriteString(w, reply)
	}))
	defer srv.Close()
	ctx, say := context.Background(), func(string, ...any) {}

	names, err := Models(ctx, srv.URL)
	if err != nil || !Has(names, "a") || !Has(names, "b:4b") || Has(names, "b") {
		t.Fatalf("%v %v", names, err)
	}
	if err := Pull(ctx, srv.URL, "a", say); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"error":"no such model"}`, `{"status":"pulling"}`} {
		reply = bad
		if Pull(ctx, srv.URL, "x", say) == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
