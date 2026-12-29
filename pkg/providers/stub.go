package providers

import (
	"context"
	"log/slog"

	"github.com/libdns/libdns"
)

// Stub is a provider that only logs; useful for testing a config.
type Stub struct{}

func (Stub) SetRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	for _, r := range recs {
		rr := r.RR()
		slog.Info("stub provider: would set record", "zone", zone, "name", rr.Name, "type", rr.Type, "data", rr.Data, "ttl", rr.TTL)
	}
	return recs, nil
}

func init() { add[Stub]("stub") }
