package discovery

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type webOptions struct {
	// URL returns the caller's address as plain text.
	URL     string        `yaml:"url"`
	Timeout time.Duration `yaml:"timeout"`
}

type web struct {
	url     string
	timeout time.Duration
}

func init() {
	register("web", func(o webOptions) (Discoverer, error) {
		if o.URL == "" {
			return nil, fmt.Errorf("\"url\" is required")
		}
		if o.Timeout == 0 {
			o.Timeout = 10 * time.Second
		}
		return &web{url: o.URL, timeout: o.Timeout}, nil
	})
}

// Discover asks the URL for our address. The connection is forced onto the
// requested IP family, so a single dual-stack endpoint (e.g. icanhazip.com)
// can serve both A and AAAA records.
func (w *web) Discover(ctx context.Context, family Family) (netip.Addr, error) {
	network := "tcp4"
	if family == IPv6 {
		network = "tcp6"
	}
	dialer := &net.Dialer{Timeout: w.timeout}
	client := &http.Client{
		Timeout: w.timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			},
			DisableKeepAlives: true,
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.url, nil)
	if err != nil {
		return netip.Addr{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return netip.Addr{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return netip.Addr{}, fmt.Errorf("%s: %s", w.url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil {
		return netip.Addr{}, err
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(string(body)))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%s: parsing response: %w", w.url, err)
	}
	return ip.Unmap(), nil
}
