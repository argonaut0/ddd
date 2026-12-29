package providers

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// Every registered provider must be constructible, and every key it
// advertises must be accepted (for string fields, which is nearly all).
func TestAllProvidersConfigurable(t *testing.T) {
	names := Names()
	if len(names) < 80 {
		t.Fatalf("expected many providers, got %d", len(names))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			p, err := New(name, nil)
			if err != nil {
				t.Fatal(err)
			}
			fields := fieldsOf(reflect.TypeOf(p).Elem())
			cfg := map[string]any{}
			for _, f := range fields {
				if f.typ.Kind() == reflect.String {
					cfg[strings.ToUpper(f.key)] = "x" // case-insensitive match
				}
			}
			if _, err := New(name, cfg); err != nil {
				t.Fatalf("config %v: %v", cfg, err)
			}
		})
	}
}

func TestConfigure(t *testing.T) {
	p, err := New("cloudflare", map[string]any{"api-token": "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if got := reflect.ValueOf(p).Elem().FieldByName("APIToken").String(); got != "tok" {
		t.Fatalf("APIToken = %q", got)
	}

	if _, err := New("cloudflare", map[string]any{"api_tokne": "x"}); err == nil || !strings.Contains(err.Error(), "valid keys") {
		t.Fatalf("expected unknown key error, got %v", err)
	}
	if _, err := New("nope", nil); err == nil {
		t.Fatal("expected unknown provider error")
	}
	if _, err := New("cloudflare", map[string]any{"api_token": 5}); err == nil {
		t.Fatal("expected type error")
	}
}

func TestDurationStrings(t *testing.T) {
	type dur struct {
		Wait time.Duration `json:"wait"`
	}
	var d dur
	if err := configure(&d, map[string]any{"Wait": "90s"}); err != nil {
		t.Fatal(err)
	}
	if d.Wait != 90*time.Second {
		t.Fatalf("got %v", d.Wait)
	}
}
