package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/mod/semver"
)

// tarballRegistry is a read-only npm registry over tarballs made by `npm pack`. It serves the packument and tarball
// URLs the real npm CLI requests, so `npm view`, `npm publish --dry-run`, and `npm install` run unmodified.
type tarballRegistry struct {
	t        *testing.T
	server   *httptest.Server
	mu       sync.Mutex
	versions map[string]map[string]map[string]any
	tarballs map[string][]byte
}

func newTarballRegistry(t *testing.T) *tarballRegistry {
	t.Helper()
	r := &tarballRegistry{t: t, versions: map[string]map[string]map[string]any{}, tarballs: map[string][]byte{}}
	r.server = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.server.Close)
	return r
}

func (r *tarballRegistry) serve(w http.ResponseWriter, request *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	path, err := url.PathUnescape(request.URL.EscapedPath())
	if err != nil || request.Method != http.MethodGet {
		http.NotFound(w, request)
		return
	}
	if file, ok := strings.CutPrefix(path, "/-/"); ok {
		if data, found := r.tarballs[file]; found {
			_, _ = w.Write(data)
			return
		}
	} else if versions, found := r.versions[strings.TrimPrefix(path, "/")]; found {
		latest := ""
		for version := range versions {
			if latest == "" || semver.Compare("v"+version, "v"+latest) > 0 {
				latest = version
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": strings.TrimPrefix(path, "/"), "dist-tags": map[string]string{"latest": latest}, "versions": versions})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, `{"error":"Not found"}`)
}

// pack runs the real `npm pack` on dir, which makes the tarball `npm publish` would upload, and adds it to the registry.
func (r *tarballRegistry) pack(dir string) map[string]any {
	r.t.Helper()
	out := r.t.TempDir()
	if output, err := exec.Command("npm", "pack", dir, "--pack-destination", out, "--ignore-scripts").CombinedOutput(); err != nil {
		r.t.Fatalf("npm pack %s: %v\n%s", dir, err, output)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 {
		r.t.Fatalf("npm pack wrote %v, %v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(out, entries[0].Name()))
	if err != nil {
		r.t.Fatal(err)
	}
	manifest := tarballManifest(r.t, data)
	sha := sha1.Sum(data)
	integrity := sha512.Sum512(data)
	manifest["dist"] = map[string]string{
		"tarball":   r.server.URL + "/-/" + entries[0].Name(),
		"shasum":    hex.EncodeToString(sha[:]),
		"integrity": "sha512-" + base64.StdEncoding.EncodeToString(integrity[:]),
	}
	name, _ := manifest["name"].(string)
	version, _ := manifest["version"].(string)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tarballs[entries[0].Name()] = data
	if r.versions[name] == nil {
		r.versions[name] = map[string]map[string]any{}
	}
	r.versions[name][version] = manifest
	return manifest
}

func tarballManifest(t *testing.T, data []byte) map[string]any {
	t.Helper()
	archive, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(archive)
	for {
		header, err := reader.Next()
		if err != nil {
			t.Fatalf("no package/package.json in the tarball: %v", err)
		}
		if header.Name != "package/package.json" {
			continue
		}
		var manifest map[string]any
		if err := json.NewDecoder(reader).Decode(&manifest); err != nil {
			t.Fatal(err)
		}
		return manifest
	}
}
