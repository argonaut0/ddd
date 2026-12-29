package ddd

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/argonaut0/ddd/pkg/discovery"
	"github.com/libdns/libdns"
)

type fakeSource struct {
	ip    netip.Addr
	err   error
	calls int
}

func (f *fakeSource) Discover(context.Context, discovery.Family) (netip.Addr, error) {
	f.calls++
	return f.ip, f.err
}

type fakeSetter struct {
	sets []libdns.Record
	err  error
}

func (f *fakeSetter) SetRecords(_ context.Context, _ string, r []libdns.Record) ([]libdns.Record, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.sets = append(f.sets, r...)
	return r, nil
}

func newRec(src *fakeSource, set *fakeSetter, fam discovery.Family) *Record {
	return &Record{Name: "h", Zone: "z.", Family: fam, TTL: time.Minute,
		Source: &discovery.Source{Discoverer: src, Method: "fake", Key: "k"}, Setter: set}
}

func TestTickUpdatesOnlyOnChange(t *testing.T) {
	src := &fakeSource{ip: netip.MustParseAddr("192.0.2.1")}
	set := &fakeSetter{}
	d := &Daemon{ForceUpdateAfter: time.Hour, Records: []*Record{newRec(src, set, discovery.IPv4)}}
	ctx := context.Background()

	d.Tick(ctx)
	d.Tick(ctx)
	if len(set.sets) != 1 {
		t.Fatalf("expected 1 update, got %d", len(set.sets))
	}
	src.ip = netip.MustParseAddr("192.0.2.2")
	d.Tick(ctx)
	if len(set.sets) != 2 {
		t.Fatalf("expected update after change, got %d", len(set.sets))
	}
	d.ForceUpdateAfter = 0 // everything is stale
	d.Tick(ctx)
	if len(set.sets) != 3 {
		t.Fatalf("expected forced update, got %d", len(set.sets))
	}
}

func TestTickRetriesFailures(t *testing.T) {
	src := &fakeSource{ip: netip.MustParseAddr("2001:db8::1")}
	set := &fakeSetter{err: errors.New("boom")}
	d := &Daemon{ForceUpdateAfter: time.Hour, Records: []*Record{newRec(src, set, discovery.IPv6)}}
	ctx := context.Background()

	if d.Tick(ctx) != 1 {
		t.Fatal("expected a failure")
	}
	set.err = nil
	if d.Tick(ctx) != 0 || len(set.sets) != 1 {
		t.Fatal("expected retry to succeed")
	}
}

func TestDiscoveryIsSharedAndFamilyChecked(t *testing.T) {
	src := &fakeSource{ip: netip.MustParseAddr("192.0.2.1")}
	set := &fakeSetter{}
	a, b := newRec(src, set, discovery.IPv4), newRec(src, set, discovery.IPv4)
	d := &Daemon{ForceUpdateAfter: time.Hour, Records: []*Record{a, b}}
	d.Tick(context.Background())
	if src.calls != 1 || len(set.sets) != 2 {
		t.Fatalf("calls=%d sets=%d", src.calls, len(set.sets))
	}

	wrong := &Daemon{ForceUpdateAfter: time.Hour, Records: []*Record{newRec(src, set, discovery.IPv6)}}
	if wrong.Tick(context.Background()) != 1 {
		t.Fatal("expected family mismatch to fail")
	}
}
