package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/version"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	repoAPI              = "https://api.github.com/repos/youngwoocho02/human-eye-filter/releases/latest"
	releaseMetadataLimit = 1 << 20
	binaryDownloadLimit  = 64 << 20
)

var (
	releaseClient     = &http.Client{Timeout: 3 * time.Second}
	downloadClient    = &http.Client{Timeout: 2 * time.Minute}
	releaseTagPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

func installedVersion() string {
	tag, _, _ := strings.Cut(Version, "+")
	return tag
}

func isNewerRelease(current, latest string) bool {
	if !releaseTagPattern.MatchString(latest) {
		return false
	}
	return current == "dev" || releaseTagPattern.MatchString(current) &&
		version.Compare("go"+latest[1:], "go"+current[1:]) > 0
}

func runUpdate(args []string, stdout, stderr io.Writer) (int, error) {
	flags := flag.NewFlagSet("hef update", flag.ContinueOnError)
	flags.SetOutput(stderr)
	checkOnly := flags.Bool("check", false, "check for updates without installing")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, err
	}

	if _, err := fmt.Fprintln(stdout, "Checking for updates..."); err != nil {
		return 1, err
	}
	release, err := fetchLatestRelease()
	if err != nil {
		return 1, fmt.Errorf("failed to check for updates: %w", err)
	}

	current := installedVersion()
	latest := release.TagName
	if current != "dev" && !releaseTagPattern.MatchString(current) {
		return 1, fmt.Errorf("invalid current version %q", current)
	}
	if !isNewerRelease(current, latest) {
		if _, err := fmt.Fprintf(stdout, "Already up to date (%s)\n", current); err != nil {
			return 1, err
		}
		return 0, nil
	}

	if _, err := fmt.Fprintf(stdout, "Update available: %s -> %s\n", current, latest); err != nil {
		return 1, err
	}
	if *checkOnly {
		return 0, nil
	}

	asset := findAsset(release.Assets)
	if asset == nil {
		return 1, fmt.Errorf("no binary found for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	exe, err := os.Executable()
	if err != nil {
		return 1, fmt.Errorf("cannot locate current binary: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return 1, fmt.Errorf("cannot resolve binary path: %w", err)
	}

	if _, err := fmt.Fprintf(stdout, "Downloading %s...\n", asset.Name); err != nil {
		return 1, err
	}
	tmpFile, err := download(*asset, filepath.Dir(exe))
	if err != nil {
		return 1, fmt.Errorf("download failed: %w", err)
	}
	defer func() { _ = os.Remove(tmpFile) }()

	if err := os.Chmod(tmpFile, 0o755); err != nil {
		return 1, fmt.Errorf("chmod failed: %w", err)
	}

	backup := exe + ".bak"
	if err := os.Rename(exe, backup); err != nil {
		return 1, fmt.Errorf("backup failed: %w", err)
	}

	if err := os.Rename(tmpFile, exe); err != nil {
		if restoreErr := os.Rename(backup, exe); restoreErr != nil {
			return 1, fmt.Errorf("replace failed: %w (restore also failed: %v)", err, restoreErr)
		}
		return 1, fmt.Errorf("replace failed: %w", err)
	}

	_ = os.Remove(backup)
	if _, err := fmt.Fprintf(stdout, "Updated to %s\n", latest); err != nil {
		return 1, err
	}
	return 0, nil
}

func fetchLatestRelease() (*ghRelease, error) {
	resp, err := releaseClient.Get(repoAPI)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, releaseMetadataLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > releaseMetadataLimit {
		return nil, fmt.Errorf("release metadata exceeds %d bytes", releaseMetadataLimit)
	}
	var release ghRelease
	if err := json.Unmarshal(data, &release); err != nil {
		return nil, err
	}
	if !releaseTagPattern.MatchString(release.TagName) {
		return nil, fmt.Errorf("invalid release tag %q", release.TagName)
	}
	return &release, nil
}

func findAsset(assets []ghAsset) *ghAsset {
	name := fmt.Sprintf("hef-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for i, asset := range assets {
		if asset.Name == name {
			return &assets[i]
		}
	}
	return nil
}

func download(asset ghAsset, targetDir string) (path string, err error) {
	resp, err := downloadClient.Get(asset.BrowserDownloadURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned %d", resp.StatusCode)
	}
	if resp.ContentLength > binaryDownloadLimit {
		return "", fmt.Errorf("download exceeds %d bytes", binaryDownloadLimit)
	}

	tmp, err := os.CreateTemp(targetDir, "hef-update-*")
	if err != nil {
		return "", err
	}
	defer func() {
		closeErr := tmp.Close()
		if err == nil && closeErr != nil {
			path, err = "", closeErr
		}
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()

	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(resp.Body, binaryDownloadLimit+1))
	if err != nil {
		return "", err
	}
	if size == 0 || size > binaryDownloadLimit {
		return "", fmt.Errorf("invalid download size: %d bytes", size)
	}
	if asset.Digest != "" && asset.Digest != fmt.Sprintf("sha256:%x", hash.Sum(nil)) {
		return "", errors.New("download digest does not match release metadata")
	}

	return tmp.Name(), nil
}
