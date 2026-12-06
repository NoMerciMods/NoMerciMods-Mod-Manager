package main

import (
	"context"
	"errors"
	"net"
	"net/http/httptrace"
	"os"
	"reflect"
	"testing"
)

func TestGBResolvedDialSystemLookupAndTrace(t *testing.T) {
	var attempted []string
	var host string
	var completed bool
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{DNSStart: func(i httptrace.DNSStartInfo) { host = i.Host }, DNSDone: func(i httptrace.DNSDoneInfo) { completed = i.Err == nil && len(i.Addrs) == 2 }})
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	lookup := func(_ context.Context, n, h string) ([]net.IPAddr, error) {
		if n != "tcp" || h != "gamebanana.com" {
			t.Fatalf("unexpected lookup: %s %s", n, h)
		}
		return []net.IPAddr{{IP: net.ParseIP("2001:db8::1")}, {IP: net.ParseIP("192.0.2.1")}}, nil
	}
	dial := func(_ context.Context, n, addr string) (net.Conn, error) {
		attempted = append(attempted, addr)
		if len(attempted) == 1 {
			return nil, errors.New("unreachable")
		}
		return a, nil
	}
	c, e := gbDialResolved(ctx, "tcp", "gamebanana.com:443", lookup, dial)
	if e != nil || c != a || host != "gamebanana.com" || !completed || !reflect.DeepEqual(attempted, []string{"[2001:db8::1]:443", "192.0.2.1:443"}) {
		t.Fatalf("result=%v err=%v trace=%v/%v attempts=%v", c, e, host, completed, attempted)
	}
}
func TestGBResolvedDialPermissionAndLookupFailure(t *testing.T) {
	for _, failure := range []bool{false, true} {
		calls := 0
		lookup := func(context.Context, string, string) ([]net.IPAddr, error) {
			if failure {
				return nil, os.ErrPermission
			}
			return []net.IPAddr{{IP: net.ParseIP("192.0.2.1")}, {IP: net.ParseIP("192.0.2.2")}}, nil
		}
		dial := func(context.Context, string, string) (net.Conn, error) { calls++; return nil, os.ErrPermission }
		_, err := gbDialResolved(context.Background(), "tcp", "gamebanana.com:443", lookup, dial)
		want := 1
		if failure {
			want = 0
		}
		if !errors.Is(err, os.ErrPermission) || calls != want {
			t.Fatalf("lookup fails=%v err=%v calls=%d", failure, err, calls)
		}
	}
}
func TestGBResolvedDialLiteralAndCancel(t *testing.T) {
	lookup := func(context.Context, string, string) ([]net.IPAddr, error) {
		t.Fatal("unexpected DNS lookup")
		return nil, nil
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	for _, addr := range []string{"192.0.2.1:443", "[fe80::1%3]:443"} {
		c, e := gbDialResolved(context.Background(), "tcp", addr, lookup, func(_ context.Context, _ string, got string) (net.Conn, error) {
			if got != addr {
				t.Fatalf("changed %s to %s", addr, got)
			}
			return a, nil
		})
		if e != nil || c != a {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := gbDialResolved(ctx, "tcp", "gamebanana.com:443", func(context.Context, string, string) ([]net.IPAddr, error) { return nil, context.Canceled }, func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("dial after canceled DNS")
		return nil, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
