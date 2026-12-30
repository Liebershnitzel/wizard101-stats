package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"v1.6.2-preview", "v1.6.1", false},
		{"v1.6.2-preview", "v1.6.2", true},
		{"v1.6.2", "v1.6.2", false},
		{"v1.6.2", "v1.6.10", true},
		{"v1.9.9", "v1.10.0", true},
		{"v2.0.0", "v1.99.99", false},
	} {
		if got, err := newer(tc.current, tc.latest); err != nil || got != tc.want {
			t.Errorf("newer(%q, %q) = %v, %v", tc.current, tc.latest, got, err)
		}
	}
	for _, tag := range []string{"v1.02.3", "dev", "1.2", "v2.0.0-beta", "v2.0.0/..", "v2.0.0\n"} {
		if _, err := newer("v1.0.0", tag); err == nil {
			t.Errorf("accepted %q", tag)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const payload = "test executable"

func metadata(tag, data string) string {
	return fmt.Sprintf(`{"tag_name":%q,"draft":false,"prerelease":false,"assets":[
		{"name":"oracle.exe","digest":"sha256:%x","size":%d,"state":"uploaded","browser_download_url":%q}]}`,
		tag, sha256.Sum256([]byte(data)), len(data), assetURL(tag))
}

func fixture(t *testing.T, url, data string) *http.Client {
	t.Helper()
	return &http.Client{CheckRedirect: checkRedirect, Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != url || r.Method != "GET" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
}

func TestReleaseAndDownload(t *testing.T) {
	ctx := context.Background()
	const tag = "v1.7.0"
	valid := metadata(tag, payload)
	for _, change := range [][2]string{
		{"draft\":false", "draft\":true"},
		{"prerelease\":false", "prerelease\":true"},
		{"oracle.exe", "other.exe"},
		{"uploaded", "new"},
		{"sha256:", "md5:"},
		{"github.com/", "github.com.evil/"},
		{"download/v1.7.0", "download/v1.6.1"},
		{"\"size\":15", "\"size\":999999999"},
	} {
		bad := strings.Replace(valid, change[0], change[1], 1)
		if _, err := latest(ctx, fixture(t, latestURL, bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	r, err := latest(ctx, fixture(t, latestURL, valid))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "oracle.exe")
	for _, data := range []string{"", payload + "!", "bad! executable"} {
		if _, err := r.download(ctx, fixture(t, assetURL(tag), data), exe); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("stale downloads %v, %v", files, err)
	}
	path, err := r.download(ctx, fixture(t, assetURL(tag), payload), exe)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != payload || filepath.Dir(path) != dir {
		t.Fatalf("invalid staged file %s: %s, %v", path, got, err)
	}
}

func TestRedirects(t *testing.T) {
	const cdn = "https://release-assets.githubusercontent.com/github-production-release-asset/1507226027/object"
	via := []*http.Request{httptest.NewRequest("GET", assetURL("v2.0.0"), nil)}
	if err := checkRedirect(httptest.NewRequest("GET", cdn, nil), via); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(cdn, "https", "http", 1),
		strings.Replace(cdn, ".com/", ".com.evil/", 1),
		strings.Replace(cdn, "1507226027", "1", 1),
		"https://github.com/other/project",
	} {
		if checkRedirect(httptest.NewRequest("GET", bad, nil), via) == nil {
			t.Errorf("accepted redirect to %s", bad)
		}
	}
	if checkRedirect(httptest.NewRequest("GET", cdn, nil), []*http.Request{httptest.NewRequest("GET", latestURL, nil)}) == nil {
		t.Fatal("accepted API redirect")
	}
}

func TestUpdateRequests(t *testing.T) {
	const addr = "127.0.0.1:7357"
	h := &handler{addr: addr}
	request := func(path, action string) *http.Request {
		r := httptest.NewRequest("POST", "http://"+addr+"/api/update/"+path, nil)
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", "http://"+addr)
		r.Header.Set("X-Oracle-Update", action)
		return r
	}
	call := func(r *http.Request, code int) string {
		t.Helper()
		response := httptest.NewRecorder()
		h.ServeHTTP(response, r)
		if response.Code != code || response.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s got %d, want %d: %s", r.URL, response.Code, code, response.Body)
		}
		return response.Body.String()
	}
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.RemoteAddr = "203.0.113.2:7654" },
		func(r *http.Request) { r.Header.Del("Origin") },
		func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:7356") },
		func(r *http.Request) { r.Host = "evil.example:7357"; r.Header.Set("Origin", "http://"+r.Host) },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		func(r *http.Request) { r.Header.Set("X-Forwarded-For", "203.0.113.1") },
	} {
		for _, path := range []string{"check", "install"} {
			r := request(path, "check")
			change(r)
			call(r, http.StatusForbidden)
		}
	}
	r := request("install", "v2.0.0")
	r.Method = "GET"
	call(r, http.StatusBadRequest)
	call(request("check", ""), http.StatusBadRequest)
	call(request("install", "v2.0.0"), http.StatusConflict)
	h.mu.Lock()
	call(request("check", "check"), http.StatusConflict)
	h.mu.Unlock()
	h.client = fixture(t, latestURL, metadata("v99.0.0", payload))
	if !strings.Contains(call(request("check", "check"), http.StatusOK), `"available":true`) {
		t.Fatal("expected an update")
	}
	call(request("install", "v98.0.0"), http.StatusConflict)
	h.client = fixture(t, latestURL, metadata("v99.0.0", "changed"))
	call(request("install", "v99.0.0"), http.StatusConflict)
	h.client = fixture(t, latestURL, metadata("v1.6.1", payload))
	if strings.Contains(call(request("check", "check"), http.StatusOK), `"available":true`) {
		t.Fatal("offered a downgrade")
	}
	call(request("install", "v99.0.0"), http.StatusConflict)
}
