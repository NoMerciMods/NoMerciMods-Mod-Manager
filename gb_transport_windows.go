package main

// Standard synchronous WinHTTP calls run on bounded workers. A canceled Go
// request returns immediately; the worker owns and closes native handles only
// after the current synchronous call finishes (WinHTTP's concurrency rule).
// No custom DNS, proxy bypass, certificate overrides or security policy changes.
import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Absolute System32 loading is provided by syscall.NewLazyDLL with an absolute
// system directory obtained from GetSystemDirectoryW, not the working directory.
var wh = syscall.NewLazyDLL(gbWinHTTPPath())

func gbWinHTTPPath() string {
	var b [32768]uint16
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || n >= uintptr(len(b)) {
		return `C:\Windows\System32\winhttp.dll`
	}
	return syscall.UTF16ToString(b[:n]) + `\winhttp.dll`
}

var (
	whOpen        = wh.NewProc("WinHttpOpen")
	whConnect     = wh.NewProc("WinHttpConnect")
	whOpenRequest = wh.NewProc("WinHttpOpenRequest")
	whSetOption   = wh.NewProc("WinHttpSetOption")
	whSetTimeouts = wh.NewProc("WinHttpSetTimeouts")
	whSend        = wh.NewProc("WinHttpSendRequest")
	whReceive     = wh.NewProc("WinHttpReceiveResponse")
	whQuery       = wh.NewProc("WinHttpQueryHeaders")
	whRead        = wh.NewProc("WinHttpReadData")
	whClose       = wh.NewProc("WinHttpCloseHandle")
)

const (
	whAutomaticProxy        = 4 // use Windows system/user proxy settings
	whSecure                = 0x00800000
	whDisableFeature        = 63
	whDisableCookies        = 1
	whDisableRedirects      = 2
	whDisableAuthentication = 4
	whRawHeadersCRLF        = 22
)

type gbNativeHTTP struct {
	mu      sync.Mutex
	session uintptr // process lifetime, permits native connection pooling
	slots   chan struct{}
}

func gbHTTPTransport() http.RoundTripper { return &gbNativeHTTP{slots: make(chan struct{}, 8)} }

func whError(op, host string, err error) error {
	if e, ok := err.(syscall.Errno); ok {
		switch e {
		case 5, 10013:
			return fmt.Errorf("WinHTTP %s: %w (%v)", op, os.ErrPermission, e)
		case 12007:
			return &net.DNSError{Name: host, Err: "WinHTTP name resolution failed", IsNotFound: true}
		case 12002:
			return fmt.Errorf("WinHTTP %s: %w (%v)", op, context.DeadlineExceeded, e)
		case 12175:
			return fmt.Errorf("WinHTTP %s: HTTPS certificate or secure connection validation failed (%v)", op, e)
		}
	}
	return fmt.Errorf("WinHTTP %s: %w", op, err)
}
func whUTF(s string) (*uint16, error) { return syscall.UTF16PtrFromString(s) }
func (t *gbNativeHTTP) getSession() (uintptr, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.session != 0 {
		return t.session, nil
	}
	if err := wh.Load(); err != nil {
		return 0, err
	}
	agent, _ := whUTF("NoMerciMods Mod Manager/4.0.0-rc.1")
	h, _, e := whOpen.Call(uintptr(unsafe.Pointer(agent)), whAutomaticProxy, 0, 0, 0)
	runtime.KeepAlive(agent)
	if h == 0 {
		return 0, whError("open session", "", e)
	}
	t.session = h
	return h, nil
}
func whBool(p *syscall.LazyProc, host string, args ...uintptr) error {
	r, _, e := p.Call(args...)
	if r == 0 {
		return whError(p.Name, host, e)
	}
	return nil
}

// Native timeouts are per operation; Go's context enforces the caller's total
// budget. Keep workers bounded if Windows or a security product stalls a call.
func whBudget(ctx context.Context) uintptr {
	d := 12 * time.Second
	if end, ok := ctx.Deadline(); ok && time.Until(end) < d {
		d = time.Until(end)
	}
	if d < time.Millisecond {
		d = time.Millisecond
	}
	return uintptr(d / time.Millisecond)
}

type whResult struct {
	r   *http.Response
	err error
}

