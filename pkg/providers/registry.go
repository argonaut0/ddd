// Package providers is a registry of libdns providers that can be configured
// from plain key/value maps (e.g. decoded from YAML).
//
// Every provider is registered by name via add (see all.go, which is
// generated from providers.list). Configuration keys are matched against the
// provider struct's fields, using the json tag name if present and the Go
// field name otherwise, ignoring case, underscores and dashes. So
// "api_token", "APIToken" and "api-token" are all equivalent.
package providers

//go:generate go run ./internal/gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/libdns/libdns"
)

// Factory returns a new, zero-valued provider.
type Factory func() libdns.RecordSetter

var registry = map[string]Factory{}

// Register makes a provider available under name. It panics on duplicates.
func Register(name string, f Factory) {
	if _, dup := registry[name]; dup {
		panic("providers: duplicate registration of " + name)
	}
	registry[name] = f
}

// add registers provider type P (whose pointer must implement
// libdns.RecordSetter) under name. This is all a new provider needs.
func add[P any, PT interface {
	*P
	libdns.RecordSetter
}](name string) {
	Register(name, func() libdns.RecordSetter { return PT(new(P)) })
}

// Names returns all registered provider names, sorted.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Field describes one configuration key of a provider.
type Field struct {
	Key  string // canonical config key
	Type string // human readable Go type
}

// Fields lists the configuration keys accepted by provider name.
func Fields(name string) ([]Field, error) {
	f, ok := registry[name]
	if !ok {
		return nil, unknownProvider(name)
	}
	fields := fieldsOf(reflect.TypeOf(f()).Elem())
	out := make([]Field, 0, len(fields))
	for _, fi := range fields {
		out = append(out, Field{Key: fi.key, Type: fi.typ.String()})
	}
	return out, nil
}

// New creates provider name and configures it from cfg.
func New(name string, cfg map[string]any) (libdns.RecordSetter, error) {
	f, ok := registry[name]
	if !ok {
		return nil, unknownProvider(name)
	}
	p := f()
	if err := configure(p, cfg); err != nil {
		return nil, fmt.Errorf("provider %q: %w", name, err)
	}
	return p, nil
}

func unknownProvider(name string) error {
	return fmt.Errorf("unknown provider %q (run `ddd providers` for the list)", name)
}

type fieldInfo struct {
	key  string // canonical key as understood by encoding/json
	typ  reflect.Type
	norm string
}

func normalize(s string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(s))
}

// fieldsOf returns the settable, exported (possibly embedded) fields of struct t.
func fieldsOf(t reflect.Type) []fieldInfo {
	var out []fieldInfo
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		tag := sf.Tag.Get("json")
		if tag == "-" {
			continue
		}
		tagName, _, _ := strings.Cut(tag, ",")
		if sf.Anonymous && tagName == "" {
			ft := sf.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				out = append(out, fieldsOf(ft)...)
				continue
			}
		}
		if !sf.IsExported() || !settable(sf.Type) {
			continue
		}
		key := tagName
		if key == "" {
			key = sf.Name
		}
		out = append(out, fieldInfo{key: key, typ: sf.Type, norm: normalize(key)})
	}
	return out
}

func settable(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Func, reflect.Chan, reflect.Interface, reflect.UnsafePointer, reflect.Complex64, reflect.Complex128:
		return false
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return settable(t.Elem())
	case reflect.Map:
		return settable(t.Key()) && settable(t.Elem())
	case reflect.Struct:
		return t.PkgPath() != "net/http"
	}
	return true
}

var durationType = reflect.TypeOf(time.Duration(0))

// configure applies cfg to the struct pointed to by p.
func configure(p any, cfg map[string]any) error {
	fields := fieldsOf(reflect.TypeOf(p).Elem())
	byNorm := make(map[string]fieldInfo, len(fields))
	for _, f := range fields {
		byNorm[f.norm] = f
	}

	canonical := make(map[string]any, len(cfg))
	for k, v := range cfg {
		f, ok := byNorm[normalize(k)]
		if !ok {
			keys := make([]string, len(fields))
			for i, f := range fields {
				keys[i] = f.key
			}
			return fmt.Errorf("unknown config key %q (valid keys: %s)", k, strings.Join(keys, ", "))
		}
		if f.typ == durationType {
			if s, ok := v.(string); ok {
				d, err := time.ParseDuration(s)
				if err != nil {
					return fmt.Errorf("config key %q: %w", k, err)
				}
				v = int64(d)
			}
		}
		canonical[f.key] = v
	}

	raw, err := json.Marshal(canonical)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(p); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}
	return nil
}
