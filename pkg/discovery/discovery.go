// Package discovery finds the machine's current public IP address.
//
// Methods register themselves with register; a method is configured from a
// small struct whose yaml tags define the accepted options.
package discovery

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"sort"

	"gopkg.in/yaml.v3"
)

// Family selects the IP version to discover.
type Family int

const (
	IPv4 Family = 4
	IPv6 Family = 6
)

func (f Family) String() string { return fmt.Sprintf("IPv%d", int(f)) }

// Discoverer finds the current address of the given family.
type Discoverer interface {
	Discover(ctx context.Context, family Family) (netip.Addr, error)
}

// Source is a configured Discoverer. Sources with equal Keys are
// interchangeable, which lets callers share results between records.
type Source struct {
	Discoverer
	Method string
	Key    string
}

var methods = map[string]func(opts *yaml.Node) (Discoverer, error){}

// register adds a discovery method whose options decode into T.
func register[T any](name string, build func(T) (Discoverer, error)) {
	methods[name] = func(opts *yaml.Node) (Discoverer, error) {
		var t T
		if opts != nil {
			buf, err := yaml.Marshal(opts)
			if err != nil {
				return nil, err
			}
			dec := yaml.NewDecoder(bytes.NewReader(buf))
			dec.KnownFields(true)
			if err := dec.Decode(&t); err != nil {
				return nil, err
			}
		}
		return build(t)
	}
}

// Methods returns the registered method names, sorted.
func Methods() []string {
	var out []string
	for m := range methods {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// Build creates a Source from a mapping node like
//
//	method: web
//	url: https://icanhazip.com
func Build(spec *yaml.Node) (*Source, error) {
	for spec != nil && spec.Kind == yaml.AliasNode {
		spec = spec.Alias // YAML anchors shared between records
	}
	if spec == nil || spec.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("discovery must be a mapping with a \"method\" key")
	}
	var method string
	opts := &yaml.Node{Kind: yaml.MappingNode, Tag: spec.Tag}
	for i := 0; i+1 < len(spec.Content); i += 2 {
		k, v := spec.Content[i], spec.Content[i+1]
		if k.Value == "method" {
			method = v.Value
			continue
		}
		opts.Content = append(opts.Content, k, v)
	}
	if method == "" {
		return nil, fmt.Errorf("discovery: missing \"method\" (one of %v)", Methods())
	}
	build, ok := methods[method]
	if !ok {
		return nil, fmt.Errorf("discovery: unknown method %q (one of %v)", method, Methods())
	}
	d, err := build(opts)
	if err != nil {
		return nil, fmt.Errorf("discovery %q: %w", method, err)
	}
	canon, _ := yaml.Marshal(opts) // mapping order is preserved, good enough as a key
	return &Source{Discoverer: d, Method: method, Key: method + "\n" + string(canon)}, nil
}
