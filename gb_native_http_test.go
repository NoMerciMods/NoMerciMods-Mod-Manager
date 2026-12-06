package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestGBNativeRequestValidation(t *testing.T) {
	for _, v := range []struct {
		method, url string
		valid       bool
	}{
		{"GET", "https://gamebanana.com/apiv11/Mod/Index?_aFilters%5BGeneric_Game%5D=26242", true},
		{"GET", "https://files.gamebanana.com/a.zip", true},
		{"GET", "http://gamebanana.com", false},
		{"GET", "https://user:pass@gamebanana.com/", false},
		{"POST", "https://gamebanana.com", false},
		{"GET", "https://gamebanana.com:80", false},
	} {
		r, e := http.NewRequest(v.method, v.url, nil)
		if e != nil {
			t.Fatal(e)
		}
		if (gbNativeRequestValid(r) == nil) != v.valid {
			t.Fatalf("unexpected result %s %s", v.method, v.url)
		}
	}
}
func TestGBNativeHeaders(t *testing.T) {
	r, _ := http.NewRequest("GET", "https://gamebanana.com", nil)
	r.Header.Set("Authorization", "secret")
	r.Header.Set("Cookie", "secret")
	r.Header.Set("Accept-Encoding", "gzip")
	r.Header.Set("Referer", "https://gamebanana.com/")
	h, e := gbNativeHeaderString(r)
	if e != nil || strings.Contains(h, "secret") || !strings.Contains(h, "Accept-Encoding: identity\r\n") || !strings.Contains(h, "Referer:") {
		t.Fatalf("%q %v", h, e)
	}
	r.Header.Set("X-Test", "a\r\nInjected: yes")
	if _, e = gbNativeHeaderString(r); e == nil {
		t.Fatal("accepted injected header")
	}
}
func TestGBNativeResponseHeaders(t *testing.T) {
	req, _ := http.NewRequest("GET", "https://gamebanana.com", nil)
	for _, tc := range []struct {
		raw      string
		code     int
		size     int64
		location string
	}{
		{"HTTP/1.1 200 OK\r\nContent-Length: 5000000000\r\nContent-Type: application/zip\r\n\r\n", 200, 5000000000, ""},
		{"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n", 200, -1, ""},
		{"HTTP/1.1 302 Found\r\nLocation: https://files.gamebanana.com/a.zip\r\nContent-Length: 0\r\n\r\n", 302, 0, "https://files.gamebanana.com/a.zip"},
		{"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n", 403, 0, ""},
	} {
		r, e := gbNativeResponse(req, tc.raw)
		if e != nil || r.StatusCode != tc.code || r.ContentLength != tc.size || r.Header.Get("Location") != tc.location || r.Request != req {
			t.Fatalf("%+v %v", r, e)
		}
	}
	for _, raw := range []string{"junk", "HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\n\r\n", "HTTP/1.1 200 OK\r\nContent-Length: 1\r\nContent-Length: 2\r\n\r\n"} {
		if _, e := gbNativeResponse(req, raw); e == nil {
			t.Fatalf("accepted invalid response: %q", raw)
		}
	}
}
