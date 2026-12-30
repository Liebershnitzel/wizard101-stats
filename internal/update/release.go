// Package update handles user-requested updates to the portable Windows Oracle.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version is set to the exact stable tag with -ldflags -X for release builds.
var Version = "v1.7.1-preview"

const (
	repo         = "Liebershnitzel/wizard101-stats"
	latestURL    = "https://api.github.com/repos/" + repo + "/releases/latest"
	downloadBase = "https://github.com/" + repo + "/releases/download/"
	maxAssetSize = 100 << 20
)

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func newer(current, latest string) (bool, error) {
	base, preview := strings.CutSuffix(current, "-preview")
	a, b := stableTag.FindStringSubmatch(base), stableTag.FindStringSubmatch(latest)
	if a == nil || b == nil {
		return false, errors.New("cannot compare these versions safely")
	}
	for i := 1; i <= 3; i++ {
		local, _ := strconv.Atoi(a[i])
		remote, _ := strconv.Atoi(b[i])
		if local != remote {
			return remote > local, nil
		}
	}
	return preview, nil
}

type release struct {
	tag, digest string
	size        int64
}

func assetURL(tag string) string {
	return downloadBase + tag + "/oracle.exe"
}

// Metadata must come directly from the official API. Only the fixed release
// URL may redirect, and only once to GitHub's HTTPS release asset CDN.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) != 1 || !strings.HasPrefix(via[0].URL.String(), downloadBase) ||
		req.URL.Scheme != "https" || req.URL.Host != "release-assets.githubusercontent.com" ||
		req.URL.User != nil || !strings.HasPrefix(req.URL.Path, "/github-production-release-asset/1507226027/") {
		return errors.New("unexpected release redirect")
	}
	return nil
}

func get(ctx context.Context, client *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Duel-Oracle/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("could not reach the official GitHub release securely. Check your connection and try again")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == 403 || resp.StatusCode == 429 {
			return nil, errors.New("GitHub limited access. Try again later")
		}
		return nil, fmt.Errorf("GitHub returned HTTP %d. Try again later", resp.StatusCode)
	}
	return resp.Body, nil
}

func latest(ctx context.Context, client *http.Client) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	body, err := get(ctx, client, latestURL)
	if err != nil {
		return release{}, err
	}
	defer body.Close()
	var data struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct {
			Name, Digest, State string
			Size                int64
			URL                 string `json:"browser_download_url"`
		}
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &data) != nil ||
		data.Draft || data.Prerelease || !stableTag.MatchString(data.Tag) {
		return release{}, errors.New("GitHub did not return a valid stable release")
	}
	var found release
	for _, asset := range data.Assets {
		if asset.Name != "oracle.exe" {
			continue
		}
		digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
		hash, err := hex.DecodeString(digest)
		if found.tag != "" || asset.State != "uploaded" || asset.URL != assetURL(data.Tag) ||
			asset.Size <= 0 || asset.Size > maxAssetSize || !ok || err != nil || len(hash) != sha256.Size {
			return release{}, errors.New("could not verify the official oracle.exe release details")
		}
		found = release{data.Tag, strings.ToLower(digest), asset.Size}
	}
	if found.tag == "" {
		return release{}, errors.New("this release is missing oracle.exe")
	}
	return found, nil
}

// Stage alongside the executable so both renames stay on the same volume.
func (r release) download(ctx context.Context, client *http.Client, exe string) (string, error) {
	body, err := get(ctx, client, assetURL(r.tag))
	if err != nil {
		return "", err
	}
	defer body.Close()
	file, err := os.CreateTemp(filepath.Dir(exe), ".oracle-*.tmp")
	if err != nil {
		return "", errors.New("cannot write beside Oracle. Move it to a writable folder and retry")
	}
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, r.size+1))
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil || size != r.size || hex.EncodeToString(hash.Sum(nil)) != r.digest {
		os.Remove(file.Name())
		return "", errors.New("download failed size or SHA-256 verification. Retry the update")
	}
	return file.Name(), nil
}
