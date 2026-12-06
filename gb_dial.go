package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http/httptrace"
	"os"
	"strings"
	"time"
)

type gbLookupFunc func(context.Context, string, string) ([]net.IPAddr, error)
type gbDialFunc func(context.Context, string, string) (net.Conn, error)

// Resolve with the operating system, then use the normal Go TCP dialer.
// No alternate DNS servers, security exceptions, or alternate process.
func gbDialResolved(ctx context.Context, network, address string, lookup gbLookupFunc, dial gbDialFunc) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(host) != nil {
		return dial(ctx, network, address)
	}
	// Scoped IPv6 literals need no DNS lookup.
	if base, _, ok := strings.Cut(host, "%"); ok && net.ParseIP(base) != nil {
		return dial(ctx, network, address)
	}
	trace := httptrace.ContextClientTrace(ctx)
	if trace != nil && trace.DNSStart != nil {
		trace.DNSStart(httptrace.DNSStartInfo{Host: host})
	}
	ips, err := lookup(ctx, network, host)
	if trace != nil && trace.DNSDone != nil {
		trace.DNSDone(httptrace.DNSDoneInfo{Addrs: ips, Err: err})
	}
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, &net.DNSError{Name: host, Err: "no addresses", IsNotFound: true}
	}
	var last error
	for i, ip := range ips {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		attempt := ctx
		cancel := func() {}
		// Leave time for other addresses, while respecting the caller's deadline.
		if i+1 < len(ips) {
			attempt, cancel = context.WithTimeout(ctx, 3*time.Second)
		}
		conn, e := dial(attempt, network, net.JoinHostPort(ip.String(), port))
		cancel()
		if e == nil {
			return conn, nil
		}
		if errors.Is(e, os.ErrPermission) {
			return nil, e
		}
		last = e
	}
	return nil, fmt.Errorf("connect to %s: %w", host, last)
}
