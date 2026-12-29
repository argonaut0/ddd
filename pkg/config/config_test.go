package config

import (
	"strings"
	"testing"
	"time"
)

const base = `
endpoints:
  e: {provider: stub, zone: example.com}
records:
  - name: home
    endpoint: e
    type: aaaa
    discovery: {method: web, url: "https://x"}
`

func TestParseDefaults(t *testing.T) {
	c, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	r := c.Records[0]
	if r.Type != "AAAA" || r.Zone != "example.com." || r.TTL != DefaultTTL || c.Interval != DefaultInterval {
		t.Fatalf("bad defaults: %+v", r)
	}
}

func TestEnvExpansion(t *testing.T) {
	t.Setenv("DDD_T_SECRET", "p: a#b\n- c")
	c, err := Parse([]byte(strings.Replace(base, "provider: stub", "provider: stub, config: {k: \"${DDD_T_SECRET}\"}", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Endpoints["e"].Config["k"]; got != "p: a#b\n- c" {
		t.Fatalf("got %q", got)
	}
	_, err = Parse([]byte(strings.Replace(base, "zone: example.com", "zone: \"${DDD_T_UNSET}\"", 1)))
	if err == nil || !strings.Contains(err.Error(), "DDD_T_UNSET") {
		t.Fatalf("expected missing var error, got %v", err)
	}
}

func TestDurations(t *testing.T) {
	c, err := Parse([]byte("interval: 30s\nttl: 1m\n" + base))
	if err != nil {
		t.Fatal(err)
	}
	if c.Interval != 30*time.Second || c.TTL != time.Minute {
		t.Fatalf("%v %v", c.Interval, c.TTL)
	}
}

func TestInvalid(t *testing.T) {
	cases := map[string]string{
		"unknown endpoint": strings.Replace(base, "endpoint: e", "endpoint: z", 1),
		"bad type":         strings.Replace(base, "type: aaaa", "type: MX", 1),
		"no zone":          strings.Replace(base, ", zone: example.com", "", 1),
		"typo key":         strings.Replace(base, "name: home", "nmae: home", 1),
		"no discovery":     strings.Replace(base, `    discovery: {method: web, url: "https://x"}`, "", 1),
		"duplicate":        base + "  - {name: home, endpoint: e, type: AAAA, discovery: {method: web, url: x}}\n",
	}
	for name, y := range cases {
		if _, err := Parse([]byte(y)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
