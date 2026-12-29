// Package ddd keeps a set of DNS records pointed at this machine's address.
package ddd

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/argonaut0/ddd/pkg/config"
	"github.com/argonaut0/ddd/pkg/discovery"
	"github.com/argonaut0/ddd/pkg/providers"
	"github.com/libdns/libdns"
)

const DDD_VERSION = "0.1.0"

// updateTimeout bounds a single provider call.
const updateTimeout = time.Minute

// Record is a configured record plus its runtime state.
type Record struct {
	Name     string
	Zone     string
	Endpoint string
	Family   discovery.Family
	TTL      time.Duration

	Source *discovery.Source
	Setter libdns.RecordSetter

	last       netip.Addr
	lastUpdate time.Time
}

func (r *Record) String() string {
	t := "A"
	if r.Family == discovery.IPv6 {
		t = "AAAA"
	}
	return fmt.Sprintf("%s %s.%s", t, r.Name, r.Zone)
}

type Daemon struct {
	Interval         time.Duration
	ForceUpdateAfter time.Duration
	Records          []*Record
}

// New builds a Daemon from a validated config. Each endpoint's provider is
// created once and shared by the records that use it.
func New(cfg *config.Config) (*Daemon, error) {
	setters := map[string]libdns.RecordSetter{}
	for name, ep := range cfg.Endpoints {
		fields, err := providers.Fields(ep.Provider)
		if err != nil {
			return nil, fmt.Errorf("endpoint %q: %w", name, err)
		}
		var stringKeys []string
		for _, f := range fields {
			if f.Type == "string" {
				stringKeys = append(stringKeys, f.Key)
			}
		}
		pcfg, err := ep.ResolveConfig(name, stringKeys)
		if err != nil {
			return nil, err
		}
		s, err := providers.New(ep.Provider, pcfg)
		if err != nil {
			return nil, fmt.Errorf("endpoint %q: %w", name, err)
		}
		setters[name] = s
	}

	d := &Daemon{Interval: cfg.Interval, ForceUpdateAfter: cfg.ForceUpdateAfter}
	for i, rc := range cfg.Records {
		src, err := discovery.Build(&rc.Discovery)
		if err != nil {
			return nil, fmt.Errorf("records[%d] (%s): %w", i, rc.Name, err)
		}
		fam := discovery.IPv4
		if rc.Type == "AAAA" {
			fam = discovery.IPv6
		}
		d.Records = append(d.Records, &Record{
			Name: rc.Name, Zone: rc.Zone, Endpoint: rc.Endpoint,
			Family: fam, TTL: rc.TTL,
			Source: src, Setter: setters[rc.Endpoint],
		})
	}
	return d, nil
}

// Run updates once immediately and then every Interval until ctx is done.
func (d *Daemon) Run(ctx context.Context) {
	slog.Info("starting dynamic dns daemon", "version", DDD_VERSION, "records", len(d.Records), "interval", d.Interval)
	d.Tick(ctx)
	t := time.NewTicker(d.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.Tick(ctx)
		}
	}
}

type discovered struct {
	ip  netip.Addr
	err error
}

// Tick checks every record once. It returns the number of records that
// failed (discovery or update).
func (d *Daemon) Tick(ctx context.Context) (failed int) {
	cache := map[string]discovered{}
	for _, r := range d.Records {
		if ctx.Err() != nil {
			return failed
		}
		if err := d.check(ctx, r, cache); err != nil {
			failed++
			slog.Error("record check failed", "record", r, "endpoint", r.Endpoint, "err", err)
		}
	}
	return failed
}

func (d *Daemon) check(ctx context.Context, r *Record, cache map[string]discovered) error {
	ckey := fmt.Sprintf("%s|%d", r.Source.Key, r.Family)
	res, ok := cache[ckey]
	if !ok {
		res.ip, res.err = r.Source.Discover(ctx, r.Family)
		cache[ckey] = res
	}
	if res.err != nil {
		return fmt.Errorf("discovering address (%s): %w", r.Source.Method, res.err)
	}
	ip := res.ip
	if (r.Family == discovery.IPv4) != ip.Is4() {
		return fmt.Errorf("discovered %s which does not match record type", ip)
	}

	unchanged := ip == r.last
	stale := time.Since(r.lastUpdate) >= d.ForceUpdateAfter
	if unchanged && !stale {
		slog.Debug("address unchanged", "record", r, "ip", ip)
		return nil
	}

	slog.Info("setting record", "record", r, "ip", ip, "ttl", r.TTL, "forced", unchanged)
	uctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	_, err := r.Setter.SetRecords(uctx, r.Zone, []libdns.Record{
		libdns.Address{Name: r.Name, TTL: r.TTL, IP: ip},
	})
	if err != nil {
		return fmt.Errorf("setting record: %w", err)
	}
	r.last, r.lastUpdate = ip, time.Now()
	slog.Info("record updated", "record", r, "ip", ip)
	return nil
}
