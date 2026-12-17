package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const checkInterval = time.Hour

var (
	fetchLatestReleaseFn           = fetchLatestRelease
	updateNoticeWriter   io.Writer = os.Stderr
)

type versionCache struct {
	CheckedAt int64  `json:"checked_at"`
	Latest    string `json:"latest,omitempty"`
}

func cacheFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".human-eye-filter", "version-check.json")
}

func loadCache(path string) (*versionCache, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cache versionCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}
	return &cache, nil
}

func saveCache(path string, cache *versionCache) {
	dir := filepath.Dir(path)
	_ = os.MkdirAll(dir, 0o755)
	data, err := json.Marshal(cache)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o644)
}

func printUpdateNotice() {
	if !releaseTagPattern.MatchString(installedVersion()) {
		return
	}

	path := cacheFilePath()
	if path == "" {
		return
	}

	now := time.Now().Unix()
	cache, _ := loadCache(path)
	if cache == nil {
		cache = &versionCache{}
	}
	if cache.CheckedAt <= now && cache.CheckedAt > now-int64(checkInterval.Seconds()) {
		return
	}

	release, err := fetchLatestReleaseFn()
	if err == nil {
		latest := release.TagName
		newNotice := !releaseTagPattern.MatchString(cache.Latest) || isNewerRelease(cache.Latest, latest)
		if newNotice && isNewerRelease(installedVersion(), latest) {
			printNotice(Version, latest)
			cache.Latest = latest
		}
	}
	cache.CheckedAt = now
	saveCache(path, cache)
}

func printNotice(current, latest string) {
	_, _ = fmt.Fprintf(updateNoticeWriter, "\nUpdate available: %s -> %s\nRun \"hef update\" to upgrade.\n", current, latest)
}
