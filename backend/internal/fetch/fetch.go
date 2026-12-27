// Package fetch reads addresses that users typed. It refuses those inside the
// network of the server, where services trust whoever can reach them.
package fetch

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"server/internal/errors"
)

const (
	timeout      = 20 * time.Second
	maxRedirects = 5
	userAgent    = "Mozilla/5.0 (compatible; kartonko)"
)

// reserved are ranges that netip does not count as private.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	// These contain IPv4 addresses, which would not be checked.
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
}

var errPrivate = stderrors.New("the address is not public")

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

type Client struct{ http *http.Client }

func New() *Client { return newClient(isPublic) }

// NewUnrestricted also reads private addresses. It is only for tests.
func NewUnrestricted() *Client { return newClient(func(netip.Addr) bool { return true }) }

func newClient(allowed func(netip.Addr) bool) *Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// This runs with the address that the connection really goes to, so a
		// name cannot point somewhere else than it did when it was checked.
		Control: func(_, address string, _ syscall.RawConn) error {
			target, err := netip.ParseAddrPort(address)
			if err != nil || !allowed(target.Addr()) {
				return errPrivate
			}
			return nil
		},
	}
	return &Client{&http.Client{
		Timeout: timeout,
		// No proxy: it would connect without the check.
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          20,
			IdleConnTimeout:       time.Minute,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects || !isWeb(req.URL) {
				return stderrors.New("redirect is not allowed")
			}
			return nil
		},
	}}
}

func isWeb(address *url.URL) bool {
	return (address.Scheme == "https" || address.Scheme == "http") && address.Hostname() != ""
}

// Parse reads an address the way people type it. It fails with
// errors.ErrBadRequest.
func Parse(input string) (*url.URL, error) {
	input = strings.TrimSpace(input)
	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	address, err := url.Parse(input)
	if err != nil || !isWeb(address) || len(input) > 2000 {
		return nil, errors.WrapBadRequest(fmt.Errorf("not a web address"))
	}
	address.Fragment, address.RawFragment = "", ""
	return address, nil
}

// Resolve returns the address of a link on a page, or nil if it does not lead to
// the web. Only such addresses are safe to show as links.
func Resolve(page *url.URL, link string) *url.URL {
	address, err := page.Parse(strings.TrimSpace(link))
	if err != nil || !isWeb(address) || len(link) > 2000 {
		return nil
	}
	address.Fragment, address.RawFragment = "", ""
	return address
}

type Response struct {
	URL  *url.URL // After redirects.
	Data []byte
}

// Get reads a file of up to limit bytes. It fails with errors.ErrNotFound or
// errors.ErrUnavailable.
func (c *Client) Get(ctx context.Context, address string, limit int64) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !isWeb(req.URL) {
		return nil, errors.WrapBadRequest(fmt.Errorf("not a web address"))
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := c.http.Do(req)
	if stderrors.Is(err, errPrivate) {
		return nil, errors.WrapBadRequest(errPrivate)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, withoutAddress(err))
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return nil, fmt.Errorf("%w: status %d", errors.ErrNotFound, res.StatusCode)
	default:
		return nil, fmt.Errorf("%w: status %d", errors.ErrUnavailable, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: the file is larger than %d MB", errors.ErrUnsupportedFormat, limit>>20)
	}
	return &Response{URL: res.Request.URL, Data: data}, nil
}

// withoutAddress drops the address from an error, which may have a password.
func withoutAddress(err error) error {
	var wrapped *url.Error
	if stderrors.As(err, &wrapped) {
		return wrapped.Err
	}
	return err
}
