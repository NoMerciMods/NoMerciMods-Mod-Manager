package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"sync/atomic"
	"time"
)

// Use the normal system DNS, proxy and verified TLS. Never change security settings.
const gbMetadataTimeout = 18 * time.Second

var gbNetworkLog = func(string) {}
var gbRequestSequence atomic.Uint64

type gbHTTPStatusError int

func (e gbHTTPStatusError) Error() string { return fmt.Sprintf("GameBanana HTTP %d", int(e)) }
func gbTransportFailure(e error) bool     { var u *url.Error; return errors.As(e, &u) }
func gbNetworkMessage(e error) string {
	if e == nil {
		return ""
	}
	var dns *net.DNSError
	if errors.As(e, &dns) {
		return "GameBanana DNS lookup failed."
	}
	if errors.Is(e, os.ErrPermission) {
		return "GameBanana connection denied by Windows or security policy."
	}
	var n net.Error
	if errors.As(e, &n) && n.Timeout() {
		return "GameBanana connection timed out."
	}
	if gbTransportFailure(e) {
		return "GameBanana HTTPS connection failed."
	}
	return e.Error()
}
func gbRequest(client *http.Client, endpoint string, timeout time.Duration) (*http.Response, error) {
	req, e := http.NewRequest(http.MethodGet, endpoint, nil)
	if e != nil {
		return nil, e
	}
	id := gbRequestSequence.Add(1)
	started := time.Now()
	host := req.URL.Hostname()
	log := func(s string) {
		gbNetworkLog(fmt.Sprintf("GameBanana request %d %s %s (%s)", id, host, s, time.Since(started).Round(time.Millisecond)))
	}
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { log("DNS start") }, DNSDone: func(i httptrace.DNSDoneInfo) { log(fmt.Sprintf("DNS done: %v", i.Err)) },
		ConnectStart: func(string, string) { log("TCP connect start") }, ConnectDone: func(_ string, _ string, e error) { log(fmt.Sprintf("TCP connect done: %v", e)) },
		TLSHandshakeStart: func() { log("TLS start") }, TLSHandshakeDone: func(_ tls.ConnectionState, e error) { log(fmt.Sprintf("TLS done: %v", e)) },
		GotConn: func(i httptrace.GotConnInfo) { log(fmt.Sprintf("connection ready (reused=%t)", i.Reused)) }, GotFirstResponseByte: func() { log("first response byte") }}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	c := *client
	if timeout > 0 && (c.Timeout == 0 || c.Timeout > timeout) {
		c.Timeout = timeout
	}
	log("GET start")
	r, e := c.Do(req)
	if e != nil {
		var u *url.Error
		if errors.As(e, &u) {
			log(fmt.Sprintf("GET failed: %T: %v", u.Err, u.Err))
		} else {
			log(fmt.Sprintf("GET failed: %T: %v", e, e))
		}
		return nil, e
	}
	log(fmt.Sprintf("HTTP %d", r.StatusCode))
	return r, nil
}
