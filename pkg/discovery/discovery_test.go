package discovery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"gopkg.in/yaml.v3"
)

func node(t *testing.T, s string) *yaml.Node {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(s), &n); err != nil {
		t.Fatal(err)
	}
	return n.Content[0]
}

func TestBuildErrors(t *testing.T) {
	for _, y := range []string{
		"{}", "{method: nope}", "{method: web}", "{method: web, url: x, urll: y}", "{method: interface}", "[a]",
	} {
		if _, err := Build(node(t, y)); err == nil {
			t.Errorf("%s: expected error", y)
		}
	}
}

func TestKeyEqualForEqualSpecs(t *testing.T) {
	a, _ := Build(node(t, "{method: web, url: http://x}"))
	b, _ := Build(node(t, "{method: web, url: http://x}"))
	c, _ := Build(node(t, "{method: web, url: http://y}"))
	if a.Key != b.Key || a.Key == c.Key {
		t.Fatal("keys should identify equal specs")
	}
}

func TestWeb(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, " 127.0.0.1 ")
	}))
	defer srv.Close()
	src, err := Build(node(t, fmt.Sprintf("{method: web, url: %q}", srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	ip, err := src.Discover(context.Background(), IPv4)
	if err != nil || ip != netip.MustParseAddr("127.0.0.1") {
		t.Fatalf("ip=%v err=%v", ip, err)
	}
}

func TestAlias(t *testing.T) {
	doc := node(t, "a: &w {method: interface, name: lo}\nb: *w")
	if _, err := Build(doc.Content[3]); err != nil {
		t.Fatal(err)
	}
}
