package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGBStatsHydration(t *testing.T) {
	var m gbMod
	if e := json.Unmarshal([]byte(`{"_idRow":9,"_nLikeCount":22,"_nViewCount":5309,"_aFiles":[{"_idRow":"1","_sFile":"a.zip","_nDownloadCount":20},{"_idRow":2,"_sFile":"b.zip","_nDownloadCount":14}]}`), &m); e != nil {
		t.Fatal(e)
	}
	if m.statsLabel() != "22 likes  •  34 downloads  •  5309 views" {
		t.Fatal(m.statsLabel())
	}
	m.Files[1].Downloads = nil
	if n := m.downloadCount(); n != nil {
		t.Fatal("partial sum displayed")
	}
	if strings.Contains(m.statsLabel(), "unavailable") {
		t.Fatal("misleading unavailable label")
	}
	n := 41
	c := gbMetadataRecord{ID: 9, Downloads: &n, At: time.Now()}
	if got := withGBMetadata(gbMod{ID: 9}, c, time.Now()).downloadLabel(); got != "41 downloads" {
		t.Fatal(got)
	}
	m.Downloads = &n
	if got := m.downloadLabel(); got != "41 downloads" {
		t.Fatal(got)
	}
}
func TestGBMetadataProfileFallbackCounts(t *testing.T) {
	old := gbClient
	defer func() { gbClient = old }()
	calls := 0
	gbClient = &http.Client{Transport: gbMockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"_aFiles":[{"_idRow":17,"_sFile":"a.zip","_sDownloadUrl":"https://gamebanana.com/dl/17"}]}`
		if strings.HasSuffix(r.URL.Path, "/ProfilePage") {
			body = `{"_nDownloadCount":31,"_aFiles":[{"_idRow":"17","_sFile":"a.zip","_nDownloadCount":31}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	m, e := gbAvailabilityDetail(11)
	if e != nil || calls != 2 || m.downloadLabel() != "31 downloads" || len(m.Files) != 1 || m.Files[0].URL == "" {
		t.Fatal(m, e, calls)
	}
}
func TestGBStableFileIdentity(t *testing.T) {
	a := gbFile{Name: "rupees.zip", URL: "https://gamebanana.com/dl/17", Version: "1.2"}
	b := gbFile{ID: json.Number("17"), Name: "renamed.zip", URL: "https://gamebanana.com/dl/17?source=profile"}
	if gbFileIdentity(a) != gbFileIdentity(b) {
		t.Fatal("same file different identity")
	}
	b.ID = "18"
	if gbFileIdentity(a) == gbFileIdentity(b) {
		t.Fatal("different files same identity")
	}
}
