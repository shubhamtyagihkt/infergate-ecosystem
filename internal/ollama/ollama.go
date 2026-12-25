// Package ollama finds or installs Ollama and makes sure a model is pulled.
package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/shubhamtyagihkt/infergate-ecosystem/internal/fetch"
)

// Version is the Ollama release downloaded when none is installed.
const Version = "v0.40.26"

// Asset is the release archive for a platform.
func Asset(goos, goarch string) (string, error) {
	if goarch == "amd64" || goarch == "arm64" {
		switch goos {
		case "darwin":
			return "ollama-darwin.tgz", nil
		case "linux":
			return "ollama-linux-" + goarch + ".tar.zst", nil
		case "windows":
			return "ollama-windows-" + goarch + ".zip", nil
		}
	}
	return "", fmt.Errorf("no Ollama build for %s/%s: install it from https://ollama.com/download", goos, goarch)
}

// Binary returns the path of the ollama executable: the installed one, else a
// copy downloaded into dir.
func Binary(ctx context.Context, dir string, say func(string, ...any)) (string, error) {
	if path, err := exec.LookPath("ollama"); err == nil {
		return path, nil
	}
	dir = filepath.Join(dir, "ollama-"+Version)
	if path, err := find(dir); err == nil {
		return path, nil
	}
	asset, err := Asset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	base := "https://github.com/ollama/ollama/releases/download/" + Version + "/"
	sum, err := fetch.Sum(ctx, base+"sha256sum.txt", asset)
	if err != nil {
		return "", err
	}
	say("Ollama is not installed: downloading %s (up to 2 GB, once)", asset)
	archive := filepath.Join(filepath.Dir(dir), asset)
	if err := fetch.File(ctx, base+asset, sum, archive); err != nil {
		return "", err
	}
	// Unpack beside the target so an interrupted run is not mistaken as done.
	tmp := dir + ".part"
	if err := os.RemoveAll(tmp); err != nil {
		return "", err
	}
	if err := fetch.Extract(archive, tmp); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	_ = os.Remove(archive)
	return find(dir)
}

func find(dir string) (string, error) {
	name := "ollama"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, p := range []string{filepath.Join(dir, name), filepath.Join(dir, "bin", name)} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("ollama executable not found")
}

// Models lists the models the server at base has.
func Models(ctx context.Context, base string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return nil, fmt.Errorf("%s/api/tags: %w", base, err)
	}
	var names []string
	for _, m := range tags.Models {
		names = append(names, m.Name)
	}
	return names, nil
}

// Has reports whether model is among names; a name without a tag means latest.
func Has(names []string, model string) bool {
	if !strings.Contains(model, ":") {
		model += ":latest"
	}
	for _, n := range names {
		if n == model {
			return true
		}
	}
	return false
}

// Pull downloads model on the server at base.
func Pull(ctx context.Context, base, model string, say func(string, ...any)) error {
	body, _ := json.Marshal(map[string]string{"model": model})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/pull", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	last, done := "", false
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var p struct {
			Status, Error    string
			Total, Completed int64
		}
		if err := json.Unmarshal(sc.Bytes(), &p); err != nil {
			return fmt.Errorf("pulling %s: %w", model, err)
		}
		if p.Error != "" {
			return fmt.Errorf("pulling %s: %s", model, p.Error)
		}
		done = p.Status == "success"
		line := p.Status
		if p.Total > 0 {
			line = fmt.Sprintf("%s %d%%", p.Status, p.Completed*10/p.Total*10)
		}
		if line != last {
			say("%s: %s", model, line)
			last = line
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if !done {
		return fmt.Errorf("pulling %s ended early (HTTP %s)", model, resp.Status)
	}
	return nil
}
