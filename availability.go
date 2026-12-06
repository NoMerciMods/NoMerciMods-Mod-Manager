package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A GameBanana file ID is stable across ProfilePage and selected-property
// responses even when the download URL, filename or version field differs.
func gbFileIdentity(f gbFile) string {
	if id, e := strconv.ParseInt(string(f.ID), 10, 64); e == nil && id > 0 {
		return fmt.Sprintf("id:%d", id)
	}
	if u, e := url.Parse(f.URL); e == nil && validGBDownloadURL(f.URL) {
		bits := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(bits) == 2 && strings.EqualFold(bits[0], "dl") {
			if id, e := strconv.ParseInt(bits[1], 10, 64); e == nil && id > 0 {
				return fmt.Sprintf("id:%d", id)
			}
		}
		return "url:" + strings.ToLower(u.Hostname()) + u.EscapedPath() + "|" + strings.ToLower(f.Name)
	}
	return "file:" + strings.ToLower(f.Name) + "|" + f.URL
}
func availableFile(f gbFile, platform string) bool {
	if !gbSupported(f) || f.Size > 4<<30 {
		return false
	}
	if strings.EqualFold(filepath.Ext(f.Name), ".lsmod") && platform != "Longshot Nightly" {
		return false
	}
	return true
}
func validGBDownloadURL(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "gamebanana.com" || strings.HasSuffix(h, ".gamebanana.com")
}

func gbUpdateSupported(m Mod, platform string) bool {
	return m.Managed && (m.Kind == "RomFS" || platform == "Emulator" && m.Kind == "ExeFS / RomFS") && (platform != "Longshot Nightly" || m.LocalFallback)
}

// A cached file list is useful immediately, but must not override explicit new
// release metadata. The UI re-fetches stale entries without blocking browsing.
const gbMetadataFresh = 5 * time.Minute
const gbMetadataTTL = 24 * time.Hour

type gbMetadataRecord struct {
	ID        int       `json:"id"`
	Version   string    `json:"version,omitempty"`
	Files     []gbFile  `json:"files"`
	Downloads *int      `json:"downloads,omitempty"`
	At        time.Time `json:"at"`
}

func gbMetadataUsable(m gbMod, c gbMetadataRecord, now time.Time, ttl time.Duration) bool {
	return c.ID == m.ID && c.ID > 0 && (c.Files != nil || c.Downloads != nil) && now.Sub(c.At) >= 0 && now.Sub(c.At) < ttl && (m.Version == "" || c.Version == "" || m.Version == c.Version)
}
func withGBMetadata(m gbMod, c gbMetadataRecord, now time.Time) gbMod {
	if gbMetadataUsable(m, c, now, gbMetadataTTL) {
		if m.Files == nil {
			m.Files = c.Files
		}
		if m.downloadCount() == nil {
			m.Downloads = c.Downloads
		}
		if m.Version == "" {
			m.Version = c.Version
		}
	}
	return m
}