func (t *gbNativeHTTP) RoundTrip(req *http.Request) (*http.Response, error) {
	if req != nil && req.Body != nil {
		defer req.Body.Close()
	}
	if err := gbNativeRequestValid(req); err != nil {
		return nil, err
	}
	ctx := req.Context()
	select {
	case t.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	result := make(chan whResult)
	go func() {
		defer func() { <-t.slots }()
		e := t.run(req, result)
		if e != nil {
			select {
			case result <- whResult{err: e}:
			case <-ctx.Done():
			}
		}
	}()
	select {
	case r := <-result:
		return r.r, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (t *gbNativeHTTP) run(req *http.Request, result chan<- whResult) error {
	ctx := req.Context()
	host := req.URL.Hostname()
	if err := ctx.Err(); err != nil {
		return err
	}
	gbNetworkLog("GameBanana transport: Windows WinHTTP; system proxy and certificate policy")
	session, err := t.getSession()
	if err != nil {
		return err
	}
	hostname, err := whUTF(host)
	if err != nil {
		return err
	}
	conn, _, e := whConnect.Call(session, uintptr(unsafe.Pointer(hostname)), 443, 0)
	runtime.KeepAlive(hostname)
	if conn == 0 {
		return whError("connect", host, e)
	}
	defer whClose.Call(conn)
	method, _ := whUTF("GET")
	path, err := whUTF(req.URL.RequestURI())
	if err != nil {
		return err
	}
	h, _, e := whOpenRequest.Call(conn, uintptr(unsafe.Pointer(method)), uintptr(unsafe.Pointer(path)), 0, 0, 0, whSecure)
	runtime.KeepAlive(method)
	runtime.KeepAlive(path)
	if h == 0 {
		return whError("open request", host, e)
	}
	defer whClose.Call(h)
	// Go's http.Client, including the stricter download redirect callback,
	// must see every redirect before the next network request is made.
	flags := uint32(whDisableCookies | whDisableRedirects | whDisableAuthentication)
	ok, _, se := whSetOption.Call(h, whDisableFeature, uintptr(unsafe.Pointer(&flags)), 4)
	runtime.KeepAlive(&flags)
	if ok == 0 {
		return whError("disable automatic cookies/auth/redirects", host, se)
	}
	budget := whBudget(ctx)
	if err = whBool(whSetTimeouts, host, h, budget, budget, budget, budget); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	headers, err := gbNativeHeaderString(req)
	if err != nil {
		return err
	}
	hdr, err := syscall.UTF16FromString(headers)
	if err != nil {
		return err
	}
	gbNetworkLog("GameBanana WinHTTP: sending HTTPS request")
	r, _, e := whSend.Call(h, uintptr(unsafe.Pointer(&hdr[0])), uintptr(len(hdr)-1), 0, 0, 0, 0)
	runtime.KeepAlive(hdr)
	if r == 0 {
		return whError("send request", host, e)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = whBool(whReceive, host, h, 0); err != nil {
		return err
	}
	gbNetworkLog("GameBanana WinHTTP: response headers received")
	var size uint32
	r, _, e = whQuery.Call(h, whRawHeadersCRLF, 0, 0, uintptr(unsafe.Pointer(&size)), 0)
	if r != 0 || e != syscall.Errno(122) || size < 2 || size > 256<<10 {
		return fmt.Errorf("WinHTTP response headers: invalid size %d (%v)", size, e)
	}
	buf := make([]uint16, (size+1)/2)
	ok, _, qe := whQuery.Call(h, whRawHeadersCRLF, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	runtime.KeepAlive(buf)
	if ok == 0 {
		return whError("query headers", host, qe)
	}
	resp, err := gbNativeResponse(req, syscall.UTF16ToString(buf))
	if err != nil {
		return err
	}
	// The native API decodes HTTP chunk framing; its payload is streamed directly.
	// The pipe is closed on cancellation, including during an in-flight native read.
	pr, pw := io.Pipe()
	resp.Body = pr
	stop := context.AfterFunc(ctx, func() { _ = pw.CloseWithError(ctx.Err()) })
	defer stop()
	select {
	case result <- whResult{r: resp}:
	case <-ctx.Done():
		_ = pr.CloseWithError(ctx.Err())
		_ = pw.Close()
		return nil
	}
	defer pw.Close()
	data := make([]byte, 64<<10)
	for {
		if err = ctx.Err(); err != nil {
			_ = pw.CloseWithError(err)
			return nil
		}
		var got uint32
		r, _, e = whRead.Call(h, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&got)))
		runtime.KeepAlive(data)
		runtime.KeepAlive(&got)
		if r == 0 {
			_ = pw.CloseWithError(whError("read body", host, e))
			return nil
		}
		if got == 0 {
			return nil
		}
		if got > uint32(len(data)) {
			_ = pw.CloseWithError(fmt.Errorf("invalid WinHTTP read length"))
			return nil
		}
		if _, err = pw.Write(data[:got]); err != nil {
			return nil
		}
	}
}
