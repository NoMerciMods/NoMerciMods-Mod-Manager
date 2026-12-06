package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGBPreflightCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, platform string
		members        map[string]string
		compatible     bool
	}{
		{"rupee-style-code-module", "Longshot Nightly", map[string]string{"Always On Rupee Counter/exefs/subsdk9": "module"}, false},
		{"mixed-variants", "Longshot Nightly", map[string]string{"A/exefs/subsdk9": "module", "B/romfs/UI/a": "asset"}, true},
		{"legacy-code", "Longshot", map[string]string{"exefs/patch.ips": "patch"}, false},
		{"legacy-romfs", "Longshot", map[string]string{"romfs/a": "data"}, true},
		{"installer-only", "Longshot Nightly", map[string]string{"setup.exe": "installer"}, false},
		{"emulator-code-module", "Emulator", map[string]string{"exefs/subsdk9": "module"}, false},
		{"emulator-romfs", "Emulator", map[string]string{"romfs/a": "data"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "mod.zip")
			variantZip(t, p, tc.members)
			e := inspectGBPackage(p, tc.platform)
			if (e == nil) != tc.compatible {
				t.Fatal(e)
			}
			if e != nil && !errors.Is(e, errNoVariant) && !errors.Is(e, errPackageUnavailable) {
				t.Fatal(e)
			}
		})
	}
}
func TestGBPreflightDownloadStates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mod.zip")
	variantZip(t, p, map[string]string{"exefs/subsdk9": "code"})
	incompatible, _ := os.ReadFile(p)
	variantZip(t, p, map[string]string{"romfs/a": "asset"})
	compatible, _ := os.ReadFile(p)
	old := gbClient
	defer func() { gbClient = old }()
	for _, tc := range []struct {
		name   string
		status int
		body   []byte
		limit  int64
		want   packageCheck
	}{
		{"incompatible", 200, incompatible, automaticCheckLimit, checkBlocked},
		{"compatible", 200, compatible, automaticCheckLimit, checkReady},
		{"removed", 404, nil, automaticCheckLimit, checkBlocked},
		{"temporary-failure", 503, nil, automaticCheckLimit, checkUnknown},
		{"over-budget", 200, compatible, 1, checkUnknown},
		{"invalid-zip", 200, []byte("not zip"), automaticCheckLimit, checkBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gbClient = &http.Client{Transport: gbMockTransport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(bytes.NewReader(tc.body)), ContentLength: int64(len(tc.body)), Request: r}, nil
			})}
			f := gbFile{Name: "mod.zip", URL: "https://gamebanana.com/dl/1"}
			if got := preflightGBFile(f, "Longshot Nightly", tc.limit); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
func TestGBInstantButtonStates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []gbFile
	}{
		{"unknown metadata", nil},
		{"empty metadata", []gbFile{}},
		{"unsupported installer", []gbFile{{Name: "setup.exe"}}},
		{"HUD of Time", nil},
		{"Always-On Rupee Counter", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := gbMod{ID: 123, Name: tc.name, Version: "1.2", Files: tc.files}
			m.Submitter.Name = "PixelSage"
			if a, _, _ := gbState(m, nil, nil); a != "Install" {
				t.Fatal(a)
			}
			v := Mod{Rel: "mod", Name: tc.name}
			receipts := gbReceipts{"mod": {ID: 123, Version: "1.2"}}
			if a, _, _ := gbState(m, []Mod{v}, receipts); a != "Installed" {
				t.Fatal(a)
			}
			m.Version = "1.3"
			if a, _, _ := gbState(m, []Mod{v}, receipts); a != "Update" {
				t.Fatal(a)
			}
		})
	}
}

func TestGBAvailabilityMetadataOnly(t *testing.T) {
	old := gbClient
	defer func() { gbClient = old }()
	calls := 0
	gbClient = &http.Client{Transport: gbMockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/apiv11/Mod/123" || r.URL.Query().Get("_csvProperties") != "_idRow,_sName,_aFiles,_sVersion,_nDownloadCount" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(`{"_nDownloadCount":35,"_aFiles":[{"_sFile":"mod.zip","_sDownloadUrl":"https://gamebanana.com/dl/123","_sVersion":"1.2"}]}`)), Request: r}, nil
	})}
	m, e := gbAvailabilityDetail(123)
	if e != nil || calls != 1 || m.ID != 123 || m.Version != "1.2" || len(m.Files) != 1 {
		t.Fatalf("%+v %v calls=%d", m, e, calls)
	}
}

func TestGBConfirmedRejection(t *testing.T) {
	if !confirmedGBIncompatible(errNoVariant) || !confirmedGBIncompatible(errPackageUnavailable) || confirmedGBIncompatible(errVariantCancelled) || confirmedGBIncompatible(io.ErrUnexpectedEOF) || confirmedGBIncompatible(errCheckBudget) {
		t.Fatal("incorrect rejection classification")
	}
}

func TestGBMetadataCache(t *testing.T) {
	now := time.Now()
	f := gbFile{Name: "old.zip", URL: "https://gamebanana.com/dl/1"}
	c := gbMetadataRecord{ID: 1, Version: "1.0", Files: []gbFile{f}, At: now.Add(-time.Hour)}
	m := gbMod{ID: 1, Version: "1.0"}
	if got := withGBMetadata(m, c, now); len(got.Files) != 1 {
		t.Fatal("cached metadata missing")
	}
	if gbMetadataUsable(m, c, now, gbMetadataFresh) {
		t.Fatal("stale list considered fresh")
	}
	m.Version = "2.0"
	if got := withGBMetadata(m, c, now); got.Files != nil {
		t.Fatal("old file list applied to new release")
	}
	m.Version = "1.0"
	m.Files = []gbFile{}
	if got := withGBMetadata(m, c, now); len(got.Files) != 0 {
		t.Fatal("explicit empty list overwritten")
	}
	m.Files = nil
	if got := withGBMetadata(m, c, now.Add(25*time.Hour)); got.Files != nil {
		t.Fatal("expired file list used")
	}
}
