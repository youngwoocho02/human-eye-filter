package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (transport updateTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestFindAsset(t *testing.T) {
	assets := []ghAsset{
		{Name: "hef-linux-amd64.sha256"},
		{Name: "hef-darwin-arm64.tar.gz"},
		{Name: "hef-windows-amd64"},
		{Name: "hef-darwin-amd64"},
		{Name: "hef-linux-amd64"},
		{Name: "hef-linux-arm64"},
		{Name: "hef-darwin-arm64"},
		{Name: "hef-windows-amd64.exe"},
	}

	got := findAsset(assets)
	if got == nil || got == &assets[0] || got == &assets[1] || got == &assets[2] {
		t.Fatalf("findAsset should find the exact platform binary, got %+v", got)
	}

	if got := findAsset(nil); got != nil {
		t.Fatal("findAsset should return nil for empty assets")
	}

	if got := findAsset([]ghAsset{{Name: "hef-plan9-mips"}}); got != nil {
		t.Fatal("findAsset should return nil when no platform asset matches")
	}
}

func TestIsNewerRelease(t *testing.T) {
	for _, test := range []struct {
		current string
		latest  string
		newer   bool
	}{
		{"v0.5.9", "v0.5.10", true},
		{"v0.5.10", "v0.5.9", false},
		{"v0.5.0", "v0.5.0", false},
		{"v0.5.0", "v0.6.0-rc.1", false},
		{"v0.5.0", "bad", false},
		{"dev", "v0.5.0", true},
	} {
		if got := isNewerRelease(test.current, test.latest); got != test.newer {
			t.Errorf("isNewerRelease(%q, %q) = %t", test.current, test.latest, got)
		}
	}
}

func TestDownloadChecksDigestAndCleansUpOnFailure(t *testing.T) {
	const binary = "test binary"
	previous := downloadClient
	t.Cleanup(func() { downloadClient = previous })
	downloadClient = &http.Client{Transport: updateTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Body:          io.NopCloser(strings.NewReader(binary)),
			ContentLength: int64(len(binary)),
		}, nil
	})}
	dir := t.TempDir()
	asset := ghAsset{BrowserDownloadURL: "https://example.test/hef", Digest: "sha256:bad"}
	if _, err := download(asset, dir); err == nil {
		t.Fatal("download accepted incorrect digest")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("download left temporary files: %v, %v", files, err)
	}
	asset.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(binary)))
	path, err := download(asset, dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != binary {
		t.Fatalf("downloaded content = %q, %v", data, err)
	}
}

func TestUpdateNoticeOnlyReportsNewerTags(t *testing.T) {
	homeVariable := "HOME"
	if runtime.GOOS == "windows" {
		homeVariable = "USERPROFILE"
	}
	t.Setenv(homeVariable, t.TempDir())
	previousVersion, previousFetch, previousWriter := Version, fetchLatestReleaseFn, updateNoticeWriter
	t.Cleanup(func() {
		Version, fetchLatestReleaseFn, updateNoticeWriter = previousVersion, previousFetch, previousWriter
	})
	var notices bytes.Buffer
	Version, updateNoticeWriter = "v0.5.0+local", &notices
	tag := "v0.6.0"
	fetchLatestReleaseFn = func() (*ghRelease, error) {
		return &ghRelease{TagName: tag}, nil
	}
	printUpdateNotice()
	printUpdateNotice()
	if strings.Count(notices.String(), "Update available") != 1 {
		t.Fatalf("unexpected notices: %q", notices.String())
	}
	path := cacheFilePath()
	for _, tag = range []string{"v0.6.0", "v0.5.1", "v0.4.0", "v0.7.0"} {
		cache, err := loadCache(path)
		if err != nil {
			t.Fatal(err)
		}
		cache.CheckedAt = time.Now().Add(-2 * checkInterval).Unix()
		saveCache(path, cache)
		printUpdateNotice()
	}
	if strings.Count(notices.String(), "Update available") != 2 || !strings.Contains(notices.String(), "v0.7.0") {
		t.Fatalf("unexpected notices after refresh: %q", notices.String())
	}
}
