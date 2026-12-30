//go:build windows && amd64

package update

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise actual Windows image locks and the inherited pipe. Only replace
// disposable copies of this test program, never the running Go test driver.
func TestWindowsHandoff(t *testing.T) {
	const tag = "v2.3.4"
	const marker = "replacement listening"
	if os.Getenv("ORACLE_HANDOFF_TEST") == "1" {
		if os.Getenv(restartEnv) != "" {
			Version = tag
			addr, err := Resume()
			if err != nil {
				t.Fatal(err)
			}
			listener, err := net.Listen("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			New(listener.Addr(), true, nil)
			fmt.Println(marker)
			return
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		exiting := false
		h := New(listener.Addr(), false, func() { exiting = true }).(*handler)
		staged := h.exe + ".tmp"
		original, err := os.ReadFile(h.exe)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			data []byte
			tag  string
		}{
			{[]byte("not an executable"), tag},
			{original, "v3.0.0"},
		} {
			if err := os.WriteFile(staged, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			if err := h.replace(staged, tc.tag); err == nil || !strings.Contains(err.Error(), "restored") {
				t.Fatalf("failed rollback: %v", err)
			}
			if got, err := os.ReadFile(h.exe); err != nil || !bytes.Equal(original, got) {
				t.Fatal("original was not restored")
			}
		}
		if err := os.Remove(staged); err != nil {
			t.Fatal(err)
		}
		Version = "v2.3.4-preview"
		releaseJSON := metadata(tag, string(original))
		h.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
			var body io.Reader
			switch r.URL.String() {
			case latestURL:
				body = strings.NewReader(releaseJSON)
			case assetURL(tag):
				body = bytes.NewReader(original)
			default:
				t.Fatal(r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
		})
		for _, action := range []struct{ path, value string }{{"check", "check"}, {"install", tag}} {
			req := httptest.NewRequest("POST", "http://"+h.addr+"/api/update/"+action.path, nil)
			req.RemoteAddr = "127.0.0.1:12345"
			req.Header.Set("Origin", "http://"+h.addr)
			req.Header.Set("X-Oracle-Update", action.value)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s returned %d: %s", action.path, rec.Code, rec.Body)
			}
		}
		if !exiting {
			t.Fatal("old process did not start shutdown")
		}
		return
	}

	dir := t.TempDir()
	copyPath := filepath.Join(dir, "Duel Oracle test.exe")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copyPath, data, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, copyPath, "-test.run=^TestWindowsHandoff$", "-test.v")
	cmd.Env = append(os.Environ(), "ORACLE_HANDOFF_TEST=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte(marker)) {
		t.Fatalf("handoff failed: %v\n%s", err, out)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != filepath.Base(copyPath) {
		t.Fatalf("unexpected files %v, %v", files, err)
	}
}
