// Package config loads and validates the ddd YAML configuration.
package config

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultInterval    = 2 * time.Minute
	DefaultForceUpdate = 30 * time.Minute
	DefaultTTL         = 5 * time.Minute
)

type Config struct {
	// How often addresses are checked.
	Interval time.Duration `yaml:"interval"`
	// Push a record even when its address is unchanged after this long.
	ForceUpdateAfter time.Duration `yaml:"force_update_after"`
	// Default TTL for records that do not set their own.
	TTL      time.Duration `yaml:"ttl"`
	LogLevel string        `yaml:"log_level"`

	// Named DNS provider accounts, referenced by records.
	Endpoints map[string]Endpoint `yaml:"endpoints"`
	Records   []Record            `yaml:"records"`
}

// Endpoint is a configured DNS provider account.
type Endpoint struct {
	// Name of a libdns provider, see `ddd providers`.
	Provider string `yaml:"provider"`
	// Default zone for records using this endpoint.
	Zone string `yaml:"zone"`
	// Provider specific settings, see `ddd providers <name>`. Credentials
	// must come from ${ENV}, {file: path} or the environment, never literals.
	Config map[string]any `yaml:"config"`
}

// Record is one DNS record to keep up to date.
type Record struct {
	// Name relative to the zone, "@" for the zone apex.
	Name     string `yaml:"name"`
	Endpoint string `yaml:"endpoint"`
	// Zone overrides the endpoint's zone.
	Zone string `yaml:"zone"`
	// A or AAAA.
	Type string        `yaml:"type"`
	TTL  time.Duration `yaml:"ttl"`
	// Discovery is passed to discovery.Build.
	Discovery yaml.Node `yaml:"discovery"`
}

// Load reads, expands ${ENV} references in, decodes and validates path.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

func Parse(raw []byte) (*Config, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	// Secrets must not be literals; check the config as written, before expansion.
	var written Config
	if err := doc.Decode(&written); err != nil {
		return nil, err
	}
	if err := checkNoLiteralSecrets(&written); err != nil {
		return nil, err
	}

	var missing []string
	expand(&doc, &missing)
	if len(missing) > 0 {
		return nil, fmt.Errorf("undefined environment variables referenced: %s", strings.Join(missing, ", "))
	}
	expanded, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, err
	}

	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(expanded))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expand substitutes ${VAR} in string scalars only, so values containing
// YAML metacharacters can't change the document structure.
func expand(n *yaml.Node, missing *[]string) {
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!str" || n.Tag == "") {
		n.Value = envRef.ReplaceAllStringFunc(n.Value, func(m string) string {
			name := envRef.FindStringSubmatch(m)[1]
			v, ok := os.LookupEnv(name)
			if !ok {
				*missing = append(*missing, name)
			}
			return v
		})
		if envRef.MatchString(n.Value) {
			n.Style = yaml.DoubleQuotedStyle
		}
	}
	for _, c := range n.Content {
		expand(c, missing)
	}
}

func (c *Config) validate() error {
	if c.Interval == 0 {
		c.Interval = DefaultInterval
	}
	if c.ForceUpdateAfter == 0 {
		c.ForceUpdateAfter = DefaultForceUpdate
	}
	if c.TTL == 0 {
		c.TTL = DefaultTTL
	}
	if c.Interval < 0 || c.ForceUpdateAfter < 0 || c.TTL < 0 {
		return fmt.Errorf("interval, force_update_after and ttl must be positive")
	}
	if len(c.Records) == 0 {
		return fmt.Errorf("no records configured")
	}
	for name, e := range c.Endpoints {
		if e.Provider == "" {
			return fmt.Errorf("endpoint %q: provider is required", name)
		}
	}
	seen := map[string]bool{}
	for i := range c.Records {
		r := &c.Records[i]
		where := fmt.Sprintf("records[%d]", i)
		if r.Name == "" {
			return fmt.Errorf("%s: name is required", where)
		}
		where = fmt.Sprintf("records[%d] (%s)", i, r.Name)
		ep, ok := c.Endpoints[r.Endpoint]
		if !ok {
			return fmt.Errorf("%s: unknown endpoint %q", where, r.Endpoint)
		}
		r.Type = strings.ToUpper(r.Type)
		if r.Type != "A" && r.Type != "AAAA" {
			return fmt.Errorf("%s: type must be A or AAAA, got %q", where, r.Type)
		}
		if r.Zone == "" {
			r.Zone = ep.Zone
		}
		if r.Zone == "" {
			return fmt.Errorf("%s: zone is required (set it on the record or its endpoint)", where)
		}
		r.Zone = strings.TrimSuffix(r.Zone, ".") + "."
		if r.TTL == 0 {
			r.TTL = c.TTL
		}
		if r.Discovery.Kind == 0 {
			return fmt.Errorf("%s: discovery is required", where)
		}
		key := r.Endpoint + "|" + r.Zone + "|" + r.Name + "|" + r.Type
		if seen[key] {
			return fmt.Errorf("%s: duplicate record %s %s in %s", where, r.Type, r.Name, r.Zone)
		}
		seen[key] = true
	}
	return nil
}
