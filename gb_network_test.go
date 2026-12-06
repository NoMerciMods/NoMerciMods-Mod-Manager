package main

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGBTransportFailureDoesNotRetry(t *testing.T) {
	old := gbClient
	defer func() { gbClient = old }()
	calls := 0
	gbClient = &http.Client{Transport: gbMockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return nil, &net.DNSError{Err: "blocked", Name: "gamebanana.com"}
	})}
	_, err := gbFetchRanked("MostLiked", 1, "")
	if err == nil || calls != 1 || !strings.Contains(gbNetworkMessage(err), "DNS") {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	calls = 0
	_, err = gbAvailabilityDetail(1)
	if err == nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}
func TestGBNetworkMessageAndDeadline(t *testing.T) {
	old := gbClient
	defer func() { gbClient = old }()
	gbClient = &http.Client{Timeout: 90 * time.Second, Transport: gbMockTransport(func(r *http.Request) (*http.Response, error) {
		d, ok := r.Context().Deadline()
		if !ok || time.Until(d) > gbMetadataTimeout {
			t.Fatal("metadata deadline missing")
		}
		return nil, errors.New("test transport failure")
	})}
	_, err := gbFetch("Newest", 1, "")
	if !gbTransportFailure(err) || gbNetworkMessage(err) != "GameBanana HTTPS connection failed." {
		t.Fatal(err)
	}
	if gbNetworkMessage(gbHTTPStatusError(503)) != "GameBanana HTTP 503" {
		t.Fatal("bad status")
	}
	if gbTransportFailure(nil) || gbTransportFailure(gbHTTPStatusError(503)) {
		t.Fatal("bad transport classification")
	}
}
