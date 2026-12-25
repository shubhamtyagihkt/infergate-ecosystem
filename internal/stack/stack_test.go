package stack

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
)

func TestAsset(t *testing.T) {
	if got := Gateway.Asset("windows", "amd64"); got != "infergate_windows_amd64.exe" {
		t.Error(got)
	}
	if got := Chat.Asset("darwin", "arm64"); got != "infergate-chat_darwin_arm64" {
		t.Error(got)
	}
	if got := UI.Asset("linux", "amd64"); got != uiArchive {
		t.Error(got)
	}
}

func TestGatewayConfig(t *testing.T) {
	for _, sd := range []string{"", "http://sd"} {
		b, err := GatewayConfig(":1", `C:\x\log.db`, "http://o", sd, []string{"a:latest", "b:4b"})
		if err != nil {
			t.Fatal(err)
		}
		var c struct{ Models map[string]any }
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		if c.Models["a"] == nil || c.Models["b:4b"] == nil || (c.Models["z-image-turbo"] != nil) != (sd != "") {
			t.Errorf("models %v", c.Models)
		}
	}
}

func TestCheckFree(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if CheckFree(l.Addr().String()) == nil {
		t.Error("a busy port passed")
	}
}

// The test binary doubles as a child process that fails.
func TestMain(m *testing.M) {
	if os.Getenv("STACK_CHILD") == "1" {
		println("child says no")
		os.Exit(3)
	}
	os.Exit(m.Run())
}

func TestProcessExitIsReported(t *testing.T) {
	p, err := Start("child", t.TempDir(), []string{"STACK_CHILD=1"}, os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	err = p.Wait(context.Background(), "http://127.0.0.1:0")
	if err == nil || !strings.Contains(err.Error(), "child says no") {
		t.Fatal(err)
	}
	p.Stop()
}

func TestSorted(t *testing.T) {
	if got := strings.Join(Sorted([]string{"b", "a", "b"}), ","); got != "a,b" {
		t.Error(got)
	}
}
