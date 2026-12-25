// Package stack knows the infergate releases, configures them and runs them
// together.
package stack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/shubhamtyagihkt/infergate-ecosystem/internal/fetch"
)

// Component is one released infergate repository.
type Component struct {
	Repo    string
	Binary  string // asset name prefix; empty for the UI archive
	Version string
}

// The versions that are tested together.
var (
	Gateway      = Component{"infergate-lite", "infergate", "v0.1.0"}
	Orchestrator = Component{"infergate-orchestrator", "infergate-orchestrator", "v0.1.0"}
	Chat         = Component{"infergate-chat", "infergate-chat", "v0.1.0"}
	UI           = Component{Repo: "infergate-ui", Version: "v0.1.0"}
)

const uiArchive = "infergate-ui.tar.gz"

// Asset is the release file of c for a platform.
func (c Component) Asset(goos, goarch string) string {
	if c.Binary == "" {
		return uiArchive
	}
	name := c.Binary + "_" + goos + "_" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// Install downloads c below dir and returns the binary, or for the UI the
// directory of built files.
func (c Component) Install(ctx context.Context, dir string) (string, error) {
	asset := c.Asset(runtime.GOOS, runtime.GOARCH)
	base := "https://github.com/shubhamtyagihkt/" + c.Repo + "/releases/download/" + c.Version + "/"
	dir = filepath.Join(dir, c.Repo+"-"+c.Version)
	sum, err := fetch.Sum(ctx, base+"SHA256SUMS", asset)
	if err != nil {
		// Offline: use what an earlier run verified.
		if path := c.path(dir, asset); exists(path) {
			return path, nil
		}
		return "", fmt.Errorf("%s %s: %w", c.Repo, c.Version, err)
	}
	file := filepath.Join(dir, asset)
	if err := fetch.File(ctx, base+asset, sum, file); err != nil {
		return "", err
	}
	if c.Binary == "" {
		if err := fetch.Extract(file, c.path(dir, asset)); err != nil {
			return "", err
		}
	}
	return c.path(dir, asset), nil
}

func (c Component) path(dir, asset string) string {
	if c.Binary == "" {
		return filepath.Join(dir, "dist")
	}
	return filepath.Join(dir, asset)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// GatewayConfig is the gateway's config file. JSON is valid YAML, which spares
// quoting model names by hand.
func GatewayConfig(listen, logDB, ollamaURL, sdURL string, models []string) ([]byte, error) {
	backends := map[string]any{"ollama": map[string]string{"kind": "ollama", "base_url": ollamaURL, "timeout": "300s"}}
	routes := map[string]any{}
	for _, m := range models {
		routes[strings.TrimSuffix(m, ":latest")] = map[string]string{"backend": "ollama"}
	}
	if sdURL != "" {
		backends["sdcpp"] = map[string]string{"kind": "sdcpp", "base_url": sdURL, "timeout": "10m"}
		routes["z-image-turbo"] = map[string]string{"backend": "sdcpp"}
	}
	return json.MarshalIndent(map[string]any{
		"listen": listen, "log_db": logDB, "backends": backends, "models": routes,
	}, "", "  ")
}

// CheckFree fails if something already listens on addr.
func CheckFree(addr string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%s is already in use: stop what runs there or choose another port", addr)
	}
	return l.Close()
}

// Process is a running component. Its output goes to a log file.
type Process struct {
	Name string
	Log  string
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

// Start runs the command with its output in logDir.
func Start(name, logDir string, env []string, bin string, args ...string) (*Process, error) {
	p := &Process{Name: name, Log: filepath.Join(logDir, name+".log"), done: make(chan struct{})}
	f, err := os.OpenFile(p.Log, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	p.cmd = exec.Command(bin, args...)
	p.cmd.Stdout, p.cmd.Stderr = f, f
	p.cmd.Env = append(os.Environ(), env...)
	if err := p.cmd.Start(); err != nil {
		f.Close()
		return nil, fmt.Errorf("starting %s: %w", name, err)
	}
	go func() {
		p.err = p.cmd.Wait()
		f.Close()
		close(p.done)
	}()
	return p, nil
}

// Done is closed when the process has exited.
func (p *Process) Done() <-chan struct{} { return p.done }

// Failure describes an exit, with the end of the log.
func (p *Process) Failure() error {
	data, _ := os.ReadFile(p.Log)
	if len(data) > 2000 {
		data = data[len(data)-2000:]
	}
	return fmt.Errorf("%s exited (%v); log %s:\n%s", p.Name, p.err, p.Log, data)
}

// Stop interrupts the process and kills it if it does not leave in time.
func (p *Process) Stop() {
	// Windows cannot deliver an interrupt to another process.
	if runtime.GOOS == "windows" || p.cmd.Process.Signal(os.Interrupt) != nil {
		_ = p.cmd.Process.Kill()
	}
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

// Wait polls url until it answers 200, the process exits or ctx ends.
func (p *Process) Wait(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-p.done:
			return p.Failure()
		case <-ctx.Done():
			return fmt.Errorf("%s did not answer at %s: %w", p.Name, url, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Sorted returns names in order, without duplicates.
func Sorted(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}
