package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGBDescription(t *testing.T) {
	var m gbMod
	if e := json.Unmarshal([]byte(`{"_sText":"<h2>Overview</h2><p>Works &amp; plays.</p><ul><li>First</li><li>Second</li></ul><script>ignore</script>"}`), &m); e != nil {
		t.Fatal(e)
	}
	want := "Overview\nWorks & plays.\n• First\n• Second"
	if got := m.descriptionText(); got != want {
		t.Fatalf("%q", got)
	}
}
func TestGBGallery(t *testing.T) {
	var m gbMod
	for _, f := range []string{"first.png", "second.png", "first.png", "third.jpg"} {
		m.Media.Images = append(m.Media.Images, gbImage{Base: "https://images.gamebanana.com/img/ss/mods", File: f})
	}
	if got := m.galleryURLs(); len(got) != 3 || !strings.HasSuffix(got[2], "third.jpg") {
		t.Fatal(got)
	}
}
func TestGBProgress(t *testing.T) {
	var out bytes.Buffer
	var events []gbProgress
	data := strings.Repeat("x", 300000)
	n, e := copyGB(&out, strings.NewReader(data), int64(len(data)), func(p gbProgress) { events = append(events, p) })
	if e != nil || n != int64(len(data)) || out.String() != data || len(events) < 2 || events[len(events)-1].percent() != 100 || events[0].percent() != 0 {
		t.Fatal(n, e, events)
	}
	for i := 1; i < len(events); i++ {
		if events[i].Done < events[i-1].Done {
			t.Fatal("nonmonotonic")
		}
	}
}
func TestGBTruncation(t *testing.T) {
	if _, e := copyGB(io.Discard, strings.NewReader("abc"), 4, nil); e == nil {
		t.Fatal("accepted incomplete archive")
	}
}
func TestGBUnknownLength(t *testing.T) {
	var last gbProgress
	_, e := copyGB(io.Discard, strings.NewReader("abc"), -1, func(p gbProgress) { last = p })
	if e != nil || last.Done != 3 || last.Total != -1 || last.percent() != 0 {
		t.Fatal(last, e)
	}
}
func TestGBArchiveChoice(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   bool
	}{{"mod.zip", true}, {"mod.LSMOD", true}, {"../mod.zip", false}, {"mod.rar", true}, {"mod.7z", true}, {"no_glasses_a77c2.rar", true}, {"mod.exe", false}} {
		if gbSupported(gbFile{Name: tc.name, URL: "https://gamebanana.com"}) != tc.ok {
			t.Fatal(tc)
		}
	}
}

type gbMockTransport func(*http.Request) (*http.Response, error)

func (f gbMockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestGBDetailFallback(t *testing.T) {
	old := gbClient
	defer func() { gbClient = old }()
	calls := 0
	gbClient = &http.Client{Transport: gbMockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"_sName":"Example","_aPreviewMedia":{"_aImages":[{"_sBaseUrl":"https://images.gamebanana.com/img/ss/mods","_sFile":"one.png"}]}}`
		if !strings.HasSuffix(r.URL.Path, "/ProfilePage") {
			if !strings.Contains(r.URL.Query().Get("_csvProperties"), "_sText") {
				t.Error("missing description field")
			}
			body = `{"_sText":"<p>Full text</p>","_aPreviewMedia":{"_aImages":[{"_sBaseUrl":"https://images.gamebanana.com/img/ss/mods","_sFile":"one.png"},{"_sBaseUrl":"https://images.gamebanana.com/img/ss/mods","_sFile":"two.png"}]},"_aFiles":[{"_sFile":"mod.zip","_sDownloadUrl":"https://gamebanana.com/dl/1"}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	m, e := gbDetail(123)
	if e != nil || calls != 2 || m.descriptionText() != "Full text" || len(m.galleryURLs()) != 2 || len(m.Files) != 1 {
		t.Fatal(m, e, calls)
	}
}
