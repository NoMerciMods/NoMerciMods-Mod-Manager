package main

import (
	"bufio"
	"fmt"
	"net/http"
	"strings"
)

// WinHTTP is used exclusively for the public HTTPS GET endpoints, including
// archives and images. No credentials, non-HTTPS redirect, or request body.
func gbNativeRequestValid(r *http.Request) error {
	if r == nil || r.URL == nil || r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Hostname() == "" || r.URL.User != nil || r.Body != nil || (r.URL.Port() != "" && r.URL.Port() != "443") {
		return fmt.Errorf("unsupported GameBanana HTTPS request")
	}
	return nil
}
func gbNativeHeaderString(r *http.Request) (string, error) {
	// Do not request compression: native response streams retain the original
	// Content-Length semantics needed for archive integrity and progress.
	h := r.Header.Clone()
	if h == nil {
		h = make(http.Header)
	}
	h.Set("Accept-Encoding", "identity")
	h.Del("Authorization")
	h.Del("Proxy-Authorization")
	h.Del("Cookie")
	var b strings.Builder
	for k, vs := range h {
		if strings.ContainsAny(k, "\r\n\x00:") {
			return "", fmt.Errorf("invalid HTTP header name")
		}
		for _, v := range vs {
			if strings.ContainsAny(v, "\r\n\x00") {
				return "", fmt.Errorf("invalid HTTP header value")
			}
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	return b.String(), nil
}
func gbNativeResponse(req *http.Request, raw string) (*http.Response, error) {
	// Parse the status and headers using Go's checked parser, not a bespoke
	// HTTP parser. The placeholder body is replaced with the native stream.
	r, e := http.ReadResponse(bufio.NewReader(strings.NewReader(strings.TrimRight(raw, "\r\n")+"\r\n\r\n")), req)
	if e != nil {
		return nil, e
	}
	if enc := r.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return nil, fmt.Errorf("unexpected HTTP content encoding %q", enc)
	}
	r.Body = http.NoBody
	return r, nil
}
