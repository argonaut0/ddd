package discovery

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
)

type interfaceOptions struct {
	Name string `yaml:"name"`
}

type iface struct{ name string }

func init() {
	register("interface", func(o interfaceOptions) (Discoverer, error) {
		if o.Name == "" {
			return nil, fmt.Errorf("\"name\" is required")
		}
		return &iface{name: o.Name}, nil
	})
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Discover returns the first public (global unicast, non-private, non-CGNAT)
// address of the requested family on the interface.
func (i *iface) Discover(_ context.Context, family Family) (netip.Addr, error) {
	nic, err := net.InterfaceByName(i.name)
	if err != nil {
		return netip.Addr{}, err
	}
	addrs, err := nic.Addrs()
	if err != nil {
		return netip.Addr{}, err
	}
	for _, a := range addrs {
		pfx, err := netip.ParsePrefix(a.String())
		if err != nil {
			continue
		}
		ip := pfx.Addr().Unmap()
		switch {
		case (family == IPv4) != ip.Is4():
			continue
		case !ip.IsGlobalUnicast(), ip.IsPrivate(), cgnat.Contains(ip):
			slog.Debug("ignoring non-public address", "ip", ip, "iface", i.name)
			continue
		}
		return ip, nil
	}
	return netip.Addr{}, fmt.Errorf("no public %s address on interface %q", family, i.name)
}
